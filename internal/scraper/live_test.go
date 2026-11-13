package scraper

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/torre/app/internal/media"
)

func TestLiveOnePage(t *testing.T) {
	if os.Getenv("TORRE_LIVE") == "" {
		t.Skip("set TORRE_LIVE=1 to hit the network")
	}
	s := New()
	s.Delay = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var rows []Torrent
	stats, err := s.ScrapeUser(ctx, DefaultSources[0], 1, func(tr Torrent) error {
		rows = append(rows, tr)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
	for i, r := range rows[:min(5, len(rows))] {
		info := media.Parse(r.Name, r.Category)
		t.Logf("%d: %s | %s | seeders %d | %s | %s", i, r.Name, info.Kind, r.Seeders, info.Title, info.Subtitle())
	}
	t.Logf("stats: %+v", stats)
}
