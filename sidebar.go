package main

import (
	"context"
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// sidebar draws the navigation, the uploaders and the app's foot.
func (a *app) sidebar(c *ui.Context, p palette, bar ui.TitleBar) {
	top := float32(16)
	if bar.Left > 0 {
		top = bar.Bottom + 10
	}
	ui.Column(c).Width(252).Shrink(0).FillHeight().Background(p.sidebar).
		BorderWidth(0, 0, 0, 1).BorderColor(p.border).Children(func() {
		// Brand, in the room the window controls leave.
		ui.Row(c).Height(44).Padding(top, 18, 0, 20).DragWindow().Gap(11).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(34, 34).Radius(11).Gradient(p.accent, p.accent2, 135).Center().Children(func() {
				ui.Icon(c, icons["play"]).FontSize(17).TextColor(p.onAccent)
			})
			ui.Column(c).Gap(0).Children(func() {
				ui.Text(c, "TORRE").FontSize(17).Bold().LetterSpacing(2.4).TextColor(p.text)
				ui.Text(c, "torrent cinema").FontSize(9.5).TextColor(p.faint).LetterSpacing(0.6)
			})
		})
		ui.Box(c).Height(14)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(0, 12, 12, 12).Gap(4).Children(func() {
				ui.Text(c, "LIBRARY").FontSize(9.5).Bold().LetterSpacing(1.4).TextColor(p.faint).Padding(0, 10, 6, 10)
				a.navEntry(c, p, "dashboard", "Dashboard", "home", "")
				a.navEntry(c, p, "search", "Search", "search", "")
				a.navEntry(c, p, "discover", "Discover", "globe", "")
				a.navEntry(c, p, "stream", "Stream", "zap", "")
				a.navEntry(c, p, "sources", "Sources", "users", "")
				a.navEntry(c, p, "downloads", "Downloads", "download", countBadge(a.stats.Downloads))
				a.navEntry(c, p, "player", "Player", "play", "")
				a.navEntry(c, p, "watchlist", "Watchlist", "heart", countBadge(a.stats.Watchlisted))

				ui.Row(c).Height(22)
				ui.Row(c).Padding(0, 10, 4, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "UPLOADERS").FontSize(9.5).Bold().LetterSpacing(1.4).TextColor(p.faint).Grow(1)
					if a.scraping {
						ui.Spinner(c).FontSize(12).TextColor(p.accent)
					} else if b := iconButton(c, p, "mini-scrape", "refresh", "Scrape now"); b.Clicked() {
						a.startScrape()
					} else {
						b.Hidden(true)
					}
				})
				a.sourceEntries(c, p)
				ui.Row(c).Height(18)
				a.navEntry(c, p, "settings", "Settings", "settings", "")
			})
		})
		a.sidebarFoot(c, p)
	})
}

// navEntry is one page in the sidebar.
func (a *app) navEntry(c *ui.Context, p palette, id, label, icon, badge string) {
	current := a.page == id
	b := ui.ButtonBase(c.Key("nav-"+id)).Height(38).Padding(0, 10).Radius(11).Gap(12).
		Justify(ui.Start).Label(label).Cursor(ui.CursorPointer)
	switch {
	case current:
		b.Background(p.selection)
	case b.Hovered():
		b.Background(p.hover)
	}
	ink := p.text
	if current {
		ink = p.accent2
	}
	b.Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons[icon]).FontSize(17).TextColor(ink)
			ui.Text(c, label).FontSize(13).TextColor(ink).Grow(1).SingleLine()
			if badge != "" {
				ui.Badge(c, badge).Background(p.accent).TextColor(p.onAccent)
			}
		})
	})
	if b.Clicked() {
		a.sourceFilter = ""
		a.goTo(id)
	}
}

// sourceEntries lists the uploaders the app follows.
func (a *app) sourceEntries(c *ui.Context, p palette) {
	for _, src := range a.sources {
		src := src
		on := a.sourceFilter == src.ID
		b := ui.ButtonBase(c.Key("source-"+src.ID)).Height(34).Padding(0, 10).Radius(10).Gap(10).
			Justify(ui.Start).Label("Uploader " + src.Label).Cursor(ui.CursorPointer)
		switch {
		case on:
			b.Background(p.selection)
		case b.Hovered():
			b.Background(p.hover)
		}
		clicked := b.Clicked()
		count := a.sourceCounts[src.ID]
		col := p.success
		switch {
		case !src.Enabled:
			col = p.faint
		case src.LastError != "":
			col = p.danger
		}
		b.Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				dot(c, col, 6)
				ui.Text(c, src.Label).FontSize(12).TextColor(p.muted).Grow(1).SingleLine()
				if count > 0 {
					ui.Text(c, countString(count)).FontSize(10.5).TextColor(p.faint)
				}
			})
		})
		b.ContextMenu(func(m *ui.Menu) {
			if m.Item("Enable").Checked(src.Enabled).Chosen() {
				_ = a.store.SetSourceEnabled(context.Background(), src.ID, true)
				a.reload()
			}
			if m.Item("Disable").Checked(!src.Enabled).Chosen() {
				_ = a.store.SetSourceEnabled(context.Background(), src.ID, false)
				a.reload()
			}
			if m.Item("Scrape this uploader").Chosen() {
				a.startScrapeSource(src)
			}
			if m.Item("Open source page").Chosen() {
				openExternal(sourcePageURL(src.Aggregator()))
			}
		})
		if clicked {
			a.sourceFilter = src.ID
			a.page = "dashboard"
			a.reload()
		}
	}
}

// sidebarFoot shows the scrape state and where media goes.
func (a *app) sidebarFoot(c *ui.Context, p palette) {
	ui.Column(c).Padding(12, 12, 14, 12).Gap(9).BorderWidth(1, 0, 0, 0).BorderColor(p.border).Children(func() {
		card := ui.Column(c).Padding(10, 12).Radius(12).Background(p.surface2).Border(1, p.border).Gap(6)
		card.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if a.scraping {
					ui.Spinner(c).FontSize(13).TextColor(p.accent)
				} else {
					dot(c, p.accent, 7)
				}
				ui.Text(c, "Last scrape").FontSize(10).TextColor(p.faint).Grow(1)
				ui.Text(c, agoShort(a.stats.LastScrape)).FontSize(10).TextColor(p.muted)
			})
			if a.scraping {
				ui.Text(c, truncate(a.scrapeStatus, 46)).FontSize(10.5).TextColor(p.text).SingleLine()
				ui.Progress(c, scrapeProgress(a)).Height(4).TextColor(p.accent).Background(p.surface)
			} else {
				ui.Textf(c, "%s releases · %s this scrape", count(a.stats.Total), count(a.stats.Scraped)).FontSize(10.5).TextColor(p.muted).SingleLine()
			}
		})
		if a.scraping {
			if b := textButton(c, p, "stop-scrape", "x", "Stop scraping"); b.Clicked() {
				a.stopScrape()
			}
		} else if b := accentButton(c, p, "scrape-now", "refresh", "Scrape now"); b.Clicked() {
			a.startScrape()
		}
		ui.Row(c).Gap(6).Padding(0, 2).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["folder"]).FontSize(12).TextColor(p.faint)
			ui.Text(c, truncate(a.downloadDir, 30)).FontSize(9.5).TextColor(p.faint).Grow(1).SingleLine()
			if b := iconButton(c, p, "open-dl-folder", "external", "Open download folder"); b.Clicked() {
				_ = openPath(a.downloadDir)
			}
		})
	})
}

func countBadge(n int) string {
	if n <= 0 {
		return ""
	}
	if n > 99 {
		return "99+"
	}
	return fmt.Sprint(n)
}

func countString(n int) string {
	if n > 999 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}

func scrapeProgress(a *app) float64 {
	if a.scrapePagesAt <= 0 {
		return -1
	}
	return float64(a.scrapePage) / float64(a.scrapePagesAt)
}

// openPath opens a directory in the system file manager.
func openPath(path string) error {
	return mygo.Shell.OpenPath(path)
}
