package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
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
func (a *app) playerPage(c *ui.Context, p palette, full bool) {
	if a.page != "player" {
		return
	}
	a.playerKeys(c)
	if a.playTorrent == nil {
		a.playerEmpty(c, p)
		return
	}
	if a.playLoading != "" && a.player == nil {
		a.playerLoadingView(c, p)
		return
	}
	if a.playError != "" {
		a.playerErrorView(c, p)
		return
	}
	if a.player == nil {
		a.playerLoadingView(c, p)
		return
	}
	pl := a.player
	ui.Box(c).Fill().Background(ui.Hex("#000000")).Children(func() {
		ui.Video(c, pl).Fill().Fit(ui.Contain).Label(a.playTorrent.Title)
		chrome := true
		if full {
			chrome = a.playerChrome(c, pl)
		}
		if !pl.Ready() || pl.Buffering() {
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).Children(func() {
				ui.Spinner(c).FontSize(28).TextColor(p.accent2)
				ui.Text(c, "Buffering…").FontSize(12).TextColor(ui.Hex("#d0d0d8"))
			})
		}
		if chrome {
			if !full {
				a.playerTopBar(c, p)
			}
			a.playerControls(c, p, full)
		}
	})
}

// playerChromeHideDelay is how long the full screen controls stay up after
// the pointer last moved, once the video plays.
const playerChromeHideDelay = 3 * time.Second

// playerChrome reports whether the full screen controls show, and tracks
// the pointer that brings them back. Over the video, a click shows the
// controls when they are hidden and otherwise pauses or plays the video.
func (a *app) playerChrome(c *ui.Context, pl *ui.VideoPlayer) bool {
	track := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	x, y, over := track.PointerPosition()
	if over {
		if !a.playerPointerKnown || shifted(x-a.playerPointerX) || shifted(y-a.playerPointerY) {
			a.showPlayerChrome()
		}
		a.playerPointerX, a.playerPointerY, a.playerPointerKnown = x, y, true
	} else {
		a.playerPointerKnown = false
	}
	visible := a.playerChromeVisible(pl)
	track.Cursor(map[bool]ui.Cursor{true: ui.CursorDefault, false: ui.CursorNone}[visible])
	if track.Clicked() {
		if !visible {
			a.showPlayerChrome()
		} else if pl.Playing() {
			pl.Pause()
		} else {
			pl.Play()
		}
		a.showPlayerChrome()
	}
	return visible
}

// playerChromeVisible reports whether the full screen controls show: while
// the video loads, buffers, pauses or a dialog is open, and for a moment
// after the pointer moved while it plays.
func (a *app) playerChromeVisible(pl *ui.VideoPlayer) bool {
	if a.modeOpen || !pl.Ready() || pl.Buffering() || !pl.Playing() {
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
func (a *app) playerKeys(c *ui.Context) {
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
	c.OnWindowShortcut(0, ui.KeySpace, toggle)
	c.OnWindowShortcut(0, ui.KeyK, toggle)
	c.OnWindowShortcut(0, ui.KeyM, func() {
		a.setMuted(!a.playerMuted)
		a.showPlayerChrome()
	})
	c.OnWindowShortcut(0, ui.KeyF, func() {
		a.win.ToggleFullScreen()
		a.showPlayerChrome()
	})
	c.OnWindowShortcut(0, ui.KeyLeft, func() {
		a.seekBy(-playerSeekStep)
		a.showPlayerChrome()
	})
	c.OnWindowShortcut(0, ui.KeyRight, func() {
		a.seekBy(playerSeekStep)
		a.showPlayerChrome()
	})
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if a.win.IsFullScreen() {
			a.win.SetFullScreen(false)
		} else {
			a.requestPlayerBack()
		}
	})
}

// playerSeekStep is how far the rewind and fast forward controls jump.
const playerSeekStep = 15

func (a *app) seekBy(seconds float64) {
	if a.player == nil {
		return
	}
	pos := a.player.Position().Seconds() + seconds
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
func (a *app) playerTopBar(c *ui.Context, p palette) {
	bar := c.TitleBar()
	ui.Row(c).Absolute().Top(14).Left(16).Right(16+bar.Right).Height(54).Padding(0, 8).Gap(10).
		AlignItems(ui.Center).Radius(13).Background(ui.RGBA(8, 8, 12, 0.72)).Border(1, ui.RGBA(255, 255, 255, 0.08)).
		Children(func() {
			if b := darkIcon(c, "player-back", "arrow-left", "Back"); b.Clicked() {
				a.requestPlayerBack()
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, a.playTorrent.Title).FontSize(13).Bold().TextColor(ui.Hex("#f4f4f7")).SingleLine()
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
				ui.Text(c, strings.Join(meta, " · ")).FontSize(10).TextColor(ui.Hex("#a8a8b4")).SingleLine()
			})
			mode := "Direct"
			switch a.playModeUsed {
			case stream.Remux:
				mode = "Remux"
			case stream.Transcode:
				mode = "H.264"
			}
			pill(c, mode, p.accent3, p.accent3.Alpha(0.18))
			if a.playWarning != "" {
				if b := darkIcon(c, "player-warn", "alert", a.playWarning); b.Clicked() {
					a.notify(a.playWarning)
				}
			}
			if b := darkIcon(c, "player-copy", "copy", "Copy stream URL for VLC"); b.Clicked() {
				c.WriteClipboard(a.playURL)
				a.notify("Stream URL copied — paste it into VLC or another player")
			}
		})
}

// playerControls is the transport under the video.
func (a *app) playerControls(c *ui.Context, p palette, full bool) {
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
	panel := ui.Column(c).Absolute().Left(16).Right(16).Bottom(bottom)
	if full {
		// The pointer resting on the controls keeps them up, rather than
		// letting them vanish under it.
		if _, _, over := panel.PointerPosition(); over {
			a.showPlayerChrome()
		}
	}
	panel.Padding(10, 14).Radius(14).
		Background(ui.RGBA(8, 8, 12, 0.86)).Border(1, ui.RGBA(255, 255, 255, 0.09)).
		Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.35)).Gap(6).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, clock(pos)).FontSize(10.5).TextColor(ui.Hex("#b8b8c4")).FontFeatures("tnum").Width(44).TextAlign(ui.End)
			slider := ui.Slider(c, &pos, 0, sliderMax).Grow(1).Label("Position")
			if slider.Changed() {
				a.seeking = true
				a.playerSeek = pos
				pl.Seek(time.Duration(pos * float64(time.Second)))
				a.seeking = false
			}
			ui.Text(c, clock(pl.Duration().Seconds())).FontSize(10.5).TextColor(ui.Hex("#b8b8c4")).FontFeatures("tnum").Width(44)
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if b := darkIcon(c, "player-rewind", "skip-back", fmt.Sprintf("Rewind %d seconds", playerSeekStep)); b.Clicked() {
				a.seekBy(-playerSeekStep)
			}
			if b := darkIcon(c, "player-play", playPauseIcon(pl.Playing()), playPauseLabel(pl.Playing())); b.Clicked() {
				if pl.Playing() {
					pl.Pause()
				} else {
					pl.Play()
				}
			}
			if b := darkIcon(c, "player-forward", "skip-forward", fmt.Sprintf("Fast forward %d seconds", playerSeekStep)); b.Clicked() {
				a.seekBy(playerSeekStep)
			}
			// Volume.
			ui.Icon(c, icons[volumeIcon(a.playerMuted, a.playerVolume)]).FontSize(15).TextColor(ui.Hex("#c8c8d2"))
			vol := a.playerVolume
			if ui.Slider(c, &vol, 0, 1).Width(84).Label("Volume").Changed() {
				a.playerVolume = vol
				a.playerMuted = vol == 0
				pl.SetVolume(vol).SetMuted(a.playerMuted)
			}
			ui.Spacer(c)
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
				ui.Text(c, strings.Join(stats, " · ")).FontSize(10).TextColor(ui.Hex("#8f8f9d")).SingleLine()
			}
			if b := darkIcon(c, "player-mode", "settings", "Playback mode"); b.Clicked() {
				a.modeOpen = true
			}
			if b := darkIcon(c, "player-full", "maximize", "Full screen"); b.Clicked() {
				a.win.ToggleFullScreen()
			}
			if b := darkIcon(c, "player-stop", "x", "Stop"); b.Clicked() {
				a.stopPlayer()
				a.goTo("dashboard")
			}
		})
		if !full {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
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
					if ui.Select(c, &sel, fileLabels).Width(250).Label("File").Changed() {
						for i, label := range fileLabels {
							if label == sel {
								a.switchFile(fileIndexes[i])
								break
							}
						}
					}
				}
				ui.Spacer(c)
				mode := playbackLabel(a.playbackMode)
				if ui.Select(c, &mode, playbackOptions()).Width(120).Label("Playback mode").Changed() {
					a.setPlaybackMode(playbackModeFromLabel(mode))
				}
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
func darkIcon(c *ui.Context, key, name, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(34, 34).Radius(9).Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.10))
	}
	if b.Pressed() {
		b.Background(ui.RGBA(255, 255, 255, 0.16))
	}
	b.Children(func() {
		ui.Icon(c, icons[name]).FontSize(17).TextColor(ui.Hex("#f0f0f5"))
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
}

// playerEmpty is the player before anything plays.
func (a *app) playerEmpty(c *ui.Context, p palette) {
	ui.Column(c).Fill().Center().Padding(32).Gap(14).Children(func() {
		ui.Box(c).Size(74, 74).Radius(22).Gradient(p.accent, p.accent2, 135).Center().Children(func() {
			ui.Icon(c, icons["play"]).FontSize(30).TextColor(p.onAccent)
		})
		ui.Text(c, "Nothing playing").FontSize(22).Bold().TextColor(p.text)
		ui.Text(c, "Pick a release from the dashboard, or resume one below. It plays while it downloads, and stays on disk if you keep it.").
			FontSize(12.5).TextColor(p.muted).MaxWidth(480).TextAlign(ui.Center).Wrap()
		if len(a.continueWatching) > 0 {
			sectionHeading(c, p, "Continue watching", "")
			ui.ScrollHorizontal(c).Children(func() {
				ui.Row(c).Gap(10).Children(func() {
					for i := range a.continueWatching {
						a.continueCard(c, p, a.continueWatching[i])
					}
				})
			})
		} else {
			if b := accentButton(c, p, "player-empty-browse", "home", "Browse the library"); b.Clicked() {
				a.goTo("dashboard")
			}
		}
	})
}

// playerLoadingView shows what the player is waiting for.
func (a *app) playerLoadingView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Center().Gap(12).Padding(40).Children(func() {
		ui.Spinner(c).FontSize(30).TextColor(p.accent2)
		ui.Text(c, a.playLoading).FontSize(14).TextColor(p.text)
		if a.playTorrent != nil {
			ui.Text(c, a.playTorrent.Title).FontSize(11).TextColor(p.faint).MaxWidth(520).TextAlign(ui.Center).Wrap()
		}
		if a.playStatus.Peers > 0 || a.playStatus.DownloadRate > 0 {
			ui.Textf(c, "%d peers · %s/s · %d seeders", a.playStatus.Peers, bytes(int64(a.playStatus.DownloadRate)), a.playStatus.Seeders).
				FontSize(10.5).TextColor(p.faint)
		}
		ui.Row(c).Gap(8).MarginY(6).Children(func() {
			if b := textButton(c, p, "pl-cancel", "x", "Cancel"); b.Clicked() {
				a.stopPlayer()
				a.goTo("dashboard")
			}
			if b := textButton(c, p, "pl-copy", "copy", "Copy stream URL"); b.Clicked() {
				if a.playTorrent != nil {
					c.WriteClipboard(a.stream.StreamURL(a.playTorrent.InfoHash, max(0, a.playFile)))
					a.notify("Stream URL copied")
				}
			}
		})
	})
}

// playerErrorView shows a playback error and ways around it.
func (a *app) playerErrorView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Center().Gap(12).Padding(40).Children(func() {
		ui.Box(c).Size(52, 52).Radius(16).Background(p.danger.Alpha(0.15)).Center().Children(func() {
			ui.Icon(c, icons["alert"]).FontSize(24).TextColor(p.danger)
		})
		ui.Text(c, "This stream would not play").FontSize(19).Bold().TextColor(p.text)
		ui.Text(c, a.playError).FontSize(11.5).TextColor(p.muted).MaxWidth(600).TextAlign(ui.Center).Wrap()
		ui.Text(c, "The original file is often MKV or HEVC. Install FFmpeg and Torre remuxes or converts it automatically, or copy the stream URL into VLC.").
			FontSize(11).TextColor(p.faint).MaxWidth(580).TextAlign(ui.Center).Wrap()
		ui.Row(c).Gap(8).MarginY(6).Children(func() {
			if b := accentButton(c, p, "pe-retry", "refresh", "Try direct"); b.Clicked() {
				a.playbackMode = stream.Direct
				a.playTorrentNow()
			}
			if b := textButton(c, p, "pe-copy", "copy", "Copy stream URL"); b.Clicked() {
				if a.playTorrent != nil {
					c.WriteClipboard(a.stream.StreamURL(a.playTorrent.InfoHash, max(0, a.playFile)))
					a.notify("Stream URL copied — paste it into VLC")
				}
			}
			if b := textButton(c, p, "pe-back", "arrow-left", "Back"); b.Clicked() {
				a.stopPlayer()
				a.goTo("dashboard")
			}
		})
	})
}
