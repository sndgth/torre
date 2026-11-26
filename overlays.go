package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/stream"
)

// overlays draws the toasts and dialogs over the window.
func (a *app) overlays(c *ui.Context, p palette) {
	a.addMagnetModal(c, p)
	a.removeModal(c, p)
	a.aboutModal(c, p)
	a.shortcutsModal(c, p)
	a.modeModal(c, p)
	if a.toast != "" {
		ui.Row(c).Absolute().Bottom(22).Right(26).MaxWidth(440).Padding(11, 15).Radius(12).
			Background(p.raised).Border(1, p.border).Shadow(0, 8, 26, 0, ui.RGBA(0, 0, 0, 0.35)).
			AlignItems(ui.Center).Gap(9).Children(func() {
			dot(c, p.accent, 7)
			ui.Text(c, a.toast).FontSize(11.5).TextColor(p.text).Wrap()
		})
	}
}

func (a *app) addMagnetModal(c *ui.Context, p palette) {
	if !a.addOpen {
		return
	}
	ui.Modal(c, &a.addOpen, func() {
		ui.Column(c).Width(540).Padding(22, 24).Radius(18).Background(p.raised).Border(1, p.border).
			Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.45)).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(36, 36).Radius(11).Background(p.accent.Alpha(0.16)).Center().Children(func() {
					ui.Icon(c, icons["magnet"]).FontSize(18).TextColor(p.accent2)
				})
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, "Open a torrent").FontSize(17).Bold().TextColor(p.text)
					ui.Text(c, "Paste a magnet link or an info hash. Torre fetches its metadata from the swarm.").FontSize(11).TextColor(p.muted).Wrap()
				})
			})
			ui.TextInput(c.Key("add-hash"), &a.addHash).Label("Info hash").Placeholder("40-character hex or 32-character base32")
			ui.TextArea(c.Key("add-magnet"), &a.addMagnet).Height(88).Label("Magnet link").Placeholder("magnet:?xt=urn:btih:…")
			if a.addError != "" {
				ui.Text(c, a.addError).FontSize(10.5).TextColor(p.danger).Wrap()
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if b := textButton(c, p, "add-cancel", "x", "Cancel"); b.Clicked() {
					a.addOpen = false
					a.addHash = ""
					a.addMagnet = ""
					a.addError = ""
				}
				if b := textButton(c, p, "add-confirm", "download", "Add and download"); b.Clicked() {
					a.addMagnetURL(a.addMagnet)
				}
				if b := accentButton(c, p, "add-stream", "play", "Stream now"); b.Clicked() {
					a.streamAddedLink()
				}
			})
		})
	})
}

func (a *app) removeModal(c *ui.Context, p palette) {
	if !a.removeOpen {
		return
	}
	ui.Modal(c, &a.removeOpen, func() {
		ui.Column(c).Width(460).Padding(22, 24).Radius(18).Background(p.raised).Border(1, p.border).
			Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.45)).Gap(12).Children(func() {
			ui.Text(c, "Remove this download?").FontSize(17).Bold().TextColor(p.text)
			ui.Text(c, "The torrent stops and leaves Downloads. The files stay unless you choose to delete them.").
				FontSize(11.5).TextColor(p.muted).Wrap()
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Checkbox(c, &a.removeData, "Also delete the files from disk")
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if b := textButton(c, p, "remove-cancel", "x", "Cancel"); b.Clicked() {
					a.removeOpen = false
				}
				if b := dangerButton(c, p, "remove-confirm", "trash", "Remove"); b.Clicked() {
					a.removeDownload(a.removeHash, a.removeData)
					a.removeOpen = false
				}
			})
		})
	})
}

func dangerButton(c *ui.Context, p palette, key, name, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Padding(9, 14).Radius(11).Label(label).Cursor(ui.CursorPointer).Gap(8).
		Background(p.danger)
	if b.Hovered() {
		b.Background(p.danger.Mix(ui.Hex("#ffffff"), 0.12))
	}
	b.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons[name]).FontSize(15).TextColor(ui.Hex("#ffffff"))
			ui.Text(c, label).FontSize(13).Bold().TextColor(ui.Hex("#ffffff"))
		})
	})
	return b
}

func (a *app) aboutModal(c *ui.Context, p palette) {
	if !a.aboutOpen {
		return
	}
	ui.Modal(c, &a.aboutOpen, func() {
		ui.Column(c).Width(520).Padding(24, 26).Radius(18).Background(p.raised).Border(1, p.border).
			Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.45)).Gap(12).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(52, 52).Radius(15).Gradient(p.accent, p.accent2, 135).Center().Children(func() {
					ui.Icon(c, icons["play"]).FontSize(24).TextColor(p.onAccent)
				})
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, "Torre").FontSize(24).Bold().TextColor(p.text).LetterSpacing(1)
					ui.Textf(c, "Version %s · native torrent cinema", mygo.App.Version()).FontSize(11).TextColor(p.muted)
				})
			})
			ui.Text(c, "Torre follows the uploaders you choose, keeps their releases in a local library, and plays them with a full BitTorrent client and the system's video player. Nothing about you leaves this computer.").
				FontSize(12).TextColor(p.muted).Wrap()
			for _, line := range []string{
				"Scrapes Pirate Bay uploaders and film/TV feeds into SQLite",
				"Searches the whole site for releases no scrape has seen",
				"Streams over a local HTTP server with byte ranges",
				"Remuxes MKV and converts HEVC with FFmpeg when available",
				"Shows seeders, peers, pieces and files while downloading",
			} {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons["check"]).FontSize(13).TextColor(p.success)
					ui.Text(c, line).FontSize(11.5).TextColor(p.text)
				})
			}
			ui.Text(c, "Torre does not host or index content itself. Use it only for media you have the right to access where you live.").
				FontSize(10).TextColor(p.faint).Wrap()
			ui.Row(c).Justify(ui.End).Children(func() {
				if b := accentButton(c, p, "about-close", "check", "Close"); b.Clicked() {
					a.aboutOpen = false
				}
			})
		})
	})
}

func (a *app) shortcutsModal(c *ui.Context, p palette) {
	if !a.shortcutsOpen {
		return
	}
	ui.Modal(c, &a.shortcutsOpen, func() {
		ui.Column(c).Width(520).Padding(22, 24).Radius(18).Background(p.raised).Border(1, p.border).
			Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.45)).Gap(12).Children(func() {
			ui.Text(c, "Keyboard shortcuts").FontSize(17).Bold().TextColor(p.text)
			for _, row := range [][2]string{
				{"⌘/Ctrl 1 – 8", "Dashboard, Search, Downloads, Player, Watchlist, Stream, Sources, Discover"},
				{"⌘/Ctrl R", "Scrape uploaders"},
				{"⌘/Ctrl N", "Open a torrent from a magnet link or info hash"},
				{"⌘/Ctrl F", "Search the library"},
				{"Space / K", "Play or pause in the player"},
				{"← / →", "Rewind or fast forward 15 seconds"},
				{"M", "Mute or unmute"},
				{"F", "Full screen"},
				{"Esc", "Leave full screen, or stop the player"},
			} {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, row[0]).FontSize(10.5).Bold().TextColor(p.accent2).Width(120).Shrink(0)
					ui.Text(c, row[1]).FontSize(11.5).TextColor(p.text).Grow(1).Wrap()
				})
			}
			ui.Row(c).Justify(ui.End).Children(func() {
				if b := accentButton(c, p, "shortcuts-close", "check", "Close"); b.Clicked() {
					a.shortcutsOpen = false
				}
			})
		})
	})
}

func (a *app) modeModal(c *ui.Context, p palette) {
	if !a.modeOpen {
		return
	}
	ui.Modal(c, &a.modeOpen, func() {
		ui.Column(c).Width(520).Padding(22, 24).Radius(18).Background(p.raised).Border(1, p.border).
			Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.45)).Gap(8).Children(func() {
			ui.Text(c, "Playback mode").FontSize(17).Bold().TextColor(p.text)
			ui.Text(c, "Torre restarts the stream when you choose another mode.").FontSize(11).TextColor(p.muted)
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
				b := ui.ButtonBase(c.Key("mode-"+string(m.mode))).Padding(11, 13).Radius(11).Gap(10).
					Justify(ui.Start).Label(m.title).Cursor(ui.CursorPointer)
				if on {
					b.Background(p.selection).Border(1, p.accent.Alpha(0.5))
				} else if b.Hovered() {
					b.Background(p.hover)
				} else {
					b.Border(1, p.border)
				}
				b.Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(18, 18).Radius(9).Border(1, map[bool]ui.Color{true: p.accent, false: p.border}[on]).
							Center().Children(func() {
							if on {
								dot(c, p.accent, 8)
							}
						})
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, m.title).FontSize(12.5).Bold().TextColor(p.text)
							ui.Text(c, m.body).FontSize(10.5).TextColor(p.muted)
						})
					})
				})
				if b.Clicked() {
					a.setPlaybackMode(m.mode)
					a.modeOpen = false
				}
			}
			ui.Textf(c, "FFmpeg: %s", ffmpegDescription(a.ffmpeg)).FontSize(10).TextColor(p.faint)
			ui.Row(c).Justify(ui.End).Children(func() {
				if b := textButton(c, p, "mode-close", "x", "Close"); b.Clicked() {
					a.modeOpen = false
				}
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
