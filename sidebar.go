package main

import (
	"context"
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebar draws the navigation, the uploaders and the app's foot.
func (a *app) sidebar(p palette, bar ui.TitleBar) {
	top := float32(16)
	if bar.Left > 0 {
		top = bar.Bottom + 10
	}
	ui.Column().Style(s.Width(252), s.NoShrink(true), s.Height(s.Fill), s.Background(p.sidebar), s.BorderColor(p.border), s.BorderWidth(0, 0, 0, 1)).Children(func() {
		// Brand, in the room the window controls leave.
		ui.Row().Style(s.Height(44), s.Padding(top, 18, 0, 20), s.Gap(11), s.Align(s.Center)).DragWindow().Children(func() {
			ui.Box().Style(style.Width(34), style.Height(34)).Style(s.Radius(11), ui.GradientFill(ui.LinearGradient{From: p.accent, To: p.accent2, Angle: 135}), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icons["play"]).Style(s.FontSize(17), s.TextColor(p.onAccent))
			})
			ui.Column().Style(s.Gap(0)).Children(func() {
				ui.Text("TORRE").Style(s.FontSize(17), s.FontWeight(s.Bold), s.LetterSpacing(2.4), s.TextColor(p.text))
				ui.Text("torrent cinema").Style(s.FontSize(9.5), s.TextColor(p.faint), s.LetterSpacing(0.6))
			})
		})
		ui.Box().Style(s.Height(14))
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Padding(0, 12, 12, 12), s.Gap(4)).Children(func() {
				ui.Text("LIBRARY").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.LetterSpacing(1.4), s.TextColor(p.faint), s.Padding(0, 10, 6, 10))
				a.navEntry(p, "dashboard", "Dashboard", "home", "")
				a.navEntry(p, "search", "Search", "search", "")
				a.navEntry(p, "discover", "Discover", "globe", "")
				a.navEntry(p, "stream", "Stream", "zap", "")
				a.navEntry(p, "sources", "Sources", "users", "")
				a.navEntry(p, "downloads", "Downloads", "download", countBadge(a.stats.Downloads))
				a.navEntry(p, "player", "Player", "play", "")
				a.navEntry(p, "watchlist", "Watchlist", "heart", countBadge(a.stats.Watchlisted))

				ui.Row().Style(s.Height(22))
				ui.Row().Style(s.Padding(0, 10, 4, 10), s.Align(s.Center)).Children(func() {
					ui.Text("UPLOADERS").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.LetterSpacing(1.4), s.TextColor(p.faint), s.Grow(1))
					if a.scraping {
						ui.Spinner().Style(s.FontSize(12), s.TextColor(p.accent))
					} else {
						b := iconButton(p, "mini-scrape", "refresh", "Scrape now")
						b.OnClick(func() { a.startScrape() })
					}
				})
				a.sourceEntries(p)
				ui.Row().Style(s.Height(18))
				a.navEntry(p, "settings", "Settings", "settings", "")
			})
		})
		a.sidebarFoot(p)
	})
}

// navEntry is one page in the sidebar.
func (a *app) navEntry(p palette, id, label, icon, badge string) {
	current := a.page == id
	attrs := []style.Attr{s.Height(38), s.Padding(0, 10), s.Radius(11), s.Gap(12), s.Justify(s.Start), s.Cursor(s.CursorPointer)}
	if current {
		attrs = append(attrs, s.Background(p.selection))
	} else {
		attrs = append(attrs, s.Hover(s.Background(p.hover)))
	}
	b := ui.ButtonBase().Key("nav-" + id).Style(attrs...).Label(label)
	ink := p.text
	if current {
		ink = p.accent2
	}
	b.Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Icon(icons[icon]).Style(s.FontSize(17), s.TextColor(ink))
			ui.Text(label).Style(s.FontSize(13), s.TextColor(ink), s.Grow(1), s.SingleLine(true))
			if badge != "" {
				ui.Badge(badge).Style(s.Background(p.accent), s.TextColor(p.onAccent))
			}
		})
	})
	b.OnClick(func() {
		defer a.touch()
		a.sourceFilter = ""
		a.goTo(id)
	})
}

// sourceEntries lists the uploaders the app follows.
func (a *app) sourceEntries(p palette) {
	for _, src := range a.sources {
		src := src
		on := a.sourceFilter == src.ID
		attrs := []style.Attr{s.Height(34), s.Padding(0, 10), s.Radius(10), s.Gap(10), s.Justify(s.Start), s.Cursor(s.CursorPointer)}
		if on {
			attrs = append(attrs, s.Background(p.selection))
		} else {
			attrs = append(attrs, s.Hover(s.Background(p.hover)))
		}
		b := ui.ButtonBase().Key("source-" + src.ID).Style(attrs...).Label("Uploader " + src.Label)
		b.OnClick(func() {
			defer a.touch()
			a.sourceFilter = src.ID
			a.goTo("dashboard")
		})
		count := a.sourceCounts[src.ID]
		col := p.success
		switch {
		case !src.Enabled:
			col = p.faint
		case src.LastError != "":
			col = p.danger
		}
		b.Children(func() {
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				dot(col, 6)
				ui.Text(src.Label).Style(s.FontSize(12), s.TextColor(p.muted), s.Grow(1), s.SingleLine(true))
				if count > 0 {
					ui.Text(countString(count)).Style(s.FontSize(10.5), s.TextColor(p.faint))
				}
			})
		})
		b.ContextMenu(func(m *ui.Menu) {
			m.Item("Enable").Checked(src.Enabled).OnClick(func() {
				defer a.touch()
				_ = a.store.SetSourceEnabled(context.Background(), src.ID, true)
				a.reload()
			})
			m.Item("Disable").Checked(!src.Enabled).OnClick(func() {
				defer a.touch()
				_ = a.store.SetSourceEnabled(context.Background(), src.ID, false)
				a.reload()
			})
			m.Item("Scrape this uploader").OnClick(func() {
				defer a.touch()
				a.startScrapeSource(src)
			})
			m.Item("Open source page").OnClick(func() {
				defer a.touch()
				openExternal(sourcePageURL(src.Aggregator()))
			})
		})
	}
}

// sidebarFoot shows the scrape state and where media goes.
func (a *app) sidebarFoot(p palette) {
	ui.Column().Style(s.Padding(12, 12, 14, 12), s.Gap(9), s.BorderColor(p.border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		card := ui.Column().Style(s.Padding(10, 12), s.Radius(12), s.Background(p.surface2), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(6))
		card.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if a.scraping {
					ui.Spinner().Style(s.FontSize(13), s.TextColor(p.accent))
				} else {
					dot(p.accent, 7)
				}
				ui.Text("Last scrape").Style(s.FontSize(10), s.TextColor(p.faint), s.Grow(1))
				ui.Text(agoShort(a.stats.LastScrape)).Style(s.FontSize(10), s.TextColor(p.muted))
			})
			if a.scraping {
				ui.Text(truncate(a.scrapeStatus, 46)).Style(s.FontSize(10.5), s.TextColor(p.text), s.SingleLine(true))
				ui.ProgressBar(scrapeProgress(a)).Style(s.Height(4), s.TextColor(p.accent), s.Background(p.surface))
			} else {
				ui.Textf("%s releases · %s this scrape", count(a.stats.Total), count(a.stats.Scraped)).Style(s.FontSize(10.5), s.TextColor(p.muted), s.SingleLine(true))
			}
		})
		if a.scraping {
			b := textButton(p, "stop-scrape", "x", "Stop scraping")
			b.OnClick(func() {
				defer a.touch()
				a.stopScrape()
			})
		} else {
			b := accentButton(p, "scrape-now", "refresh", "Scrape now")
			b.OnClick(func() { a.startScrape() })
		}
		ui.Row().Style(s.Gap(6), s.Padding(0, 2), s.Align(s.Center)).Children(func() {
			ui.Icon(icons["folder"]).Style(s.FontSize(12), s.TextColor(p.faint))
			ui.Text(truncate(a.downloadDir, 30)).Style(s.FontSize(9.5), s.TextColor(p.faint), s.Grow(1), s.SingleLine(true))
			b := iconButton(p, "open-dl-folder", "external", "Open download folder")
			b.OnClick(func() {
				defer a.touch()
				_ = openPath(a.downloadDir)
			})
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
