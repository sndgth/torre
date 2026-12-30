package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo"

	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/torrents"
)

// startScrape scans every enabled uploader.
func (a *app) startScrape() {
	if a.scraping {
		a.notify("A scrape is already running")
		return
	}
	var sources []scraper.Source
	for _, s := range a.sources {
		if s.Enabled {
			sources = append(sources, s.Aggregator())
		}
	}
	if len(sources) == 0 {
		a.notify("No sources enabled. Add one in Sources.")
		return
	}
	a.runScrape(sources, a.scrapePages)
}

// startScrapeSource scans just one uploader.
func (a *app) startScrapeSource(src store.Source) {
	if a.scraping {
		a.notify("A scrape is already running")
		return
	}
	a.runScrape([]scraper.Source{src.Aggregator()}, a.scrapePages)
}

// errScrapeStopped is the cancellation cause when the user presses Stop.
var errScrapeStopped = errors.New("scrape stopped")

func (a *app) runScrape(sources []scraper.Source, pages int) {
	ctx, cancel := context.WithCancelCause(context.Background())
	a.scrapeGen++
	gen := a.scrapeGen
	a.scrapeCancel = func() { cancel(errScrapeStopped) }
	a.scraping = true
	a.scrapeStopping = false
	// Any scrape, manual or scheduled, moves the next scheduled one a full
	// interval out.
	if a.scrapeInterval > 0 {
		a.nextScrapeAt = time.Now().Add(time.Duration(a.scrapeInterval) * time.Minute)
	}
	a.scrapeNew = 0
	a.scrapeErrors = 0
	a.scrapeSource = ""
	a.scrapePage = 0
	a.scrapePagesAt = 0
	for _, src := range sources {
		a.scrapePagesAt += src.PagesFor(pages)
	}
	a.scrapeStatus = "Starting…"
	a.touch()
	go a.scrapeAll(ctx, cancel, gen, sources, pages)
}

// postScrape runs fn on the UI thread only if gen is still the current
// scrape. This keeps a late update from a stopped scrape from overwriting
// the status or results of a newer one.
func (a *app) postScrape(gen int, fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(func() {
		if gen != a.scrapeGen {
			return
		}
		fn()
	})
}

// postScrapeProgress is postScrape for intermediate status updates, which
// must not overwrite "Stopping…" after the user pressed Stop.
func (a *app) postScrapeProgress(gen int, fn func()) {
	if a.win == nil {
		if !a.scrapeStopping {
			fn()
		}
		return
	}
	a.win.Update(func() {
		if gen != a.scrapeGen || a.scrapeStopping {
			return
		}
		fn()
	})
}

// scrapeAll reads each source in turn and saves its pages as they come.
func (a *app) scrapeAll(ctx context.Context, cancel context.CancelCauseFunc, gen int, sources []scraper.Source, pages int) {
	newTotal := 0
	foundTotal := 0
	donePages := 0
	errTotal := 0
	for _, src := range sources {
		if ctx.Err() != nil {
			break
		}
		a.postScrapeProgress(gen, func() {
			a.scrapeSource = src.Label
			a.scrapeStatus = src.Label + " · starting"
		})
		var pending []scraper.Torrent
		srcNew := 0
		var srcErr error
		flush := func() {
			if len(pending) == 0 {
				return
			}
			newCount, err := a.store.SavePage(context.Background(), src.ID, pending)
			if err != nil {
				srcErr = err
			}
			srcNew += newCount
			pending = pending[:0]
		}
		a.scraper.OnPage = func(source scraper.Source, page, found int) {
			if ctx.Err() != nil {
				return
			}
			flush()
			donePages++
			a.postScrapeProgress(gen, func() {
				a.scrapePage = donePages
				a.scrapeSource = source.Label
				a.scrapeStatus = fmt.Sprintf("%s · page %d/%d · %d new", source.Label, page, src.PagesFor(pages), srcNew)
			})
		}
		stats, err := a.scraper.ScrapeUser(ctx, src, pages, func(t scraper.Torrent) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if t.InfoHash == "" {
				return nil
			}
			pending = append(pending, t)
			if len(pending) >= 30 {
				flush()
			}
			return nil
		})
		flush()
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, errScrapeStopped) {
			srcErr = err
		}
		if ctx.Err() != nil {
			// A stopped scrape is not a source failure; keep the source's
			// previous scrape time and error state untouched.
			if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, errScrapeStopped) && !errors.Is(cause, context.Canceled) {
				_ = a.store.RecordScrape(context.Background(), src, stats.Found, stats.Pages, cause)
			}
			break
		}
		if srcErr == nil && len(stats.Errors) > 0 {
			srcErr = stats.Errors[0]
		}
		if srcErr != nil {
			errTotal++
		}
		_ = a.store.RecordScrape(context.Background(), src, stats.Found, stats.Pages, srcErr)
		newTotal += srcNew
		foundTotal += stats.Found
		a.postScrapeProgress(gen, func() {
			a.scrapeNew = newTotal
			a.reload()
		})
	}
	a.scraper.OnPage = nil
	a.postScrape(gen, func() {
		a.scraping = false
		a.scrapeStopping = false
		a.scrapeCancel = nil
		if cancel != nil {
			cancel(context.Canceled)
		}
		a.scrapeStatus = ""
		a.scrapeSource = ""
		a.scrapePage = 0
		a.scrapePagesAt = 0
		a.scrapeErrors = errTotal
		if a.scrapeInterval > 0 {
			// The interval runs from the end of the scrape, so a long scrape
			// does not immediately trigger the next one.
			a.nextScrapeAt = time.Now().Add(time.Duration(a.scrapeInterval) * time.Minute)
		}
		a.reload()
		switch {
		case errors.Is(context.Cause(ctx), errScrapeStopped):
			a.notify("Scrape stopped")
		case foundTotal > 0 && errTotal > 0:
			a.notify(fmt.Sprintf("Scraped %s releases · %s new · %d uploaders had errors", count(foundTotal), count(newTotal), errTotal))
		case foundTotal > 0:
			a.notify(fmt.Sprintf("Scraped %s releases · %s new", count(foundTotal), count(newTotal)))
		case errTotal > 0:
			a.notify("The uploader pages could not be read. Check the connection and try again.")
		default:
			a.notify("Scrape finished; no releases found")
		}
	})
}

func (a *app) stopScrape() {
	if !a.scraping {
		return
	}
	a.scrapeStopping = true
	if a.scrapeCancel != nil {
		a.scrapeCancel()
	}
	a.scrapeStatus = "Stopping…"
	a.notify("Stopping scrape")
}

// downloadTorrent starts a download and shows it in the download manager.
func (a *app) downloadTorrent(t store.Torrent) {
	if a.playTorrent != nil && a.playTorrent.InfoHash == t.InfoHash {
		a.stopPlayer()
		a.notify("Stopped streaming to start the download")
	}
	a.page = "downloads"
	a.selectedDownload = t.InfoHash
	a.downloadTab = 0
	_ = a.store.SetDownload(context.Background(), t.InfoHash, a.downloadDir, "queued", "")
	a.reload()
	go func() {
		if err := a.startDownload(t, true); err != nil {
			a.win.Update(func() { a.notify("Download failed: " + err.Error()) })
		}
	}()
}

// startDownload adds a torrent and downloads every file in it.
func (a *app) startDownload(t store.Torrent, announce bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	s, err := a.engine.Add(ctx, t.Magnet, t.InfoHash, t.Name, "download")
	if err != nil {
		_ = a.store.SetDownload(context.Background(), t.InfoHash, "", "error", err.Error())
		return err
	}
	if announce {
		a.win.Update(func() {
			a.notify("Fetching metadata for " + t.Title)
			a.reload()
		})
	}
	if err := s.WaitInfo(ctx); err != nil {
		_ = a.store.SetDownload(context.Background(), t.InfoHash, s.Dir, "error", err.Error())
		s.SetError(err)
		return err
	}
	if err := s.PromoteToDownload(ctx); err != nil {
		_ = a.store.SetDownload(context.Background(), t.InfoHash, "", "error", err.Error())
		return err
	}
	s.DownloadAll()
	_ = a.store.SetDownload(context.Background(), t.InfoHash, s.Dir, "downloading", "")
	go a.monitorDownload(s, t)
	files, total := a.saveFiles(t.InfoHash, s)
	a.win.Update(func() {
		a.selectedDownload = t.InfoHash
		a.reload()
		if announce && len(files) > 0 {
			a.notify(fmt.Sprintf("%s · %d files · %s", t.Title, len(files), bytes(total)))
		}
	})
	return nil
}

// monitorDownload marks a download complete when every piece arrived.
func (a *app) monitorDownload(s *torrents.Session, t store.Torrent) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if a.engine.Get(t.InfoHash) != s {
			return
		}
		st := s.Status()
		if st.Done && st.Length > 0 {
			_ = a.store.SetDownload(context.Background(), t.InfoHash, s.Dir, "done", "")
			a.win.Update(func() {
				a.notify(fmt.Sprintf("%s · download complete (%s)", t.Title, bytes(st.Length)))
				if mygo.NotificationsSupported() {
					_ = mygo.NewNotification(mygo.NotificationOptions{
						Title: "Download complete",
						Body:  t.Title,
					}).Show()
				}
				a.reload()
			})
			return
		}
		if s.Err() != "" {
			_ = a.store.SetDownload(context.Background(), t.InfoHash, s.Dir, "error", s.Err())
			a.win.Update(func() { a.reload() })
			return
		}
	}
}

// toggleWatchlist flips a release's watchlist flag.
func (a *app) toggleWatchlist(t store.Torrent) {
	a.setWatchlist(t, !t.Watchlisted)
}

// removeFromWatchlist takes a release off the watchlist.
func (a *app) removeFromWatchlist(t store.Torrent) {
	a.setWatchlist(t, false)
}

// setWatchlist saves a release's watchlist flag.
func (a *app) setWatchlist(t store.Torrent, on bool) {
	if err := a.store.SetWatchlist(context.Background(), t.InfoHash, on); err != nil {
		a.win.Update(func() { a.notify("Could not update the watchlist: " + err.Error()) })
		return
	}
	a.win.Update(func() {
		for i := range a.torrents {
			if a.torrents[i].InfoHash == t.InfoHash {
				a.torrents[i].Watchlisted = on
			}
		}
		for i := range a.discoverResults {
			if a.discoverResults[i].InfoHash == t.InfoHash {
				a.discoverResults[i].Watchlisted = on
			}
		}
		if on {
			a.notify("Added to watchlist")
		} else {
			a.notify("Removed from watchlist")
		}
		a.reload()
	})
}

// addMagnet adds a magnet link or info hash the user pasted and downloads
// the torrent.
func (a *app) addMagnetURL(raw string) {
	t, err := a.manualTorrent(a.addHash, raw)
	if err != nil {
		a.addError = err.Error()
		return
	}
	a.addOpen = false
	a.addHash = ""
	a.addHashSig.Set("")
	a.addMagnet = ""
	a.addMagnetSig.Set("")
	a.addError = ""
	a.notify("Added " + t.Title)
	a.downloadTorrent(t)
}

// streamAddedLink opens the torrent from the add dialog in the player.
func (a *app) streamAddedLink() {
	t, err := a.manualTorrent(a.addHash, a.addMagnet)
	if err != nil {
		a.addError = err.Error()
		return
	}
	a.addOpen = false
	a.addHash = ""
	a.addHashSig.Set("")
	a.addMagnet = ""
	a.addMagnetSig.Set("")
	a.addError = ""
	a.playRelease(t)
}

// scheduleNextScrape works out when the next scheduled scrape is due, from
// the last scrape and the interval set in Settings. A schedule that is
// already overdue fires on the next tick.
func (a *app) scheduleNextScrape() {
	if a.scrapeInterval <= 0 {
		a.nextScrapeAt = time.Time{}
		return
	}
	interval := time.Duration(a.scrapeInterval) * time.Minute
	last := a.stats.LastScrape
	if last.IsZero() || time.Since(last) >= interval {
		a.nextScrapeAt = time.Now()
		return
	}
	a.nextScrapeAt = last.Add(interval)
}

// scheduledScrapeTick starts a scrape when the schedule says it is due. It
// runs once a minute from the app's ticker.
func (a *app) scheduledScrapeTick() {
	if a.scrapeInterval <= 0 || a.scraping || a.nextScrapeAt.IsZero() {
		return
	}
	if time.Now().Before(a.nextScrapeAt) {
		return
	}
	// Move the slot before starting, so a scrape that cannot run (no sources,
	// say) waits a full interval instead of retrying every minute.
	a.nextScrapeAt = time.Now().Add(time.Duration(a.scrapeInterval) * time.Minute)
	a.startScrape()
}

// nextScrapeLabel says when the next scheduled scrape is due.
func (a *app) nextScrapeLabel() string {
	if a.scrapeInterval <= 0 {
		return "off"
	}
	if a.nextScrapeAt.IsZero() || !a.nextScrapeAt.After(time.Now()) {
		return "due now"
	}
	return "in " + duration(time.Until(a.nextScrapeAt))
}
