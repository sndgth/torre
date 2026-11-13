package scraper

import (
	"os"
	"testing"
	"time"
)

func TestParseSize(t *testing.T) {
	mib := func(v float64) int64 { return int64(v * 1024 * 1024) }
	gib := func(v float64) int64 { return int64(v * 1024 * 1024 * 1024) }
	cases := map[string]int64{
		"192.27 MiB": mib(192.27),
		"1.66 GiB":   gib(1.66),
		"637.75 MiB": mib(637.75),
		"4.54 GiB":   gib(4.54),
	}
	for in, want := range cases {
		if got := ParseSize(in); got != want {
			t.Errorf("ParseSize(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseUploaded(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	cases := map[string]time.Time{
		"40 mins ago": now.Add(-40 * time.Minute),
		"2 hours ago": now.Add(-2 * time.Hour),
		"3 days ago":  now.AddDate(0, 0, -3),
		"11-05 21:22": time.Date(2026, 11, 5, 21, 22, 0, 0, time.UTC),
		"11-05 2019":  time.Date(2019, 11, 5, 0, 0, 0, 0, time.UTC),
	}
	for in, want := range cases {
		if got := ParseUploaded(in, now); !got.Equal(want) {
			t.Errorf("ParseUploaded(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestParsePage(t *testing.T) {
	b, err := os.ReadFile("testdata/page.html")
	if err != nil {
		t.Skip("no fixture")
	}
	rows, err := ParsePage(string(b), DefaultBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 30 {
		t.Fatalf("got %d rows, want 30", len(rows))
	}
	first := rows[0]
	if first.Name != "Shetland S11E01 720p HEVC x265-MeGusta" {
		t.Errorf("name %q", first.Name)
	}
	if first.InfoHash != "a97f214a276aa0412726b16dbf9896a4b0ec40c2" {
		t.Errorf("info hash %q", first.InfoHash)
	}
	if first.Seeders != 6 || first.Leechers != 10 {
		t.Errorf("seeders/leechers %d/%d", first.Seeders, first.Leechers)
	}
	if first.Size != 201609707 {
		t.Errorf("size %d", first.Size)
	}
	if first.TPBURL == "" || first.Magnet == "" {
		t.Errorf("missing urls")
	}
}
