package torrents

import (
	"context"
	"io"
	"os"
	"testing"
	"time"
)

const testMagnet = "magnet:?xt=urn:btih:1178A5CC2EF6AFBF1F82A116BB004B87100E8322&dn=9-1-1+S10E05+720p+x264-FENiX&tr=udp%3A%2F%2Ftracker.opentrackr.org%3A1337&tr=udp%3A%2F%2Ftracker.openbittorrent.com%3A6969%2Fannounce"

func TestLiveMetadata(t *testing.T) {
	if os.Getenv("TORRE_LIVE") == "" {
		t.Skip("set TORRE_LIVE=1")
	}
	e, err := New(context.Background(), Config{DownloadDir: t.TempDir(), MetadataTimeout: 90 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	s, err := e.Add(ctx, testMagnet, "", "", "stream")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WaitInfo(ctx); err != nil {
		t.Fatal(err)
	}
	files := s.Files()
	t.Logf("name %q files %d", s.t.Name(), len(files))
	for i, f := range files {
		t.Logf("%d: %s (%d)", i, f.Path, f.Size)
	}
	best := s.BestFile(-1)
	if best < 0 {
		t.Fatal("no video")
	}
	if err := s.ChooseFile(best); err != nil {
		t.Fatal(err)
	}
	r, size, err := s.Reader(ctx, best)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	buf := make([]byte, 4096)
	n, err := r.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("read %d of %d bytes", n, size)
	st := s.Status()
	t.Logf("status %+v", st)
}

func TestStatusBeforeInfo(t *testing.T) {
	e, err := New(context.Background(), Config{DownloadDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	s, err := e.Add(context.Background(), testMagnet, "", "", "download")
	if err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	t.Logf("status before info: %+v", st)
	if !st.MetadataPending {
		t.Fatal("expected metadata pending")
	}
}

func TestLiveMemoryStream(t *testing.T) {
	if os.Getenv("TORRE_LIVE") == "" {
		t.Skip("set TORRE_LIVE=1")
	}
	dir := t.TempDir()
	e, err := New(context.Background(), Config{DownloadDir: dir, MetadataTimeout: 90 * time.Second, StreamCacheBytes: 32 << 20})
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
	r, size, err := s.Reader(ctx, best)
	if err != nil {
		t.Fatal(err)
	}
	const want = 40 << 20
	n, err := io.CopyN(io.Discard, r, want)
	r.Close()
	if err != nil {
		t.Fatalf("read %d: %v", n, err)
	}
	if cache := s.CacheBytes(); cache > 34<<20 {
		t.Fatalf("cache bytes %d > cap", cache)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("streaming wrote to disk: %v", entries)
	}
	t.Logf("read %d of %d, cache %d, no files on disk", n, size, s.CacheBytes())

	// Seeking back to an evicted piece must re-download it.
	r2, _, err := s.Reader(ctx, best)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64<<10)
	if _, err := r2.Read(buf); err != nil {
		t.Fatal(err)
	}
	r2.Close()
	t.Log("seek back to start read ok")

	if err := s.PromoteToDownload(ctx); err != nil {
		t.Fatal(err)
	}
	if s.UsesMemory() {
		t.Fatal("still memory after promotion")
	}
	s.DownloadAll()
	if s.Dir == "" {
		t.Fatal("no download dir after promotion")
	}
	t.Logf("promoted to download in %s", s.Dir)
}
