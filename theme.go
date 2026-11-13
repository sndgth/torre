package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// palette is Torre's colors: a dark stage with hot pink, or its light
// counterpart.
type palette struct {
	dark bool

	bg        ui.Color
	sidebar   ui.Color
	surface   ui.Color
	surface2  ui.Color
	raised    ui.Color
	border    ui.Color
	text      ui.Color
	muted     ui.Color
	faint     ui.Color
	accent    ui.Color
	accent2   ui.Color
	accent3   ui.Color
	onAccent  ui.Color
	success   ui.Color
	warning   ui.Color
	danger    ui.Color
	hover     ui.Color
	press     ui.Color
	selection ui.Color
}

func newPalette(dark bool) palette {
	if dark {
		return palette{
			dark:      true,
			bg:        ui.Hex("#08080c"),
			sidebar:   ui.Hex("#0d0d13"),
			surface:   ui.Hex("#14141c"),
			surface2:  ui.Hex("#1b1b25"),
			raised:    ui.Hex("#20202c"),
			border:    ui.RGBA(255, 255, 255, 0.08),
			text:      ui.Hex("#f4f4f7"),
			muted:     ui.Hex("#9292a0"),
			faint:     ui.Hex("#5f5f6d"),
			accent:    ui.Hex("#e6007e"),
			accent2:   ui.Hex("#ff4da6"),
			accent3:   ui.Hex("#22d3ee"),
			onAccent:  ui.Hex("#ffffff"),
			success:   ui.Hex("#45d483"),
			warning:   ui.Hex("#f5b544"),
			danger:    ui.Hex("#ff5c66"),
			hover:     ui.RGBA(255, 255, 255, 0.06),
			press:     ui.RGBA(255, 255, 255, 0.10),
			selection: ui.RGBA(230, 0, 126, 0.16),
		}
	}
	return palette{
		dark:      false,
		bg:        ui.Hex("#f4f4f7"),
		sidebar:   ui.Hex("#ffffff"),
		surface:   ui.Hex("#ffffff"),
		surface2:  ui.Hex("#f1f1f5"),
		raised:    ui.Hex("#ffffff"),
		border:    ui.RGBA(16, 16, 24, 0.09),
		text:      ui.Hex("#121218"),
		muted:     ui.Hex("#6c6c7a"),
		faint:     ui.Hex("#a0a0ac"),
		accent:    ui.Hex("#d60073"),
		accent2:   ui.Hex("#ff4da6"),
		accent3:   ui.Hex("#0891b2"),
		onAccent:  ui.Hex("#ffffff"),
		success:   ui.Hex("#128a4a"),
		warning:   ui.Hex("#a16207"),
		danger:    ui.Hex("#d92d3a"),
		hover:     ui.RGBA(16, 16, 24, 0.05),
		press:     ui.RGBA(16, 16, 24, 0.09),
		selection: ui.RGBA(214, 0, 115, 0.10),
	}
}

// theme is the widgets' theme in the palette.
func (p palette) theme() *ui.Theme {
	var t *ui.Theme
	if p.dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.bg
	t.Surface = p.surface2
	t.SurfaceHover = p.raised
	t.SurfacePressed = p.surface
	t.Border = p.border
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.accent
	t.AccentHover = p.accent2
	t.AccentPressed = p.accent
	t.AccentText = p.onAccent
	t.InactiveAccent = p.accent
	t.Danger = p.danger
	t.Warning = p.warning
	t.Success = p.success
	t.Selection = p.accent.Alpha(0.28)
	t.Focus = p.accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Radius = 10
	t.Spacing = 4
	t.FontSize = 14
	if p.dark {
		t.Inverse = ui.Hex("#f4f4f7")
		t.InverseText = ui.Hex("#121218")
	} else {
		t.Inverse = ui.Hex("#121218")
		t.InverseText = ui.Hex("#ffffff")
	}
	t.Scrollbar = p.muted.Alpha(0.45)
	t.ScrollbarWidth = 8
	return t
}

// currentPalette follows the system's appearance unless the user chose
// one.
func (a *app) currentPalette() palette {
	var dark bool
	switch a.appearance {
	case "light":
		dark = false
	case "dark":
		dark = true
	default:
		dark = mygo.Theme.IsDark()
	}
	return newPalette(dark)
}
