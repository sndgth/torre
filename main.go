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
	"runtime"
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
	scrapeInterval int // minutes between scheduled scrapes; 0 keeps them off
	seed           bool
	maxConns       int
	streamCacheMB  int
	confirmRemove  bool
	resumePlayback bool

	// dashboard
	page             string
	sourceFilter     string
	query            string
	querySig         *ui.Signal[string]
	kindFilter       media.Kind
	qualityFilter    string
	sortBy           string
	watchOnly        bool
	newOnly          bool
	newSince         time.Time
	newCount         int
	newArrivals      []store.Torrent
	listPageSize     int
	listDone         bool
	listLoading      bool
	listGen          int
	searchLoading    bool
	searchFocused    bool
	searchCancel     context.CancelFunc
	selectedIndex    int
	selectedHash     string
	torrents         []store.Torrent
	pageScroll       map[string]*ui.ScrollState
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

	// scraping
	scraping       bool
	scrapeStopping bool
	scrapeGen      int
	scrapeCancel   context.CancelFunc
	scrapeStatus   string
	scrapeSource   string
	scrapePage     int
	scrapePagesAt  int
	scrapeNew      int
	scrapeErrors   int
	nextScrapeAt   time.Time // when the scheduled scrape is due

	// discover searches the site itself, beyond the uploaders the app follows
	discoverQuery    string
	discoverQuerySig *ui.Signal[string]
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
	seekSig       *ui.Signal[float64]
	volumeSig     *ui.Signal[float64]
	seeking       bool
	playStarted   time.Time
	lastPlaySave  time.Time
	playerFS      bool
	// playerReturn is the page to show when the player closes: the page
	// playback started from, or the last page visited while it was open.
	playerReturn string
	// playerBackPending asks the next frame to close the player. A button
	// handler cannot do it while the same frame still reads the torrent the
	// close would clear.
	playerBackPending bool

	// subtitles
	subtitleOpen      bool
	subtitleTracks    []subtitleTrack
	subtitleActive    int
	subtitleOffset    float64
	subtitleSize      float64
	subtitleGen       int
	subtitleErrOnce   bool
	subtitleProbeDone bool   // the embedded-track listing finished
	subtitleProbeNote string // why embedded tracks could not be listed
	// subtitleCtx bounds the work for the video that is playing: closing it
	// stops a probe or an extraction that is still running.
	subtitleCtx    context.Context
	subtitleCancel context.CancelFunc
	subtitleLoad   context.CancelFunc

	// player chrome (full screen controls) state
	playerChromeAt     time.Time
	playerPointerX     float32
	playerPointerY     float32
	playerPointerKnown bool
	keepAwake          func()

	// dialogs and settings editing
	addOpen       bool
	addHash       string
	addHashSig    *ui.Signal[string]
	addMagnet     string
	addMagnetSig  *ui.Signal[string]
	addError      string
	streamHash    string
	streamMagnet  string
	streamError   string
	removeOpen    bool
	removeHash    string
	removeData    bool
	removeDataSig *ui.Signal[bool]
	aboutOpen     bool
	shortcutsOpen bool
	modeOpen      bool

	editDownloadDir string
	editFfmpeg      string
	editPages       int
	editAuto        bool
	editSchedule    string // scrape interval label, as the settings select shows it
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
	version    *ui.Signal[int]
}

func newApp() *app {
	a := &app{
		page:             "dashboard",
		querySig:         ui.NewSignal(""),
		addHashSig:       ui.NewSignal(""),
		addMagnetSig:     ui.NewSignal(""),
		removeDataSig:    ui.NewSignal(false),
		discoverQuerySig: ui.NewSignal(""),
		seekSig:          ui.NewSignal(0.0),
		volumeSig:        ui.NewSignal(1.0),
		kindFilter:       "",
		sortBy:           "uploaded",
		selectedIndex:    -1,
		selectedHash:     "",
		playerVolume:     1,
		subtitleActive:   -1,
		subtitleSize:     20,
		playbackMode:     stream.Remux,
		sourceKind:       scraper.KindPirateBay,
		discoverSort:     scraper.SearchSortSeeders,
		discoverPageNum:  1,
		listPageSize:     300,
		pageScroll:       map[string]*ui.ScrollState{},
		downloadStatuses: map[string]torrents.Status{},
		downloadPeers:    map[string][]torrents.Peer{},
	}
	return a
}

func main() {
	// MyGo 1.0's Vulkan path panics in its Linux layout callback on some
	// Intel drivers (Ivy Bridge, Mesa hasvk), leaving a white window. Use
	// the CPU renderer there unless the user asks for a GPU explicitly.
	if runtime.GOOS == "linux" && os.Getenv("MYGO_GPU") == "" {
		_ = os.Setenv("MYGO_GPU", "0")
	}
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
	// Automatic scraping happens once, at startup; repeating scrapes follow
	// the schedule set in Settings.
	a.scheduleNextScrape()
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
	if a.searchCancel != nil {
		a.searchCancel()
	}
	if a.subtitleCancel != nil {
		a.subtitleCancel()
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
		// The next launch treats only what arrives after this session as
		// new. A crash falls back to the launch time written at startup.
		_ = a.store.SetSetting(context.Background(), "last_library_visit", time.Now().Format(time.RFC3339))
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
	a.accentTheme = accentPresetFor(a.store.GetSetting(ctx, "accent", "roam")).id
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
	a.scrapeInterval = max(0, a.store.GetInt(ctx, "scrape_interval", 0))
	a.seed = a.store.GetBool(ctx, "seed", true)
	a.maxConns = a.store.GetInt(ctx, "max_conns", 60)
	if a.maxConns < 10 {
		a.maxConns = 10
	}
	a.streamCacheMB = a.store.GetInt(ctx, "stream_cache_mb", 512)
	a.streamCacheMB = max(64, min(4096, a.streamCacheMB))
	a.confirmRemove = a.store.GetBool(ctx, "confirm_remove", true)
	a.resumePlayback = a.store.GetBool(ctx, "resume_playback", true)
	// New arrivals are what a scrape found since the app was last opened.
	// A first launch looks back a week, so it does not greet the user with
	// the whole library as new.
	lastVisit, _ := time.Parse(time.RFC3339, a.store.GetSetting(ctx, "last_library_visit", ""))
	if lastVisit.IsZero() {
		lastVisit = time.Now().Add(-7 * 24 * time.Hour)
	}
	a.newSince = lastVisit
	_ = a.store.SetSetting(ctx, "last_library_visit", time.Now().Format(time.RFC3339))
	size := a.store.GetInt(ctx, "subtitle_size", 20)
	a.subtitleSize = float64(max(12, min(48, size)))
	a.editDownloadDir = a.downloadDir
	a.editFfmpeg = a.ffmpeg
	a.editPages = a.scrapePages
	a.editAuto = a.autoScrape
	a.editSchedule = scrapeScheduleLabel(a.scrapeInterval)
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
	a.touch()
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
			{Label: "Torre on GitHub", Click: openURL("https://github.com/sndgth/torre")},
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
		a.touch()
		return
	}
	a.win.Update(func() {
		fn()
		a.touch()
	})
}

// touch asks the window to build the view again from the app's state.
func (a *app) touch() {
	if a.version != nil {
		a.version.Update(func(v int) int { return v + 1 })
	}
}

// goTo shows a page. Leaving a playing torrent through the sidebar or the
// menu remembers that page, so closing the player comes back to it.
func (a *app) goTo(page string) {
	if a.page == "player" && page != "player" && a.playTorrent != nil {
		a.playerReturn = page
	}
	if a.page != page {
		// The page left starts at its top when shown again.
		delete(a.pageScroll, a.page)
		a.page = page
	}
	if page != "player" {
		a.playerFS = false
	}
	a.cancelListLoad()
	a.reload()
	a.touch()
}

// reload reads the data the current page shows.
func (a *app) reload() {
	ctx := context.Background()
	a.cancelListLoad()
	a.stats, _ = a.store.Stats(ctx)
	a.sources, _ = a.store.Sources(ctx)
	a.sourceCounts, _ = a.store.SourceCounts(ctx)
	a.downloads, _ = a.store.Downloads(ctx)
	switch a.page {
	case "dashboard", "search", "watchlist":
		a.newCount, _ = a.store.CountNew(ctx, a.newSince)
		a.newArrivals, _ = a.store.NewSince(ctx, a.newSince, 12)
	}
	switch a.page {
	case "dashboard", "search", "watchlist":
		list, err := a.store.List(ctx, a.libraryFilter(a.listPageSize))
		if err != nil {
			a.notify("Could not read the library: " + err.Error())
		}
		a.torrents = list
		a.listDone = len(list) < a.listPageSize
		a.continueWatching, _ = a.store.ContinueWatching(ctx, 10)
	case "discover":
		a.torrents = a.discoverResults
	}
	switch a.page {
	case "dashboard", "search", "watchlist", "discover":
		a.syncSelection()
	}
	a.loadDownloadStatuses()
	a.touch()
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
		a.win.Update(func() {
			a.tick()
			if a.page == "downloads" || a.page == "player" || a.scraping {
				a.touch()
			}
		})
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
				a.seekSig.Set(a.playerSeek)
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
	if a.page == "downloads" || a.page == "player" {
		a.reload()
	}
	if a.frame%60 == 0 {
		a.scheduledScrapeTick()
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
