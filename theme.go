package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// accentPreset is one choice in the color setting. Dark and light each get
// three colors: the accent, its hover shade and the secondary accent.
type accentPreset struct {
	id    string
	label string
	dark  [3]s.Color
	light [3]s.Color
	// ink is the text color on top of the accent.
	darkInk  s.Color
	lightInk s.Color
}

// accentPresets are the colors the user can pick in Settings. The first one
// is Torre's default: a restrained steel blue, the only color on a neutral
// canvas.
var accentPresets = []accentPreset{
	{
		id: "roam", label: "Roam",
		dark:    [3]s.Color{s.Hex("#4a86c5"), s.Hex("#669bcf"), s.Hex("#7fa8c9")},
		light:   [3]s.Color{s.Hex("#336f9f"), s.Hex("#4884b3"), s.Hex("#4e88a3")},
		darkInk: s.Hex("#ffffff"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "pink", label: "Hot pink",
		dark:    [3]s.Color{s.Hex("#e6007e"), s.Hex("#ff4da6"), s.Hex("#22d3ee")},
		light:   [3]s.Color{s.Hex("#d60073"), s.Hex("#ff4da6"), s.Hex("#0891b2")},
		darkInk: s.Hex("#ffffff"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "violet", label: "Violet",
		dark:    [3]s.Color{s.Hex("#8b5cf6"), s.Hex("#a78bfa"), s.Hex("#f472b6")},
		light:   [3]s.Color{s.Hex("#6d28d9"), s.Hex("#8b5cf6"), s.Hex("#db2777")},
		darkInk: s.Hex("#ffffff"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "blue", label: "Blue",
		dark:    [3]s.Color{s.Hex("#3b82f6"), s.Hex("#60a5fa"), s.Hex("#22d3ee")},
		light:   [3]s.Color{s.Hex("#1d4ed8"), s.Hex("#3b82f6"), s.Hex("#0891b2")},
		darkInk: s.Hex("#ffffff"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "teal", label: "Teal",
		dark:    [3]s.Color{s.Hex("#14b8a6"), s.Hex("#2dd4bf"), s.Hex("#38bdf8")},
		light:   [3]s.Color{s.Hex("#0f766e"), s.Hex("#14b8a6"), s.Hex("#0284c7")},
		darkInk: s.Hex("#042f2e"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "green", label: "Green",
		dark:    [3]s.Color{s.Hex("#22c55e"), s.Hex("#4ade80"), s.Hex("#22d3ee")},
		light:   [3]s.Color{s.Hex("#15803d"), s.Hex("#22c55e"), s.Hex("#0891b2")},
		darkInk: s.Hex("#052e16"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "amber", label: "Amber",
		dark:    [3]s.Color{s.Hex("#f59e0b"), s.Hex("#fbbf24"), s.Hex("#22d3ee")},
		light:   [3]s.Color{s.Hex("#b45309"), s.Hex("#f59e0b"), s.Hex("#0891b2")},
		darkInk: s.Hex("#1a1305"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "orange", label: "Orange",
		dark:    [3]s.Color{s.Hex("#f97316"), s.Hex("#fb923c"), s.Hex("#22d3ee")},
		light:   [3]s.Color{s.Hex("#c2410c"), s.Hex("#f97316"), s.Hex("#0891b2")},
		darkInk: s.Hex("#1c0d04"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "red", label: "Red",
		dark:    [3]s.Color{s.Hex("#e11d48"), s.Hex("#f43f5e"), s.Hex("#22d3ee")},
		light:   [3]s.Color{s.Hex("#be123c"), s.Hex("#e11d48"), s.Hex("#0891b2")},
		darkInk: s.Hex("#ffffff"), lightInk: s.Hex("#ffffff"),
	},
	{
		id: "graphite", label: "Graphite",
		dark:    [3]s.Color{s.Hex("#a1a1aa"), s.Hex("#d4d4d8"), s.Hex("#22d3ee")},
		light:   [3]s.Color{s.Hex("#52525b"), s.Hex("#71717a"), s.Hex("#0891b2")},
		darkInk: s.Hex("#18181b"), lightInk: s.Hex("#ffffff"),
	},
}

// accentPresetFor returns the named preset, or the default Roam accent.
func accentPresetFor(id string) accentPreset {
	for _, preset := range accentPresets {
		if preset.id == id {
			return preset
		}
	}
	return accentPresets[0]
}

// colors returns the accent trio for an appearance.
func (preset accentPreset) colors(dark bool) [3]s.Color {
	if dark {
		return preset.dark
	}
	return preset.light
}

// swatch returns the color shown next to the preset's name.
func (preset accentPreset) swatch(dark bool) s.Color {
	return preset.colors(dark)[0]
}

// palette is Torre's colors: a neutral near-black canvas with hairline
// borders and the chosen accent used sparingly, or its light counterpart.
type palette struct {
	dark bool

	bg           s.Color
	sidebar      s.Color
	surface      s.Color
	surface2     s.Color
	raised       s.Color
	border       s.Color
	borderStrong s.Color
	text         s.Color
	muted        s.Color
	faint        s.Color
	accent       s.Color
	accent2      s.Color
	accent3      s.Color
	onAccent     s.Color
	success      s.Color
	warning      s.Color
	danger       s.Color
	violet       s.Color
	hover        s.Color
	press        s.Color
	selection    s.Color
}

func newPalette(dark bool, accentID string) palette {
	preset := accentPresetFor(accentID)
	colors := preset.colors(dark)
	if dark {
		return palette{
			dark:         true,
			bg:           s.Hex("#1b1b1b"),
			sidebar:      s.Hex("#1b1b1b"),
			surface:      s.Hex("#222222"),
			surface2:     s.Hex("#282828"),
			raised:       s.Hex("#2e2e2e"),
			border:       s.RGBA(255, 255, 255, 0.09),
			borderStrong: s.RGBA(255, 255, 255, 0.18),
			text:         s.Hex("#ededed"),
			muted:        s.Hex("#a1a1a1"),
			faint:        s.Hex("#6b6b6b"),
			accent:       colors[0],
			accent2:      colors[1],
			accent3:      colors[2],
			onAccent:     preset.darkInk,
			success:      s.Hex("#5cc08c"),
			warning:      s.Hex("#d9b061"),
			danger:       s.Hex("#e06c75"),
			violet:       s.Hex("#b195e8"),
			hover:        s.RGBA(255, 255, 255, 0.055),
			press:        s.RGBA(255, 255, 255, 0.09),
			selection:    s.RGBA(255, 255, 255, 0.075),
		}
	}
	return palette{
		dark:         false,
		bg:           s.Hex("#fcfcfc"),
		sidebar:      s.Hex("#f7f7f7"),
		surface:      s.Hex("#ffffff"),
		surface2:     s.Hex("#f2f2f2"),
		raised:       s.Hex("#ffffff"),
		border:       s.RGBA(17, 17, 17, 0.09),
		borderStrong: s.RGBA(17, 17, 17, 0.18),
		text:         s.Hex("#111111"),
		muted:        s.Hex("#6a6a6a"),
		faint:        s.Hex("#9b9b9b"),
		accent:       colors[0],
		accent2:      colors[1],
		accent3:      colors[2],
		onAccent:     preset.lightInk,
		success:      s.Hex("#2f8a5c"),
		warning:      s.Hex("#9a6b1a"),
		danger:       s.Hex("#c94a4a"),
		violet:       s.Hex("#6e5bc9"),
		hover:        s.RGBA(17, 17, 17, 0.045),
		press:        s.RGBA(17, 17, 17, 0.08),
		selection:    s.RGBA(17, 17, 17, 0.06),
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
	t.Selection = p.selection
	t.Focus = p.accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Radius = 8
	t.Spacing = 4
	t.FontSize = 13
	if p.dark {
		t.Inverse = s.Hex("#ededed")
		t.InverseText = s.Hex("#1b1b1b")
	} else {
		t.Inverse = s.Hex("#111111")
		t.InverseText = s.Hex("#ffffff")
	}
	t.Scrollbar = p.muted.Alpha(0.4)
	t.ScrollbarWidth = 8
	return t
}

// appearanceBackground is the native window background for an appearance
// setting, used before the window's first frame and while it resizes.
func appearanceBackground(appearance string) string {
	switch appearance {
	case "light":
		return "#fcfcfc"
	case "dark":
		return "#1b1b1b"
	default:
		return "light-dark(#fcfcfc, #1b1b1b)"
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
