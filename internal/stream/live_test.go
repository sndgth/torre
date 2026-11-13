package stream

import (
	"context"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/torre/app/internal/torrents"
)

const testMagnet = "magnet:?xt=urn:btih:1178A5CC2EF6AFBF1F82A116BB004B87100E8322&dn=9-1-1+S10E05+720p+x264-FENiX&tr=udp%3A%2F%2Ftracker.opentrackr.org%3A1337&tr=udp%3A%2F%2Ftracker.openbittorrent.com%3A6969%2Fannounce"

func TestLiveStream(t *testing.T) {
	if os.Getenv("TORRE_LIVE") == "" {
		t.Skip("set TORRE_LIVE=1")
	}
	e, err := torrents.New(context.Background(), torrents.Config{DownloadDir: t.TempDir(), MetadataTimeout: 90 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	s, err := e.Add(ctx, testMagnet, "", "", "stream")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WaitInfo(ctx); err != nil {
		t.Fatal(err)
	}
	best := s.BestFile(-1)
	if err := s.ChooseFile(best); err != nil {
		t.Fatal(err)
	}
	srv, err := New(e, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	url := srv.StreamURL(s.InfoHash, best)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Range", "bytes=0-65535")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("status %d", resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	if len(b) != 65536 {
		t.Fatalf("got %d bytes", len(b))
	}
	t.Logf("served %d bytes, content type %s", len(b), resp.Header.Get("Content-Type"))

	// A remux should start and produce a playlist.
	if _, err := os.Stat("/usr/bin/ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	hls, err := srv.startHLS(ctx, s, best, Remux)
	if err != nil {
		t.Fatalf("hls: %v", err)
	}
	t.Logf("hls %s", hls)
	resp2, err := http.Get(hls)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp2.Body, 4096))
	t.Logf("playlist: %s", string(body))
}
