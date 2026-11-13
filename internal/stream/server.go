// Package stream serves torrent files to the app's video player over
// local HTTP, with byte ranges, and remuxes or transcodes them to HLS with
// FFmpeg when the system player cannot open the original file.
package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/torre/app/internal/torrents"
)

// Mode says how a file reaches the player.
type Mode string

const (
	// Auto plays MP4 directly and remuxes other containers.
	Auto Mode = "auto"
	// Direct serves the torrent file as it is.
	Direct Mode = "direct"
	// Remux copies the streams into HLS without re-encoding.
	Remux Mode = "remux"
	// Transcode encodes H.264 and AAC into HLS.
	Transcode Mode = "transcode"
)

// Server is the local streaming HTTP server.
type Server struct {
	eng      *torrents.Engine
	ln       net.Listener
	srv      *http.Server
	base     string
	cacheDir string
	ffmpeg   string

	mu    sync.Mutex
	jobs  map[string]*job
	start time.Time
}

// New starts a server on a loopback port.
func New(eng *torrents.Engine, cacheDir, ffmpeg string) (*Server, error) {
	if cacheDir == "" {
		cacheDir = filepath.Join(os.TempDir(), "torre-transcodes")
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{
		eng:      eng,
		ln:       ln,
		cacheDir: cacheDir,
		ffmpeg:   ffmpeg,
		jobs:     map[string]*job{},
		start:    time.Now(),
	}
	s.base = "http://" + ln.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/stream/", s.handleStream)
	mux.HandleFunc("/hls/", s.handleHLS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "ok")
	})
	s.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go s.srv.Serve(ln)
	return s, nil
}

// BaseURL is the local server's address.
func (s *Server) BaseURL() string { return s.base }

// Close stops the server and every FFmpeg job.
func (s *Server) Close() {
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
	_ = s.srv.Close()
}

// StreamURL is the direct URL of a file in a session.
func (s *Server) StreamURL(infoHash string, index int) string {
	return fmt.Sprintf("%s/stream/%s/%d", s.base, url.PathEscape(infoHash), index)
}

// PlaybackURL picks how to play a file and returns the URL the player
// opens. codec is the release's codec, as "x265" or "x264".
func (s *Server) PlaybackURL(ctx context.Context, s2 *torrents.Session, index int, codec string, mode Mode) (string, Mode, error) {
	files := s2.Files()
	if index < 0 || index >= len(files) {
		return "", mode, fmt.Errorf("file %d is not in the torrent", index)
	}
	file := files[index]
	chosen := mode
	if chosen == "" || chosen == Auto {
		switch {
		case runtime.GOOS == "linux":
			// GStreamer plays Matroska, HEVC, AVI and WebM directly with its
			// base and libav plugins. Direct also avoids an FFmpeg pass.
			chosen = Direct
		case isDirectContainer(file.Path) && !needsConversion(codec):
			chosen = Direct
		case needsConversion(codec):
			chosen = Transcode
		default:
			chosen = Remux
		}
	}
	if chosen == Direct {
		return s.StreamURL(s2.InfoHash, index), chosen, nil
	}
	url, err := s.startHLS(ctx, s2, index, chosen)
	return url, chosen, err
}

func isDirectContainer(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".m4v", ".mov":
		return true
	}
	return false
}

func needsConversion(codec string) bool {
	switch strings.ToLower(codec) {
	case "x265", "hevc", "h.265", "av1", "vp9", "xvid", "divx":
		return true
	}
	return false
}

// handleStream serves a torrent file with byte ranges.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/stream/"), "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	infoHash := parts[0]
	index, err := strconv.Atoi(parts[1])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sess := s.eng.Get(infoHash)
	if sess == nil {
		http.Error(w, "torrent is not open", http.StatusNotFound)
		return
	}
	reader, size, err := sess.Reader(r.Context(), index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer reader.Close()
	name := filepath.Base(sess.FilePath(index))
	if name == "." || name == string(filepath.Separator) {
		name = "video"
	}
	w.Header().Set("Content-Type", contentTypeOf(name))
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "no-store")
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename=%q`, disposition, name))
	http.ServeContent(w, r, name, time.Time{}, &sizeReader{reader, size})
}

type sizeReader struct {
	io.ReadSeeker
	size int64
}

func (r *sizeReader) Seek(offset int64, whence int) (int64, error) {
	// Serving a file's size should not seek a torrent reader to its end
	// and wait for a piece there.
	if whence == io.SeekEnd && offset == 0 {
		if _, err := r.ReadSeeker.Seek(0, io.SeekCurrent); err != nil {
			return 0, err
		}
		return r.size, nil
	}
	return r.ReadSeeker.Seek(offset, whence)
}

// contentTypeOf names the type of a media file.
func contentTypeOf(name string) string {
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".mkv":
		return "video/x-matroska"
	case ".webm":
		return "video/webm"
	case ".avi":
		return "video/x-msvideo"
	case ".ts", ".m2ts":
		return "video/mp2t"
	case ".m3u8":
		return "application/vnd.apple.mpegurl"
	case ".m4s", ".mp4s":
		return "video/iso.segment"
	case ".srt":
		return "application/x-subrip"
	case ".vtt":
		return "text/vtt"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}

// ErrFFmpegMissing reports a machine without FFmpeg, which is needed for
// remuxing and transcoding.
var ErrFFmpegMissing = errors.New("FFmpeg is not installed: install it to play this format, or open the stream in an external player")

// SetFFmpeg changes the FFmpeg binary used for new conversions. An empty
// path finds ffmpeg on PATH.
func (s *Server) SetFFmpeg(path string) {
	s.mu.Lock()
	s.ffmpeg = path
	s.mu.Unlock()
}
