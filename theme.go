package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// accentPreset is one choice in the color setting. Dark and light each get
// three colors: the accent, its hover shade and the secondary accent.
type accentPreset struct {
	id    string
	label string
	dark  [3]ui.Color
	light [3]ui.Color
	// ink is the text color on top of the accent.
	darkInk  ui.Color
	lightInk ui.Color
}

// accentPresets are the colors the user can pick in Settings. The first one
// is Torre's default hot pink.
var accentPresets = []accentPreset{
	{
		id: "pink", label: "Hot pink",
		dark:    [3]ui.Color{ui.Hex("#e6007e"), ui.Hex("#ff4da6"), ui.Hex("#22d3ee")},
		light:   [3]ui.Color{ui.Hex("#d60073"), ui.Hex("#ff4da6"), ui.Hex("#0891b2")},
		darkInk: ui.Hex("#ffffff"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "violet", label: "Violet",
		dark:    [3]ui.Color{ui.Hex("#8b5cf6"), ui.Hex("#a78bfa"), ui.Hex("#f472b6")},
		light:   [3]ui.Color{ui.Hex("#6d28d9"), ui.Hex("#8b5cf6"), ui.Hex("#db2777")},
		darkInk: ui.Hex("#ffffff"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "blue", label: "Blue",
		dark:    [3]ui.Color{ui.Hex("#3b82f6"), ui.Hex("#60a5fa"), ui.Hex("#22d3ee")},
		light:   [3]ui.Color{ui.Hex("#1d4ed8"), ui.Hex("#3b82f6"), ui.Hex("#0891b2")},
		darkInk: ui.Hex("#ffffff"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "teal", label: "Teal",
		dark:    [3]ui.Color{ui.Hex("#14b8a6"), ui.Hex("#2dd4bf"), ui.Hex("#38bdf8")},
		light:   [3]ui.Color{ui.Hex("#0f766e"), ui.Hex("#14b8a6"), ui.Hex("#0284c7")},
		darkInk: ui.Hex("#042f2e"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "green", label: "Green",
		dark:    [3]ui.Color{ui.Hex("#22c55e"), ui.Hex("#4ade80"), ui.Hex("#22d3ee")},
		light:   [3]ui.Color{ui.Hex("#15803d"), ui.Hex("#22c55e"), ui.Hex("#0891b2")},
		darkInk: ui.Hex("#052e16"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "amber", label: "Amber",
		dark:    [3]ui.Color{ui.Hex("#f59e0b"), ui.Hex("#fbbf24"), ui.Hex("#22d3ee")},
		light:   [3]ui.Color{ui.Hex("#b45309"), ui.Hex("#f59e0b"), ui.Hex("#0891b2")},
		darkInk: ui.Hex("#1a1305"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "orange", label: "Orange",
		dark:    [3]ui.Color{ui.Hex("#f97316"), ui.Hex("#fb923c"), ui.Hex("#22d3ee")},
		light:   [3]ui.Color{ui.Hex("#c2410c"), ui.Hex("#f97316"), ui.Hex("#0891b2")},
		darkInk: ui.Hex("#1c0d04"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "red", label: "Red",
		dark:    [3]ui.Color{ui.Hex("#e11d48"), ui.Hex("#f43f5e"), ui.Hex("#22d3ee")},
		light:   [3]ui.Color{ui.Hex("#be123c"), ui.Hex("#e11d48"), ui.Hex("#0891b2")},
		darkInk: ui.Hex("#ffffff"), lightInk: ui.Hex("#ffffff"),
	},
	{
		id: "graphite", label: "Graphite",
		dark:    [3]ui.Color{ui.Hex("#a1a1aa"), ui.Hex("#d4d4d8"), ui.Hex("#22d3ee")},
		light:   [3]ui.Color{ui.Hex("#52525b"), ui.Hex("#71717a"), ui.Hex("#0891b2")},
		darkInk: ui.Hex("#18181b"), lightInk: ui.Hex("#ffffff"),
	},
}

// accentPresetFor returns the named preset, or the default hot pink.
func accentPresetFor(id string) accentPreset {
	for _, preset := range accentPresets {
		if preset.id == id {
			return preset
		}
	}
	return accentPresets[0]
}

// colors returns the accent trio for an appearance.
func (preset accentPreset) colors(dark bool) [3]ui.Color {
	if dark {
		return preset.dark
	}
	return preset.light
}

// swatch returns the color shown next to the preset's name.
func (preset accentPreset) swatch(dark bool) ui.Color {
	return preset.colors(dark)[0]
}

// palette is Torre's colors: a dark stage with the chosen accent, or its
// light counterpart.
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

func newPalette(dark bool, accentID string) palette {
	preset := accentPresetFor(accentID)
	colors := preset.colors(dark)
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
			accent:    colors[0],
			accent2:   colors[1],
			accent3:   colors[2],
			onAccent:  preset.darkInk,
			success:   ui.Hex("#45d483"),
			warning:   ui.Hex("#f5b544"),
			danger:    ui.Hex("#ff5c66"),
			hover:     ui.RGBA(255, 255, 255, 0.06),
			press:     ui.RGBA(255, 255, 255, 0.10),
			selection: colors[0].Alpha(0.16),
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
		accent:    colors[0],
		accent2:   colors[1],
		accent3:   colors[2],
		onAccent:  preset.lightInk,
		success:   ui.Hex("#128a4a"),
		warning:   ui.Hex("#a16207"),
		danger:    ui.Hex("#d92d3a"),
		hover:     ui.RGBA(16, 16, 24, 0.05),
		press:     ui.RGBA(16, 16, 24, 0.09),
		selection: colors[0].Alpha(0.10),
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

// appearanceBackground is the native window background for an appearance
// setting, used before the window's first frame and while it resizes.
func appearanceBackground(appearance string) string {
	switch appearance {
	case "light":
		return "#f4f4f7"
	case "dark":
		return "#08080c"
	default:
		return "light-dark(#f4f4f7, #08080c)"
	}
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
	return newPalette(dark, a.accentTheme)
}
