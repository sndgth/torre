package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anacrolix/torrent/metainfo"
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
		a.notify("No uploaders enabled. Add one in Settings.")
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

func (a *app) runScrape(sources []scraper.Source, pages int) {
	ctx, cancel := context.WithCancel(context.Background())
	a.scrapeCancel = cancel
	a.scraping = true
	a.scrapeNew = 0
	a.scrapeErrors = 0
	a.scrapeSource = ""
	a.scrapePage = 0
	a.scrapePagesAt = pages * len(sources)
	a.scrapeStatus = "Starting…"
	go a.scrapeAll(ctx, sources, pages)
}

// scrapeAll reads each source in turn and saves its pages as they come.
func (a *app) scrapeAll(ctx context.Context, sources []scraper.Source, pages int) {
	newTotal := 0
	foundTotal := 0
	donePages := 0
	errTotal := 0
	for _, src := range sources {
		if ctx.Err() != nil {
			break
		}
		a.win.Update(func() {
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
			flush()
			donePages++
			a.win.Update(func() {
				a.scrapePage = donePages
				a.scrapeSource = source.Label
				a.scrapeStatus = fmt.Sprintf("%s · page %d/%d · %d new", source.Label, page, pages, srcNew)
			})
		}
		stats, err := a.scraper.ScrapeUser(ctx, src, pages, func(t scraper.Torrent) error {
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
		if err != nil && !errors.Is(err, context.Canceled) {
			srcErr = err
		}
		if srcErr != nil || len(stats.Errors) > 0 {
			errTotal++
		}
		if ctx.Err() != nil {
			_ = a.store.RecordScrape(context.Background(), src, stats.Found, stats.Pages, context.Canceled)
			break
		}
		_ = a.store.RecordScrape(context.Background(), src, stats.Found, stats.Pages, srcErr)
		newTotal += srcNew
		foundTotal += stats.Found
		a.win.Update(func() {
			a.scrapeNew = newTotal
			a.reload()
		})
	}
	cancel := a.scrapeCancel
	a.win.Update(func() {
		a.scraping = false
		a.scrapeCancel = nil
		if cancel != nil {
			cancel()
		}
		a.scrapeStatus = ""
		a.scrapeSource = ""
		a.scrapePage = 0
		a.scrapePagesAt = 0
		a.scrapeErrors = errTotal
		a.reload()
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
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
	on := !t.Watchlisted
	if err := a.store.SetWatchlist(context.Background(), t.InfoHash, on); err != nil {
		a.win.Update(func() { a.notify("Could not update the watchlist: " + err.Error()) })
		return
	}
	a.win.Update(func() {
		if on {
			a.notify("Added to watchlist")
		} else {
			a.notify("Removed from watchlist")
		}
		a.reload()
	})
}

// addMagnet adds a magnet link the user pasted.
func (a *app) addMagnetURL(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		a.addError = "Paste a magnet link first."
		return
	}
	m, err := metainfo.ParseMagnetUri(raw)
	if err != nil {
		a.addError = "That is not a usable magnet link: " + err.Error()
		return
	}
	hash := m.InfoHash.HexString()
	name := m.DisplayName
	if name == "" {
		name = hash
	}
	ctx := context.Background()
	if t, err := a.store.Get(ctx, hash); err == nil {
		a.addOpen = false
		a.addMagnet = ""
		a.downloadTorrent(t)
		return
	}
	_, err = a.store.SavePage(ctx, "manual", []scraper.Torrent{{
		InfoHash:  hash,
		Name:      name,
		Magnet:    raw,
		Uploader:  "Magnet link",
		ScrapedAt: time.Now(),
	}})
	if err != nil {
		a.addError = "Could not add the magnet: " + err.Error()
		return
	}
	t, err := a.store.Get(ctx, hash)
	if err != nil {
		a.addError = "The torrent was added but could not be read back: " + err.Error()
		return
	}
	a.addOpen = false
	a.addMagnet = ""
	a.addError = ""
	a.notify("Added " + t.Title)
	a.downloadTorrent(t)
}

// autoScrapeTick starts a background scrape when the library is old.
func (a *app) autoScrapeTick() {
	if !a.autoScrape || a.scraping {
		return
	}
	last := a.stats.LastScrape
	if last.IsZero() || time.Since(last) > 20*time.Minute {
		a.startScrape()
	}
}
