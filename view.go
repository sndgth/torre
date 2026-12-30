package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// view makes the frame loop and the dynamic body that rebuilds it from the
// app's state on every frame.
func (a *app) view() {
	a.version = ui.NewSignal(0)
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.DynamicOn(func() int { return a.version.Get() }, func(int) { a.viewBody() })
	})
}

// viewBody builds the window from the app's state. It runs again every
// frame, as the pre-1.0 immediate view did.
func (a *app) viewBody() {
	c := ui.Current()
	if a.playerBackPending {
		a.playerBackPending = false
		a.closePlayer()
	}
	p := a.currentPalette()
	c.SetTheme(p.theme())
	size := c.Size().Peek()
	w, h := size.Width, size.Height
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
	bar := c.TitleBar().Peek()

	if a.page == "player" && a.playerFS {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Hex("#000000"))).Children(func() { a.playerPage(p, true) })
		a.overlays(p)
		return
	}

	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch), style.Background(p.bg)).Children(func() {
		a.sidebar(p, bar)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			if a.page != "player" {
				a.topbar(p, bar)
			}
			switch a.page {
			case "stream":
				a.streamPage(p)
			case "sources":
				a.sourcesPage(p)
			case "discover":
				a.discoverPage(p)
			case "downloads":
				a.downloadsPage(p)
			case "player":
				a.playerPage(p, false)
			case "settings":
				a.settingsPage(p)
			case "watchlist":
				a.dashboardPage(p, "Watchlist", "Saved for later")
			case "search":
				a.dashboardPage(p, "Search", "Find anything in your library")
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
				a.dashboardPage(p, title, subtitle)
			}
		})
		if a.detailVisible(w) {
			a.detailPanel(p)
		}
	})
	a.overlays(p)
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
func iconButton(p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Width(32), style.Height(32)).Style(
		style.Radius(8), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.hover)),
		style.Pressed(style.Background(p.press)),
	).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(icons[name]).Style(style.FontSize(16), style.TextColor(p.muted))
	})
	return b
}

// watchButton is the heart that saves a release. Once saved it stays filled
// and tinted, so the state is visible after the pointer leaves the row.
func watchButton(p palette, key string, on bool, label string) ui.Element {
	name := "heart"
	ink := p.muted
	attrs := []style.Attr{
		style.Radius(8), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.hover)),
		style.Pressed(style.Background(p.press)),
	}
	if on {
		name = "heart-filled"
		ink = p.accent
		attrs = append(attrs,
			style.Background(p.accent.Alpha(0.12)),
			style.Hover(style.Background(p.accent.Alpha(0.18))),
			style.Pressed(style.Background(p.accent.Alpha(0.24))),
		)
	}
	b := ui.ButtonBase().Key(key).Style(style.Width(32), style.Height(32)).Style(attrs...).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(icons[name]).Style(style.FontSize(16), style.TextColor(ink))
	})
	return b
}

// textButton is a quiet button of an icon and a label.
func textButton(p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(
		style.Padding(7, 11), style.Radius(8), style.Cursor(style.CursorPointer), style.Gap(7),
		style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border),
		style.Hover(style.Background(p.raised)),
		style.Pressed(style.Background(p.press)),
	).Label(label)
	b.Children(func() {
		ui.Icon(icons[name]).Style(style.FontSize(14), style.TextColor(p.muted))
		ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(style.Medium), style.TextColor(p.text), style.SingleLine(true))
	})
	return b
}

// accentButton is the primary action with an icon.
func accentButton(p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(
		style.Padding(8, 13), style.Radius(8), style.Cursor(style.CursorPointer), style.Gap(7),
		style.Background(p.accent),
		style.Hover(style.Background(p.accent2)),
		style.Pressed(style.Background(p.accent)),
	).Label(label)
	b.Children(func() {
		ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
			ui.Icon(icons[name]).Style(style.FontSize(14), style.TextColor(p.onAccent))
			ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(style.Medium), style.TextColor(p.onAccent), style.SingleLine(true))
		})
	})
	return b
}

// chip is a filter chip.
func chip(p palette, key, label string, on bool) ui.Element {
	attrs := []style.Attr{
		style.Padding(6, 11), style.Radius(999), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.hover)),
		style.Pressed(style.Background(p.press)),
		style.BorderWidth(1),
	}
	ink := p.muted
	if on {
		attrs = append(attrs, style.Background(p.raised), style.BorderColor(p.borderStrong))
		ink = p.text
	} else {
		attrs = append(attrs, style.BorderColor(p.border))
	}
	b := ui.ButtonBase().Key(key).Style(attrs...).Label(label)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.TextColor(ink), style.SingleLine(true))
	})
	return b
}

// colorChip is a chip with a color swatch, used to pick an accent.
func colorChip(p palette, key, label string, swatch style.Color, on bool) ui.Element {
	attrs := []style.Attr{
		style.Padding(6, 11), style.Radius(999), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.hover)),
		style.Pressed(style.Background(p.press)),
		style.BorderWidth(1),
	}
	ink := p.muted
	if on {
		attrs = append(attrs, style.Background(p.raised), style.BorderColor(p.borderStrong))
		ink = p.text
	} else {
		attrs = append(attrs, style.BorderColor(p.border))
	}
	b := ui.ButtonBase().Key(key).Style(attrs...).Label(label)
	b.Children(func() {
		ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
			dot(swatch, 10)
			ui.Text(label).Style(style.FontSize(12), style.TextColor(ink), style.SingleLine(true))
		})
	})
	return b
}

// statCard is one number in the dashboard's summary.
func statCard(p palette, label, value, note string, accent style.Color) ui.Element {
	return ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(120), style.Padding(13, 15), style.Radius(10), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Gap(4)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(7)).Children(func() {
			dot(accent, 6)
			ui.Text(label).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
		})
		ui.Text(value).Style(style.FontSize(20), style.FontWeight(style.Semibold), style.TextColor(p.text), style.SingleLine(true))
		if note != "" {
			ui.Text(note).Style(style.FontSize(11), style.TextColor(p.faint), style.SingleLine(true))
		}
	})
}

// sectionHeading is a title and an optional trailing element.
func sectionHeading(p palette, title, note string) {
	ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Text(title).Style(style.FontSize(14), style.FontWeight(style.Semibold), style.TextColor(p.text))
		if note != "" {
			ui.Text(note).Style(style.FontSize(11.5), style.TextColor(p.faint))
		}
		ui.Spacer()
	})
}

// fieldRow is a label and a value in a detail panel.
func fieldRow(p palette, label, value string) {
	if value == "" {
		return
	}
	ui.Row().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
		ui.Text(label).Style(style.FontSize(11.5), style.TextColor(p.faint), style.Width(92), style.NoShrink(true))
		ui.Text(value).Style(style.FontSize(12), style.TextColor(p.text), style.Grow(1))
	})
}

// emptyState is a quiet message in the middle of a page.
func emptyState(p palette, icon, title, body string, action func()) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(40)).Children(func() {
		ui.Box().Style(style.Width(48), style.Height(48)).Style(style.Radius(12), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icons[icon]).Style(style.FontSize(21), style.TextColor(p.muted))
		})
		ui.Text(title).Style(style.FontSize(16), style.FontWeight(style.Semibold), style.TextColor(p.text))
		ui.Text(body).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxWidth(420), style.TextAlign(style.Center))
		if action != nil {
			ui.Row().Style(style.Margin(6, 0, 6, 0)).Children(action)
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
