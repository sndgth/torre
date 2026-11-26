package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
)

// discoverSorts are the orders the site's search offers.
var discoverSorts = []struct {
	label string
	value string
}{
	{"Most seeders", scraper.SearchSortSeeders},
	{"Newest first", scraper.SearchSortNewest},
	{"Oldest first", scraper.SearchSortOldest},
	{"Largest first", scraper.SearchSortLargest},
}

// discoverCategories are the site categories the page searches. The
// numbers are The Pirate Bay's.
var discoverCategories = []struct {
	label string
	value string
}{
	{"All categories", ""},
	{"Films", "201"},
	{"HD films", "207"},
	{"TV", "205"},
	{"HD TV", "208"},
}

func discoverSortLabel(value string) string {
	for _, s := range discoverSorts {
		if s.value == value {
			return s.label
		}
	}
	return discoverSorts[0].label
}

func discoverSortLabels() []string {
	out := make([]string, len(discoverSorts))
	for i, s := range discoverSorts {
		out[i] = s.label
	}
	return out
}

// discoverPage searches the site itself, so releases no scrape has indexed
// can be played or saved.
func (a *app) discoverPage(c *ui.Context, p palette) {
	if a.discoverSearched == "" {
		a.discoverHome(c, p)
		return
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(18, 26, 30, 26).Gap(12).Children(func() {
			ui.Column(c).Width(780).MaxWidthPercent(100).AlignSelf(ui.Center).Gap(10).Children(func() {
				a.discoverSearchBar(c, p)
				a.discoverFilters(c, p)
			})
			a.discoverStatus(c, p)
			if len(a.torrents) > 0 {
				a.discoverList(c, p)
				a.discoverPager(c, p)
				ui.Text(c, "Results come straight from the site. Play, Download or the heart adds a release to your library.").
					FontSize(10.5).TextColor(p.faint).Wrap()
			} else if !a.discoverLoading && a.discoverErr == "" {
				emptyState(c, p, "search", "No torrents found",
					fmt.Sprintf("Nothing on the site matches %q. Try fewer words, another spelling, or all categories.", a.discoverSearched), nil)
			}
		})
	})
}

// discoverHome is the search page before the first search: a wordmark and
// one large search field in the middle of the page, as a search engine has.
func (a *app) discoverHome(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).Center().Padding(28, 26, 68, 26).Children(func() {
		ui.Column(c).Width(780).MaxWidthPercent(100).Gap(18).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(58, 58).Radius(18).Gradient(p.accent, p.accent2, 135).Center().Children(func() {
					ui.Icon(c, icons["globe"]).FontSize(28).TextColor(p.onAccent)
				})
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, "TORRE").FontSize(34).Bold().LetterSpacing(4).TextColor(p.text)
					ui.Text(c, "DISCOVER THE PIRATE BAY").FontSize(10).Bold().LetterSpacing(2.2).TextColor(p.accent2)
				})
			})
			ui.Text(c, "Search every uploader, and every year, not only the sources you follow.").
				FontSize(13).TextColor(p.muted).MaxWidth(560).TextAlign(ui.Center).Wrap()
			a.discoverSearchBar(c, p)
			if a.discoverErr != "" {
				discoverError(c, p, a.discoverErr)
			}
			ui.Row(c).Gap(6).Wrap().Justify(ui.Center).Children(func() {
				a.discoverCategoryChips(c, p)
			})
			ui.Column(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Try one of these").FontSize(10.5).TextColor(p.faint)
				ui.Row(c).Gap(6).Wrap().Justify(ui.Center).Children(func() {
					for _, q := range []string{"The Matrix", "Blade Runner 2049", "The Wire S01", "4K REMUX", "Studio Ghibli"} {
						q := q
						if b := chip(c, p, "discover-try-"+q, q, false); b.Clicked() {
							a.discoverQuery = q
							a.startDiscoverSearch(1)
						}
					}
				})
			})
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				if b := textButton(c, p, "discover-site", "external", "Open The Pirate Bay"); b.Clicked() {
					openExternal(a.discoverBaseURL())
				}
				ui.Text(c, "Results stay out of your library until you use them.").
					FontSize(10.5).TextColor(p.faint)
			})
		})
	})
}

// discoverSearchBar is the page's own search field and button, not the top
// bar's.
func (a *app) discoverSearchBar(c *ui.Context, p palette) {
	ui.Row(c).WidthPercent(100).Height(58).Padding(5, 5, 5, 7).Radius(18).
		Background(p.surface).Border(1, p.border).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.28)).
		Gap(6).AlignItems(ui.Center).Children(func() {
		field := ui.SearchField(c.Key("discover-query"), &a.discoverQuery).
			Grow(1).Height(46).FontSize(16).Background(ui.Transparent).Border(0, ui.Transparent).
			Label("Search The Pirate Bay").Placeholder("Search for a film, show, group or year…")
		if field.Submitted() {
			a.startDiscoverSearch(1)
		}
		if b := discoverSearchButton(c, p, "discover-search"); b.Clicked() {
			a.startDiscoverSearch(1)
		}
	})
}

// discoverSearchButton is the large accent button beside the page's field.
func discoverSearchButton(c *ui.Context, p palette, key string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(46).Padding(0, 20).Radius(13).Gap(8).
		Label("Search").Cursor(ui.CursorPointer).Background(p.accent)
	if b.Hovered() {
		b.Background(p.accent2)
	}
	if b.Pressed() {
		b.Background(p.accent)
	}
	b.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["search"]).FontSize(16).TextColor(p.onAccent)
			ui.Text(c, "Search").FontSize(13).Bold().TextColor(p.onAccent).SingleLine()
		})
	})
	return b
}

// discoverError explains a search that did not start or did not finish.
func discoverError(c *ui.Context, p palette, message string) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).MaxWidth(560).Children(func() {
		ui.Icon(c, icons["alert"]).FontSize(14).TextColor(p.danger)
		ui.Text(c, message).FontSize(11.5).TextColor(p.danger).Grow(1).Wrap()
	})
}

// discoverCategoryChips draws the category filter, shared by the search page
// and the results page.
func (a *app) discoverCategoryChips(c *ui.Context, p palette) {
	for _, category := range discoverCategories {
		category := category
		on := a.discoverCategory == category.value
		if b := chip(c, p, "discover-cat-"+category.label, category.label, on); b.Clicked() && !on {
			a.discoverCategory = category.value
			if strings.TrimSpace(a.discoverQuery) != "" {
				a.startDiscoverSearch(1)
			}
		}
	}
}

// discoverFilters draws the category chips and the sort choice.
func (a *app) discoverFilters(c *ui.Context, p palette) {
	ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
		a.discoverCategoryChips(c, p)
		ui.Spacer(c)
		label := discoverSortLabel(a.discoverSort)
		if ui.Select(c, &label, discoverSortLabels()).Width(168).Label("Sort results").Changed() {
			for _, s := range discoverSorts {
				if s.label == label && a.discoverSort != s.value {
					a.discoverSort = s.value
					if strings.TrimSpace(a.discoverQuery) != "" {
						a.startDiscoverSearch(1)
					}
				}
			}
		}
	})
}

// discoverStatus reports the search's state above the results.
func (a *app) discoverStatus(c *ui.Context, p palette) {
	ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
		if a.discoverLoading {
			ui.Spinner(c).FontSize(13).TextColor(p.accent)
			ui.Textf(c, "Searching the site for %q…", a.discoverSearched).FontSize(11.5).TextColor(p.muted).Grow(1)
			return
		}
		if a.discoverErr != "" {
			ui.Icon(c, icons["alert"]).FontSize(14).TextColor(p.danger)
			ui.Text(c, a.discoverErr).FontSize(11.5).TextColor(p.danger).Grow(1).Wrap()
			return
		}
		if a.discoverSearched == "" {
			ui.Spacer(c)
			return
		}
		ui.Textf(c, "%s for %q", count(len(a.torrents)), a.discoverSearched).
			FontSize(11.5).TextColor(p.muted).Grow(1)
		if a.discoverTotal > 0 {
			ui.Textf(c, "about %s on the site · page %d", count(a.discoverTotal), a.discoverPageNum).
				FontSize(10.5).TextColor(p.faint)
		} else {
			ui.Textf(c, "page %d", a.discoverPageNum).FontSize(10.5).TextColor(p.faint)
		}
	})
}

// discoverList draws the results in the library's table.
func (a *app) discoverList(c *ui.Context, p palette) {
	box := ui.Column(c).Radius(14).Background(p.surface).Border(1, p.border).Clip()
	box.Children(func() {
		ui.Row(c).Height(34).Padding(0, 14).Gap(12).AlignItems(ui.Center).
			Background(p.surface2).BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
			ui.Text(c, "RELEASE").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Grow(1)
			if a.rowWidth > 1180 {
				ui.Text(c, "TYPE").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(64)
				ui.Text(c, "SIZE").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(76).TextAlign(ui.End)
				ui.Text(c, "HEALTH").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(90).TextAlign(ui.End)
				ui.Text(c, "UPLOADED").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(68).TextAlign(ui.End)
				ui.Box(c).Width(96)
			}
		})
		a.list.Key = func(i int) any { return a.torrents[i].InfoHash }
		a.list.Label = func(i int) string { return a.torrents[i].Title }
		ui.List(c, &a.list, len(a.torrents), func(i int) { a.torrentRow(c, p, i) }).Grow(1)
	})
}

// discoverPager moves between the site's result pages.
func (a *app) discoverPager(c *ui.Context, p palette) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "Page %d", a.discoverPageNum).FontSize(11).TextColor(p.muted)
		ui.Spacer(c)
		if a.discoverPageNum > 1 {
			if b := textButton(c, p, "discover-prev", "arrow-left", "Previous"); b.Clicked() {
				a.startDiscoverSearch(a.discoverPageNum - 1)
			}
		}
		if a.discoverHasNext {
			if b := textButton(c, p, "discover-next", "chevron-right", "Next page"); b.Clicked() {
				a.startDiscoverSearch(a.discoverPageNum + 1)
			}
		}
	})
}

// startDiscoverSearch searches the site from the first page, or another
// page of the same search. The old search is cancelled.
func (a *app) startDiscoverSearch(page int) {
	query := strings.TrimSpace(a.discoverQuery)
	// Whatever the outcome, the previous search must not land on top of
	// this one.
	if a.discoverCancel != nil {
		a.discoverCancel()
		a.discoverCancel = nil
	}
	a.discoverGen++
	gen := a.discoverGen
	if query == "" {
		a.discoverLoading = false
		a.discoverSearched = ""
		a.discoverResults = nil
		a.torrents = nil
		a.discoverErr = "Type a title, a group or a year to search for."
		a.discoverPageNum = 1
		a.discoverTotal = 0
		a.discoverHasNext = false
		a.selectedIndex = -1
		a.selectedHash = ""
		return
	}
	if page < 1 {
		page = 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.discoverCancel = cancel
	a.discoverLoading = true
	a.discoverErr = ""
	a.discoverSearched = query
	a.discoverPageNum = page
	a.discoverTotal = 0
	a.discoverHasNext = false
	a.discoverResults = nil
	a.torrents = nil
	a.selectedIndex = -1
	a.selectedHash = ""
	sort := a.discoverSort
	category := a.discoverCategory

	baseURL := a.discoverBaseURL()
	go func() {
		result, err := a.scraper.Search(ctx, scraper.SearchOptions{
			Query:    query,
			BaseURL:  baseURL,
			Page:     page,
			Sort:     sort,
			Category: category,
		})
		a.onUI(func() {
			if gen != a.discoverGen {
				return
			}
			a.discoverCancel = nil
			a.discoverLoading = false
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				a.discoverErr = friendlySearchError(err)
				return
			}
			rows := searchedTorrents(result.Torrents)
			a.discoverResults = rows
			a.torrents = rows
			a.discoverPageNum = result.Page
			a.discoverTotal = result.Total
			a.discoverHasNext = result.HasNext
			a.mergeDiscoverLibrary()
		})
	}()
}

// discoverBaseURL is the Pirate Bay mirror to search: the first enabled
// uploader source's, which the user may have pointed at another mirror, or
// the built-in site.
func (a *app) discoverBaseURL() string {
	for _, src := range a.sources {
		if !src.Enabled {
			continue
		}
		agg := src.Aggregator()
		if agg.KindName() == scraper.KindPirateBay && agg.BaseURL != "" {
			return agg.BaseURL
		}
	}
	return scraper.DefaultBaseURL
}

// friendlySearchError explains the likely causes of a failed search.
func friendlySearchError(err error) string {
	message := err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		return "The site took too long to answer. Check your connection and search again."
	}
	if strings.Contains(message, "403") || strings.Contains(message, "429") {
		return "The site is rate-limiting or blocking requests. Wait a minute and search again."
	}
	return "The search failed: " + message
}

// searchedTorrents turns the site's rows into the shape the library views
// use, without saving them.
func searchedTorrents(rows []scraper.Torrent) []store.Torrent {
	now := time.Now()
	out := make([]store.Torrent, 0, len(rows))
	seen := map[string]bool{}
	for _, row := range rows {
		if row.InfoHash == "" || row.Magnet == "" || seen[row.InfoHash] {
			continue
		}
		seen[row.InfoHash] = true
		info := row.Info
		if info.Title == "" {
			info = media.Parse(row.Name, row.Category)
		}
		scrapedAt := row.ScrapedAt
		if scrapedAt.IsZero() {
			scrapedAt = now
		}
		out = append(out, store.Torrent{
			InfoHash:    row.InfoHash,
			Name:        row.Name,
			Magnet:      row.Magnet,
			TPBID:       row.TPBID,
			TPBURL:      row.TPBURL,
			Category:    row.Category,
			CategoryID:  row.CategoryID,
			Uploader:    row.Uploader,
			UploadedAt:  row.UploadedAt,
			Size:        row.Size,
			Seeders:     row.Seeders,
			Leechers:    row.Leechers,
			Kind:        info.Kind,
			Title:       info.Title,
			Year:        info.Year,
			Season:      info.Season,
			Episode:     info.Episode,
			Episode2:    info.Episode2,
			Quality:     info.Quality,
			Source:      info.Source,
			Codec:       info.Codec,
			Audio:       info.Audio,
			Group:       info.Group,
			Container:   info.Container,
			FirstSeen:   now,
			LastSeen:    now,
			LastScraped: scrapedAt,
			SourceID:    "discover",
		})
	}
	return out
}

// mergeDiscoverLibrary takes the watchlist and download state of results
// the library already knows, so their rows say so.
func (a *app) mergeDiscoverLibrary() {
	ctx := context.Background()
	for i := range a.torrents {
		known, err := a.store.Get(ctx, a.torrents[i].InfoHash)
		if err != nil {
			continue
		}
		a.torrents[i].Watchlisted = known.Watchlisted
		a.torrents[i].DownloadState = known.DownloadState
		a.torrents[i].DownloadDir = known.DownloadDir
		a.torrents[i].DownloadError = known.DownloadError
		a.torrents[i].PlayPosition = known.PlayPosition
		a.torrents[i].PlayDuration = known.PlayDuration
		a.torrents[i].PlayedFile = known.PlayedFile
	}
	a.discoverResults = a.torrents
}

// saveSearched adds a search result to the library, or returns the row the
// library already has. No scrape had to see it.
func (a *app) saveSearched(t store.Torrent) (store.Torrent, error) {
	ctx := context.Background()
	if known, err := a.store.Get(ctx, t.InfoHash); err == nil {
		return known, nil
	}
	_, err := a.store.SavePage(ctx, "discover", []scraper.Torrent{{
		InfoHash:   t.InfoHash,
		Name:       t.Name,
		Magnet:     t.Magnet,
		TPBID:      t.TPBID,
		TPBURL:     t.TPBURL,
		Category:   t.Category,
		CategoryID: t.CategoryID,
		Uploader:   t.Uploader,
		UploadedAt: t.UploadedAt,
		Size:       t.Size,
		Seeders:    t.Seeders,
		Leechers:   t.Leechers,
		ScrapedAt:  time.Now(),
	}})
	if err != nil {
		return store.Torrent{}, fmt.Errorf("could not add the release to the library: %w", err)
	}
	known, err := a.store.Get(ctx, t.InfoHash)
	if err != nil {
		return store.Torrent{}, fmt.Errorf("the release was saved but could not be read back: %w", err)
	}
	return known, nil
}

// playFromList plays a row of the current page, adding a search result to
// the library first.
func (a *app) playFromList(t store.Torrent) {
	if a.page != "discover" {
		a.playRelease(t)
		return
	}
	saved, err := a.saveSearched(t)
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.mergeDiscoverLibrary()
	a.playRelease(saved)
}

// downloadFromList downloads a row of the current page, adding a search
// result to the library first.
func (a *app) downloadFromList(t store.Torrent) {
	if a.page != "discover" {
		a.downloadTorrent(t)
		return
	}
	saved, err := a.saveSearched(t)
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.mergeDiscoverLibrary()
	a.downloadTorrent(saved)
}

// watchFromList flips a row's watchlist flag, adding a search result to the
// library first.
func (a *app) watchFromList(t store.Torrent) {
	if a.page != "discover" {
		go a.toggleWatchlist(t)
		return
	}
	saved, err := a.saveSearched(t)
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.mergeDiscoverLibrary()
	go a.toggleWatchlist(saved)
}

// prepareFromList loads a row's file list, adding a search result to the
// library first.
func (a *app) prepareFromList(t store.Torrent) {
	if a.page == "discover" {
		saved, err := a.saveSearched(t)
		if err != nil {
			a.notify(err.Error())
			return
		}
		a.mergeDiscoverLibrary()
		t = saved
	}
	a.prepareTorrent(t)
}
