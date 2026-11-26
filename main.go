// Torre is a torrent library for films and series: it scrapes the
// uploaders you follow, keeps their releases in SQLite, and plays them
// with a built-in BitTorrent client and video player.
package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/stream"
	"github.com/torre/app/internal/torrents"
)

// app is the state Torre's window shows and the services behind it. The
// view and the callbacks it builds run on the main thread; background
// work reaches them through win.Update.
type app struct {
	win     *mygo.Window
	store   *store.Store
	engine  *torrents.Engine
	stream  *stream.Server
	scraper *scraper.Scraper
	dbPath  string
	dataDir string

	// settings
	appearance     string
	accentTheme    string
	downloadDir    string
	ffmpeg         string
	playbackMode   stream.Mode
	autoScrape     bool
	scrapePages    int
	seed           bool
	maxConns       int
	streamCacheMB  int
	confirmRemove  bool
	resumePlayback bool

	// dashboard
	page             string
	sourceFilter     string
	query            string
	kindFilter       media.Kind
	qualityFilter    string
	sortBy           string
	watchOnly        bool
	list             ui.ListState
	selectedIndex    int
	selectedHash     string
	torrents         []store.Torrent
	continueWatching []store.Torrent
	stats            store.Stats
	sources          []store.Source
	sourceCounts     map[string]int
	downloads        []store.Download
	rowWidth         float32
	showDetail       bool

	// downloads
	downloadTab      int
	downloadStatuses map[string]torrents.Status
	downloadPeers    map[string][]torrents.Peer
	selectedDownload string
	peerList         ui.ListState

	// scraping
	scraping      bool
	scrapeCancel  context.CancelFunc
	scrapeStatus  string
	scrapeSource  string
	scrapePage    int
	scrapePagesAt int
	scrapeNew     int
	scrapeErrors  int

	// discover searches the site itself, beyond the uploaders the app follows
	discoverQuery    string
	discoverSearched string
	discoverResults  []store.Torrent
	discoverLoading  bool
	discoverErr      string
	discoverPageNum  int
	discoverTotal    int
	discoverHasNext  bool
	discoverSort     string
	discoverCategory string
	discoverGen      int
	discoverCancel   context.CancelFunc

	// player
	player        *ui.VideoPlayer
	playTorrent   *store.Torrent
	playSession   *torrents.Session
	playFile      int
	playFiles     []torrents.File
	playError     string
	playWarning   string
	playLoading   string
	playGen       int
	playResumeTo  float64
	resumeApplied bool
	playStatus    torrents.Status
	playURL       string
	playModeUsed  stream.Mode
	playerVolume  float64
	playerMuted   bool
	playerSeek    float64
	seeking       bool
	playStarted   time.Time
	lastPlaySave  time.Time
	playerFS      bool
	playerStopped bool
	// playerBackPending asks the next frame to close the player and show
	// the empty player page. The Back button cannot do it while the top
	// bar is still reading the torrent it would clear.
	playerBackPending bool

	// player chrome (full screen controls) state
	playerChromeAt     time.Time
	playerPointerX     float32
	playerPointerY     float32
	playerPointerKnown bool
	keepAwake          func()

	// dialogs and settings editing
	addOpen       bool
	addHash       string
	addMagnet     string
	addError      string
	streamHash    string
	streamMagnet  string
	streamError   string
	removeOpen    bool
	removeHash    string
	removeData    bool
	aboutOpen     bool
	shortcutsOpen bool
	modeOpen      bool

	editDownloadDir string
	editFfmpeg      string
	editPages       int
	editAuto        bool
	editSeed        bool
	editConns       int
	editStreamCache int
	editPlayback    string
	editAppearance  string
	editAccent      string
	editConfirm     bool
	editResume      bool
	editSaved       string

	// source management
	editSourceID  string
	sourceKind    string
	sourceLabel   string
	sourceUser    string
	sourceBaseURL string
	sourceURL     string
	sourceMsg     string

	toast      string
	toastUntil time.Time
	frame      int
}

func newApp() *app {
	return &app{
		page:             "dashboard",
		kindFilter:       "",
		sortBy:           "uploaded",
		selectedIndex:    -1,
		selectedHash:     "",
		playerVolume:     1,
		playbackMode:     stream.Remux,
		sourceKind:       scraper.KindPirateBay,
		discoverSort:     scraper.SearchSortSeeders,
		discoverPageNum:  1,
		downloadStatuses: map[string]torrents.Status{},
		downloadPeers:    map[string][]torrents.Peer{},
	}
}

func main() {
	a := newApp()
	mygo.App.WhenReady(a.start)
	mygo.App.OnQuit(a.shutdown)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// start opens the database, the torrent client and the window.
func (a *app) start() {
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	a.dataDir = dataDir
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	a.dbPath = filepath.Join(dataDir, "torre.db")
	st, err := store.Open(context.Background(), a.dbPath)
	if err != nil {
		mygo.Dialog.Error("Torre could not open its library", err.Error())
		log.Fatal(err)
	}
	a.store = st
	a.loadSettings()

	if err := os.MkdirAll(a.downloadDir, 0o755); err != nil {
		log.Println("download directory:", err)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	a.engine, err = torrents.New(context.Background(), torrents.Config{
		DownloadDir:    a.downloadDir,
		Seed:           a.seed,
		MaxConnections: a.maxConns,
		Logger:         logger,
	})
	if err != nil {
		mygo.Dialog.Error("Torre could not start the torrent client", err.Error())
		log.Fatal(err)
	}
	a.stream, err = stream.New(a.engine, filepath.Join(dataDir, "transcodes"), a.ffmpeg)
	if err != nil {
		mygo.Dialog.Error("Torre could not start its streaming server", err.Error())
		log.Fatal(err)
	}
	a.stream.CleanupOld()
	a.scraper = scraper.New()

	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Torre",
		Width:           1380,
		Height:          880,
		MinWidth:        1000,
		MinHeight:       660,
		StateKey:        "main",
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  38,
		BackgroundColor: appearanceBackground(a.appearance),
		Content:         ui.View(a.view),
	})
	a.setMenu()
	mygo.Theme.OnUpdated(func() {
		if a.win != nil {
			a.win.Update(func() {})
		}
	})
	a.reload()
	a.resumeDownloads()
	go a.ticker()
	if a.autoScrape {
		last := a.stats.LastScrape
		if last.IsZero() || time.Since(last) > 20*time.Minute {
			a.win.Update(func() { a.startScrape() })
		}
	}
}

// shutdown stops the services in order.
func (a *app) shutdown() {
	a.releaseKeepAwake()
	if a.scrapeCancel != nil {
		a.scrapeCancel()
	}
	if a.discoverCancel != nil {
		a.discoverCancel()
	}
	a.savePlayback()
	if a.player != nil {
		a.player.Close()
	}
	if a.stream != nil {
		a.stream.Close()
	}
	if a.engine != nil {
		a.engine.Close()
	}
	if a.store != nil {
		a.store.Close()
	}
}

// loadSettings reads the preferences the app saved.
func (a *app) loadSettings() {
	ctx := context.Background()
	defDownloads, _ := mygo.App.Path(mygo.PathDownloads)
	if defDownloads == "" {
		defDownloads = a.dataDir
	}
	a.appearance = a.store.GetSetting(ctx, "appearance", "dark")
	a.accentTheme = accentPresetFor(a.store.GetSetting(ctx, "accent", "pink")).id
	a.downloadDir = a.store.GetSetting(ctx, "download_dir", filepath.Join(defDownloads, "Torre"))
	a.ffmpeg = a.store.GetSetting(ctx, "ffmpeg", "")
	a.playbackMode = stream.Mode(a.store.GetSetting(ctx, "playback_mode", string(stream.Remux)))
	if a.playbackMode == "" {
		a.playbackMode = stream.Remux
	}
	a.autoScrape = a.store.GetBool(ctx, "auto_scrape", true)
	a.scrapePages = a.store.GetInt(ctx, "scrape_pages", 5)
	if a.scrapePages < 1 {
		a.scrapePages = 1
	}
	a.seed = a.store.GetBool(ctx, "seed", true)
	a.maxConns = a.store.GetInt(ctx, "max_conns", 60)
	if a.maxConns < 10 {
		a.maxConns = 10
	}
	a.streamCacheMB = a.store.GetInt(ctx, "stream_cache_mb", 512)
	a.streamCacheMB = max(64, min(4096, a.streamCacheMB))
	a.confirmRemove = a.store.GetBool(ctx, "confirm_remove", true)
	a.resumePlayback = a.store.GetBool(ctx, "resume_playback", true)
	a.editDownloadDir = a.downloadDir
	a.editFfmpeg = a.ffmpeg
	a.editPages = a.scrapePages
	a.editAuto = a.autoScrape
	a.editSeed = a.seed
	a.editConns = a.maxConns
	a.editStreamCache = a.streamCacheMB
	a.editPlayback = playbackLabel(a.playbackMode)
	a.editAppearance = a.appearance
	a.editAccent = a.accentTheme
	a.editConfirm = a.confirmRemove
	a.editResume = a.resumePlayback
}

func (a *app) saveSetting(key, value string) {
	if err := a.store.SetSetting(context.Background(), key, value); err != nil {
		a.notify("Could not save the setting: " + err.Error())
	}
}

func (a *app) notify(msg string) {
	a.toast = msg
	a.toastUntil = time.Now().Add(4 * time.Second)
}

// setMenu builds the application menu.
func (a *app) setMenu() {
	openURL := func(url string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { mygo.Shell.OpenExternal(url) }
	}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleEditMenu},
		{Label: "Library", Submenu: []*mygo.MenuItem{
			{Label: "Dashboard", Accelerator: "CmdOrCtrl+1", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("dashboard") }) }},
			{Label: "Search", Accelerator: "CmdOrCtrl+2", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("search") }) }},
			{Label: "Downloads", Accelerator: "CmdOrCtrl+3", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("downloads") }) }},
			{Label: "Player", Accelerator: "CmdOrCtrl+4", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("player") }) }},
			{Label: "Watchlist", Accelerator: "CmdOrCtrl+5", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("watchlist") }) }},
			{Label: "Stream a Link…", Accelerator: "CmdOrCtrl+6", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("stream") }) }},
			{Label: "Sources & Uploaders…", Accelerator: "CmdOrCtrl+7", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("sources") }) }},
			{Label: "Discover Torrents…", Accelerator: "CmdOrCtrl+8", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.goTo("discover") }) }},
			mygo.Separator(),
			{Label: "Scrape Now", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(a.startScrape) }},
			{Label: "Open Torrent Link…", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.addOpen = true }) }},
		}},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
		{Label: "Help", Submenu: []*mygo.MenuItem{
			{Label: "Keyboard Shortcuts", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.shortcutsOpen = true }) }},
			{Label: "Torre on GitHub", Click: openURL("https://github.com/torre-app/torre")},
			{Label: "The Pirate Bay", Click: openURL(scraper.DefaultBaseURL)},
			mygo.Separator(),
			{Label: "About Torre", Click: func(*mygo.MenuItem, *mygo.Window) { a.onUI(func() { a.aboutOpen = true }) }},
		}},
	}))
}

// onUI runs fn on the UI thread and asks for a frame. Use it from native
// menus and dialogs, whose callbacks may come between frames.
func (a *app) onUI(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

// goTo shows a page.
func (a *app) goTo(page string) {
	if a.page != page {
		a.page = page
	}
	if page != "player" {
		a.playerFS = false
	}
	a.reload()
}

// reload reads the data the current page shows.
func (a *app) reload() {
	ctx := context.Background()
	a.stats, _ = a.store.Stats(ctx)
	a.sources, _ = a.store.Sources(ctx)
	a.sourceCounts, _ = a.store.SourceCounts(ctx)
	a.downloads, _ = a.store.Downloads(ctx)
	switch a.page {
	case "dashboard", "search", "watchlist":
		f := store.Filter{
			Query:     a.query,
			Kind:      a.kindFilter,
			Quality:   a.qualityFilter,
			SourceID:  a.sourceFilter,
			Watchlist: a.page == "watchlist" || a.watchOnly,
			Sort:      a.sortBy,
			Limit:     5000,
		}
		if a.page == "watchlist" {
			f.Kind = ""
			f.Watchlist = true
			f.Sort = "recent"
		}
		if a.page == "search" {
			f.Sort = "seeders"
		}
		list, err := a.store.List(ctx, f)
		if err != nil {
			a.notify("Could not read the library: " + err.Error())
		}
		a.torrents = list
		a.continueWatching, _ = a.store.ContinueWatching(ctx, 10)
	case "discover":
		a.torrents = a.discoverResults
	}
	switch a.page {
	case "dashboard", "search", "watchlist", "discover":
		a.syncSelection()
	}
	a.loadDownloadStatuses()
}

// syncSelection points the detail panel at the selected release after the
// list changed, or clears it when the release is gone.
func (a *app) syncSelection() {
	if a.selectedHash != "" {
		found := false
		for i, t := range a.torrents {
			if t.InfoHash == a.selectedHash {
				a.selectedIndex = i
				found = true
				break
			}
		}
		if !found {
			a.selectedIndex = -1
		}
	}
	if a.selectedIndex >= len(a.torrents) {
		a.selectedIndex = -1
	}
}

// loadDownloadStatuses reads the live state of the app's downloads.
func (a *app) loadDownloadStatuses() {
	for _, d := range a.downloads {
		s := a.engine.Get(d.InfoHash)
		if s == nil {
			continue
		}
		st := s.Status()
		a.downloadStatuses[d.InfoHash] = st
		if d.InfoHash == a.selectedDownload {
			a.downloadPeers[d.InfoHash] = s.Peers()
		}
	}
}

// tick refreshes live numbers and the clock while the window is open.
func (a *app) ticker() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		if a.win == nil || a.win.IsDestroyed() {
			return
		}
		a.win.Update(func() { a.tick() })
	}
}

func (a *app) tick() {
	a.frame++
	a.loadDownloadStatuses()
	if a.playSession != nil {
		a.playStatus = a.playSession.Status()
		if a.player != nil {
			if !a.seeking {
				a.playerSeek = a.player.Position().Seconds()
			}
			if a.player.Err() != nil && a.playError == "" {
				a.playError = a.player.Err().Error()
			}
		}
		if a.win != nil && time.Since(a.lastPlaySave) > 5*time.Second {
			a.savePlayback()
		}
	}
	a.updateKeepAwake()
	if a.toast != "" && time.Now().After(a.toastUntil) {
		a.toast = ""
	}
	if a.page == "downloads" || a.page == "player" || a.scraping {
		a.reload()
	}
	if a.frame%60 == 0 {
		a.autoScrapeTick()
	}
}

// savePlayback stores where the current video stopped.
func (a *app) savePlayback() {
	if a.playTorrent == nil || a.player == nil || a.playSession == nil {
		return
	}
	pos := a.player.Position().Seconds()
	dur := a.player.Duration().Seconds()
	if pos <= 0 && dur <= 0 {
		return
	}
	if pos < 3 && dur > 0 {
		// A video that just started is not worth resuming.
		return
	}
	_ = a.store.SetPlayback(context.Background(), a.playTorrent.InfoHash, a.playFile, pos, dur)
	a.lastPlaySave = time.Now()
}

// resumeDownloads restarts the downloads that were active when Torre last
// closed.
func (a *app) resumeDownloads() {
	ctx := context.Background()
	for _, d := range a.downloads {
		if d.State != "downloading" && d.State != "queued" {
			continue
		}
		t, err := a.store.Get(ctx, d.InfoHash)
		if err != nil {
			continue
		}
		go func(t store.Torrent) {
			_ = a.startDownload(t, false)
		}(t)
	}
}

// dialogParent is the window for native dialogs; nil before it exists.
func (a *app) dialogParent() *mygo.Window { return a.win }
