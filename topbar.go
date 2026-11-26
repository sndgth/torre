package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

var sortOptions = []struct {
	label string
	value string
}{
	{"Recently scraped", "recent"},
	{"Recently uploaded", "uploaded"},
	{"Most seeders", "seeders"},
	{"Largest first", "size"},
	{"Title A–Z", "name"},
}

func sortLabel(value string) string {
	for _, o := range sortOptions {
		if o.value == value {
			return o.label
		}
	}
	return sortOptions[0].label
}

// topbar draws the page's title and actions.
func (a *app) topbar(c *ui.Context, p palette, bar ui.TitleBar) {
	height := max(bar.Height, 62)
	right := bar.Right + 16
	if right < 18 {
		right = 18
	}
	ui.Row(c).Height(height).Shrink(0).Padding(0, right, 0, 24).Gap(14).AlignItems(ui.Center).
		Background(p.bg).BorderWidth(0, 0, 1, 0).BorderColor(p.border).DragWindow().Children(func() {
		// Title.
		if a.page == "player" {
			if b := iconButton(c, p, "top-back", "arrow-left", "Back"); b.Clicked() {
				a.goTo("dashboard")
			}
		}
		ui.Column(c).Gap(1).MinWidth(0).Children(func() {
			title, subtitle := a.pageTitle()
			ui.Text(c, title).FontSize(18).Bold().TextColor(p.text).SingleLine()
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11).TextColor(p.faint).SingleLine()
			}
		})
		ui.Spacer(c)

		switch a.page {
		case "dashboard", "search", "watchlist":
			w, _ := c.Size()
			if w > 1120 {
				search := ui.SearchField(c, &a.query).Width(230).Label("Search the library").Placeholder("Search titles, groups…")
				if search.Changed() {
					a.selectedIndex = -1
					a.reload()
				}
			}
			if w > 1280 && a.page != "search" {
				label := sortLabel(a.sortBy)
				if ui.Select(c, &label, optionLabelsOf()).Width(168).Label("Sort by").Changed() {
					for _, o := range sortOptions {
						if o.label == label {
							a.sortBy = o.value
						}
					}
					a.reload()
				}
			}
			if a.page != "watchlist" {
				if a.scraping {
					if b := textButton(c, p, "top-stop", "x", "Stop"); b.Clicked() {
						a.stopScrape()
					}
				} else if b := accentButton(c, p, "top-scrape", "refresh", "Scrape now"); b.Clicked() {
					a.startScrape()
				}
			}
			if b := iconButton(c, p, "top-add", "plus", "Open a torrent link"); b.Clicked() {
				a.addOpen = true
				a.addError = ""
			}
		case "discover":
			field := ui.SearchField(c, &a.discoverQuery).Width(260).
				Label("Search The Pirate Bay").Placeholder("Search the site…")
			if field.Submitted() {
				a.startDiscoverSearch(1)
			}
			if b := accentButton(c, p, "discover-search", "search", "Search"); b.Clicked() {
				a.startDiscoverSearch(1)
			}
			if b := iconButton(c, p, "discover-site", "external", "Open The Pirate Bay"); b.Clicked() {
				openExternal(a.discoverBaseURL())
			}
		case "downloads":
			if b := textButton(c, p, "top-folder", "folder", "Download folder"); b.Clicked() {
				_ = openPath(a.downloadDir)
			}
			if b := accentButton(c, p, "top-add", "plus", "Open torrent"); b.Clicked() {
				a.addOpen = true
				a.addError = ""
			}
		case "settings":
			if b := textButton(c, p, "top-data", "folder", "Data folder"); b.Clicked() {
				_ = openPath(a.dataDir)
			}
		}
	})
}

func (a *app) pageTitle() (string, string) {
	switch a.page {
	case "dashboard":
		if a.sourceFilter != "" {
			for _, s := range a.sources {
				if s.ID == a.sourceFilter {
					return s.Label, "Uploader · " + count(a.sourceCounts[s.ID]) + " releases indexed"
				}
			}
		}
		return "Dashboard", fmt.Sprintf("%s %s · %s %s · %s %s", count(a.stats.Total), plural(a.stats.Total, "release", "releases"), count(a.stats.Shows), plural(a.stats.Shows, "show", "shows"), count(a.stats.Movies), plural(a.stats.Movies, "film", "films"))
	case "search":
		return "Search", "Find a title, group, quality or uploader"
	case "discover":
		return "Discover", "Search The Pirate Bay for old and new releases"
	case "stream":
		return "Stream", "Play a torrent from an info hash or magnet link"
	case "sources":
		return "Sources", "Uploaders and feeds from any site"
	case "watchlist":
		return "Watchlist", fmt.Sprintf("%s saved", count(a.stats.Watchlisted))
	case "downloads":
		return "Downloads", "Live progress, peers and the media on disk"
	case "player":
		if a.playTorrent != nil {
			return a.playTorrent.Title, "Now playing"
		}
		return "Player", "Your built-in torrent player"
	case "settings":
		return "Settings", "Library, playback, scraping and the torrent client"
	}
	return "Torre", ""
}

// optionLabelsOf lists the labels of the sort options.
func optionLabelsOf() []string {
	out := make([]string, len(sortOptions))
	for i, o := range sortOptions {
		out[i] = o.label
	}
	return out
}
