package main

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var sortOptions = []struct {
	label string
	value string
}{
	{"New to Torre", "new"},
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
func (a *app) topbar(p palette, bar ui.TitleBar) {
	c := ui.Current()
	height := max(bar.Height, 56)
	right := bar.Right + 16
	if right < 18 {
		right = 18
	}
	ui.Row().Style(style.Height(height), style.NoShrink(true), style.Padding(0, right, 0, 22), style.Gap(12), style.Align(style.Center), style.Background(p.bg), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).DragWindow().Children(func() {
		// Title.
		ui.Column().Style(style.Gap(1), style.MinWidth(0)).Children(func() {
			title, subtitle := a.pageTitle()
			ui.Text(title).Style(style.FontSize(16), style.FontWeight(style.Semibold), style.TextColor(p.text), style.SingleLine(true))
			if subtitle != "" {
				ui.Text(subtitle).Style(style.FontSize(11), style.TextColor(p.faint), style.SingleLine(true))
			}
		})
		ui.Spacer()
		var b ui.Element

		switch a.page {
		case "dashboard", "search", "watchlist":
			w := c.Size().Peek().Width
			if w > 1120 {
				sf := ui.SearchField(a.querySig).Placeholder("Search titles, groups…")
				sf.OnChange(func() {
					a.query = a.querySig.Peek()
					a.onSearchChanged()
				})
				sf.OnFocus(func(in bool) { a.searchFocused = in })
				if a.searchFocused {
					sf.AutoFocus()
				}
				sf.Style(style.Width(230)).Label("Search the library")
			}
			if w > 1280 && a.page != "search" {
				label := ui.NewSignal(sortLabel(a.sortBy))
				ui.Select(label, optionLabelsOf()).OnChange(func() {
					for _, o := range sortOptions {
						if o.label == label.Peek() {
							a.sortBy = o.value
						}
					}
					a.reload()
				}).Style(style.Width(168)).Label("Sort by")
			}
			if a.page != "watchlist" {
				if a.scraping {
					b = textButton(p, "top-stop", "x", "Stop")
					b.OnClick(func() {
						defer a.touch()
						a.stopScrape()
					})
				} else {
					b = accentButton(p, "top-scrape", "refresh", "Scrape now")
					b.OnClick(func() { a.startScrape() })
				}
			}
			b = iconButton(p, "top-add", "plus", "Open a torrent link")
			b.OnClick(func() {
				defer a.touch()
				a.addOpen = true
				a.addError = ""
			})
		case "downloads":
			b = textButton(p, "top-folder", "folder", "Download folder")
			b.OnClick(func() {
				defer a.touch()
				_ = openPath(a.downloadDir)
			})
			b = accentButton(p, "top-add", "plus", "Open torrent")
			b.OnClick(func() {
				defer a.touch()
				a.addOpen = true
				a.addError = ""
			})
		case "settings":
			b = textButton(p, "top-data", "folder", "Data folder")
			b.OnClick(func() {
				defer a.touch()
				_ = openPath(a.dataDir)
			})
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
