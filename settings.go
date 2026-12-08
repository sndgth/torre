package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsPage is the app's preferences.
func (a *app) settingsPage(p palette) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Padding(22, 26, 30, 26), s.Gap(14), s.MaxWidth(860)).Children(func() {
				ui.Row().Children(func() {
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text("Preferences").Style(s.FontSize(21), s.FontWeight(s.Bold), s.TextColor(p.text))
						ui.Text("Appearance changes immediately; the rest apply when you press Save.").Style(s.FontSize(11.5), s.TextColor(p.muted))
					})
					b := accentButton(p, "settings-save-top", "check", "Save changes")
					b.OnClick(func() {
						defer a.touch()
						a.applySettings()
					})
				})
				if a.editSaved != "" {
					ui.Row().Style(s.Padding(8, 12), s.Radius(10), s.Background(p.success.Alpha(0.12))).Children(func() {
						ui.Icon(icons["check"]).Style(s.FontSize(14), s.TextColor(p.success))
						ui.Text(a.editSaved).Style(s.FontSize(11), s.TextColor(p.success), s.PaddingStart(8))
					})
				}

				a.librarySettings(p)
				a.playbackSettings(p)
				a.clientSettings(p)
				a.scrapeSettings(p)
				a.appearanceSettings(p)
				a.dataSettings(p)

				ui.Row().Style(s.Margin(6, 0, 6, 0)).Children(func() {
					b := accentButton(p, "settings-save", "check", "Save changes")
					b.OnClick(func() {
						defer a.touch()
						a.applySettings()
					})
				})
			})
		})
	})
}

func settingsCard(p palette, title, subtitle string, fn func()) {
	ui.Column().Style(s.Padding(16, 18), s.Radius(14), s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(p.muted))
			}
		})
		fn()
	})
}

func (a *app) librarySettings(p palette) {
	settingsCard(p, "Library", "Where completed downloads live. Streaming keeps a bounded window in RAM and never writes the playing file here.", func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			dirSig := ui.NewSignal(a.editDownloadDir)
			ui.TextInput(dirSig).OnChange(func() { a.editDownloadDir = dirSig.Peek() }).Style(s.Grow(1)).Label("Download folder")
			b := textButton(p, "browse-downloads", "folder", "Change")
			b.OnClick(func() {
				defer a.touch()
				if paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent: a.dialogParent(), Title: "Choose where Torre saves media", Directory: true, CreateDirectories: true,
				}); err == nil && len(paths) > 0 {
					a.editDownloadDir = paths[0]
				}
			})
			b = iconButton(p, "open-downloads-setting", "external", "Open folder")
			b.OnClick(func() {
				defer a.touch()
				_ = openPath(a.editDownloadDir)
			})
		})
		ui.Textf("New downloads use this folder. Active downloads keep the folder they started in.").Style(s.FontSize(10), s.TextColor(p.faint))
	})
}

func (a *app) playbackSettings(p palette) {
	settingsCard(p, "Playback", "Remux is the default: it copies the video into HLS and re-encodes the audio for consistent playback. Auto plays the original file on Linux and picks remux or conversion elsewhere. Direct serves the file as it is.", func() {
		ui.Row().Style(s.Gap(14), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Gap(4), s.Width(230)).Children(func() {
				ui.Text("Playback mode").Style(s.FontSize(11), s.TextColor(p.muted))
				playSig := ui.NewSignal(a.editPlayback)
				ui.Select(playSig, playbackOptions()).OnChange(func() { a.editPlayback = playSig.Peek() }).Label("Playback mode")
			})
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(220)).Children(func() {
				ui.Text("FFmpeg path (optional)").Style(s.FontSize(11), s.TextColor(p.muted))
				ffSig := ui.NewSignal(a.editFfmpeg)
				ui.TextInput(ffSig).OnChange(func() { a.editFfmpeg = ffSig.Peek() }).Placeholder("Leave empty to find ffmpeg on PATH").Label("FFmpeg path")
			})
			b := iconButton(p, "find-ffmpeg", "refresh", "Find FFmpeg")
			b.OnClick(func() {
				defer a.touch()
				if found, err := exec.LookPath("ffmpeg"); err == nil {
					a.editFfmpeg = found
				} else {
					a.editFfmpeg = ""
				}
			})
		})
		path, ok := ffmpegPath(a.editFfmpeg)
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			dot(map[bool]s.Color{true: p.success, false: p.warning}[ok], 6)
			if ok {
				ui.Textf("FFmpeg found: %s", path).Style(s.FontSize(10.5), s.TextColor(p.muted), s.SingleLine(true))
			} else {
				ui.Text("FFmpeg not found. Direct MP4 playback still works; MKV and HEVC need FFmpeg or an external player.").Style(s.FontSize(10.5), s.TextColor(p.warning))
			}
		})
		ui.Row().Style(s.Gap(20), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Width(220)).Children(func() {
				ui.Text("Resume where I stopped").Style(s.FontSize(11.5), s.TextColor(p.text))
				ui.Text("Keeps the position of every video.").Style(s.FontSize(10), s.TextColor(p.faint))
			})
			resumeSig := ui.NewSignal(a.editResume)
			ui.Switch(resumeSig, "").OnChange(func() { a.editResume = resumeSig.Peek() })
			ui.Column().Style(s.Gap(4), s.Width(230)).Children(func() {
				ui.Text("Stream cache (RAM)").Style(s.FontSize(11), s.TextColor(p.muted))
				cache := ui.NewSignal(float64(a.editStreamCache))
				ui.NumberInput(cache, 64, 4096, 64).OnChange(func() { a.editStreamCache = int(cache.Peek()) }).Style(s.Width(150)).Label("Stream cache in megabytes")
			})
		})
		ui.Text("Streaming keeps only a window of pieces in memory. It never writes the playing file to disk; Download writes to the media folder.").
			Style(s.FontSize(10), s.TextColor(p.faint))
	})
}

func (a *app) clientSettings(p palette) {
	settingsCard(p, "Torrent client", "Torre runs a full BitTorrent client in the app: DHT, trackers, peer exchange and seeding.", func() {
		ui.Row().Style(s.Gap(20), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Width(200)).Children(func() {
				ui.Text("Seed completed downloads").Style(s.FontSize(11.5), s.TextColor(p.text))
				ui.Text("Shares back while Torre is open.").Style(s.FontSize(10), s.TextColor(p.faint))
			})
			seedSig := ui.NewSignal(a.editSeed)
			ui.Switch(seedSig, "").OnChange(func() { a.editSeed = seedSig.Peek() })
			ui.Column().Style(s.Gap(4), s.Width(220)).Children(func() {
				ui.Text("Peers per torrent").Style(s.FontSize(11), s.TextColor(p.muted))
				conns := ui.NewSignal(float64(a.editConns))
				ui.NumberInput(conns, 10, 300, 5).OnChange(func() { a.editConns = int(conns.Peek()) }).Style(s.Width(150)).Label("Peers per torrent")
			})
		})
		ui.Row().Style(s.Gap(18), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Width(230)).Children(func() {
				ui.Text("Ask before removing downloads").Style(s.FontSize(11.5), s.TextColor(p.text))
				ui.Text("Keeps a stray click from deleting media.").Style(s.FontSize(10), s.TextColor(p.faint))
			})
			confirmSig := ui.NewSignal(a.editConfirm)
			ui.Switch(confirmSig, "").OnChange(func() { a.editConfirm = confirmSig.Peek() })
		})
		ui.Textf("Listening on port %d · %s", a.engine.LocalPort(), "DHT and PEX on").Style(s.FontSize(10), s.TextColor(p.faint))
	})
}

func (a *app) scrapeSettings(p palette) {
	settingsCard(p, "Scraping", "Torre reads the uploader pages you follow and keeps each release in SQLite with the time it was scraped.", func() {
		ui.Row().Style(s.Gap(20), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Width(200)).Children(func() {
				ui.Text("Scrape at startup").Style(s.FontSize(11.5), s.TextColor(p.text))
				ui.Text("Once each time Torre opens.").Style(s.FontSize(10), s.TextColor(p.faint))
			})
			autoSig := ui.NewSignal(a.editAuto)
			ui.Switch(autoSig, "").OnChange(func() { a.editAuto = autoSig.Peek() })
			ui.Column().Style(s.Gap(4), s.Width(210)).Children(func() {
				ui.Text("Pages per uploader").Style(s.FontSize(11), s.TextColor(p.muted))
				pagesSig := ui.NewSignal(float64(a.editPages))
				ui.NumberInput(pagesSig, 1, 100, 1).OnChange(func() { a.editPages = int(pagesSig.Peek()) }).Style(s.Width(150)).Label("Pages per uploader")
			})
			ui.Spacer()
			b := textButton(p, "settings-scrape", "refresh", "Scrape now")
			b.OnClick(func() {
				defer a.touch()
				a.applySettings()
				a.startScrape()
			})
		})
		ui.Row().Style(s.Gap(20), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(4), s.Width(200)).Children(func() {
				ui.Text("Repeat while open").Style(s.FontSize(11.5), s.TextColor(p.text))
				ui.Text("Scrapes on this interval.").Style(s.FontSize(10), s.TextColor(p.faint))
			})
			schedule := ui.NewSignal(a.editSchedule)
			ui.Select(schedule, scrapeScheduleLabels()).OnChange(func() { a.editSchedule = schedule.Peek() }).Style(s.Width(200)).Label("Scheduled scrapes")
			ui.Textf("Next scheduled scrape: %s.", a.nextScrapeLabel()).Style(s.FontSize(10.5), s.TextColor(p.muted))
		})
		ui.Text("Scheduled scrapes repeat while Torre is open. Press Save to apply a new interval.").
			Style(s.FontSize(10), s.TextColor(p.faint))
		ui.Divider()
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text("UPLOADERS & FEEDS").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.LetterSpacing(1.2), s.TextColor(p.faint))
				ui.Textf("%d sources · Pirate Bay mirrors, RSS and Atom feeds, magnet pages", len(a.sources)).Style(s.FontSize(10.5), s.TextColor(p.muted))
			})
			b := textButton(p, "settings-sources", "users", "Manage sources")
			b.OnClick(func() {
				defer a.touch()
				a.goTo("sources")
			})
		})
	})
}

func (a *app) appearanceSettings(p palette) {
	settingsCard(p, "Appearance", "Torre follows the system, or stays dark for the cinema. Pick an accent color to make it yours.", func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			for _, option := range []string{"system", "dark", "light"} {
				option := option
				label := strings.ToUpper(option[:1]) + option[1:]
				b := chip(p, "appearance-"+option, label, a.editAppearance == option)
				b.OnClick(func() {
					defer a.touch()
					a.setAppearance(option)
				})
			}
		})
		ui.Divider()
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				ui.Text("Accent color").Style(s.FontSize(11.5), s.TextColor(p.text), s.Grow(1))
				ui.Text(accentPresetFor(a.editAccent).label).Style(s.FontSize(10.5), s.TextColor(p.muted))
			})
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				for _, preset := range accentPresets {
					preset := preset
					b := colorChip(p, "accent-"+preset.id, preset.label, preset.swatch(p.dark), a.editAccent == preset.id)
					b.OnClick(func() {
						defer a.touch()
						a.setAccent(preset.id)
					})
				}
			})
		})
	})
}

// setAccent applies an accent color at once and saves it.
func (a *app) setAccent(id string) {
	preset := accentPresetFor(id)
	a.editAccent = preset.id
	a.accentTheme = preset.id
	a.saveSetting("accent", preset.id)
	if a.win != nil {
		a.win.Update(func() {})
	}
	a.notify("Accent color: " + preset.label)
}

// setAppearance applies a theme at once, saves it, and keeps the native
// window background in step with the palette.
func (a *app) setAppearance(option string) {
	switch option {
	case "system", "dark", "light":
	default:
		option = "dark"
	}
	a.editAppearance = option
	a.appearance = option
	a.saveSetting("appearance", option)
	if a.win != nil {
		switch option {
		case "light":
			_ = a.win.SetBackgroundColor("#f4f4f7")
		case "dark":
			_ = a.win.SetBackgroundColor("#08080c")
		default:
			_ = a.win.SetBackgroundColor("light-dark(#f4f4f7, #08080c)")
		}
		a.win.Update(func() {})
	}
	a.notify("Appearance: " + strings.ToUpper(option[:1]) + option[1:])
}

func (a *app) dataSettings(p palette) {
	settingsCard(p, "Data", "The library, downloads and settings live on this computer. Nothing is sent anywhere but The Pirate Bay and the torrent swarm.", func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			fieldRow(p, "Library", a.dbPath)
			fieldRow(p, "Media", a.downloadDir)
			fieldRow(p, "Version", mygo.App.Version())
		})
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			var b ui.Element
			b = textButton(p, "open-data", "folder", "Open data folder")
			b.OnClick(func() {
				defer a.touch()
				_ = openPath(a.dataDir)
			})
			b = textButton(p, "clear-transcodes", "trash", "Clear conversion cache")
			b.OnClick(func() {
				defer a.touch()
				a.stream.ClearCache()
				a.notify("Conversion cache cleared")
			})
			b = textButton(p, "open-db", "database", "Reveal library")
			b.OnClick(func() {
				defer a.touch()
				mygo.Shell.ShowItemInFolder(a.dbPath)
			})
		})
	})
}

func ffmpegPath(preferred string) (string, bool) {
	if preferred != "" {
		if info, err := os.Stat(preferred); err == nil && !info.IsDir() {
			return preferred, true
		}
	}
	p, err := exec.LookPath("ffmpeg")
	return p, err == nil
}

// applySettings writes the edited settings and applies what can change at
// run time.
func (a *app) applySettings() {
	if strings.TrimSpace(a.editDownloadDir) == "" {
		a.editSaved = "The download folder cannot be empty."
		return
	}
	a.appearance = a.editAppearance
	a.accentTheme = accentPresetFor(a.editAccent).id
	a.downloadDir = strings.TrimSpace(a.editDownloadDir)
	a.ffmpeg = strings.TrimSpace(a.editFfmpeg)
	a.playbackMode = playbackModeFromLabel(a.editPlayback)
	a.autoScrape = a.editAuto
	a.scrapePages = max(1, a.editPages)
	a.scrapeInterval = max(0, scrapeScheduleMinutes(a.editSchedule))
	a.seed = a.editSeed
	a.maxConns = max(10, a.editConns)
	a.streamCacheMB = max(64, min(4096, a.editStreamCache))
	a.confirmRemove = a.editConfirm
	a.resumePlayback = a.editResume

	a.saveSetting("appearance", a.appearance)
	a.saveSetting("accent", a.accentTheme)
	a.saveSetting("download_dir", a.downloadDir)
	a.saveSetting("ffmpeg", a.ffmpeg)
	a.saveSetting("playback_mode", string(a.playbackMode))
	a.saveSetting("auto_scrape", boolSetting(a.autoScrape))
	a.saveSetting("scrape_pages", fmt.Sprint(a.scrapePages))
	a.saveSetting("scrape_interval", fmt.Sprint(a.scrapeInterval))
	a.saveSetting("seed", boolSetting(a.seed))
	a.saveSetting("max_conns", fmt.Sprint(a.maxConns))
	a.saveSetting("stream_cache_mb", fmt.Sprint(a.streamCacheMB))
	a.saveSetting("confirm_remove", boolSetting(a.confirmRemove))
	a.saveSetting("resume_playback", boolSetting(a.resumePlayback))

	if err := a.engine.SetDownloadDir(a.downloadDir); err != nil {
		a.editSaved = "The media folder could not be created: " + err.Error()
		return
	}
	a.engine.SetSeed(a.seed)
	a.engine.SetStreamCacheBytes(int64(a.streamCacheMB) << 20)
	a.stream.SetFFmpeg(a.ffmpeg)
	a.scheduleNextScrape()
	a.editSaved = "Saved at " + time.Now().Format("15:04:05")
	a.notify("Settings saved")
	a.reload()
}

func boolSetting(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
