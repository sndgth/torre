package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/torre/app/internal/scraper"
)

func TestStoreDoesNotReseedDeletedSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reseed.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSource(context.Background(), "bone"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sources, err := s.Sources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range sources {
		if src.ID == "bone" {
			t.Fatal("deleted default source came back")
		}
	}
}

func TestStoreSaveList(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(context.Background(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	n, err := s.SavePage(ctx, "jajaja", []scraper.Torrent{{
		InfoHash: "a97f214a276aa0412726b16dbf9896a4b0ec40c2",
		Name:     "Shetland S11E01 720p HEVC x265-MeGusta",
		Magnet:   "magnet:?xt=urn:btih:a97f214a276aa0412726b16dbf9896a4b0ec40c2",
		Category: "Video > HD - TV shows",
		Uploader: "jajaja",
		Size:     192 * 1024 * 1024,
		Seeders:  6,
		Leechers: 10,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("new = %d, want 1", n)
	}
	list, err := s.List(ctx, Filter{Kind: "show", Sort: "seeders"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Title != "Shetland" || list[0].Season != 11 || list[0].Episode != 1 {
		t.Fatalf("list = %+v", list)
	}
	st, err := s.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Total != 1 || st.Shows != 1 {
		t.Fatalf("stats = %+v", st)
	}
	if err := s.SetWatchlist(ctx, list[0].InfoHash, true); err != nil {
		t.Fatal(err)
	}
	for _, f := range []Filter{{Watchlist: true}, {Watchlist: true, Kind: "show"}, {}, {Kind: "show"}} {
		w, err := s.List(ctx, f)
		t.Logf("filter %+v -> %d, %v", f, len(w), err)
	}
	w, err := s.List(ctx, Filter{Watchlist: true})
	if err != nil || len(w) != 1 {
		t.Fatalf("watchlist = %v, %v", w, err)
	}
}
