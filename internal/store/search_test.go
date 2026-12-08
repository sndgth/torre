package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/torre/app/internal/scraper"
)

func openSearchStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "search.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func torrent(hash, name, category string, upload time.Time) scraper.Torrent {
	return scraper.Torrent{
		InfoHash:   hash,
		Name:       name,
		Magnet:     "magnet:?xt=urn:btih:" + hash,
		Category:   category,
		Uploader:   "tester",
		UploadedAt: upload,
		ScrapedAt:  time.Now(),
	}
}

func TestFTSQuerySanitizesAndPrefixes(t *testing.T) {
	cases := map[string]string{
		"spider-man":     `"spider"* AND "man"*`,
		"  The Matrix  ": `"the"* AND "matrix"*`,
		"S01E01":         `"s01e01"*`,
		"c++":            `"c"*`,
		"---":            "",
		"the the":        `"the"*`,
	}
	for in, want := range cases {
		if got := ftsQuery(in); got != want {
			t.Errorf("ftsQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchFindsWhileTyping(t *testing.T) {
	s := openSearchStore(t)
	ctx := context.Background()
	_, err := s.SavePage(ctx, "tester", []scraper.Torrent{
		torrent("1111111111111111111111111111111111111111", "Spider-Man.Across.the.Spider-Verse.2023.2160p.WEB-DL.x265", "Video > HD - Movies", time.Now().Add(-48*time.Hour)),
		torrent("2222222222222222222222222222222222222222", "The.Matrix.1999.1080p.BluRay.x264", "Video > HD - Movies", time.Now().Add(-72*time.Hour)),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"spid", "spider man", "spider-man", "verse", "matrix 1999"} {
		list, err := s.List(ctx, Filter{Query: query, Sort: "relevance"})
		if err != nil {
			t.Fatalf("search %q: %v", query, err)
		}
		if len(list) == 0 {
			t.Fatalf("search %q returned nothing", query)
		}
	}
	list, err := s.List(ctx, Filter{Query: "spider", Sort: "relevance"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].InfoHash != "1111111111111111111111111111111111111111" {
		t.Fatalf("spider results = %+v", list)
	}
	// A word in the middle of a title still matches, through the fallback.
	list, err = s.List(ctx, Filter{Query: "ider"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].InfoHash != "1111111111111111111111111111111111111111" {
		t.Fatalf("substring results = %+v", list)
	}
}

func TestSearchIndexFollowsRenamedRelease(t *testing.T) {
	s := openSearchStore(t)
	ctx := context.Background()
	row := torrent("1111111111111111111111111111111111111111", "Old.Name.2024.1080p", "Video > HD - Movies", time.Now())
	if _, err := s.SavePage(ctx, "tester", []scraper.Torrent{row}); err != nil {
		t.Fatal(err)
	}
	row.Name = "New.Name.2025.2160p"
	if _, err := s.SavePage(ctx, "tester", []scraper.Torrent{row}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(ctx, Filter{Query: "new name"}); len(list) != 1 {
		t.Fatalf("renamed release not found: %+v", list)
	}
	if list, _ := s.List(ctx, Filter{Query: "old name"}); len(list) != 0 {
		t.Fatalf("old name still indexed: %+v", list)
	}
}

func TestUploadedSortUsesFirstSeenWhenUploadIsUnknown(t *testing.T) {
	s := openSearchStore(t)
	ctx := context.Background()
	_, err := s.SavePage(ctx, "tester", []scraper.Torrent{
		torrent("1111111111111111111111111111111111111111", "Known.Old.Release.2010.1080p", "Video > HD - Movies", time.Now().Add(-500*24*time.Hour)),
		torrent("2222222222222222222222222222222222222222", "Fresh.Release.With.No.Date.1080p", "Video > HD - Movies", time.Time{}),
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, Filter{Sort: "uploaded"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	if list[0].InfoHash != "2222222222222222222222222222222222222222" {
		t.Fatalf("release without an upload date was buried: %+v", list)
	}
	fresh, err := s.List(ctx, Filter{Sort: "new", Limit: 1})
	if err != nil || len(fresh) != 1 {
		t.Fatalf("new sort = %+v, %v", fresh, err)
	}
}

func TestNewSinceFiltersFirstSeen(t *testing.T) {
	s := openSearchStore(t)
	ctx := context.Background()
	old := time.Now().Add(-48 * time.Hour)
	if _, err := s.SavePage(ctx, "tester", []scraper.Torrent{
		torrent("1111111111111111111111111111111111111111", "Older.Release.1080p", "Video > HD - Movies", old),
	}); err != nil {
		t.Fatal(err)
	}
	// Move the only row into the past.
	if _, err := s.db.Execute(ctx, `UPDATE torrents SET first_seen=?`, old.Unix()); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CountNew(ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("CountNew = %d, %v, want 0", n, err)
	}
	if _, err := s.SavePage(ctx, "tester", []scraper.Torrent{
		torrent("2222222222222222222222222222222222222222", "Fresh.Release.1080p", "Video > HD - Movies", time.Now()),
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CountNew(ctx, time.Now().Add(-time.Hour)); err != nil || n != 1 {
		t.Fatalf("CountNew = %d, %v, want 1", n, err)
	}
	list, err := s.NewSince(ctx, time.Now().Add(-time.Hour), 10)
	if err != nil || len(list) != 1 || list[0].InfoHash != "2222222222222222222222222222222222222222" {
		t.Fatalf("NewSince = %+v, %v", list, err)
	}
}

func TestOpenBuildsSearchIndexForExistingLibrary(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SavePage(ctx, "tester", []scraper.Torrent{
		torrent("1111111111111111111111111111111111111111", "Legacy.Release.1080p.x265", "Video > HD - Movies", time.Now()),
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Make the database look like a 0.9 library: rows but no FTS index.
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DROP TRIGGER IF EXISTS torrents_ai`,
		`DROP TRIGGER IF EXISTS torrents_ad`,
		`DROP TRIGGER IF EXISTS torrents_au`,
		`DROP TABLE IF EXISTS torrents_fts`,
		`DELETE FROM settings WHERE key='fts_built_v1'`,
	} {
		if _, err := db.Execute(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List(ctx, Filter{Query: "legacy release"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].InfoHash != "1111111111111111111111111111111111111111" {
		t.Fatalf("rebuilt index returned %+v", list)
	}
}
