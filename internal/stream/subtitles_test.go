package stream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/torre/app/internal/subs"
)

// makeSubtitleVideo writes a small Matroska file with one embedded English
// SubRip track and returns its path. It skips the test when FFmpeg or its
// encoders are not available.
func makeSubtitleVideo(t *testing.T) string {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	srt := filepath.Join(dir, "en.srt")
	const text = "1\n00:00:00,500 --> 00:00:01,500\nHello there\n\n2\n00:00:02,000 --> 00:00:03,000\nSecond line\n"
	if err := os.WriteFile(srt, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "video.mkv")
	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=3:size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=duration=3",
		"-i", srt,
		"-map", "0:v", "-map", "1:a", "-map", "2:s",
		"-c:v", "mpeg4", "-c:a", "mp2", "-c:s", "srt",
		"-metadata:s:s:0", "language=eng",
		"-metadata:s:s:0", "title=English",
		out,
	)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("this ffmpeg cannot build the sample: %v: %s", err, b)
	}
	return out
}

func TestProbeAndExtractEmbeddedSubtitles(t *testing.T) {
	file := makeSubtitleVideo(t)
	media := &Server{}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	tracks, err := media.ProbeSubtitleStreams(ctx, file)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if len(tracks) != 1 {
		t.Fatalf("got %d tracks, want 1: %+v", len(tracks), tracks)
	}
	if tracks[0].Codec != "subrip" {
		t.Errorf("codec = %q, want subrip", tracks[0].Codec)
	}
	if tracks[0].Language != "eng" {
		t.Errorf("language = %q, want eng", tracks[0].Language)
	}
	if tracks[0].Title != "English" {
		t.Errorf("title = %q, want English", tracks[0].Title)
	}

	check := func(name string, at string) {
		t.Helper()
		tracks, err := media.ProbeSubtitleStreams(ctx, at)
		if err != nil {
			t.Fatalf("%s probe: %v", name, err)
		}
		if len(tracks) != 1 {
			t.Fatalf("%s: got %d tracks, want 1", name, len(tracks))
		}
		data, err := media.ExtractSubtitleStream(ctx, at, tracks[0].Index)
		if err != nil {
			t.Fatalf("%s extract: %v", name, err)
		}
		cues, err := subs.Parse("embedded.srt", data)
		if err != nil {
			t.Fatalf("%s parse: %v", name, err)
		}
		if len(cues) != 2 || !strings.Contains(cues[0].Text, "Hello there") {
			t.Fatalf("%s: unexpected cues: %+v", name, cues)
		}
	}
	check("file", file)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, err := os.Open(file)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "video/x-matroska")
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, "video.mkv", st.ModTime(), f)
	}))
	defer srv.Close()
	check("http", srv.URL+"/stream/hash/0")
}

// TestProbeWithFFmpegFallback covers machines where only FFmpeg ships: the
// stream listing is read from its input report.
func TestProbeWithFFmpegFallback(t *testing.T) {
	file := makeSubtitleVideo(t)
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	tracks, err := probeFFmpeg(ctx, ffmpeg, file)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if len(tracks) != 1 {
		t.Fatalf("got %d tracks, want 1: %+v", len(tracks), tracks)
	}
	if tracks[0].Codec != "subrip" || tracks[0].Language != "eng" || tracks[0].Title != "English" {
		t.Fatalf("unexpected track: %+v", tracks[0])
	}
}

// TestProbeWithoutFFprobe checks the fallback a machine that ships FFmpeg
// alone relies on.
func TestProbeWithoutFFprobe(t *testing.T) {
	file := makeSubtitleVideo(t)
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	ffmpeg := filepath.Join(dir, "ffmpeg")
	if err := os.Symlink(real, ffmpeg); err != nil {
		t.Skipf("cannot stage ffmpeg: %v", err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	media := &Server{ffmpeg: ffmpeg}
	tracks, err := media.ProbeSubtitleStreams(ctx, file)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if len(tracks) != 1 || tracks[0].Codec != "subrip" {
		t.Fatalf("unexpected tracks: %+v", tracks)
	}
}
