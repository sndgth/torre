package main

import (
	stdbytes "bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/stream"
	"github.com/torre/app/internal/torrents"
)

func TestRenderDashboard(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(context.Background(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	rows := []scraper.Torrent{
		{InfoHash: "1111111111111111111111111111111111111111", Name: "Shetland S11E01 720p HEVC x265-MeGusta", Magnet: "magnet:?xt=urn:btih:1111111111111111111111111111111111111111", Category: "Video > HD - TV shows", Uploader: "jajaja", Size: 201000000, Seeders: 6, Leechers: 10, UploadedAt: now, ScrapedAt: now},
		{InfoHash: "2222222222222222222222222222222222222222", Name: "Resident.Evil.2026.2160p.iT.WEBRip.DDP5.1.Atmos.DV.HDR10P+.x265-NeoNoir", Magnet: "magnet:?xt=urn:btih:2222222222222222222222222222222222222222", Category: "Video > UHD/4k - Movies", Uploader: "Donk0013", Size: 4870000000, Seeders: 140, Leechers: 349, UploadedAt: now.Add(-48 * time.Hour), ScrapedAt: now},
		{InfoHash: "3333333333333333333333333333333333333333", Name: "The Real Housewives of Orange County S20E19 1080p HEVC x265-MeGusta", Magnet: "magnet:?xt=urn:btih:3333333333333333333333333333333333333333", Category: "Video > HD - TV shows", Uploader: "jajaja", Size: 637000000, Seeders: 0, Leechers: 0, UploadedAt: now.Add(-2 * time.Hour), ScrapedAt: now},
		{InfoHash: "4444444444444444444444444444444444444444", Name: "MobLand.S02E08.1080p.WEBRip.10Bit.DDP5.1.x265-NeoNoir", Magnet: "magnet:?xt=urn:btih:4444444444444444444444444444444444444444", Category: "Video > HD - TV shows", Uploader: "Donk0013", Size: 1300000000, Seeders: 1055, Leechers: 1057, UploadedAt: now.Add(-7 * 24 * time.Hour), ScrapedAt: now},
	}
	if _, err := s.SavePage(context.Background(), "jajaja", rows); err != nil {
		t.Fatal(err)
	}
	_ = s.SetWatchlist(context.Background(), rows[0].InfoHash, true)
	a := newApp()
	a.store = s
	a.appearance = "dark"
	a.page = "dashboard"
	a.torrents, _ = s.List(context.Background(), store.Filter{Sort: "recent"})
	a.stats, _ = s.Stats(context.Background())
	a.sources, _ = s.Sources(context.Background())
	a.sourceCounts, _ = s.SourceCounts(context.Background())
	a.continueWatching, _ = s.ContinueWatching(context.Background(), 5)
	a.selectedIndex = 1
	a.selectedHash = a.torrents[1].InfoHash
	a.downloadStatuses = map[string]torrents.Status{}
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	if !tt.HasText("Dashboard") || !tt.HasText("Shetland") {
		t.Fatalf("texts: %v", tt.Texts())
	}
	f, err := os.Create("/tmp/torre-dashboard.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func testApp(t *testing.T) (*app, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(context.Background(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.Now()
	rows := []scraper.Torrent{
		{InfoHash: "1111111111111111111111111111111111111111", Name: "Shetland S11E01 720p HEVC x265-MeGusta", Magnet: "magnet:?xt=urn:btih:1111111111111111111111111111111111111111", Category: "Video > HD - TV shows", Uploader: "jajaja", Size: 201000000, Seeders: 6, Leechers: 10, UploadedAt: now, ScrapedAt: now},
		{InfoHash: "2222222222222222222222222222222222222222", Name: "Resident.Evil.2026.2160p.iT.WEBRip.DDP5.1.Atmos.DV.HDR10P+.x265-NeoNoir", Magnet: "magnet:?xt=urn:btih:2222222222222222222222222222222222222222", Category: "Video > UHD/4k - Movies", Uploader: "Donk0013", Size: 4870000000, Seeders: 140, Leechers: 349, UploadedAt: now.Add(-48 * time.Hour), ScrapedAt: now},
	}
	if _, err := s.SavePage(context.Background(), "jajaja", rows); err != nil {
		t.Fatal(err)
	}
	_ = s.SetDownload(context.Background(), rows[0].InfoHash, "/tmp/Torre/Shetland", "downloading", "")
	_ = s.SetMeta(context.Background(), rows[0].InfoHash, 900000000, []store.File{
		{InfoHash: rows[0].InfoHash, Index: 0, Path: "Shetland.S11E01.720p.mkv", Size: 890000000, Selected: true},
		{InfoHash: rows[0].InfoHash, Index: 1, Path: "Shetland.S11E01.srt", Size: 10000000, Selected: true},
	})
	a := newApp()
	a.store = s
	a.appearance = "dark"
	a.downloadDir = "/tmp/Torre"
	a.dataDir = dir
	a.dbPath = s.Path()
	eng, err := torrents.New(context.Background(), torrents.Config{DownloadDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	a.engine = eng
	a.stats, _ = s.Stats(context.Background())
	a.sources, _ = s.Sources(context.Background())
	a.sourceCounts, _ = s.SourceCounts(context.Background())
	a.torrents, _ = s.List(context.Background(), store.Filter{Sort: "recent"})
	a.continueWatching, _ = s.ContinueWatching(context.Background(), 5)
	a.downloads, _ = s.Downloads(context.Background())
	a.downloadStatuses = map[string]torrents.Status{
		rows[0].InfoHash: {InfoHash: rows[0].InfoHash, Length: 900000000, Completed: 360000000, Progress: 0.4, DownloadRate: 2_400_000, UploadRate: 300_000, Seeders: 22, Peers: 64, Pieces: 1024, PiecesComplete: 410, ETA: 4 * time.Minute,
			Files: []torrents.File{{Index: 0, Path: "Shetland.S11E01.720p.mkv", Size: 890000000, Completed: 350000000, Selected: true, Video: true}, {Index: 1, Path: "Shetland.S11E01.srt", Size: 10000000, Completed: 10000000, Selected: true}}},
	}
	a.downloadPeers = map[string][]torrents.Peer{
		rows[0].InfoHash: {{Address: "185.125.190.58:51413", Client: "qBittorrent 5.0", DownloadRate: 900000, Progress: 0.92}, {Address: "[2001:db8::1]:6881", Client: "Transmission 4", DownloadRate: 300000, Progress: 0.74}},
	}
	a.selectedDownload = rows[0].InfoHash
	a.selectedIndex = 1
	a.selectedHash = rows[1].InfoHash
	return a, s
}

func TestDefaultPlaybackModeIsRemux(t *testing.T) {
	a, _ := testApp(t)
	a.loadSettings()
	if a.playbackMode != stream.Remux {
		t.Fatalf("playbackMode = %q, want %q", a.playbackMode, stream.Remux)
	}
}

func TestScrapeScheduleLabelsRoundTrip(t *testing.T) {
	for _, minutes := range []int{0, 30, 60, 180, 360, 720, 1440} {
		label := scrapeScheduleLabel(minutes)
		if got := scrapeScheduleMinutes(label); got != minutes {
			t.Fatalf("scrapeScheduleMinutes(%q) = %d, want %d", label, got, minutes)
		}
	}
	if got, want := len(scrapeScheduleLabels()), len(scrapeSchedules); got != want {
		t.Fatalf("labels = %d, want %d", got, want)
	}
}

func TestScheduleNextScrape(t *testing.T) {
	a, _ := testApp(t)
	a.scrapeInterval = 0
	a.scheduleNextScrape()
	if !a.nextScrapeAt.IsZero() {
		t.Fatalf("next scrape = %v, want zero when the schedule is off", a.nextScrapeAt)
	}
	a.scrapeInterval = 60
	a.stats.LastScrape = time.Now().Add(-10 * time.Minute)
	a.scheduleNextScrape()
	if until := time.Until(a.nextScrapeAt); until < 45*time.Minute || until > 55*time.Minute {
		t.Fatalf("next scrape in %v, want about 50m", until)
	}
	a.stats.LastScrape = time.Now().Add(-2 * time.Hour)
	a.scheduleNextScrape()
	if time.Until(a.nextScrapeAt) > time.Minute {
		t.Fatalf("an overdue schedule should be due now, got %v", a.nextScrapeAt)
	}
}

func TestScheduledScrapeFiresWhenDue(t *testing.T) {
	a, _ := testApp(t)
	a.sources = nil // keep the test offline
	a.scrapeInterval = 60
	a.nextScrapeAt = time.Now().Add(-time.Minute)
	a.scheduledScrapeTick()
	if !strings.Contains(a.toast, "No sources enabled") {
		t.Fatalf("scrape did not start when due: %q", a.toast)
	}
	if !a.nextScrapeAt.After(time.Now()) {
		t.Fatalf("next scrape was not pushed out: %v", a.nextScrapeAt)
	}
	a.toast = ""
	a.scheduledScrapeTick()
	if a.toast != "" {
		t.Fatalf("scrape fired again before the interval: %q", a.toast)
	}
}

func TestScheduledScrapeOffDoesNothing(t *testing.T) {
	a, _ := testApp(t)
	a.sources = nil
	a.scrapeInterval = 0
	a.nextScrapeAt = time.Now().Add(-time.Minute)
	a.scheduledScrapeTick()
	if a.toast != "" {
		t.Fatalf("scraped with the schedule off: %q", a.toast)
	}
}

func scrollToLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	var last ui.Rect
	found := false
	for i := 0; i < 80; i++ {
		if r, ok := tt.Find(label); ok {
			last, found = r, true
			if r.Y >= 80 && r.Y+r.H <= 850 {
				return
			}
		}
		tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 100)
		tt.Frame()
	}
	t.Fatalf("%q was not brought into view: found=%v last=%+v", label, found, last)
}

func TestPageScrollSurvivesReload(t *testing.T) {
	a, s := testApp(t)
	now := time.Now()
	var rows []scraper.Torrent
	for i := 0; i < 40; i++ {
		hash := fmt.Sprintf("%040d", 5000+i)
		rows = append(rows, scraper.Torrent{
			InfoHash: hash, Name: fmt.Sprintf("Filler Release %02d 1080p WEBRip x265-GRP", i),
			Magnet: "magnet:?xt=urn:btih:" + hash, Category: "Video > HD - TV shows",
			Uploader: "jajaja", Size: 100_000_000, Seeders: 5, Leechers: 2,
			UploadedAt: now, ScrapedAt: now,
		})
	}
	if _, err := s.SavePage(context.Background(), "jajaja", rows); err != nil {
		t.Fatal(err)
	}
	a.page = "dashboard"
	a.reload()
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	for i := 0; i < 6; i++ {
		tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 100)
	}
	const label = "Filler Release 10 1080p WEBRip x265-GRP"
	before, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%q not found after scrolling", label)
	}
	// Reloading the library, as adding or removing a watchlist entry does,
	// leaves the page where it was.
	a.reload()
	tt.Frame()
	after, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%q not found after the reload", label)
	}
	if after != before {
		t.Fatalf("%q moved from %+v to %+v", label, before, after)
	}
}

func TestAppearanceAppliesImmediately(t *testing.T) {
	a, _ := testApp(t)
	a.page = "settings"
	a.appearance = "dark"
	a.editAppearance = "dark"
	a.editDownloadDir = a.downloadDir
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	scrollToLabel(t, tt, "Light")
	if err := tt.Click("Light"); err != nil {
		t.Fatal(err)
	}
	if a.appearance != "light" || a.editAppearance != "light" {
		t.Fatalf("appearance = %q, edit = %q", a.appearance, a.editAppearance)
	}
	if a.currentPalette().dark {
		t.Fatal("palette is still dark")
	}
	if got := a.store.GetSetting(context.Background(), "appearance", ""); got != "light" {
		t.Fatalf("saved appearance = %q", got)
	}
}

func TestAccentColorAppliesImmediately(t *testing.T) {
	a, _ := testApp(t)
	a.page = "settings"
	a.appearance = "dark"
	a.editAppearance = "dark"
	a.accentTheme = "pink"
	a.editAccent = "pink"
	a.editDownloadDir = a.downloadDir
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	scrollToLabel(t, tt, "Violet")
	if err := tt.Click("Violet"); err != nil {
		t.Fatal(err)
	}
	if a.accentTheme != "violet" || a.editAccent != "violet" {
		t.Fatalf("accent = %q, edit = %q", a.accentTheme, a.editAccent)
	}
	if got, want := a.currentPalette().accent, accentPresetFor("violet").dark[0]; got != want {
		t.Fatalf("accent color = %v, want %v", got, want)
	}
	if got := a.store.GetSetting(context.Background(), "accent", ""); got != "violet" {
		t.Fatalf("saved accent = %q", got)
	}
}

func TestPlayerBackReturnsToPreviousPage(t *testing.T) {
	a, _ := testApp(t)
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	f2.Pix[0] = 1
	var buf stdbytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{
		Image:  []*image.Paletted{f1, f2},
		Delay:  []int{10, 10},
		Config: image.Config{ColorModel: pal, Width: 2, Height: 2},
	}); err != nil {
		t.Fatal(err)
	}
	dec, err := ui.NewGIFDecoder(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	pl, err := ui.NewVideoPlayer(dec)
	if err != nil {
		t.Fatal(err)
	}
	a.page = "player"
	a.playerReturn = "downloads"
	a.player = pl
	a.playTorrent = &store.Torrent{InfoHash: "1111111111111111111111111111111111111111", Title: "Test release"}
	a.playFile = -1
	a.playFiles = nil
	a.playLoading = ""
	a.playError = ""

	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	// Back is applied on the next frame, after the top bar is done.
	tt.Frame()
	if a.playTorrent != nil || a.player != nil {
		t.Fatalf("player still open: torrent=%v player=%v", a.playTorrent, a.player)
	}
	if a.page != "downloads" {
		t.Fatalf("page = %q, want downloads", a.page)
	}
	if tt.HasText("Nothing playing") {
		t.Fatalf("player empty page was shown instead of the previous page: %v", tt.Texts())
	}
}

func TestPlayerBackFallsBackToDashboard(t *testing.T) {
	a, _ := testApp(t)
	a.page = "player"
	a.playerReturn = ""
	a.closePlayer()
	if a.page != "dashboard" {
		t.Fatalf("page = %q, want dashboard", a.page)
	}
}

func TestLeavingPlayerRemembersReturnPage(t *testing.T) {
	a, _ := testApp(t)
	tor := a.torrents[0]
	a.page = "player"
	a.playTorrent = &tor
	a.playerReturn = "downloads"
	a.goTo("watchlist")
	if a.playerReturn != "watchlist" {
		t.Fatalf("playerReturn = %q, want watchlist", a.playerReturn)
	}
}

func TestSettingsShowsScrapeSchedule(t *testing.T) {
	a, _ := testApp(t)
	a.page = "settings"
	a.editDownloadDir = a.downloadDir
	a.editPlayback = playbackLabel(a.playbackMode)
	a.editAppearance = a.appearance
	a.editSchedule = scrapeScheduleLabel(60)
	a.scrapeInterval = 60
	a.nextScrapeAt = time.Now().Add(50 * time.Minute)
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	for _, want := range []string{"Scrape at startup", "Repeat while open", "Every hour", "Next scheduled scrape: in 49m"} {
		if !tt.HasText(want) {
			t.Fatalf("settings missing %q: %v", want, tt.Texts())
		}
	}
}

func TestRenderPages(t *testing.T) {
	a, _ := testApp(t)
	for _, page := range []string{"downloads", "settings", "player", "stream", "sources", "discover"} {
		a.page = page
		if page == "discover" {
			// The search page, without the detail panel of a selection
			// made on another page.
			a.torrents = nil
			a.selectedIndex = -1
			a.selectedHash = ""
		}
		a.editDownloadDir = a.downloadDir
		a.editPlayback = "auto"
		a.editAppearance = "dark"
		a.editPages = 5
		a.editConns = 60
		a.editStreamCache = 512
		tt := ui.NewTester(a.view, 1380, 880)
		tt.SetDark(true)
		f, err := os.Create("/tmp/torre-" + page + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
	a.page = "dashboard"
	a.addOpen = true
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	f, err := os.Create("/tmp/torre-modal.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestRenderDiscover(t *testing.T) {
	a, _ := testApp(t)
	a.page = "discover"
	a.discoverQuery = "the matrix"
	a.discoverSearched = "the matrix"
	a.discoverResults = a.torrents
	a.discoverTotal = 2107
	a.discoverHasNext = true
	a.discoverPageNum = 2
	a.torrents = a.discoverResults
	a.selectedIndex = -1
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	for _, want := range []string{"Discover", "the matrix", "2 107", "Next page", "Previous", "Shetland"} {
		if !tt.HasText(want) {
			t.Fatalf("discover page is missing %q: %v", want, tt.Texts())
		}
	}
	f, err := os.Create("/tmp/torre-discover-results.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestRenderDiscoverHome(t *testing.T) {
	a, _ := testApp(t)
	a.page = "discover"
	a.torrents = nil
	a.selectedIndex = -1
	a.selectedHash = ""
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	for _, want := range []string{"Discover The Pirate Bay", "Search every uploader", "All categories", "The Matrix", "Open The Pirate Bay"} {
		if !tt.HasText(want) {
			t.Fatalf("discover search page is missing %q: %v", want, tt.Texts())
		}
	}
	f, err := os.Create("/tmp/torre-discover-home.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestSearchResultIsSavedOnlyWhenUsed(t *testing.T) {
	a, s := testApp(t)
	row := scraper.Torrent{
		InfoHash:   "5555555555555555555555555555555555555555",
		Name:       "An.Old.Film.1994.720p.BluRay.x264-GROUP",
		Magnet:     "magnet:?xt=urn:btih:5555555555555555555555555555555555555555&dn=An+Old+Film",
		Category:   "Video > HD - Movies",
		CategoryID: "207",
		Uploader:   "olduser",
		Seeders:    3,
		Leechers:   1,
		UploadedAt: time.Now().AddDate(-10, 0, 0),
		ScrapedAt:  time.Now(),
	}
	rows := searchedTorrents([]scraper.Torrent{row})
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	if rows[0].Title == "" || rows[0].Kind != media.Movie {
		t.Errorf("parsed result = %+v", rows[0])
	}
	if _, err := s.Get(context.Background(), row.InfoHash); err == nil {
		t.Fatal("the search result was saved before it was used")
	}
	saved, err := a.saveSearched(rows[0])
	if err != nil {
		t.Fatal(err)
	}
	if saved.InfoHash != row.InfoHash || saved.Uploader != "olduser" {
		t.Errorf("saved = %+v", saved)
	}
	if _, err := s.Get(context.Background(), row.InfoHash); err != nil {
		t.Fatalf("the used result is not in the library: %v", err)
	}
	if _, err := a.saveSearched(rows[0]); err != nil {
		t.Fatalf("saving twice failed: %v", err)
	}
}

func TestEmptyDiscoverSearchCancelsTheOldOne(t *testing.T) {
	a, _ := testApp(t)
	canceled := false
	a.discoverCancel = func() { canceled = true }
	a.discoverLoading = true
	a.discoverQuery = "   "
	a.discoverSearched = "the matrix"
	a.discoverResults = a.torrents
	a.discoverTotal = 2107
	a.discoverHasNext = true
	a.discoverPageNum = 2
	a.selectedIndex = 0
	a.selectedHash = a.torrents[0].InfoHash

	a.startDiscoverSearch(3)

	if !canceled {
		t.Fatal("the running search was not cancelled")
	}
	if a.discoverLoading {
		t.Error("the cleared search is still loading")
	}
	if a.discoverSearched != "" || a.discoverResults != nil || a.torrents != nil {
		t.Error("the old results survived an empty query")
	}
	if a.discoverErr == "" {
		t.Error("an empty query did not explain itself")
	}
	if a.discoverPageNum != 1 || a.discoverTotal != 0 || a.discoverHasNext {
		t.Errorf("page state = %d/%d/%v", a.discoverPageNum, a.discoverTotal, a.discoverHasNext)
	}
	if a.selectedIndex != -1 || a.selectedHash != "" {
		t.Errorf("selection = %d/%q", a.selectedIndex, a.selectedHash)
	}
}

func TestRenderPlayer(t *testing.T) {
	a, _ := testApp(t)
	// A tiny animated GIF plays without the system's media framework.
	var buf stdbytes.Buffer
	pal := color.Palette{color.RGBA{230, 0, 126, 255}, color.RGBA{10, 10, 16, 255}}
	g := &gif.GIF{LoopCount: 0}
	for i := 0; i < 2; i++ {
		img := image.NewPaletted(image.Rect(0, 0, 64, 36), pal)
		for x := 0; x < 64; x++ {
			for y := 0; y < 36; y++ {
				img.SetColorIndex(x, y, uint8((x/8+i)%2))
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 50)
	}
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	d, err := ui.NewGIFDecoder(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	pl, err := ui.NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	defer pl.Close()
	a.page = "player"
	tor := a.torrents[0]
	a.playTorrent = &tor
	a.player = pl
	a.playFile = 0
	a.playFiles = []torrents.File{{Index: 0, Path: "Shetland.S11E01.720p.mkv", Size: 900000000, Video: true}}
	a.playStatus = torrents.Status{Peers: 12, Seeders: 4, DownloadRate: 1200000, Progress: 0.3}
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	if tt.HasText("1.0×") {
		t.Fatalf("speed control is still present: %v", tt.Texts())
	}
	f, err := os.Create("/tmp/torre-player-video.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestFullScreenControlsHideAndReturn(t *testing.T) {
	a, _ := testApp(t)
	var buf stdbytes.Buffer
	pal := color.Palette{color.RGBA{230, 0, 126, 255}, color.RGBA{10, 10, 16, 255}}
	g := &gif.GIF{LoopCount: 0}
	for i := 0; i < 2; i++ {
		img := image.NewPaletted(image.Rect(0, 0, 64, 36), pal)
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 50)
	}
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	d, err := ui.NewGIFDecoder(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	pl, err := ui.NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	defer pl.Close()
	a.page = "player"
	tor := a.torrents[0]
	a.playTorrent = &tor
	a.player = pl
	a.playFile = 0
	a.playFiles = []torrents.File{{Index: 0, Path: "Shetland.S11E01.720p.mkv", Size: 900000000, Video: true}}
	a.playerFS = true
	a.playStatus = torrents.Status{Peers: 12, Seeders: 4, DownloadRate: 1200000}
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	if !tt.HasText("12 peers") {
		t.Fatalf("controls missing at first: %v", tt.Texts())
	}
	// As if the pointer had rested for longer than the hide delay.
	a.playerChromeAt = time.Now().Add(-time.Second)
	a.touch()
	tt.Frame()
	if tt.HasText("12 peers") {
		t.Fatalf("controls stayed after playback idle: %v", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 700, Y: 400})
	tt.Frame()
	if !tt.HasText("12 peers") {
		t.Fatalf("controls did not return on pointer move: %v", tt.Texts())
	}
	// A key brings the controls back too.
	a.playerChromeAt = time.Now().Add(-time.Second)
	a.touch()
	tt.Frame()
	if tt.HasText("12 peers") {
		t.Fatalf("controls stayed before a key: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyRight)
	if !tt.HasText("12 peers") {
		t.Fatalf("controls did not return on a key: %v", tt.Texts())
	}
}

func TestClickSelectsRow(t *testing.T) {
	a, _ := testApp(t)
	a.selectedIndex = -1
	a.selectedHash = ""
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	if err := tt.Click("Shetland"); err != nil {
		t.Fatal(err)
	}
	if a.selectedIndex < 0 || a.torrents[a.selectedIndex].Title != "Shetland" {
		t.Fatalf("selected %d: %+v", a.selectedIndex, a.torrents)
	}
}

func TestFreshArrivalsAppearAfterScrape(t *testing.T) {
	a, _ := testApp(t)
	a.page = "dashboard"
	a.newSince = time.Now().Add(-time.Hour)
	a.reload()
	if a.newCount != 2 {
		t.Fatalf("newCount = %d, want 2", a.newCount)
	}
	if len(a.newArrivals) != 2 {
		t.Fatalf("newArrivals = %d, want 2", len(a.newArrivals))
	}
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	tt.Frame()
	for _, want := range []string{"Fresh from the scrape", "NEW", "2 new since your last visit"} {
		if !tt.HasText(want) {
			t.Fatalf("dashboard does not show %q; texts: %v", want, tt.Texts())
		}
	}
}

func TestLibrarySearchIsDebouncedAndFilters(t *testing.T) {
	a, _ := testApp(t)
	a.page = "search"
	a.query = "reshetland"
	a.onSearchChanged()
	deadline := time.Now().Add(2 * time.Second)
	for a.searchLoading && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if a.searchLoading {
		t.Fatal("search did not finish")
	}
	if len(a.torrents) != 0 {
		t.Fatalf("typo search returned %d rows", len(a.torrents))
	}
	a.query = "shetland"
	a.onSearchChanged()
	for a.searchLoading && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(a.torrents) != 1 || a.torrents[0].Title != "Shetland" {
		t.Fatalf("search results = %+v", a.torrents)
	}
}

func TestSearchFieldKeepsFocusWhileTyping(t *testing.T) {
	a, _ := testApp(t)
	a.page = "dashboard"
	tt := ui.NewTester(a.view, 1380, 880)
	tt.SetDark(true)
	tt.Frame()
	if err := tt.Click("Search the library"); err != nil {
		t.Fatal(err)
	}
	tt.Type("she")
	if a.query != "she" {
		t.Fatalf("query = %q after typing, want %q", a.query, "she")
	}
	// The debounced search result rebuilds the view; the field keeps focus.
	a.touch()
	tt.Frame()
	tt.Type("tland")
	if a.query != "shetland" {
		t.Fatalf("query = %q after typing, want %q", a.query, "shetland")
	}
	if len(a.torrents) != 1 || a.torrents[0].Title != "Shetland" {
		t.Fatalf("search results = %+v", a.torrents)
	}
}

// Stopping a scrape must end it quickly, report "Scrape stopped", and not
// record the cancellation as a source failure.
func TestStopScrapeEndsCleanly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()

	a, s := testApp(t)
	a.scraper = scraper.New()
	a.scraper.Delay = 10 * time.Millisecond
	a.scrapePages = 3
	a.sources = []store.Source{{
		ID: "stoptest", Kind: scraper.KindPirateBay, User: "stoptest",
		Label: "Stop test", BaseURL: srv.URL, Enabled: true,
	}}
	// Keep the seeded sources out of the scrape set.
	a.startScrape()
	if !a.scraping {
		t.Fatal("scrape did not start")
	}
	// Let the goroutine reach the slow page request.
	time.Sleep(80 * time.Millisecond)
	a.stopScrape()
	if !a.scrapeStopping {
		t.Fatal("scrape is not marked as stopping")
	}
	deadline := time.Now().Add(2 * time.Second)
	for a.scraping && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if a.scraping {
		t.Fatal("scrape did not stop")
	}
	if !strings.Contains(a.toast, "Scrape stopped") {
		t.Fatalf("toast = %q, want Scrape stopped", a.toast)
	}
	sources, err := s.Sources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range sources {
		if src.LastError != "" {
			t.Fatalf("stopping recorded a source error: %q", src.LastError)
		}
	}
}
