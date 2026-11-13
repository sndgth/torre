package media

import "testing"

func TestParseShow(t *testing.T) {
	cases := []struct {
		name, category string
		kind           Kind
		title          string
		season, ep     int
		year           int
		quality, codec string
	}{
		{"Shetland S11E01 720p HEVC x265-MeGusta", "Video > HD - TV shows", Show, "Shetland", 11, 1, 0, "720p", "x265"},
		{"The.Real.Housewives.of.Orange.County.S20E19.1080p.HEVC.x265-MeGusta", "Video > HD - TV shows", Show, "The Real Housewives of Orange County", 20, 19, 0, "1080p", "x265"},
		{"MobLand.S02E08.1080p.WEBRip.10Bit.DDP5.1.x265-NeoNoir", "Video > HD - TV shows", Show, "MobLand", 2, 8, 0, "1080p", "x265"},
		{"9-1-1 S10E05 720p x264-FENiX", "Video > HD - TV shows", Show, "9-1-1", 10, 5, 0, "720p", "x264"},
		{"Brothers.2026.S01.Complete.1080p.WEBRip.10Bit.DDP5.1.x265-NeoNoir", "Video > HD - TV shows", Show, "Brothers", 1, 0, 2026, "1080p", "x265"},
		{"Mum.Im.Alien.Pregnant.2026.1080p.WEBRip.10Bit.DDP5.1.x265-NeoNoir", "Video > HD - Movies", Movie, "Mum Im Alien Pregnant", 0, 0, 2026, "1080p", "x265"},
		{"Resident.Evil.2026.2160p.iT.WEBRip.DDP5.1.Atmos.DV.HDR10P+.x265-NeoNoir", "Video > UHD/4k - Movies", Movie, "Resident Evil", 0, 0, 2026, "2160p", "x265"},
		{"The Samurai And The Prisoner 2026 1080p Japanese WEB-DL HEVC x265 BONE", "Video > HD - Movies", Movie, "The Samurai And The Prisoner", 0, 0, 2026, "1080p", "x265"},
		{"1923 S02E01 1080p", "Video > HD - TV shows", Show, "1923", 2, 1, 1923, "1080p", ""},
	}
	for _, c := range cases {
		got := Parse(c.name, c.category)
		if got.Kind != c.kind {
			t.Errorf("%q: kind %q, want %q", c.name, got.Kind, c.kind)
		}
		if got.Title != c.title {
			t.Errorf("%q: title %q, want %q", c.name, got.Title, c.title)
		}
		if got.Season != c.season || got.Episode != c.ep {
			t.Errorf("%q: S%02dE%02d, want S%02dE%02d", c.name, got.Season, got.Episode, c.season, c.ep)
		}
		if got.Year != c.year {
			t.Errorf("%q: year %d, want %d", c.name, got.Year, c.year)
		}
		if got.Quality != c.quality {
			t.Errorf("%q: quality %q, want %q", c.name, got.Quality, c.quality)
		}
		if got.Codec != c.codec {
			t.Errorf("%q: codec %q, want %q", c.name, got.Codec, c.codec)
		}
	}
}

func TestBestVideo(t *testing.T) {
	names := []string{"Sample/sample.mkv", "Show/S01E01.mkv", "Show/S01E01.srt", "Show/featurette.mp4"}
	sizes := []int64{100, 900, 1, 50}
	if got := BestVideo(names, sizes); got != 1 {
		t.Fatalf("BestVideo = %d, want 1", got)
	}
}
