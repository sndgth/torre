package torrents

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(context.Background(), Config{DownloadDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

func makeFolder(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "movie.mkv"), []byte("pieces"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A finished download from an earlier run has no session left in the engine.
// Removing it with the delete option must still delete its folder, which the
// caller passes in from the database.
func TestRemoveDeletesFolderWithoutSession(t *testing.T) {
	e := newTestEngine(t)
	const hash = "fa151318f8cec27c341e8eb21b11b8b70cc5f8ed"
	dir := e.DirFor("Tyson Fury 2026 1080p", hash)
	makeFolder(t, dir)

	if err := e.Remove(hash, dir, true); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("folder is still on disk: %v", err)
	}
}

// Removing without the delete option leaves the media where it is.
func TestRemoveKeepsFolderWhenNotDeleting(t *testing.T) {
	e := newTestEngine(t)
	const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	dir := e.DirFor("Kept", hash)
	makeFolder(t, dir)

	if err := e.Remove(hash, dir, false); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("folder should still be there: %v", err)
	}
}

// Asking to delete files for a download with no known folder has to be an
// error, so the interface can say the files were left behind.
func TestRemoveWithoutFolderReports(t *testing.T) {
	e := newTestEngine(t)
	err := e.Remove("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "", true)
	if err == nil {
		t.Fatal("expected an error when the folder is unknown")
	}
}

// The folder comes from the database, so a stale row must never be able to
// delete the root, the home folder, the download folder or its parents.
func TestRemoveRefusesDangerousFolders(t *testing.T) {
	e := newTestEngine(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{
		"/",
		"",
		"relative/path",
		e.cfg.DownloadDir,
		filepath.Dir(e.cfg.DownloadDir),
		home,
	} {
		if err := e.removeDir(dir); err == nil {
			t.Fatalf("deleted %q", dir)
		}
	}
}
