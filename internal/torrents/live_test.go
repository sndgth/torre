package torrents

import (
	"context"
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
