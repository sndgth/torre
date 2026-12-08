package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// SubtitleStream is an embedded subtitle track of a video file, as FFprobe
// reports it.
type SubtitleStream struct {
	// Index is the stream's index in the container, for FFmpeg's -map.
	Index    int    `json:"index"`
	Codec    string `json:"codec_name"`
	Language string `json:"-"`
	Title    string `json:"-"`
	Forced   bool   `json:"-"`
	Default  bool   `json:"-"`
}

// ErrFFprobeMissing reports a machine without FFprobe, which lists the
// subtitle tracks embedded in a video.
var ErrFFprobeMissing = errors.New("FFprobe is not installed: install FFmpeg to read embedded subtitles")

// ProbeSubtitleStreams lists the subtitle tracks embedded in the media at
// input, which can be a local path or an HTTP URL.
func (s *Server) ProbeSubtitleStreams(ctx context.Context, input string) ([]SubtitleStream, error) {
	ffprobe, err := s.ffprobe()
	if err != nil {
		// FFprobe usually ships next to FFmpeg, but some builds and app
		// bundles ship FFmpeg alone. It lists the same streams in its input
		// report, so use it instead of reporting no subtitles.
		ffmpeg, ferr := s.ffmpegBinary()
		if ferr != nil {
			return nil, err
		}
		return probeFFmpeg(ctx, ffmpeg, input)
	}
	return probeFFprobe(ctx, ffprobe, input)
}

// probeFFprobe asks FFprobe for the container's subtitle streams.
func probeFFprobe(ctx context.Context, ffprobe, input string) ([]SubtitleStream, error) {
	cmd := exec.CommandContext(ctx, ffprobe,
		"-v", "error",
		// A torrent that just started may need a moment before it serves the
		// header and the index a stream listing reads; look further in.
		"-probesize", "12M",
		"-analyzeduration", "12M",
		"-select_streams", "s",
		"-show_entries", "stream=index,codec_name:stream_tags=language,title:stream_disposition=forced,default",
		"-of", "json",
		input,
	)
	configureProcess(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("reading subtitle tracks: %s", msg)
	}
	var report struct {
		Streams []struct {
			Index       int            `json:"index"`
			Codec       string         `json:"codec_name"`
			Tags        map[string]any `json:"tags"`
			Disposition struct {
				Forced  int `json:"forced"`
				Default int `json:"default"`
			} `json:"disposition"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		return nil, fmt.Errorf("reading subtitle tracks: %w", err)
	}
	tracks := make([]SubtitleStream, 0, len(report.Streams))
	for _, st := range report.Streams {
		tracks = append(tracks, SubtitleStream{
			Index:    st.Index,
			Codec:    st.Codec,
			Language: tagString(st.Tags, "language"),
			Title:    tagString(st.Tags, "title"),
			Forced:   st.Disposition.Forced != 0,
			Default:  st.Disposition.Default != 0,
		})
	}
	return tracks, nil
}

// reFFmpegSubtitle matches FFmpeg's input report lines such as
//
//	Stream #0:2(eng): Subtitle: subrip (srt)
//	Stream #0:3[0x1c](eng): Subtitle: hdmv_pgs_subtitle
var reFFmpegSubtitle = regexp.MustCompile(
	`^\s*Stream #0:(\d+)(?:\[0x[0-9a-fA-F]+\])?(?:\(([^)]*)\))?: Subtitle: ([\w.-]+)`)

// probeFFmpeg reads the subtitle streams out of FFmpeg's input report. It is
// the fallback for machines without FFprobe.
func probeFFmpeg(ctx context.Context, ffmpeg, input string) ([]SubtitleStream, error) {
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-nostdin", "-loglevel", "info",
		"-probesize", "12M", "-analyzeduration", "12M",
		"-i", input,
	)
	configureProcess(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard
	// FFmpeg exits with an error when no output file is given; the stream
	// report on stderr is what matters here.
	_ = cmd.Run()
	report := stderr.String()
	if !strings.Contains(report, "Input #0") {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(report)
		if len(msg) > 600 {
			msg = msg[len(msg)-600:]
		}
		if msg == "" {
			msg = "FFmpeg printed no stream information"
		}
		return nil, fmt.Errorf("reading subtitle tracks: %s", msg)
	}
	lines := splitLines(report)
	var tracks []SubtitleStream
	for i := 0; i < len(lines); i++ {
		m := reFFmpegSubtitle.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		index, _ := strconv.Atoi(m[1])
		st := SubtitleStream{Index: index, Codec: m[3], Language: m[2]}
		rest := lines[i][len(m[0]):]
		st.Default = strings.Contains(rest, "(default)")
		st.Forced = strings.Contains(rest, "(forced)")
		// The tag lines that follow the stream line, until the next stream
		// or the end of the input section.
		for j := i + 1; j < len(lines); j++ {
			line := lines[j]
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "Stream #") || !strings.HasPrefix(line, " ") {
				break
			}
			i = j
			name, value, ok := strings.Cut(trimmed, ":")
			if !ok {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "title":
				st.Title = strings.TrimSpace(value)
			case "language":
				if st.Language == "" {
					st.Language = strings.TrimSpace(value)
				}
			}
		}
		tracks = append(tracks, st)
	}
	return tracks, nil
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

// tagString reads a tag FFprobe reported, which is normally a string but is
// decoded as a generic value so one odd tag cannot fail the whole listing.
func tagString(tags map[string]any, key string) string {
	v, ok := tags[key]
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	return ""
}

// ExtractSubtitleStream converts one embedded subtitle track to SubRip,
// which the app parses like any other subtitle file.
func (s *Server) ExtractSubtitleStream(ctx context.Context, input string, index int) ([]byte, error) {
	ffmpeg, err := s.ffmpegBinary()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-nostdin", "-loglevel", "error",
		"-probesize", "12M", "-analyzeduration", "12M",
		"-i", input,
		"-map", fmt.Sprintf("0:%d", index),
		"-c:s", "srt",
		"-f", "srt",
		"pipe:1",
	)
	configureProcess(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if strings.Contains(msg, "only possible from text to text or bitmap to bitmap") {
			return nil, errors.New("this embedded track holds bitmap subtitles (PGS or VobSub), which cannot be shown as text")
		}
		if len(msg) > 600 {
			msg = msg[len(msg)-600:]
		}
		return nil, fmt.Errorf("extracting the subtitle track: %s", msg)
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, errors.New("the subtitle track is empty")
	}
	return out, nil
}

// ffmpegBinary finds the FFmpeg binary, the configured one or PATH's.
func (s *Server) ffmpegBinary() (string, error) {
	s.mu.Lock()
	ffmpeg := s.ffmpeg
	s.mu.Unlock()
	if ffmpeg != "" {
		return ffmpeg, nil
	}
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", ErrFFmpegMissing
	}
	return path, nil
}

// ffprobe finds FFprobe next to the configured FFmpeg, or on PATH.
func (s *Server) ffprobe() (string, error) {
	name := "ffprobe"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	s.mu.Lock()
	ffmpeg := s.ffmpeg
	s.mu.Unlock()
	if ffmpeg != "" {
		local := filepath.Join(filepath.Dir(ffmpeg), name)
		if st, err := os.Stat(local); err == nil && !st.IsDir() {
			return local, nil
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", ErrFFprobeMissing
	}
	return path, nil
}
