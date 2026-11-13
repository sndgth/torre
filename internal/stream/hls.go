package stream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/torre/app/internal/torrents"
)

// job is one FFmpeg conversion writing HLS into a directory.
type job struct {
	key      string
	dir      string
	playlist string
	cmd      *exec.Cmd
	stderr   bytes.Buffer

	mu       sync.Mutex
	finished bool
	err      string
	started  time.Time
}

func (j *job) setErr(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.err == "" {
		j.err = err.Error()
	}
}

func (j *job) errorText() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.err
}

func (j *job) isFinished() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.finished
}

func (j *job) stop() {
	if j.cmd != nil && j.cmd.Process != nil {
		_ = j.cmd.Process.Kill()
	}
}

// startHLS starts FFmpeg for a file and waits for its first segment.
func (s *Server) startHLS(ctx context.Context, sess *torrents.Session, index int, mode Mode) (string, error) {
	s.mu.Lock()
	ffmpeg := s.ffmpeg
	s.mu.Unlock()
	if ffmpeg == "" {
		var err error
		ffmpeg, err = exec.LookPath("ffmpeg")
		if err != nil {
			return "", ErrFFmpegMissing
		}
	}
	key := fmt.Sprintf("%s:%d:%s", sess.InfoHash, index, mode)
	s.mu.Lock()
	if j := s.jobs[key]; j != nil {
		s.mu.Unlock()
		if errText := j.errorText(); errText != "" {
			return "", errors.New(errText)
		}
		if err := waitPlaylist(ctx, j); err != nil {
			return "", err
		}
		return s.hlsURL(sess.InfoHash, index, mode), nil
	}
	dir := filepath.Join(s.cacheDir, sess.InfoHash, fmt.Sprintf("%d-%s", index, mode))
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.mu.Unlock()
		return "", err
	}
	playlist := filepath.Join(dir, "index.m3u8")
	input := s.StreamURL(sess.InfoHash, index)
	args := []string{
		"-hide_banner", "-nostdin", "-y", "-loglevel", "error",
		"-probesize", "12M", "-analyzeduration", "12M",
		"-i", input,
		"-map", "0:v:0?", "-map", "0:a:0?",
		"-sn", "-dn",
	}
	if mode == Transcode {
		args = append(args,
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "21",
			"-pix_fmt", "yuv420p", "-profile:v", "high", "-level", "4.1",
			"-c:a", "aac", "-b:a", "192k", "-ac", "2",
		)
	} else {
		args = append(args,
			"-c:v", "copy",
			"-c:a", "aac", "-b:a", "192k", "-ac", "2",
		)
	}
	args = append(args,
		"-f", "hls",
		"-hls_time", "4",
		"-hls_playlist_type", "event",
		"-hls_flags", "independent_segments",
		"-hls_segment_type", "mpegts",
		"-hls_segment_filename", filepath.Join(dir, "seg%05d.ts"),
		playlist,
	)
	cmd := exec.Command(ffmpeg, args...)
	configureProcess(cmd)
	j := &job{key: key, dir: dir, playlist: playlist, cmd: cmd, started: time.Now()}
	cmd.Stderr = &j.stderr
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("starting FFmpeg: %w", err)
	}
	s.jobs[key] = j
	s.mu.Unlock()

	go func() {
		err := cmd.Wait()
		j.mu.Lock()
		j.finished = true
		if err != nil && j.err == "" {
			msg := strings.TrimSpace(j.stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			if len(msg) > 600 {
				msg = msg[len(msg)-600:]
			}
			j.err = msg
		}
		j.mu.Unlock()
	}()

	if err := waitPlaylist(ctx, j); err != nil {
		// A conversion that could not start should not linger or block a
		// retry.
		if !j.isFinished() {
			j.stop()
		}
		s.mu.Lock()
		delete(s.jobs, key)
		s.mu.Unlock()
		_ = os.RemoveAll(dir)
		return "", err
	}
	return s.hlsURL(sess.InfoHash, index, mode), nil
}

func (s *Server) hlsURL(infoHash string, index int, mode Mode) string {
	return fmt.Sprintf("%s/hls/%s/%d/%s/index.m3u8", s.base, infoHash, index, mode)
}

// waitPlaylist waits until FFmpeg wrote a playlist with a segment.
func waitPlaylist(ctx context.Context, j *job) error {
	deadline := time.Now().Add(90 * time.Second)
	for {
		if errText := j.errorText(); errText != "" {
			return errors.New(errText)
		}
		if b, err := os.ReadFile(j.playlist); err == nil {
			if strings.Contains(string(b), "#EXTINF") || strings.Contains(string(b), "#EXT-X-ENDLIST") {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return errors.New("FFmpeg is taking too long to produce the stream; try an external player")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// handleHLS serves a conversion's playlist and segments.
func (s *Server) handleHLS(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/hls/"), "/")
	if len(parts) < 4 {
		http.NotFound(w, r)
		return
	}
	infoHash, idxText, mode := parts[0], parts[1], parts[2]
	name := strings.Join(parts[3:], "/")
	if name == "" || strings.Contains(name, "..") || path.IsAbs(name) || strings.Contains(name, `\`) {
		http.NotFound(w, r)
		return
	}
	index, err := parseIndex(idxText)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	key := fmt.Sprintf("%s:%d:%s", infoHash, index, Mode(mode))
	s.mu.Lock()
	j := s.jobs[key]
	s.mu.Unlock()
	if j == nil {
		http.Error(w, "stream is not ready", http.StatusNotFound)
		return
	}
	file := filepath.Join(j.dir, filepath.FromSlash(name))
	// Keep the file inside the job's directory.
	rel, err := filepath.Rel(j.dir, file)
	if err != nil || strings.HasPrefix(rel, "..") {
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(file); err != nil {
		// FFmpeg may be about to write it; let the player retry.
		http.Error(w, "segment is not ready", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentTypeOf(file))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, file)
}

func parseIndex(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, errors.New("empty")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errors.New("not a number")
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}

// CleanupOld removes conversions older than a day.
func (s *Server) CleanupOld() {
	entries, err := os.ReadDir(s.cacheDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(s.cacheDir, e.Name()))
		}
	}
}

// StopHLS stops a conversion and removes its files.
func (s *Server) StopHLS(infoHash string, index int) {
	s.mu.Lock()
	var stopped []*job
	for key, j := range s.jobs {
		if strings.HasPrefix(key, fmt.Sprintf("%s:%d:", infoHash, index)) {
			stopped = append(stopped, j)
			delete(s.jobs, key)
		}
	}
	s.mu.Unlock()
	for _, j := range stopped {
		j.stop()
		_ = os.RemoveAll(j.dir)
	}
}

// ClearCache removes every conversion, stopping the ones running.
func (s *Server) ClearCache() {
	s.mu.Lock()
	jobs := make([]*job, 0, len(s.jobs))
	for _, j := range s.jobs {
		jobs = append(jobs, j)
	}
	s.jobs = map[string]*job{}
	s.mu.Unlock()
	for _, j := range jobs {
		j.stop()
	}
	_ = os.RemoveAll(s.cacheDir)
	_ = os.MkdirAll(s.cacheDir, 0o755)
}
