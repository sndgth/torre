package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/torrents"
)

// A download from an earlier run has no live session, so removal used to skip
// the disk entirely. It must delete the folder recorded when it started.
func TestRemoveDownloadDeletesFilesOfFinishedDownload(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := store.Open(ctx, filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	media := t.TempDir()
	eng, err := torrents.New(ctx, torrents.Config{DownloadDir: media})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)

	const hash = "fa151318f8cec27c341e8eb21b11b8b70cc5f8ed"
	const name = "Tyson Fury 2026 1080p WEB-DL HEVC x265-RMTeam"
	if _, err := s.SavePage(ctx, "src", []scraper.Torrent{{
		InfoHash: hash, Name: name, Magnet: "magnet:?xt=urn:btih:" + hash,
	}}); err != nil {
		t.Fatal(err)
	}
	folder := eng.DirFor(name, hash)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "movie.mkv"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = s.SetDownload(ctx, hash, folder, "done", "")

	a := newApp()
	a.store = s
	a.engine = eng
	a.downloadDir = media
	a.downloadStatuses = map[string]torrents.Status{}
	a.downloadPeers = map[string][]torrents.Peer{}
	a.reload()
	if len(a.downloads) != 1 {
		t.Fatalf("downloads = %d, want 1", len(a.downloads))
	}

	a.removeDownload(hash, true)

	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("folder still on disk after removing the download: %v", err)
	}
	a.reload()
	if len(a.downloads) != 0 {
		t.Fatalf("removed download is still listed: %+v", a.downloads)
	}
}

// Keeping the files is the default, and the entry still leaves Downloads.
func TestRemoveDownloadKeepsFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := store.Open(ctx, filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	media := t.TempDir()
	eng, err := torrents.New(ctx, torrents.Config{DownloadDir: media})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)

	const hash = "1111111111111111111111111111111111111111"
	folder := filepath.Join(media, "Kept [11111111]")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SavePage(ctx, "src", []scraper.Torrent{{
		InfoHash: hash, Name: "Kept", Magnet: "magnet:?xt=urn:btih:" + hash,
	}}); err != nil {
		t.Fatal(err)
	}
	_ = s.SetDownload(ctx, hash, folder, "done", "")

	a := newApp()
	a.store = s
	a.engine = eng
	a.downloadDir = media
	a.downloadStatuses = map[string]torrents.Status{}
	a.downloadPeers = map[string][]torrents.Peer{}
	a.reload()

	a.removeDownload(hash, false)

	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("folder should still be there: %v", err)
	}
	a.reload()
	if len(a.downloads) != 0 {
		t.Fatalf("removed download is still listed: %+v", a.downloads)
	}
}

func TestDownloadDirForPrefersRecordedFolder(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := store.Open(ctx, filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	eng, err := torrents.New(ctx, torrents.Config{DownloadDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)

	const hash = "2222222222222222222222222222222222222222"
	if _, err := s.SavePage(ctx, "src", []scraper.Torrent{{
		InfoHash: hash, Name: "Moved", Magnet: "magnet:?xt=urn:btih:" + hash,
	}}); err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.store = s
	a.engine = eng
	a.downloadStatuses = map[string]torrents.Status{}
	a.downloadPeers = map[string][]torrents.Peer{}

	// No recorded folder: fall back to the folder the engine would use today.
	if got, want := a.downloadDirFor(hash), eng.DirFor("Moved", hash); got != want {
		t.Fatalf("downloadDirFor = %q, want %q", got, want)
	}

	// A recorded folder wins, because the download folder setting may have
	// changed since the download started.
	old := filepath.Join(a.engine.Config().DownloadDir, "old-place [22222222]")
	_ = s.SetDownload(ctx, hash, old, "done", "")
	a.reload()
	if got := a.downloadDirFor(hash); got != old {
		t.Fatalf("downloadDirFor = %q, want the recorded %q", got, old)
	}
}
