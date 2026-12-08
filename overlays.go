package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/stream"
)

// overlays draws the toasts and dialogs over the window.
func (a *app) overlays(p palette) {
	a.addMagnetModal(p)
	a.removeModal(p)
	a.aboutModal(p)
	a.shortcutsModal(p)
	a.modeModal(p)
	a.subtitlesModal(p)
	if a.toast != "" {
		ui.Row().Style(s.Position(s.Absolute), s.Bottom(22), s.Right(26), s.MaxWidth(440), s.Padding(11, 15), s.Radius(12), s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 26, Spread: 0, Color: s.RGBA(0, 0, 0, 0.35)}), s.Align(s.Center), s.Gap(9)).Children(func() {
			dot(p.accent, 7)
			ui.Text(a.toast).Style(s.FontSize(11.5), s.TextColor(p.text))
		})
	}
}

func (a *app) addMagnetModal(p palette) {
	if !a.addOpen {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.62)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(540), s.Padding(22, 24), s.Radius(18), s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: s.RGBA(0, 0, 0, 0.45)}), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(style.Width(36), style.Height(36)).Style(s.Radius(11), s.Background(p.accent.Alpha(0.16)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(icons["magnet"]).Style(s.FontSize(18), s.TextColor(p.accent2))
				})
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("Open a torrent").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(p.text))
					ui.Text("Paste a magnet link or an info hash. Torre fetches its metadata from the swarm.").Style(s.FontSize(11), s.TextColor(p.muted))
				})
			})
			ui.TextInput(a.addHashSig).Placeholder("40-character hex or 32-character base32").Key("add-hash").Label("Info hash").OnChange(func() { a.addHash = a.addHashSig.Peek() })
			ui.TextArea(a.addMagnetSig).Placeholder("magnet:?xt=urn:btih:…").Key("add-magnet").Style(s.Height(88)).Label("Magnet link").OnChange(func() { a.addMagnet = a.addMagnetSig.Peek() })
			if a.addError != "" {
				ui.Text(a.addError).Style(s.FontSize(10.5), s.TextColor(p.danger))
			}
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				var b ui.Element
				b = textButton(p, "add-cancel", "x", "Cancel")
				b.OnClick(func() {
					defer a.touch()
					a.addOpen = false
					a.addHash = ""
					a.addHashSig.Set("")
					a.addMagnet = ""
					a.addMagnetSig.Set("")
					a.addError = ""
				})
				b = textButton(p, "add-confirm", "download", "Add and download")
				b.OnClick(func() {
					defer a.touch()
					a.addMagnetURL(a.addMagnet)
				})
				b = accentButton(p, "add-stream", "play", "Stream now")
				b.OnClick(func() {
					defer a.touch()
					a.streamAddedLink()
				})
			})
		})
	})
}

func (a *app) removeModal(p palette) {
	if !a.removeOpen {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.62)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(460), s.Padding(22, 24), s.Radius(18), s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: s.RGBA(0, 0, 0, 0.45)}), s.Gap(12)).Children(func() {
			ui.Text("Remove this download?").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(p.text))
			ui.Text("The torrent stops and leaves Downloads. The files stay unless you choose to delete them.").
				Style(s.FontSize(11.5), s.TextColor(p.muted))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Checkbox(a.removeDataSig, "Also delete the files from disk").OnChange(func() { a.removeData = a.removeDataSig.Peek() })
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				var b ui.Element
				b = textButton(p, "remove-cancel", "x", "Cancel")
				b.OnClick(func() {
					defer a.touch()
					a.removeOpen = false
				})
				b = dangerButton(p, "remove-confirm", "trash", "Remove")
				b.OnClick(func() {
					defer a.touch()
					a.removeDownload(a.removeHash, a.removeData)
					a.removeOpen = false
				})
			})
		})
	})
}

func dangerButton(p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(s.Padding(9, 14), s.Radius(11), s.Cursor(s.CursorPointer), s.Gap(8), s.Background(p.danger), style.Hover(s.Background(p.danger.Mix(s.Hex("#ffffff"), 0.12)))).Label(label)
	b.Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icons[name]).Style(s.FontSize(15), s.TextColor(s.Hex("#ffffff")))
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
		})
	})
	return b
}

func (a *app) aboutModal(p palette) {
	if !a.aboutOpen {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.62)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(520), s.Padding(24, 26), s.Radius(18), s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: s.RGBA(0, 0, 0, 0.45)}), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Box().Style(style.Width(52), style.Height(52)).Style(s.Radius(15), ui.GradientFill(ui.LinearGradient{From: p.accent, To: p.accent2, Angle: 135}), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(icons["play"]).Style(s.FontSize(24), s.TextColor(p.onAccent))
				})
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("Torre").Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(p.text), s.LetterSpacing(1))
					ui.Textf("Version %s · native torrent cinema", mygo.App.Version()).Style(s.FontSize(11), s.TextColor(p.muted))
				})
			})
			ui.Text("Torre follows the uploaders you choose, keeps their releases in a local library, and plays them with a full BitTorrent client and the system's video player. Nothing about you leaves this computer.").
				Style(s.FontSize(12), s.TextColor(p.muted))
			for _, line := range []string{
				"Scrapes Pirate Bay uploaders and film/TV feeds into SQLite",
				"Searches the whole site for releases no scrape has seen",
				"Streams over a local HTTP server with byte ranges",
				"Remuxes MKV and converts HEVC with FFmpeg when available",
				"Shows seeders, peers, pieces and files while downloading",
			} {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(icons["check"]).Style(s.FontSize(13), s.TextColor(p.success))
					ui.Text(line).Style(s.FontSize(11.5), s.TextColor(p.text))
				})
			}
			ui.Text("Torre does not host or index content itself. Use it only for media you have the right to access where you live.").
				Style(s.FontSize(10), s.TextColor(p.faint))
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				b := accentButton(p, "about-close", "check", "Close")
				b.OnClick(func() {
					defer a.touch()
					a.aboutOpen = false
				})
			})
		})
	})
}

func (a *app) shortcutsModal(p palette) {
	if !a.shortcutsOpen {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.62)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(520), s.Padding(22, 24), s.Radius(18), s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: s.RGBA(0, 0, 0, 0.45)}), s.Gap(12)).Children(func() {
			ui.Text("Keyboard shortcuts").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(p.text))
			for _, row := range [][2]string{
				{"⌘/Ctrl 1 – 8", "Dashboard, Search, Downloads, Player, Watchlist, Stream, Sources, Discover"},
				{"⌘/Ctrl R", "Scrape uploaders"},
				{"⌘/Ctrl N", "Open a torrent from a magnet link or info hash"},
				{"⌘/Ctrl F", "Search the library"},
				{"Space / K", "Play or pause in the player"},
				{"← / →", "Rewind or fast forward 15 seconds"},
				{"M", "Mute or unmute"},
				{"C", "Turn subtitles on or off"},
				{"F", "Full screen"},
				{"Esc", "Leave full screen, or stop the player"},
			} {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text(row[0]).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(p.accent2), s.Width(120), s.NoShrink(true))
					ui.Text(row[1]).Style(s.FontSize(11.5), s.TextColor(p.text), s.Grow(1))
				})
			}
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				b := accentButton(p, "shortcuts-close", "check", "Close")
				b.OnClick(func() {
					defer a.touch()
					a.shortcutsOpen = false
				})
			})
		})
	})
}

func (a *app) modeModal(p palette) {
	if !a.modeOpen {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.62)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(520), s.Padding(22, 24), s.Radius(18), s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: s.RGBA(0, 0, 0, 0.45)}), s.Gap(8)).Children(func() {
			ui.Text("Playback mode").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(p.text))
			ui.Text("Torre restarts the stream when you choose another mode.").Style(s.FontSize(11), s.TextColor(p.muted))
			for _, m := range []struct {
				mode  stream.Mode
				title string
				body  string
			}{
				{stream.Auto, "Automatic", "Direct MP4, remux MKV, convert HEVC to H.264."},
				{stream.Direct, "Direct", "Serve the original file. Best with VLC and capable players."},
				{stream.Remux, "Remux", "Copy video into HLS and re-encode only audio. Fast, no quality loss."},
				{stream.Transcode, "Convert to H.264", "Re-encode video for any player. Slower, lower CPU-friendly quality."},
			} {
				m := m
				on := a.playbackMode == m.mode
				attrs := []style.Attr{s.Padding(11, 13), s.Radius(11), s.Gap(10), s.Justify(s.Start), s.Cursor(s.CursorPointer)}
				if on {
					attrs = append(attrs, s.Background(p.selection), s.BorderWidth(1), s.BorderColor(p.accent.Alpha(0.5)))
				} else {
					attrs = append(attrs, s.BorderWidth(1), s.BorderColor(p.border), s.Hover(s.Background(p.hover)))
				}
				b := ui.ButtonBase().Key("mode-" + string(m.mode)).Style(attrs...).Label(m.title)
				b.Children(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Box().Style(style.Width(18), style.Height(18)).Style(s.Radius(9), s.BorderWidth(1), s.BorderColor(map[bool]s.Color{true: p.accent, false: p.border}[on]), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							if on {
								dot(p.accent, 8)
							}
						})
						ui.Column().Style(s.Gap(1)).Children(func() {
							ui.Text(m.title).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(p.text))
							ui.Text(m.body).Style(s.FontSize(10.5), s.TextColor(p.muted))
						})
					})
				})
				b.OnClick(func() {
					defer a.touch()
					a.setPlaybackMode(m.mode)
					a.modeOpen = false
				})
			}
			ui.Textf("FFmpeg: %s", ffmpegDescription(a.ffmpeg)).Style(s.FontSize(10), s.TextColor(p.faint))
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				b := textButton(p, "mode-close", "x", "Close")
				b.OnClick(func() {
					defer a.touch()
					a.modeOpen = false
				})
			})
		})
	})
}

func ffmpegDescription(path string) string {
	if p, ok := ffmpegPath(path); ok {
		return p
	}
	return "not found — direct MP4 only"
}
