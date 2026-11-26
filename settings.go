package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// settingsPage is the app's preferences.
func (a *app) settingsPage(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(22, 26, 30, 26).Gap(14).MaxWidth(860).Children(func() {
				ui.Row(c).Children(func() {
					ui.Column(c).Gap(2).Grow(1).Children(func() {
						ui.Text(c, "Preferences").FontSize(21).Bold().TextColor(p.text)
						ui.Text(c, "Appearance changes immediately; the rest apply when you press Save.").FontSize(11.5).TextColor(p.muted)
					})
					if b := accentButton(c, p, "settings-save-top", "check", "Save changes"); b.Clicked() {
						a.applySettings()
					}
				})
				if a.editSaved != "" {
					ui.Row(c).Padding(8, 12).Radius(10).Background(p.success.Alpha(0.12)).Children(func() {
						ui.Icon(c, icons["check"]).FontSize(14).TextColor(p.success)
						ui.Text(c, a.editSaved).FontSize(11).TextColor(p.success).PaddingStart(8)
					})
				}

				a.librarySettings(c, p)
				a.playbackSettings(c, p)
				a.clientSettings(c, p)
				a.scrapeSettings(c, p)
				a.appearanceSettings(c, p)
				a.dataSettings(c, p)

				ui.Row(c).MarginY(6).Children(func() {
					if b := accentButton(c, p, "settings-save", "check", "Save changes"); b.Clicked() {
						a.applySettings()
					}
				})
			})
		})
	})
}

func settingsCard(c *ui.Context, p palette, title, subtitle string, fn func()) {
	ui.Column(c).Padding(16, 18).Radius(14).Background(p.surface).Border(1, p.border).Gap(12).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14).Bold().TextColor(p.text)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11).TextColor(p.muted).Wrap()
			}
		})
		fn()
	})
}

func (a *app) librarySettings(c *ui.Context, p palette) {
	settingsCard(c, p, "Library", "Where completed downloads live. Streaming keeps a bounded window in RAM and never writes the playing file here.", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.editDownloadDir).Grow(1).Label("Download folder")
			if b := textButton(c, p, "browse-downloads", "folder", "Change"); b.Clicked() {
				if paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent: a.dialogParent(), Title: "Choose where Torre saves media", Directory: true, CreateDirectories: true,
				}); err == nil && len(paths) > 0 {
					a.editDownloadDir = paths[0]
				}
			}
			if b := iconButton(c, p, "open-downloads-setting", "external", "Open folder"); b.Clicked() {
				_ = openPath(a.editDownloadDir)
			}
		})
		ui.Textf(c, "New downloads use this folder. Active downloads keep the folder they started in.").FontSize(10).TextColor(p.faint).Wrap()
	})
}

func (a *app) playbackSettings(c *ui.Context, p palette) {
	settingsCard(c, p, "Playback", "Auto plays the original file on Linux and picks remux or conversion elsewhere. Remux copies the video into HLS and re-encodes only the audio; it is useful when the player cannot open the original container, but it works FFmpeg harder.", func() {
		ui.Row(c).Gap(14).Wrap().Children(func() {
			ui.Column(c).Gap(4).Width(230).Children(func() {
				ui.Text(c, "Playback mode").FontSize(11).TextColor(p.muted)
				if ui.Select(c, &a.editPlayback, playbackOptions()).Label("Playback mode").Changed() {
					// The select already updated the string.
				}
			})
			ui.Column(c).Gap(4).Grow(1).MinWidth(220).Children(func() {
				ui.Text(c, "FFmpeg path (optional)").FontSize(11).TextColor(p.muted)
				ui.TextInput(c, &a.editFfmpeg).Placeholder("Leave empty to find ffmpeg on PATH").Label("FFmpeg path")
			})
			if b := iconButton(c, p, "find-ffmpeg", "refresh", "Find FFmpeg"); b.Clicked() {
				if found, err := exec.LookPath("ffmpeg"); err == nil {
					a.editFfmpeg = found
				} else {
					a.editFfmpeg = ""
				}
			}
		})
		path, ok := ffmpegPath(a.editFfmpeg)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			dot(c, map[bool]ui.Color{true: p.success, false: p.warning}[ok], 6)
			if ok {
				ui.Textf(c, "FFmpeg found: %s", path).FontSize(10.5).TextColor(p.muted).SingleLine()
			} else {
				ui.Text(c, "FFmpeg not found. Direct MP4 playback still works; MKV and HEVC need FFmpeg or an external player.").FontSize(10.5).TextColor(p.warning).Wrap()
			}
		})
		ui.Row(c).Gap(20).Wrap().Children(func() {
			ui.Column(c).Gap(2).Width(220).Children(func() {
				ui.Text(c, "Resume where I stopped").FontSize(11.5).TextColor(p.text)
				ui.Text(c, "Keeps the position of every video.").FontSize(10).TextColor(p.faint)
			})
			ui.Switch(c, &a.editResume)
			ui.Column(c).Gap(4).Width(230).Children(func() {
				ui.Text(c, "Stream cache (RAM)").FontSize(11).TextColor(p.muted)
				cache := float64(a.editStreamCache)
				if ui.NumberInput(c, &cache, 64, 4096, 64).Width(150).Label("Stream cache in megabytes").Changed() {
					a.editStreamCache = int(cache)
				}
			})
		})
		ui.Text(c, "Streaming keeps only a window of pieces in memory. It never writes the playing file to disk; Download writes to the media folder.").
			FontSize(10).TextColor(p.faint).Wrap()
	})
}

func (a *app) clientSettings(c *ui.Context, p palette) {
	settingsCard(c, p, "Torrent client", "Torre runs a full BitTorrent client in the app: DHT, trackers, peer exchange and seeding.", func() {
		ui.Row(c).Gap(20).Wrap().Children(func() {
			ui.Column(c).Gap(2).Width(200).Children(func() {
				ui.Text(c, "Seed completed downloads").FontSize(11.5).TextColor(p.text)
				ui.Text(c, "Shares back while Torre is open.").FontSize(10).TextColor(p.faint)
			})
			ui.Switch(c, &a.editSeed)
			ui.Column(c).Gap(4).Width(220).Children(func() {
				ui.Text(c, "Peers per torrent").FontSize(11).TextColor(p.muted)
				conns := float64(a.editConns)
				if ui.NumberInput(c, &conns, 10, 300, 5).Width(150).Label("Peers per torrent").Changed() {
					a.editConns = int(conns)
				}
			})
		})
		ui.Row(c).Gap(18).Wrap().Children(func() {
			ui.Column(c).Gap(2).Width(230).Children(func() {
				ui.Text(c, "Ask before removing downloads").FontSize(11.5).TextColor(p.text)
				ui.Text(c, "Keeps a stray click from deleting media.").FontSize(10).TextColor(p.faint)
			})
			ui.Switch(c, &a.editConfirm)
		})
		ui.Textf(c, "Listening on port %d · %s", a.engine.LocalPort(), "DHT and PEX on").FontSize(10).TextColor(p.faint)
	})
}

func (a *app) scrapeSettings(c *ui.Context, p palette) {
	settingsCard(c, p, "Scraping", "Torre reads the uploader pages you follow and keeps each release in SQLite with the time it was scraped.", func() {
		ui.Row(c).Gap(20).Wrap().Children(func() {
			ui.Column(c).Gap(2).Width(210).Children(func() {
				ui.Text(c, "Scrape automatically").FontSize(11.5).TextColor(p.text)
				ui.Text(c, "At launch and every 20 minutes.").FontSize(10).TextColor(p.faint)
			})
			ui.Switch(c, &a.editAuto)
			ui.Column(c).Gap(4).Width(210).Children(func() {
				ui.Text(c, "Pages per uploader").FontSize(11).TextColor(p.muted)
				pages := float64(a.editPages)
				if ui.NumberInput(c, &pages, 1, 100, 1).Width(150).Label("Pages per uploader").Changed() {
					a.editPages = int(pages)
				}
			})
			ui.Spacer(c)
			if b := textButton(c, p, "settings-scrape", "refresh", "Scrape now"); b.Clicked() {
				a.applySettings()
				a.startScrape()
			}
		})
		ui.Divider(c)
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "UPLOADERS & FEEDS").FontSize(9.5).Bold().LetterSpacing(1.2).TextColor(p.faint)
				ui.Textf(c, "%d sources · Pirate Bay mirrors, RSS and Atom feeds, magnet pages", len(a.sources)).FontSize(10.5).TextColor(p.muted)
			})
			if b := textButton(c, p, "settings-sources", "users", "Manage sources"); b.Clicked() {
				a.goTo("sources")
			}
		})
	})
}

func (a *app) appearanceSettings(c *ui.Context, p palette) {
	settingsCard(c, p, "Appearance", "Torre follows the system, or stays dark for the cinema. Pick an accent color to make it yours.", func() {
		ui.Row(c).Gap(8).Children(func() {
			for _, option := range []string{"system", "dark", "light"} {
				option := option
				label := strings.ToUpper(option[:1]) + option[1:]
				if b := chip(c, p, "appearance-"+option, label, a.editAppearance == option); b.Clicked() {
					a.setAppearance(option)
				}
			}
		})
		ui.Divider(c)
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Accent color").FontSize(11.5).TextColor(p.text).Grow(1)
				ui.Text(c, accentPresetFor(a.editAccent).label).FontSize(10.5).TextColor(p.muted)
			})
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, preset := range accentPresets {
					preset := preset
					if b := colorChip(c, p, "accent-"+preset.id, preset.label, preset.swatch(p.dark), a.editAccent == preset.id); b.Clicked() {
						a.setAccent(preset.id)
					}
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

func (a *app) dataSettings(c *ui.Context, p palette) {
	settingsCard(c, p, "Data", "The library, downloads and settings live on this computer. Nothing is sent anywhere but The Pirate Bay and the torrent swarm.", func() {
		ui.Column(c).Gap(4).Children(func() {
			fieldRow(c, p, "Library", a.dbPath)
			fieldRow(c, p, "Media", a.downloadDir)
			fieldRow(c, p, "Version", mygo.App.Version())
		})
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if b := textButton(c, p, "open-data", "folder", "Open data folder"); b.Clicked() {
				_ = openPath(a.dataDir)
			}
			if b := textButton(c, p, "clear-transcodes", "trash", "Clear conversion cache"); b.Clicked() {
				a.stream.ClearCache()
				a.notify("Conversion cache cleared")
			}
			if b := textButton(c, p, "open-db", "database", "Reveal library"); b.Clicked() {
				mygo.Shell.ShowItemInFolder(a.dbPath)
			}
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
