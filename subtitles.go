package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/stream"
	"github.com/torre/app/internal/subs"
	"github.com/torre/app/internal/torrents"
)

// subtitleTrack is one subtitle the player can show: a file that came with
// the torrent, a track embedded in the video, or a file the user imported.
type subtitleTrack struct {
	id          string
	label       string
	language    string
	source      string // "file", "embedded" or "imported"
	detail      string
	name        string // the name Parse uses to pick a parser
	fileIndex   int    // file in the torrent, for source "file"
	streamIndex int    // stream in the container, for source "embedded"
	cues        []subs.Cue
	loaded      bool
	loading     bool
	err         string
}

// resetSubtitles clears the tracks of the previous video and stops the
// subtitle work that video still has running.
func (a *app) resetSubtitles() {
	a.subtitleGen++
	if a.subtitleCancel != nil {
		a.subtitleCancel()
	}
	a.subtitleLoad = nil
	a.subtitleCtx, a.subtitleCancel = context.WithCancel(context.Background())
	a.subtitleTracks = nil
	a.subtitleActive = -1
	a.subtitleOffset = 0
	a.subtitleErrOnce = false
	a.subtitleProbeDone = false
	a.subtitleProbeNote = ""
}

// subtitleErrOnce remembers that a load already reported its error, so a
// retry does not toast the same message twice.
func (a *app) reportSubtitleError(err error) {
	if a.subtitleErrOnce {
		return
	}
	a.subtitleErrOnce = true
	a.notify("Subtitles: " + err.Error())
}

// loadSubtitleFiles lists the subtitle files that came with the torrent.
func (a *app) loadSubtitleFiles(files []torrents.File, video int) {
	for _, f := range files {
		if f.Index == video || !media.IsSubtitle(f.Path) || strings.EqualFold(path.Ext(f.Path), ".idx") {
			continue
		}
		code, lang := subs.DetectLanguage(f.Path)
		label := lang
		if label == "" {
			label = strings.TrimSuffix(path.Base(f.Path), path.Ext(f.Path))
		}
		label = subtitleLabelFlags(path.Base(f.Path), label)
		a.subtitleTracks = append(a.subtitleTracks, subtitleTrack{
			id:        fmt.Sprintf("file:%d", f.Index),
			label:     label,
			language:  code,
			source:    "file",
			detail:    f.Path,
			name:      f.Path,
			fileIndex: f.Index,
		})
	}
	a.autoSelectSubtitle()
}

// autoSelectSubtitle turns on the first English sidecar, the way the
// release's own subtitle file is meant to be used. Embedded tracks are not
// picked automatically: extracting one can take a while.
func (a *app) autoSelectSubtitle() {
	if a.subtitleActive >= 0 {
		return
	}
	fallback, files := -1, 0
	for i, tr := range a.subtitleTracks {
		if tr.source != "file" {
			continue
		}
		files++
		if tr.language != "en" {
			continue
		}
		lower := strings.ToLower(tr.label)
		if !strings.Contains(lower, "forced") && !strings.Contains(lower, "sdh") {
			a.selectSubtitle(i)
			return
		}
		if fallback < 0 {
			fallback = i
		}
	}
	if fallback >= 0 {
		a.selectSubtitle(fallback)
		return
	}
	// A lone subtitle file with no language in its name is still the
	// release's subtitle, so use it.
	if files == 1 {
		for i, tr := range a.subtitleTracks {
			if tr.source == "file" {
				a.selectSubtitle(i)
				return
			}
		}
	}
}

// probeEmbeddedSubtitles asks FFprobe for the subtitle tracks inside the
// video and adds them to the menu. A probe that fails is retried once after
// a pause: the torrent may still be fetching the parts FFprobe needs.
func (a *app) probeEmbeddedSubtitles(ctx context.Context, gen int, input string) {
	for attempt := 0; ; attempt++ {
		probeCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		streams, err := a.stream.ProbeSubtitleStreams(probeCtx, input)
		cancel()
		if err == nil {
			if len(streams) > 0 {
				a.addEmbeddedTracks(gen, streams)
			} else {
				a.finishSubtitleProbe(gen)
			}
			return
		}
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, stream.ErrFFprobeMissing) {
			a.setSubtitleProbeNote(gen, "Embedded subtitle tracks need FFmpeg, which was not found.")
			return
		}
		if attempt >= 1 {
			a.setSubtitleProbeNote(gen, "Could not read the embedded subtitle tracks: "+err.Error())
			return
		}
		select {
		case <-time.After(20 * time.Second):
		case <-ctx.Done():
			return
		}
	}
}

// addEmbeddedTracks adds the tracks a probe found to the subtitle menu.
func (a *app) addEmbeddedTracks(gen int, streams []stream.SubtitleStream) {
	a.win.Update(func() {
		if gen != a.playGen {
			return
		}
		a.subtitleProbeDone = true
		a.subtitleProbeNote = ""
		for _, st := range streams {
			id := fmt.Sprintf("embed:%d", st.Index)
			seen := false
			for _, tr := range a.subtitleTracks {
				if tr.id == id {
					seen = true
					break
				}
			}
			if seen {
				continue
			}
			lang := subs.LanguageLabel(st.Language)
			label := lang
			if label == "" {
				label = strings.TrimSpace(st.Title)
			}
			if label == "" {
				label = fmt.Sprintf("Embedded track %d", st.Index)
			}
			detail := st.Codec
			if detail == "" {
				detail = "embedded"
			}
			if st.Forced {
				detail += " · forced"
			}
			if st.Default {
				detail += " · default"
			}
			a.subtitleTracks = append(a.subtitleTracks, subtitleTrack{
				id:          id,
				label:       label,
				language:    strings.ToLower(st.Language),
				source:      "embedded",
				detail:      detail,
				name:        "embedded.srt",
				streamIndex: st.Index,
			})
		}
	})
}

// finishSubtitleProbe records that the embedded-track listing ended, even
// when the video has no subtitle tracks.
func (a *app) finishSubtitleProbe(gen int) {
	a.win.Update(func() {
		if gen != a.playGen {
			return
		}
		a.subtitleProbeDone = true
	})
}

// setSubtitleProbeNote remembers why no embedded track could be listed, so
// the subtitle menu can explain the empty list.
func (a *app) setSubtitleProbeNote(gen int, note string) {
	a.win.Update(func() {
		if gen != a.playGen {
			return
		}
		a.subtitleProbeDone = true
		a.subtitleProbeNote = note
	})
}

// selectSubtitle turns a track on, loading it the first time it is used.
// A negative index turns subtitles off.
func (a *app) selectSubtitle(index int) {
	if index < 0 || index >= len(a.subtitleTracks) {
		a.subtitleActive = -1
		return
	}
	a.subtitleActive = index
	tr := a.subtitleTracks[index]
	if tr.loaded || tr.loading {
		return
	}
	a.subtitleTracks[index].err = ""
	a.subtitleTracks[index].loading = true
	// Capture what the loader needs here, on the UI thread, so a video
	// change while it runs cannot mix two torrents.
	gen := a.playGen
	sess := a.playSession
	base := a.subtitleCtx
	if base == nil {
		base = context.Background()
	}
	// Picking another track abandons the extraction of the previous one.
	if a.subtitleLoad != nil {
		a.subtitleLoad()
	}
	ctx, cancel := context.WithCancel(base)
	a.subtitleLoad = cancel
	var input string
	if a.playTorrent != nil && a.playFile >= 0 {
		input = a.stream.StreamURL(a.playTorrent.InfoHash, a.playFile)
	}
	if tr.source == "embedded" {
		// Extracting a track demuxes the whole video: over a torrent that
		// means the rest of the file has to arrive first.
		a.notify("Extracting the embedded subtitle track — this can take a while on a torrent")
	}
	go func() {
		defer cancel()
		var cues []subs.Cue
		var err error
		switch tr.source {
		case "file":
			if sess == nil {
				err = fmt.Errorf("the torrent is not open")
				break
			}
			var data []byte
			data, err = sess.ReadFile(ctx, tr.fileIndex, 32<<20)
			if err == nil {
				cues, err = subs.Parse(tr.name, data)
			}
		case "embedded":
			if input == "" {
				err = fmt.Errorf("the video is not open")
				break
			}
			var data []byte
			data, err = a.stream.ExtractSubtitleStream(ctx, input, tr.streamIndex)
			if err == nil {
				cues, err = subs.Parse(tr.name, data)
			}
		case "imported":
			var data []byte
			data, err = readSubtitleFile(tr.detail, 32<<20)
			if err == nil {
				cues, err = subs.Parse(tr.name, data)
			}
		default:
			err = fmt.Errorf("unknown subtitle source %q", tr.source)
		}
		a.win.Update(func() {
			if gen != a.playGen || index >= len(a.subtitleTracks) || a.subtitleTracks[index].id != tr.id {
				return
			}
			a.subtitleTracks[index].loading = false
			if err != nil {
				if errors.Is(err, context.Canceled) {
					// Another track was picked while this one was loading.
					return
				}
				a.subtitleTracks[index].err = err.Error()
				if a.subtitleActive == index {
					a.subtitleActive = -1
				}
				a.reportSubtitleError(err)
				return
			}
			a.subtitleTracks[index].cues = cues
			a.subtitleTracks[index].loaded = true
		})
	}()
}

// toggleSubtitles is the C shortcut: off when a track shows, otherwise the
// first usable track, or the menu when there is none.
func (a *app) toggleSubtitles() {
	if a.subtitleActive >= 0 {
		a.subtitleActive = -1
		return
	}
	for i, tr := range a.subtitleTracks {
		if tr.loaded && tr.err == "" {
			a.subtitleActive = i
			return
		}
	}
	for i, tr := range a.subtitleTracks {
		if tr.err == "" {
			a.selectSubtitle(i)
			return
		}
	}
	a.subtitleOpen = true
	a.notify("No subtitles found — import a subtitle file from this menu")
}

func (a *app) nudgeSubtitleOffset(delta float64) {
	a.subtitleOffset = max(-60, min(60, a.subtitleOffset+delta))
}

func (a *app) setSubtitleSize(size float64) {
	before := fmt.Sprintf("%.0f", a.subtitleSize)
	a.subtitleSize = max(12, min(48, size))
	if after := fmt.Sprintf("%.0f", a.subtitleSize); after != before {
		a.saveSetting("subtitle_size", after)
	}
}

// subtitleCuesAt returns the cues shown at the player's position, with the
// user's delay applied.
func (a *app) subtitleCuesAt(pl *ui.VideoPlayer) []subs.Cue {
	if pl == nil || a.subtitleActive < 0 || a.subtitleActive >= len(a.subtitleTracks) {
		return nil
	}
	tr := a.subtitleTracks[a.subtitleActive]
	if !tr.loaded || tr.loading || len(tr.cues) == 0 {
		return nil
	}
	pos := pl.Position() - time.Duration(a.subtitleOffset*float64(time.Second))
	return subs.At(tr.cues, pos)
}

// subtitleOverlay draws the caption above the video. The controls panel
// needs room when it shows, so the caption sits higher then.
func (a *app) subtitleOverlay(pl *ui.VideoPlayer, full, chrome bool) {
	// The player's position moves between the second-by-second ticks. While
	// a track is on, ask for frames so a caption starts when it should.
	if pl != nil && a.subtitleActive >= 0 && a.subtitleActive < len(a.subtitleTracks) && pl.Playing() {
		// The window already draws every frame with this view.
	}
	cues := a.subtitleCuesAt(pl)
	if len(cues) == 0 {
		return
	}
	bottom := float32(72)
	if !full || chrome {
		bottom = 142
	}
	size := float32(a.subtitleSize)
	ui.Column().Style(s.Position(s.Absolute), s.Left(20), s.Right(20), s.Bottom(bottom), s.Align(s.Center), s.Gap(4)).Children(func() {
		for _, cue := range cues {
			for _, line := range strings.Split(cue.Text, "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				ui.Box().Style(s.Padding(3, 9), s.Radius(5), s.Background(s.RGBA(0, 0, 0, 0.58))).Children(func() {
					ui.Text(line).Style(s.FontSize(size), s.TextColor(s.Hex("#ffffff")), s.TextAlign(s.Center), s.MaxWidth(880), ui.TextShadow(0, 2, 3, s.RGBA(0, 0, 0, 0.9)))
				})
			}
		}
	})
}

// subtitleButton is the CC control. It stays lit while a track is on.
func (a *app) subtitleButton() ui.Element {
	label := "Subtitles"
	if a.subtitleActive >= 0 && a.subtitleActive < len(a.subtitleTracks) {
		label = "Subtitles: " + a.subtitleTracks[a.subtitleActive].label
	}
	b := darkIcon("player-subs", "captions", label)
	if a.subtitleActive >= 0 {
		b.Style(s.Background(s.RGBA(255, 255, 255, 0.16)))
	}
	return b
}

// subtitlesModal is the subtitle menu over the player.
func (a *app) subtitlesModal(p palette) {
	if !a.subtitleOpen {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.55)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(560), s.Padding(20, 22), s.Radius(12), s.Background(p.raised), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: s.RGBA(0, 0, 0, 0.35)}), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(style.Width(32), style.Height(32)).Style(s.Radius(8), s.Background(p.accent.Alpha(0.15)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(icons["captions"]).Style(s.FontSize(16), s.TextColor(p.accent2))
				})
				ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
					ui.Text("Subtitles").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(p.text))
					ui.Text("Tracks found in the torrent, embedded in the video, or imported from a file.").Style(s.FontSize(11), s.TextColor(p.muted))
				})
			})
			listHeight := float32(52 * (len(a.subtitleTracks) + 1))
			if listHeight > 286 {
				listHeight = 286
			}
			if listHeight < 92 {
				listHeight = 92
			}
			ui.ScrollView().Style(s.Height(listHeight)).Children(func() {
				ui.Column().Style(s.Gap(5)).Children(func() {
					a.subtitleChoice(p, -1)
					for i := range a.subtitleTracks {
						a.subtitleChoice(p, i)
					}
				})
			})
			if len(a.subtitleTracks) == 0 {
				switch {
				case a.subtitleProbeNote != "":
					ui.Text(a.subtitleProbeNote).Style(s.FontSize(11), s.TextColor(p.danger))
				case !a.subtitleProbeDone:
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Spinner().Style(s.FontSize(13), s.TextColor(p.accent2))
						ui.Text("Looking for subtitle tracks embedded in the video…").
							Style(s.FontSize(11), s.TextColor(p.muted))
					})
				default:
					ui.Text("No subtitle tracks found yet. Import a .srt, .vtt, .ass, .ssa or .sub file below.").
						Style(s.FontSize(11), s.TextColor(p.faint))
				}
			} else if a.subtitleProbeNote != "" {
				ui.Text(a.subtitleProbeNote).Style(s.FontSize(10.5), s.TextColor(p.faint))
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				var b ui.Element
				ui.Text("Delay").Style(s.FontSize(11), s.TextColor(p.muted), s.Width(46))
				b = textButton(p, "sub-earlier", "skip-back", "Earlier")
				b.OnClick(func() {
					defer a.touch()
					a.nudgeSubtitleOffset(-0.5)
					a.showPlayerChrome()
				})
				ui.Text(subtitleOffsetLabel(a.subtitleOffset)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(p.text), s.Width(58), s.TextAlign(s.Center), s.FontFeatures("tnum"))
				b = textButton(p, "sub-later", "skip-forward", "Later")
				b.OnClick(func() {
					defer a.touch()
					a.nudgeSubtitleOffset(0.5)
					a.showPlayerChrome()
				})
				b = textButton(p, "sub-reset", "refresh", "Reset")
				b.OnClick(func() {
					defer a.touch()
					a.subtitleOffset = 0
				})
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("Text size").Style(s.FontSize(11), s.TextColor(p.muted), s.Width(58))
				size := ui.NewSignal(a.subtitleSize)
				ui.Slider(size, 12, 48).OnChange(func() { a.setSubtitleSize(size.Peek()) }).Style(s.Width(180)).Label("Subtitle text size")
				ui.Textf("%.0f", a.subtitleSize).Style(s.FontSize(10.5), s.TextColor(p.faint), s.Width(20), s.FontFeatures("tnum"))
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				var b ui.Element
				b = textButton(p, "sub-import", "upload", "Import subtitle file…")
				b.OnClick(func() {
					defer a.touch()
					a.importSubtitles()
				})
				ui.Spacer()
				b = accentButton(p, "sub-close", "check", "Done")
				b.OnClick(func() {
					defer a.touch()
					a.subtitleOpen = false
				})
			})
		})
	})
}

// subtitleChoice is one radio row of the subtitle menu.
func (a *app) subtitleChoice(p palette, index int) {
	on := a.subtitleActive == index
	label, detail := "Off", "Hide subtitles"
	if index >= 0 && index < len(a.subtitleTracks) {
		tr := a.subtitleTracks[index]
		label = tr.label
		switch {
		case tr.loading:
			if tr.source == "embedded" {
				detail = "Extracting from the video…"
			} else {
				detail = "Loading…"
			}
		case tr.err != "":
			detail = tr.err
		default:
			detail = tr.detail
		}
	}
	attrs := []style.Attr{s.Padding(9, 11), s.Radius(10), s.Gap(10), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.BorderWidth(1)}
	if on {
		attrs = append(attrs, s.Background(p.selection), s.BorderColor(p.accent.Alpha(0.5)))
	} else {
		attrs = append(attrs, s.BorderColor(p.border), s.Hover(s.Background(p.hover)))
	}
	b := ui.ButtonBase().Key(fmt.Sprintf("sub-track-%d", index)).Style(attrs...).Label("Subtitles: " + label)
	b.Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Box().Style(style.Width(18), style.Height(18)).Style(s.Radius(9), s.BorderWidth(1), s.BorderColor(map[bool]s.Color{true: p.accent, false: p.border}[on]), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if on {
					dot(p.accent, 8)
				}
			})
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(p.text), s.SingleLine(true))
					if index >= 0 && index < len(a.subtitleTracks) && a.subtitleTracks[index].source != "" {
						uri := map[string]string{"file": "FILE", "embedded": "EMBEDDED", "imported": "IMPORTED"}[a.subtitleTracks[index].source]
						if uri != "" {
							pill(uri, p.accent3, p.accent3.Alpha(0.16))
						}
					}
				})
				ink := p.muted
				if index >= 0 && index < len(a.subtitleTracks) && a.subtitleTracks[index].err != "" {
					ink = p.danger
				}
				ui.Text(detail).Style(s.FontSize(10.5), s.TextColor(ink), s.SingleLine(true))
			})
			if index >= 0 && index < len(a.subtitleTracks) && a.subtitleTracks[index].loading {
				ui.Spinner().Style(s.FontSize(13), s.TextColor(p.accent2))
			}
		})
	})
	b.OnClick(func() {
		defer a.touch()
		if index < 0 {
			a.subtitleActive = -1
		} else {
			a.selectSubtitle(index)
		}
		a.showPlayerChrome()
	})
}

// importSubtitles lets the user pick subtitle files and adds them to the
// menu. Parsing runs off the UI thread; the dialog itself blocks, like the
// app's other open dialogs.
func (a *app) importSubtitles() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.dialogParent(),
		Title:  "Import subtitles",
		Filters: []mygo.FileFilter{
			{Name: "Subtitles", Extensions: []string{"srt", "vtt", "ass", "ssa", "sub", "txt"}},
			{Name: "All files", Extensions: []string{"*"}},
		},
		Multiple: true,
	})
	if err != nil {
		a.notify("Could not open the file picker: " + err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	gen := a.playGen
	go func() {
		type result struct {
			name string
			cues []subs.Cue
			err  error
		}
		results := make([]result, 0, len(paths))
		for _, file := range paths {
			data, err := readSubtitleFile(file, 32<<20)
			if err != nil {
				results = append(results, result{name: file, err: err})
				continue
			}
			cues, err := subs.Parse(file, data)
			results = append(results, result{name: file, cues: cues, err: err})
		}
		a.win.Update(func() {
			if gen != a.playGen {
				return
			}
			added, first, firstErr := 0, -1, error(nil)
			for _, r := range results {
				if r.err != nil {
					if firstErr == nil {
						firstErr = r.err
					}
					continue
				}
				code, lang := subs.DetectLanguage(r.name)
				label := lang
				if label == "" {
					label = strings.TrimSuffix(path.Base(r.name), path.Ext(r.name))
				}
				label = subtitleLabelFlags(path.Base(r.name), label)
				a.subtitleTracks = append(a.subtitleTracks, subtitleTrack{
					id:       fmt.Sprintf("imported:%d:%d", a.subtitleGen, len(a.subtitleTracks)),
					label:    label,
					language: code,
					source:   "imported",
					detail:   r.name,
					name:     r.name,
					cues:     r.cues,
					loaded:   true,
				})
				if first < 0 {
					first = len(a.subtitleTracks) - 1
				}
				added++
			}
			if added > 0 {
				a.selectSubtitle(first)
				a.notify(fmt.Sprintf("Imported %d subtitle file(s)", added))
			} else if firstErr != nil {
				a.notify("Could not import the subtitle: " + firstErr.Error())
			}
		})
	}()
}

func readSubtitleFile(name string, max int64) ([]byte, error) {
	st, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s is a folder", path.Base(name))
	}
	if st.Size() > max {
		return nil, fmt.Errorf("%s is too large for a subtitle file", path.Base(name))
	}
	return os.ReadFile(name)
}

// subtitleLabelFlags adds the markers the file name carries to its label.
func subtitleLabelFlags(name, label string) string {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "forced") {
		return label + " (forced)"
	}
	if strings.Contains(lower, "sdh") || strings.Contains(lower, "hearing impaired") {
		return label + " (SDH)"
	}
	return label
}

func subtitleOffsetLabel(offset float64) string {
	if offset == 0 {
		return "0.0s"
	}
	return fmt.Sprintf("%+.1fs", offset)
}
