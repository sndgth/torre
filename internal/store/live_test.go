package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/torre/app/internal/scraper"
)

func TestLiveScrapeSave(t *testing.T) {
	if os.Getenv("TORRE_LIVE") == "" {
		t.Skip("set TORRE_LIVE=1")
	}
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sc := scraper.New()
	sc.Delay = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	var batch []scraper.Torrent
	totalNew := 0
	flush := func() {
		if len(batch) > 0 {
			n, err := s.SavePage(ctx, "jajaja", batch)
			if err != nil {
				t.Fatal(err)
			}
			totalNew += n
			batch = batch[:0]
		}
	}
	stats, err := sc.ScrapeUser(ctx, scraper.DefaultSources[0], 2, func(tr scraper.Torrent) error {
		batch = append(batch, tr)
		if len(batch) >= 30 {
			flush()
		}
		return nil
	})
	flush()
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, Filter{Sort: "recent", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("stats %+v, new %d, source found %d, pages %d", st, totalNew, stats.Found, stats.Pages)
	for _, tt := range list {
		t.Logf("%s | %s | %s | seeders %d | scraped %s", tt.Title, tt.Kind, tt.EpisodeLabel(), tt.Seeders, tt.LastScraped.Format(time.RFC3339))
	}
	if st.Total < 30 {
		t.Fatalf("only %d rows", st.Total)
	}
}
