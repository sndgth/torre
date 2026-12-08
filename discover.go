package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
func (a *app) discoverPage(p palette) {
	if a.discoverSearched == "" {
		a.discoverHome(p)
		return
	}
	ui.ScrollView().Style(style.Grow(1)).Children(func() {
		ui.Column().Style(style.Padding(18, 26, 30, 26), style.Gap(12)).Children(func() {
			ui.Column().Style(style.Width(780), style.MaxWidth(style.Percent(100)), style.AlignSelf(style.Center), style.Gap(10)).Children(func() {
				a.discoverSearchBar(p)
				a.discoverFilters(p)
			})
			a.discoverStatus(p)
			if len(a.torrents) > 0 {
				a.discoverList(p)
				a.discoverPager(p)
				ui.Text("Results come straight from the site. Play, Download or the heart adds a release to your library.").
					Style(style.FontSize(10.5), style.TextColor(p.faint))
			} else if !a.discoverLoading && a.discoverErr == "" {
				emptyState(p, "search", "No torrents found",
					fmt.Sprintf("Nothing on the site matches %q. Try fewer words, another spelling, or all categories.", a.discoverSearched), nil)
			}
		})
	})
}

// discoverHome is the search page before the first search: a wordmark and
// one large search field in the middle of the page, as a search engine has.
func (a *app) discoverHome(p palette) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Padding(28, 26, 68, 26)).Children(func() {
		ui.Column().Style(style.Width(780), style.MaxWidth(style.Percent(100)), style.Gap(18), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(58), style.Height(58)).Style(style.Radius(18), ui.GradientFill(ui.LinearGradient{From: p.accent, To: p.accent2, Angle: 135}), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(icons["globe"]).Style(style.FontSize(28), style.TextColor(p.onAccent))
				})
				ui.Column().Style(style.Gap(1)).Children(func() {
					ui.Text("TORRE").Style(style.FontSize(34), style.FontWeight(style.Bold), style.LetterSpacing(4), style.TextColor(p.text))
					ui.Text("DISCOVER THE PIRATE BAY").Style(style.FontSize(10), style.FontWeight(style.Bold), style.LetterSpacing(2.2), style.TextColor(p.accent2))
				})
			})
			ui.Text("Search every uploader, and every year, not only the sources you follow.").
				Style(style.FontSize(13), style.TextColor(p.muted), style.MaxWidth(560), style.TextAlign(style.Center))
			a.discoverSearchBar(p)
			if a.discoverErr != "" {
				discoverError(p, a.discoverErr)
			}
			ui.Row().Style(style.Gap(6), style.Wrap(true), style.Justify(style.Center)).Children(func() {
				a.discoverCategoryChips(p)
			})
			ui.Column().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text("Try one of these").Style(style.FontSize(10.5), style.TextColor(p.faint))
				ui.Row().Style(style.Gap(6), style.Wrap(true), style.Justify(style.Center)).Children(func() {
					for _, q := range []string{"The Matrix", "Blade Runner 2049", "The Wire S01", "4K REMUX", "Studio Ghibli"} {
						q := q
						b := chip(p, "discover-try-"+q, q, false)
						b.OnClick(func() {
							defer a.touch()
							a.discoverQuery = q
							a.discoverQuerySig.Set(q)
							a.startDiscoverSearch(1)
						})
					}
				})
			})
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				b := textButton(p, "discover-site", "external", "Open The Pirate Bay")
				b.OnClick(func() {
					defer a.touch()
					openExternal(a.discoverBaseURL())
				})
				ui.Text("Results stay out of your library until you use them.").
					Style(style.FontSize(10.5), style.TextColor(p.faint))
			})
		})
	})
}

// discoverSearchBar is the page's own search field and button, not the top
// bar's.
func (a *app) discoverSearchBar(p palette) {
	ui.Row().Style(style.Width(style.Percent(100)), style.Height(58), style.Padding(5, 5, 5, 7), style.Radius(18), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)}), style.Gap(6), style.Align(style.Center)).Children(func() {
		field := ui.SearchField(a.discoverQuerySig).
			Placeholder("Search for a film, show, group or year…")
		field.OnChange(func() { a.discoverQuery = a.discoverQuerySig.Peek() })
		field.OnSubmit(func() {
			a.discoverQuery = a.discoverQuerySig.Peek()
			a.startDiscoverSearch(1)
		})
		field.Label("Search The Pirate Bay").Key("discover-query").Style(style.Grow(1), style.Height(46), style.FontSize(16), style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent))
		b := discoverSearchButton(p, "discover-search")
		b.OnClick(func() {
			defer a.touch()
			a.startDiscoverSearch(1)
		})
	})
}

// discoverSearchButton is the large accent button beside the page's field.
func discoverSearchButton(p palette, key string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Height(46), style.Padding(0, 20), style.Radius(13), style.Gap(8), style.Cursor(style.CursorPointer), style.Background(p.accent), style.Hover(style.Background(p.accent2)), style.Pressed(style.Background(p.accent))).Label("Search")
	b.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(icons["search"]).Style(style.FontSize(16), style.TextColor(p.onAccent))
			ui.Text("Search").Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(p.onAccent), style.SingleLine(true))
		})
	})
	return b
}

// discoverError explains a search that did not start or did not finish.
func discoverError(p palette, message string) {
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MaxWidth(560)).Children(func() {
		ui.Icon(icons["alert"]).Style(style.FontSize(14), style.TextColor(p.danger))
		ui.Text(message).Style(style.FontSize(11.5), style.TextColor(p.danger), style.Grow(1))
	})
}

// discoverCategoryChips draws the category filter, shared by the search page
// and the results page.
func (a *app) discoverCategoryChips(p palette) {
	for _, category := range discoverCategories {
		category := category
		on := a.discoverCategory == category.value
		b := chip(p, "discover-cat-"+category.label, category.label, on)
		if !on {
			b.OnClick(func() {
				defer a.touch()
				a.discoverCategory = category.value
				if strings.TrimSpace(a.discoverQuery) != "" {
					a.startDiscoverSearch(1)
				}
			})
		}
	}
}

// discoverFilters draws the category chips and the sort choice.
func (a *app) discoverFilters(p palette) {
	ui.Row().Style(style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
		a.discoverCategoryChips(p)
		ui.Spacer()
		label := ui.NewSignal(discoverSortLabel(a.discoverSort))
		ui.Select(label, discoverSortLabels()).Style(style.Width(168)).Label("Sort results").OnChange(func() {
			for _, s := range discoverSorts {
				if s.label == label.Peek() && a.discoverSort != s.value {
					a.discoverSort = s.value
					if strings.TrimSpace(a.discoverQuery) != "" {
						a.startDiscoverSearch(1)
					}
				}
			}
		})
	})
}

// discoverStatus reports the search's state above the results.
func (a *app) discoverStatus(p palette) {
	ui.Row().Style(style.Gap(9), style.Align(style.Center)).Children(func() {
		if a.discoverLoading {
			ui.Spinner().Style(style.FontSize(13), style.TextColor(p.accent))
			ui.Textf("Searching the site for %q…", a.discoverSearched).Style(style.FontSize(11.5), style.TextColor(p.muted), style.Grow(1))
			return
		}
		if a.discoverErr != "" {
			ui.Icon(icons["alert"]).Style(style.FontSize(14), style.TextColor(p.danger))
			ui.Text(a.discoverErr).Style(style.FontSize(11.5), style.TextColor(p.danger), style.Grow(1))
			return
		}
		if a.discoverSearched == "" {
			ui.Spacer()
			return
		}
		ui.Textf("%s for %q", count(len(a.torrents)), a.discoverSearched).
			Style(style.FontSize(11.5), style.TextColor(p.muted), style.Grow(1))
		if a.discoverTotal > 0 {
			ui.Textf("about %s on the site · page %d", count(a.discoverTotal), a.discoverPageNum).
				Style(style.FontSize(10.5), style.TextColor(p.faint))
		} else {
			ui.Textf("page %d", a.discoverPageNum).Style(style.FontSize(10.5), style.TextColor(p.faint))
		}
	})
}

// discoverList draws the results in the library's table.
func (a *app) discoverList(p palette) {
	box := ui.Column().Style(style.Radius(14), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Overflow(style.Clip))
	box.Children(func() {
		ui.Row().Style(style.Height(34), style.Padding(0, 14), style.Gap(12), style.Align(style.Center), style.Background(p.surface2), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("RELEASE").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1), style.TextColor(p.faint), style.Grow(1))
			if a.rowWidth > 1180 {
				ui.Text("TYPE").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1), style.TextColor(p.faint), style.Width(64))
				ui.Text("SIZE").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1), style.TextColor(p.faint), style.Width(76), style.TextAlign(style.End))
				ui.Text("HEALTH").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1), style.TextColor(p.faint), style.Width(90), style.TextAlign(style.End))
				ui.Text("UPLOADED").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1), style.TextColor(p.faint), style.Width(68), style.TextAlign(style.End))
				ui.Box().Style(style.Width(96))
			}
		})
		ui.List(a.torrents, func(t store.Torrent) string { return t.InfoHash }, func(t store.Torrent, r ui.ListRow) {
			a.torrentRow(p, t)
		}).Style(style.Grow(1))
	})
}

// discoverPager moves between the site's result pages.
func (a *app) discoverPager(p palette) {
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Textf("Page %d", a.discoverPageNum).Style(style.FontSize(11), style.TextColor(p.muted))
		ui.Spacer()
		if a.discoverPageNum > 1 {
			b := textButton(p, "discover-prev", "arrow-left", "Previous")
			b.OnClick(func() {
				defer a.touch()
				a.startDiscoverSearch(a.discoverPageNum - 1)
			})
		}
		if a.discoverHasNext {
			b := textButton(p, "discover-next", "chevron-right", "Next page")
			b.OnClick(func() {
				defer a.touch()
				a.startDiscoverSearch(a.discoverPageNum + 1)
			})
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
