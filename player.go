package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/stream"
	"github.com/torre/app/internal/torrents"
)

// playTorrent opens a release in the player, fetching what it needs in the
// background.
func (a *app) playRelease(t store.Torrent) {
	a.playGen++
	gen := a.playGen
	a.savePlayback()
	if a.playTorrent != nil && a.playFile >= 0 && (a.playTorrent.InfoHash != t.InfoHash || a.playFile != t.PlayedFile) {
		a.stream.StopHLS(a.playTorrent.InfoHash, a.playFile)
	}
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	if a.playSession != nil {
		a.playSession.ClearStreamCache()
	}
	if a.page != "player" && a.page != "" {
		// Closing the player comes back here.
		a.playerReturn = a.page
	}
	a.page = "player"
	a.playTorrent = &t
	a.playError = ""
	a.playWarning = ""
	a.playLoading = "Contacting peers…"
	a.playStatus = torrents.Status{}
	a.playSession = nil
	a.playFiles = nil
	a.playFile = -1
	a.playURL = ""
	a.playStarted = time.Now()
	a.resetSubtitles()
	a.subtitleErrOnce = false
	a.resumeApplied = false
	a.playResumeTo = 0
	a.playerChromeAt = time.Time{}
	a.playerPointerKnown = false
	if a.resumePlayback {
		a.playResumeTo = t.PlayPosition
	}
	go func(t store.Torrent, gen int) {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		s, err := a.engine.Add(ctx, t.Magnet, t.InfoHash, t.Name, "stream")
		if err != nil {
			a.playFailed(gen, "Could not open the torrent", err)
			return
		}
		a.win.Update(func() {
			if gen != a.playGen {
				return
			}
			a.playSession = s
			a.playLoading = "Fetching torrent metadata…"
		})
		if err := s.WaitInfo(ctx); err != nil {
			a.playFailed(gen, "No metadata", err)
			return
		}
		if err := s.EnsureStorage(ctx); err != nil {
			a.playFailed(gen, "Could not open stream storage", err)
			return
		}
		file := s.BestFile(t.PlayedFile)
		if file < 0 {
			a.playFailed(gen, "No video in torrent", errors.New("the torrent has no file with a video extension"))
			return
		}
		_ = s.ChooseFile(file)
		files := s.Files()
		_, total := a.saveFiles(t.InfoHash, s)
		a.win.Update(func() {
			if gen != a.playGen {
				return
			}
			a.playFiles = files
			a.playFile = file
			a.loadSubtitleFiles(files, file)
			a.playLoading = "Buffering…"
			if total > 0 && t.Size == 0 {
				t.Size = total
			}
		})
		mode := a.playbackMode
		a.win.Update(func() {
			if gen == a.playGen {
				switch mode {
				case stream.Remux:
					a.playLoading = "Remuxing for the player…"
				case stream.Transcode:
					a.playLoading = "Converting to H.264 — the first seconds take a moment…"
				}
			}
		})
		url, chosen, err := a.stream.PlaybackURL(ctx, s, file, t.Codec, mode)
		warning := ""
		if err != nil {
			// The system player may still manage the original file, and it
			// is a better error to show than no player at all.
			url = a.stream.StreamURL(t.InfoHash, file)
			chosen = stream.Direct
			warning = err.Error()
			if errors.Is(err, stream.ErrFFmpegMissing) {
				warning = "FFmpeg is missing, so Torre will try the original file directly."
			}
		}
		a.win.Update(func() {
			if gen != a.playGen {
				return
			}
			p, openErr := video.OpenURL(url)
			if openErr != nil {
				a.playFailed(gen, "The player could not open the stream", openErr)
				return
			}
			a.player = p
			a.playURL = url
			a.playWarning = warning
			a.playLoading = ""
			a.playModeUsed = chosen
			p.SetVolume(a.playerVolume).SetMuted(a.playerMuted)
			go a.probeEmbeddedSubtitles(a.subtitleCtx, gen, a.stream.StreamURL(t.InfoHash, file))
			if a.playResumeTo > 3 {
				p.Seek(time.Duration(a.playResumeTo * float64(time.Second)))
				a.resumeApplied = true
			}
			p.Play()
		})
	}(t, gen)
}

// playFailed shows why playback stopped.
func (a *app) playFailed(gen int, title string, err error) {
	a.win.Update(func() {
		if gen != a.playGen {
			return
		}
		a.playLoading = ""
		a.playError = title + ": " + err.Error()
		if a.player != nil {
			a.player.Close()
			a.player = nil
		}
	})
}

// playerPage draws the video and its controls.
func (a *app) playerPage(p palette, full bool) {
	if a.page != "player" {
		return
	}
	a.playerKeys()
	if a.playTorrent == nil {
		a.playerEmpty(p)
		return
	}
	if a.playLoading != "" && a.player == nil {
		a.playerLoadingView(p)
		return
	}
	if a.playError != "" {
		a.playerErrorView(p)
		return
	}
	if a.player == nil {
		a.playerLoadingView(p)
		return
	}
	pl := a.player
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Hex("#000000"))).Children(func() {
		ui.Video(pl).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(a.playTorrent.Title)
		chrome := true
		if full {
			chrome = a.playerChrome(pl)
		}
		a.subtitleOverlay(pl, full, chrome)
		if !pl.Ready() || pl.Buffering() {
			ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
				ui.Spinner().Style(style.FontSize(28), style.TextColor(p.accent2))
				ui.Text("Buffering…").Style(style.FontSize(12), style.TextColor(style.Hex("#d0d0d8")))
			})
		}
		if chrome {
			if !full {
				a.playerTopBar(p)
			}
			a.playerControls(p, full)
		}
	})
}

// playerChromeHideDelay is how long the full screen controls stay up after
// the pointer last moved, once the video plays.
const playerChromeHideDelay = 3 * time.Second

// playerChrome reports whether the full screen controls show, and tracks
// the pointer that brings them back. Over the video, a click shows the
// controls when they are hidden and otherwise pauses or plays the video.
func (a *app) playerChrome(pl *ui.VideoPlayer) bool {
	track := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Cursor(style.CursorDefault))
	track.OnHover(func(in bool) {
		if !in {
			a.playerPointerKnown = false
		}
	})
	track.OnPointerMove(func(x, y float32) {
		if !a.playerPointerKnown || shifted(x-a.playerPointerX) || shifted(y-a.playerPointerY) {
			a.showPlayerChrome()
		}
		a.playerPointerX, a.playerPointerY, a.playerPointerKnown = x, y, true
	})
	visible := a.playerChromeVisible(pl)
	track.OnClick(func() {
		defer a.touch()
		if !visible {
			a.showPlayerChrome()
		} else if pl.Playing() {
			pl.Pause()
		} else {
			pl.Play()
		}
		a.showPlayerChrome()
	})
	return visible
}

// playerChromeVisible reports whether the full screen controls show: while
// the video loads, buffers, pauses or a dialog is open, and for a moment
// after the pointer moved while it plays.
func (a *app) playerChromeVisible(pl *ui.VideoPlayer) bool {
	if a.modeOpen || a.subtitleOpen || !pl.Ready() || pl.Buffering() || !pl.Playing() {
		a.playerChromeAt = time.Time{}
		return true
	}
	if a.playerChromeAt.IsZero() {
		a.playerChromeAt = time.Now().Add(playerChromeHideDelay)
	}
	return time.Now().Before(a.playerChromeAt)
}

// showPlayerChrome brings the full screen controls back and keeps them up
// for a moment.
func (a *app) showPlayerChrome() {
	a.playerChromeAt = time.Now().Add(playerChromeHideDelay)
	a.touch()
}

// updateKeepAwake keeps the display and the computer awake while a video
// plays in full screen, and lets them sleep again otherwise.
func (a *app) updateKeepAwake() {
	want := a.page == "player" && a.playerFS && a.player != nil && a.player.Playing()
	if !want {
		a.releaseKeepAwake()
		return
	}
	if a.keepAwake == nil {
		a.keepAwake = mygo.Power.KeepAwake("Playing a video in Torre", true)
	}
}

// releaseKeepAwake lets the display sleep again.
func (a *app) releaseKeepAwake() {
	if a.keepAwake != nil {
		a.keepAwake()
		a.keepAwake = nil
	}
}

// shifted reports whether a pointer moved more than a pixel, rather than
// jittered in place.
func shifted(d float32) bool { return d > 1 || d < -1 }

// playerKeys handles the player's keyboard shortcuts.
func (a *app) playerKeys() {
	if a.player == nil {
		return
	}
	toggle := func() {
		if a.player.Playing() {
			a.player.Pause()
		} else {
			a.player.Play()
		}
		a.showPlayerChrome()
	}
	a.shortcut(0, ui.KeySpace, toggle)
	a.shortcut(0, ui.KeyK, toggle)
	a.shortcut(0, ui.KeyM, func() {
		a.setMuted(!a.playerMuted)
		a.showPlayerChrome()
	})
	a.shortcut(0, ui.KeyC, func() {
		a.toggleSubtitles()
		a.showPlayerChrome()
	})
	a.shortcut(0, ui.KeyF, func() {
		a.win.ToggleFullScreen()
		a.showPlayerChrome()
	})
	a.shortcut(0, ui.KeyLeft, func() {
		a.seekBy(-playerSeekStep)
		a.showPlayerChrome()
	})
	a.shortcut(0, ui.KeyRight, func() {
		a.seekBy(playerSeekStep)
		a.showPlayerChrome()
	})
	a.shortcut(0, ui.KeyEscape, func() {
		if a.win.IsFullScreen() {
			a.win.SetFullScreen(false)
		} else {
			a.requestPlayerBack()
		}
	})
}

func (a *app) shortcut(mods ui.Modifiers, key ui.Key, fn func()) {
	ui.Shortcut(mods, key, func() {
		fn()
		a.touch()
	})
}

// playerSeekStep is how far the rewind and fast forward controls jump.
const playerSeekStep = 15

func (a *app) seekBy(seconds float64) {
	if a.player == nil {
		return
	}
	pos := a.player.Position().Seconds() + seconds
	a.seekSig.Set(pos)
	if pos < 0 {
		pos = 0
	}
	a.player.Seek(time.Duration(pos * float64(time.Second)))
	a.playerSeek = pos
}

func (a *app) setMuted(m bool) {
	a.playerMuted = m
	if a.player != nil {
		a.player.SetMuted(m)
	}
}

// playerTopBar shows the title and the stream's health over the video.
func (a *app) playerTopBar(p palette) {
	c := ui.Current()
	bar := c.TitleBar().Get()
	ui.Row().Style(style.Position(style.Absolute), style.Top(14), style.Left(16), style.Right(16+bar.Right), style.Height(54), style.Padding(0, 8), style.Gap(10), style.Align(style.Center), style.Radius(13), style.Background(style.RGBA(8, 8, 12, 0.72)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.08))).
		Children(func() {
			var b ui.Element
			b = darkIcon("player-back", "arrow-left", "Back")
			b.OnClick(func() {
				defer a.touch()
				a.requestPlayerBack()
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				ui.Text(a.playTorrent.Title).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Hex("#f4f4f7")), style.SingleLine(true))
				meta := []string{}
				if a.playStatus.Peers > 0 {
					meta = append(meta, fmt.Sprintf("%d peers", a.playStatus.Peers))
				}
				if a.playStatus.DownloadRate > 0 {
					meta = append(meta, bytes(int64(a.playStatus.DownloadRate))+"/s")
				}
				if a.playStatus.CacheBytes > 0 {
					meta = append(meta, bytes(a.playStatus.CacheBytes)+" in RAM")
				} else if a.playStatus.Progress > 0 {
					meta = append(meta, percent(a.playStatus.Progress)+" cached")
				}
				if a.playFile >= 0 && a.playFile < len(a.playFiles) {
					meta = append(meta, a.playFiles[a.playFile].Path)
				}
				ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(10), style.TextColor(style.Hex("#a8a8b4")), style.SingleLine(true))
			})
			mode := "Direct"
			switch a.playModeUsed {
			case stream.Remux:
				mode = "Remux"
			case stream.Transcode:
				mode = "H.264"
			}
			pill(mode, p.accent3, p.accent3.Alpha(0.18))
			if a.playWarning != "" {
				b = darkIcon("player-warn", "alert", a.playWarning)
				b.OnClick(func() {
					defer a.touch()
					a.notify(a.playWarning)
				})
			}
			b = darkIcon("player-copy", "copy", "Copy stream URL for VLC")
			b.OnClick(func() {
				defer a.touch()
				c.Clipboard().SetText(a.playURL)
				a.notify("Stream URL copied — paste it into VLC or another player")
			})
		})
}

// playerControls is the transport under the video.
func (a *app) playerControls(p palette, full bool) {
	pl := a.player
	dur := pl.Duration().Seconds()
	pos := a.playerSeek
	if !a.seeking {
		pos = pl.Position().Seconds()
	}
	// Until the stream reports its length, keep the knob inside the track
	// rather than pinned to its end.
	sliderMax := max(dur, pos+1, 1)
	bottom := float32(16)
	panel := ui.Column().Style(style.Position(style.Absolute), style.Left(16), style.Right(16), style.Bottom(bottom))
	if full {
		panel.OnPointerMove(func(x, y float32) { a.showPlayerChrome() })
	}
	panel.Style(style.Padding(10, 14), style.Radius(14), style.Background(style.RGBA(8, 8, 12, 0.86)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.09)), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: style.RGBA(0, 0, 0, 0.35)}), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(clock(pos)).Style(style.FontSize(10.5), style.TextColor(style.Hex("#b8b8c4")), style.FontFeatures("tnum"), style.Width(44), style.TextAlign(style.End))
			ui.Slider(a.seekSig, 0, sliderMax).OnChange(func() {
				p := a.seekSig.Peek()
				a.playerSeek = p
				pl.Seek(time.Duration(p * float64(time.Second)))
			}).Style(style.Grow(1)).Label("Position")
			ui.Text(clock(pl.Duration().Seconds())).Style(style.FontSize(10.5), style.TextColor(style.Hex("#b8b8c4")), style.FontFeatures("tnum"), style.Width(44))
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			var b ui.Element
			b = darkIcon("player-rewind", "skip-back", fmt.Sprintf("Rewind %d seconds", playerSeekStep))
			b.OnClick(func() {
				defer a.touch()
				a.seekBy(-playerSeekStep)
			})
			b = darkIcon("player-play", playPauseIcon(pl.Playing()), playPauseLabel(pl.Playing()))
			b.OnClick(func() {
				defer a.touch()
				if pl.Playing() {
					pl.Pause()
				} else {
					pl.Play()
				}
			})
			b = darkIcon("player-forward", "skip-forward", fmt.Sprintf("Fast forward %d seconds", playerSeekStep))
			b.OnClick(func() {
				defer a.touch()
				a.seekBy(playerSeekStep)
			})
			// Volume.
			ui.Icon(icons[volumeIcon(a.playerMuted, a.playerVolume)]).Style(style.FontSize(15), style.TextColor(style.Hex("#c8c8d2")))
			ui.Slider(a.volumeSig, 0, 1).OnChange(func() {
				vol := a.volumeSig.Peek()
				a.playerVolume = vol
				a.playerMuted = vol == 0
				pl.SetVolume(vol).SetMuted(a.playerMuted)
			}).Style(style.Width(84)).Label("Volume")
			b = a.subtitleButton()
			b.OnClick(func() {
				defer a.touch()
				a.subtitleOpen = true
				a.showPlayerChrome()
			})
			ui.Spacer()
			stats := []string{}
			if a.playStatus.Peers > 0 {
				stats = append(stats, fmt.Sprintf("%d peers", a.playStatus.Peers))
			}
			if a.playStatus.DownloadRate > 0 {
				stats = append(stats, bytes(int64(a.playStatus.DownloadRate))+"/s")
			}
			if a.playStatus.Seeders > 0 {
				stats = append(stats, fmt.Sprintf("%d seeders", a.playStatus.Seeders))
			}
			if len(stats) > 0 {
				ui.Text(strings.Join(stats, " · ")).Style(style.FontSize(10), style.TextColor(style.Hex("#8f8f9d")), style.SingleLine(true))
			}
			b = darkIcon("player-mode", "settings", "Playback mode")
			b.OnClick(func() {
				defer a.touch()
				a.modeOpen = true
			})
			b = darkIcon("player-full", "maximize", "Full screen")
			b.OnClick(func() {
				defer a.touch()
				a.win.ToggleFullScreen()
			})
			b = darkIcon("player-stop", "x", "Stop")
			b.OnClick(func() {
				defer a.touch()
				a.requestPlayerBack()
			})
		})
		if !full {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				if len(a.playFiles) > 1 {
					fileLabels := make([]string, 0, len(a.playFiles))
					fileIndexes := make([]int, 0, len(a.playFiles))
					for i, f := range a.playFiles {
						if media.IsVideo(f.Path) {
							fileLabels = append(fileLabels, baseName(f.Path))
							fileIndexes = append(fileIndexes, i)
						}
					}
					sel := ""
					if a.playFile >= 0 && a.playFile < len(a.playFiles) {
						sel = baseName(a.playFiles[a.playFile].Path)
					}
					selSig := ui.NewSignal(sel)
					ui.Select(selSig, fileLabels).OnChange(func() {
						for i, label := range fileLabels {
							if label == selSig.Peek() {
								a.switchFile(fileIndexes[i])
								break
							}
						}
					}).Style(style.Width(250)).Label("File")
				}
				ui.Spacer()
				mode := playbackLabel(a.playbackMode)
				modeSig := ui.NewSignal(mode)
				ui.Select(modeSig, playbackOptions()).OnChange(func() {
					a.setPlaybackMode(playbackModeFromLabel(modeSig.Peek()))
				}).Style(style.Width(120)).Label("Playback mode")
			})
		}
	})
}

func playPauseIcon(playing bool) string {
	if playing {
		return "pause"
	}
	return "play"
}

func playPauseLabel(playing bool) string {
	if playing {
		return "Pause"
	}
	return "Play"
}

func volumeIcon(muted bool, v float64) string {
	if muted || v == 0 {
		return "volume-off"
	}
	return "volume"
}

// darkIcon is an icon button for the player's dark chrome.
func darkIcon(key, name, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Width(34), style.Height(34), style.Radius(9), style.Cursor(style.CursorPointer), style.Hover(style.Background(style.RGBA(255, 255, 255, 0.10))), style.Pressed(style.Background(style.RGBA(255, 255, 255, 0.16)))).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(icons[name]).Style(style.FontSize(17), style.TextColor(style.Hex("#f0f0f5")))
	})
	return b
}

// switchFile restarts playback at another file of the torrent.
func (a *app) switchFile(index int) {
	if a.playTorrent == nil || index == a.playFile {
		return
	}
	t := *a.playTorrent
	t.PlayedFile = index
	t.PlayPosition = 0
	a.playTorrent = &t
	a.playTorrent.PlayedFile = index
	a.playTorrent.PlayPosition = 0
	a.playResumeTo = 0
	a.playTorrentNow()
}

// setPlaybackMode saves and applies a new playback mode.
func (a *app) setPlaybackMode(m stream.Mode) {
	a.playbackMode = m
	a.saveSetting("playback_mode", string(m))
	a.editPlayback = playbackLabel(m)
	if a.playTorrent != nil {
		t := *a.playTorrent
		t.PlayedFile = a.playFile
		t.PlayPosition = a.playerSeek
		a.playTorrent = &t
		a.playTorrentNow()
	}
}

// playTorrentNow restarts the current torrent, closing the player first.
func (a *app) playTorrentNow() {
	if a.playTorrent == nil {
		return
	}
	if a.playFile >= 0 {
		a.stream.StopHLS(a.playTorrent.InfoHash, a.playFile)
	}
	t := *a.playTorrent
	a.playTorrent = nil
	a.playRelease(t)
}

// requestPlayerBack asks the next frame to close the player and show the
// player's empty page. The Back button's handler runs while the top bar is
// still building the same frame, so it cannot stop the player immediately:
// the rest of the top bar would read the torrent it just cleared.
func (a *app) requestPlayerBack() {
	a.playerBackPending = true
	if a.win != nil {
		a.win.Update(func() {})
	}
}

// closePlayer stops the player and returns to the page playback started
// from, or to the Dashboard when it started from the empty player.
func (a *app) closePlayer() {
	page := a.playerReturn
	if page == "" || page == "player" {
		page = "dashboard"
	}
	a.stopPlayer()
	a.playerReturn = ""
	a.goTo(page)
}

// stopPlayer closes the player and remembers the position.
func (a *app) stopPlayer() {
	a.savePlayback()
	if a.playTorrent != nil && a.playFile >= 0 {
		a.stream.StopHLS(a.playTorrent.InfoHash, a.playFile)
	}
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	if a.playSession != nil {
		a.playSession.ClearStreamCache()
	}
	a.playSession = nil
	a.playTorrent = nil
	a.playFiles = nil
	a.playFile = -1
	a.playError = ""
	a.playWarning = ""
	a.playLoading = ""
	a.playURL = ""
	a.playerChromeAt = time.Time{}
	a.playerPointerKnown = false
	a.subtitleOpen = false
	a.playerReturn = ""
	a.resetSubtitles()
}

// playerEmpty is the player before anything plays.
func (a *app) playerEmpty(p palette) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(32), style.Gap(14)).Children(func() {
		ui.Box().Style(style.Width(74), style.Height(74)).Style(style.Radius(22), ui.GradientFill(ui.LinearGradient{From: p.accent, To: p.accent2, Angle: 135}), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icons["play"]).Style(style.FontSize(30), style.TextColor(p.onAccent))
		})
		ui.Text("Nothing playing").Style(style.FontSize(22), style.FontWeight(style.Bold), style.TextColor(p.text))
		ui.Text("Pick a release from the dashboard, or resume one below. It plays while it downloads, and stays on disk if you keep it.").
			Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxWidth(480), style.TextAlign(style.Center))
		if len(a.continueWatching) > 0 {
			sectionHeading(p, "Continue watching", "")
			ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Children(func() {
				ui.Row().Style(style.Gap(10)).Children(func() {
					for i := range a.continueWatching {
						a.continueCard(p, a.continueWatching[i])
					}
				})
			})
		} else {
			b := accentButton(p, "player-empty-browse", "home", "Browse the library")
			b.OnClick(func() {
				defer a.touch()
				a.goTo("dashboard")
			})
		}
	})
}

// playerLoadingView shows what the player is waiting for.
func (a *app) playerLoadingView(p palette) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12), style.Padding(40)).Children(func() {
		ui.Spinner().Style(style.FontSize(30), style.TextColor(p.accent2))
		ui.Text(a.playLoading).Style(style.FontSize(14), style.TextColor(p.text))
		if a.playTorrent != nil {
			ui.Text(a.playTorrent.Title).Style(style.FontSize(11), style.TextColor(p.faint), style.MaxWidth(520), style.TextAlign(style.Center))
		}
		if a.playStatus.Peers > 0 || a.playStatus.DownloadRate > 0 {
			ui.Textf("%d peers · %s/s · %d seeders", a.playStatus.Peers, bytes(int64(a.playStatus.DownloadRate)), a.playStatus.Seeders).
				Style(style.FontSize(10.5), style.TextColor(p.faint))
		}
		ui.Row().Style(style.Gap(8), style.Margin(6, 0, 6, 0)).Children(func() {
			var b ui.Element
			b = textButton(p, "pl-cancel", "x", "Cancel")
			b.OnClick(func() {
				defer a.touch()
				a.requestPlayerBack()
			})
			b = textButton(p, "pl-copy", "copy", "Copy stream URL")
			b.OnClick(func() {
				defer a.touch()
				if a.playTorrent != nil {
					c.Clipboard().SetText(a.stream.StreamURL(a.playTorrent.InfoHash, max(0, a.playFile)))
					a.notify("Stream URL copied")
				}
			})
		})
	})
}

// playerErrorView shows a playback error and ways around it.
func (a *app) playerErrorView(p palette) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12), style.Padding(40)).Children(func() {
		ui.Box().Style(style.Width(52), style.Height(52)).Style(style.Radius(16), style.Background(p.danger.Alpha(0.15)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icons["alert"]).Style(style.FontSize(24), style.TextColor(p.danger))
		})
		ui.Text("This stream would not play").Style(style.FontSize(19), style.FontWeight(style.Bold), style.TextColor(p.text))
		ui.Text(a.playError).Style(style.FontSize(11.5), style.TextColor(p.muted), style.MaxWidth(600), style.TextAlign(style.Center))
		ui.Text("The original file is often MKV or HEVC. Install FFmpeg and Torre remuxes or converts it automatically, or copy the stream URL into VLC.").
			Style(style.FontSize(11), style.TextColor(p.faint), style.MaxWidth(580), style.TextAlign(style.Center))
		ui.Row().Style(style.Gap(8), style.Margin(6, 0, 6, 0)).Children(func() {
			var b ui.Element
			b = accentButton(p, "pe-retry", "refresh", "Try direct")
			b.OnClick(func() {
				defer a.touch()
				a.playbackMode = stream.Direct
				a.playTorrentNow()
			})
			b = textButton(p, "pe-copy", "copy", "Copy stream URL")
			b.OnClick(func() {
				defer a.touch()
				if a.playTorrent != nil {
					c.Clipboard().SetText(a.stream.StreamURL(a.playTorrent.InfoHash, max(0, a.playFile)))
					a.notify("Stream URL copied — paste it into VLC")
				}
			})
			b = textButton(p, "pe-back", "arrow-left", "Back")
			b.OnClick(func() {
				defer a.touch()
				a.requestPlayerBack()
			})
		})
	})
}
