package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// view builds the window from the app's state.
func (a *app) view(c *ui.Context) {
	if a.playerBackPending {
		a.playerBackPending = false
		a.stopPlayer()
		a.page = "player"
		a.reload()
	}
	p := a.currentPalette()
	c.SetTheme(p.theme())
	w, h := c.Size()
	a.rowWidth = w
	if a.win != nil {
		// The window's state is read here so a full screen player can use
		// the whole window without its chrome.
		wasFull := a.playerFS
		a.playerFS = a.win.IsFullScreen()
		if a.playerFS != wasFull {
			a.playerChromeAt = time.Time{}
			a.playerPointerKnown = false
		}
	}
	bar := c.TitleBar()

	if a.page == "player" && a.playerFS {
		ui.Box(c).Fill().Background(ui.Hex("#000000")).Children(func() { a.playerPage(c, p, true) })
		a.overlays(c, p)
		return
	}

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(p.bg).Children(func() {
		a.sidebar(c, p, bar)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			if a.page != "player" {
				a.topbar(c, p, bar)
			}
			switch a.page {
			case "stream":
				a.streamPage(c, p)
			case "sources":
				a.sourcesPage(c, p)
			case "discover":
				a.discoverPage(c, p)
			case "downloads":
				a.downloadsPage(c, p)
			case "player":
				a.playerPage(c, p, false)
			case "settings":
				a.settingsPage(c, p)
			case "watchlist":
				a.dashboardPage(c, p, "Watchlist", "Saved for later")
			case "search":
				a.dashboardPage(c, p, "Search", "Find anything in your library")
			default:
				title := "Dashboard"
				subtitle := "Your torrent library, fresh from the scrape"
				if a.sourceFilter != "" {
					for _, s := range a.sources {
						if s.ID == a.sourceFilter {
							title = s.Label
							subtitle = "Releases from this uploader"
							break
						}
					}
				}
				a.dashboardPage(c, p, title, subtitle)
			}
		})
		if a.detailVisible(w) {
			a.detailPanel(c, p)
		}
	})
	a.overlays(c, p)
	_ = h
}

// detailVisible tells whether the dashboard's detail panel fits.
func (a *app) detailVisible(w float32) bool {
	if w < 1220 {
		return false
	}
	switch a.page {
	case "dashboard", "search", "watchlist", "discover":
		return len(a.torrents) > 0 && a.selectedIndex >= 0 && a.selectedIndex < len(a.torrents)
	}
	return false
}

// iconButton is a square, quiet button of one icon.
func iconButton(c *ui.Context, p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(34, 34).Radius(10).Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	hover := b.Hovered()
	press := b.Pressed()
	ink := p.muted
	switch {
	case press:
		b.Background(p.press)
		ink = p.text
	case hover:
		b.Background(p.hover)
		ink = p.text
	}
	b.Children(func() {
		ui.Icon(c, icons[name]).FontSize(17).TextColor(ink)
	})
	return b
}

// textButton is a quiet button of an icon and a label.
func textButton(c *ui.Context, p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Padding(8, 12).Radius(10).Label(label).Cursor(ui.CursorPointer).Gap(7)
	hover := b.Hovered()
	press := b.Pressed()
	ink := p.text
	switch {
	case press:
		b.Background(p.press)
	case hover:
		b.Background(p.hover)
	default:
		b.Background(p.surface2)
	}
	b.Children(func() {
		ui.Icon(c, icons[name]).FontSize(15).TextColor(ink)
		ui.Text(c, label).FontSize(12.5).TextColor(ink).SingleLine()
	})
	return b
}

// accentButton is a pink button with an icon.
func accentButton(c *ui.Context, p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Padding(9, 14).Radius(11).Label(label).Cursor(ui.CursorPointer).Gap(8).
		Background(p.accent)
	if b.Hovered() {
		b.Background(p.accent2)
	}
	if b.Pressed() {
		b.Background(p.accent)
	}
	b.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons[name]).FontSize(15).TextColor(p.onAccent)
			ui.Text(c, label).FontSize(13).Bold().TextColor(p.onAccent).SingleLine()
		})
	})
	return b
}

// chip is a filter chip.
func chip(c *ui.Context, p palette, key, label string, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Padding(7, 12).Radius(999).Label(label).Cursor(ui.CursorPointer)
	ink := p.muted
	switch {
	case on:
		b.Background(p.accent).Border(1, p.accent)
		ink = p.onAccent
	case b.Hovered():
		b.Background(p.hover).Border(1, p.border)
		ink = p.text
	default:
		b.Border(1, p.border)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(ink).SingleLine()
	})
	return b
}

// colorChip is a chip with a color swatch, used to pick an accent.
func colorChip(c *ui.Context, p palette, key, label string, swatch ui.Color, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Padding(7, 12).Radius(999).Label(label).Cursor(ui.CursorPointer)
	ink := p.muted
	switch {
	case on:
		b.Background(p.accent).Border(1, p.accent)
		ink = p.onAccent
	case b.Hovered():
		b.Background(p.hover).Border(1, p.border)
		ink = p.text
	default:
		b.Border(1, p.border)
	}
	b.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			dot(c, swatch, 11)
			ui.Text(c, label).FontSize(12).TextColor(ink).SingleLine()
		})
	})
	return b
}

// statCard is one number in the dashboard's summary.
func statCard(c *ui.Context, p palette, label, value, note string, accent ui.Color) ui.Element {
	return ui.Column(c).Grow(1).Basis(0).MinWidth(120).Padding(14, 16).Radius(14).
		Background(p.surface).Border(1, p.border).Gap(4).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			dot(c, accent, 7)
			ui.Text(c, label).FontSize(11).TextColor(p.muted).SingleLine()
		})
		ui.Text(c, value).FontSize(22).Bold().TextColor(p.text).SingleLine()
		if note != "" {
			ui.Text(c, note).FontSize(11).TextColor(p.faint).SingleLine()
		}
	})
}

// sectionHeading is a title and an optional trailing element.
func sectionHeading(c *ui.Context, p palette, title, note string) {
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, title).FontSize(15).Bold().TextColor(p.text)
		if note != "" {
			ui.Text(c, note).FontSize(11.5).TextColor(p.faint)
		}
		ui.Spacer(c)
	})
}

// fieldRow is a label and a value in a detail panel.
func fieldRow(c *ui.Context, p palette, label, value string) {
	if value == "" {
		return
	}
	ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(p.faint).Width(92).Shrink(0)
		ui.Text(c, value).FontSize(12).TextColor(p.text).Grow(1).Wrap()
	})
}

// emptyState is a quiet message in the middle of a page.
func emptyState(c *ui.Context, p palette, icon, title, body string, action func()) {
	ui.Column(c).Fill().Center().Gap(10).Padding(40).Children(func() {
		ui.Box(c).Size(56, 56).Radius(18).Background(p.surface2).Center().Children(func() {
			ui.Icon(c, icons[icon]).FontSize(24).TextColor(p.muted)
		})
		ui.Text(c, title).FontSize(17).Bold().TextColor(p.text)
		ui.Text(c, body).FontSize(12.5).TextColor(p.muted).MaxWidth(420).TextAlign(ui.Center).Wrap()
		if action != nil {
			ui.Row(c).MarginY(6).Children(action)
		}
	})
}

// agoShort is a compact age.
func agoShort(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return age(t)
}

// openExternal opens a URL in the system browser.
func openExternal(url string) {
	_ = mygo.Shell.OpenExternal(url)
}

// asLines joins nonempty strings with a middle dot.
func asLines(parts ...string) string {
	out := ""
	for _, s := range parts {
		if s == "" {
			continue
		}
		if out != "" {
			out += " · "
		}
		out += s
	}
	return out
}

// labelOf is a fallback label.
func labelOf(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
