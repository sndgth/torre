package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/torrents"
)

// downloadsPage is the download manager: progress, peers and files.
func (a *app) downloadsPage(p palette) {
	var active, done int
	var down, up float64
	for _, d := range a.downloads {
		if d.State == "done" {
			done++
		} else {
			active++
		}
		if st, ok := a.downloadStatuses[d.InfoHash]; ok {
			down += st.DownloadRate
			up += st.UploadRate
		}
	}
	if a.selectedDownload == "" && len(a.downloads) > 0 {
		a.selectedDownload = a.downloads[0].InfoHash
	}
	ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
		ui.ScrollView().Style(style.Grow(1)).Children(func() {
			ui.Column().Style(style.Padding(22, 26, 30, 26), style.Gap(14)).Children(func() {
				ui.Row().Style(style.Gap(10)).Children(func() {
					statCard(p, "Active", count(active), "downloading or paused", p.accent)
					statCard(p, "Down speed", bytes(int64(down))+"/s", "from all torrents", p.accent3)
					statCard(p, "Up speed", bytes(int64(up))+"/s", "shared with peers", p.success)
					statCard(p, "Completed", count(done), "kept in the library", style.Hex("#a78bfa"))
				})
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					tab := ui.NewSignal(a.downloadTab)
					ui.Segmented(tab, "Active", "Completed", "All").Style(style.Width(280)).OnChange(func() { a.downloadTab = tab.Peek() })
					ui.Spacer()
					ui.Textf("%s in %s", count(len(a.downloads)), a.downloadDir).Style(style.FontSize(10.5), style.TextColor(p.faint), style.SingleLine(true))
				})
				rows := a.filteredDownloads()
				if len(rows) == 0 {
					emptyState(p, "download", "No downloads yet", "Pick a release and press Download. Torre then shows every peer, piece and file while it fetches the media.", func() {
						b := accentButton(p, "dl-empty-browse", "home", "Browse the library")
						b.OnClick(func() {
							defer a.touch()
							a.goTo("dashboard")
						})
					})
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(14), style.Align(style.Start)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
						for _, d := range rows {
							a.downloadCard(p, d)
						}
					})
					if a.selectedDownload != "" && a.rowWidth > 1220 {
						a.downloadDetail(p)
					}
				})
			})
		})
	})
}

func (a *app) filteredDownloads() []store.Download {
	var out []store.Download
	for _, d := range a.downloads {
		switch a.downloadTab {
		case 0:
			if d.State == "done" {
				continue
			}
		case 1:
			if d.State != "done" {
				continue
			}
		}
		out = append(out, d)
	}
	return out
}

// downloadCard is one line of the download manager.
func (a *app) downloadCard(p palette, d store.Download) {
	st := a.downloadStatuses[d.InfoHash]
	progress := st.Progress
	if d.State == "done" {
		progress = 1
	}
	selected := a.selectedDownload == d.InfoHash
	cardAttrs := []style.Attr{style.Height(72), style.Radius(12), style.BorderWidth(1), style.Cursor(style.CursorPointer)}
	if selected {
		cardAttrs = append(cardAttrs, style.Background(p.selection), style.BorderColor(p.accent.Alpha(0.5)))
	} else {
		cardAttrs = append(cardAttrs, style.Background(p.surface), style.BorderColor(p.border), style.Hover(style.Background(p.surface2)))
	}
	card := ui.ButtonBase().Key("dl-card-" + d.InfoHash).Style(cardAttrs...).Label(d.Name)
	col := p.faint
	state := "Queued"
	switch d.State {
	case "downloading":
		col, state = p.accent, "Downloading"
	case "paused":
		col, state = p.warning, "Paused"
	case "done":
		col, state = p.success, "Completed"
	case "error":
		col, state = p.danger, "Error"
	}
	card.OnClick(func() { a.selectedDownload = d.InfoHash })
	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(4), style.Height(36), style.Radius(2), style.Background(col), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(d.Name).Style(style.FontSize(12.5), style.FontWeight(style.Bold), style.TextColor(p.text), style.Grow(1), style.SingleLine(true), style.MinWidth(0))
					pill(state, col, col.Alpha(0.14))
				})
				ui.ProgressBar(progress).Style(style.Height(4), style.TextColor(col), style.Background(p.surface2))
				meta := []string{percent(progress)}
				if st.Length > 0 {
					meta = append(meta, bytes(st.Completed)+" of "+bytes(st.Length))
				}
				if d.State != "done" {
					if st.DownloadRate > 0 {
						meta = append(meta, bytes(int64(st.DownloadRate))+"/s")
					}
					if st.ETA > 0 {
						meta = append(meta, "ETA "+duration(st.ETA))
					}
					meta = append(meta, fmt.Sprintf("%d peers · %d seeders", max(st.Peers, 0), max(st.Seeders, 0)))
				} else {
					meta = append(meta, bytes(d.Total)+" on disk")
				}
				ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(10.5), style.TextColor(p.muted), style.SingleLine(true))
			})
			ui.Row().Style(style.Gap(2), style.NoShrink(true)).Children(func() {
				var b ui.Element
				if d.State == "paused" {
					b = iconButton(p, "dl-resume-"+d.InfoHash, "play", "Resume")
					b.OnClick(func() {
						defer a.touch()
						a.resumeDownload(d)
					})
				} else if d.State != "done" {
					b = iconButton(p, "dl-pause-"+d.InfoHash, "pause", "Pause")
					b.OnClick(func() {
						defer a.touch()
						a.pauseDownload(d)
					})
				}
				b = iconButton(p, "dl-play-"+d.InfoHash, "play", "Play")
				b.OnClick(func() {
					defer a.touch()
					if t, err := a.store.Get(context.Background(), d.InfoHash); err == nil {
						a.playRelease(t)
					}
				})
				if d.State == "done" {
					b = iconButton(p, "dl-folder-"+d.InfoHash, "folder", "Show in folder")
					b.OnClick(func() {
						defer a.touch()
						_ = openPath(d.Dir)
					})
				}
				b = iconButton(p, "dl-remove-"+d.InfoHash, "trash", "Remove download")
				b.OnClick(func() {
					defer a.touch()
					a.askRemove(d.InfoHash)
				})
			})
		})
	})
}

// downloadDetail shows the selected download's peers and files.
func (a *app) downloadDetail(p palette) {
	d, ok := a.findDownload(a.selectedDownload)
	if !ok {
		return
	}
	st := a.downloadStatuses[d.InfoHash]
	a.downloadStatuses[d.InfoHash] = st
	tor, _ := a.store.Get(context.Background(), d.InfoHash)
	ui.Column().Style(style.Width(390), style.NoShrink(true), style.Gap(10)).Children(func() {
		card := ui.Column().Style(style.Padding(16, 16), style.Radius(14), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Gap(10))
		card.Children(func() {
			ui.Text(d.Name).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(p.text))
			ui.Text(truncate(d.Dir, 52)).Style(style.FontSize(10), style.TextColor(p.faint))
			ui.ProgressBar(st.Progress).Style(style.Height(5), style.TextColor(p.accent), style.Background(p.surface2))
			ui.Row().Style(style.Gap(16), style.Wrap(true)).Children(func() {
				miniStat(p, "Downloaded", bytes(st.Completed))
				miniStat(p, "Remaining", bytes(max(0, st.Length-st.Completed)))
				miniStat(p, "Down", bytes(int64(st.DownloadRate))+"/s")
				miniStat(p, "Up", bytes(int64(st.UploadRate))+"/s")
				miniStat(p, "Seeders", fmt.Sprint(max(st.Seeders, tor.Seeders)))
				miniStat(p, "Peers", fmt.Sprint(st.Peers))
				miniStat(p, "Swarm", fmt.Sprint(st.TotalPeers))
				miniStat(p, "ETA", duration(st.ETA))
				miniStat(p, "Pieces", fmt.Sprintf("%d/%d", st.PiecesComplete, st.Pieces))
			})
			ui.Row().Style(style.Gap(6)).Children(func() {
				var b ui.Element
				if d.State == "paused" {
					b := accentButton(p, "dd-resume", "play", "Resume")
					b.OnClick(func() {
						defer a.touch()
						a.resumeDownload(d)
					})
				} else if d.State != "done" {
					b = textButton(p, "dd-pause", "pause", "Pause")
					b.OnClick(func() {
						defer a.touch()
						a.pauseDownload(d)
					})
				}
				b = textButton(p, "dd-folder", "folder", "Folder")
				b.OnClick(func() {
					defer a.touch()
					_ = openPath(d.Dir)
				})
				b = textButton(p, "dd-remove", "trash", "Remove")
				b.OnClick(func() {
					defer a.touch()
					a.askRemove(d.InfoHash)
				})
			})
		})

		if len(st.Files) > 0 {
			card := ui.Column().Style(style.Padding(14, 16), style.Radius(14), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Gap(8))
			card.Children(func() {
				ui.Text("FILES").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1.2), style.TextColor(p.faint))
				for i, f := range st.Files {
					if i >= 8 {
						ui.Textf("+ %d more files", len(st.Files)-8).Style(style.FontSize(10), style.TextColor(p.faint))
						break
					}
					f := f
					ui.Column().Style(style.Gap(3)).Children(func() {
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							ic := "list"
							if media.IsVideo(f.Path) {
								ic = "film"
							}
							ui.Icon(icons[ic]).Style(style.FontSize(11), style.TextColor(p.muted), style.NoShrink(true))
							ui.Text(baseName(f.Path)).Style(style.FontSize(10.5), style.TextColor(p.text), style.Grow(1), style.SingleLine(true))
							ui.Text(bytes(f.Size)).Style(style.FontSize(9.5), style.TextColor(p.faint))
						})
						if f.Selected && f.Size > 0 {
							ui.ProgressBar(float64(f.Completed)/float64(f.Size)).Style(style.Height(2), style.TextColor(p.accent3), style.Background(p.surface2))
						}
					})
				}
			})
		}

		peers := a.downloadPeers[d.InfoHash]
		peersCard := ui.Column().Style(style.Padding(14, 16), style.Radius(14), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Gap(8))
		peersCard.Children(func() {
			ui.Row().Children(func() {
				ui.Text("PEERS").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1.2), style.TextColor(p.faint), style.Grow(1))
				ui.Textf("%d connected", len(peers)).Style(style.FontSize(10), style.TextColor(p.faint))
			})
			if len(peers) == 0 {
				ui.Text("No peers connected. New peers appear as trackers and DHT answer.").Style(style.FontSize(10.5), style.TextColor(p.muted))
				return
			}
			ui.ScrollView().Style(style.Height(180)).Children(func() {
				ui.Column().Style(style.Gap(2)).Children(func() {
					for _, peer := range peers {
						ui.Row().Style(style.Gap(8), style.Padding(4, 6), style.Radius(6)).Children(func() {
							ui.Text(peer.Address).Style(style.FontSize(10), style.TextColor(p.text), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
							ui.Text(labelOf(peer.Client, "—")).Style(style.FontSize(9.5), style.TextColor(p.muted), style.Width(88), style.SingleLine(true))
							ui.Text(bytes(int64(peer.DownloadRate))+"/s").Style(style.FontSize(9.5), style.TextColor(p.muted), style.Width(78), style.TextAlign(style.End))
							ui.Text(percent(peer.Progress)).Style(style.FontSize(9.5), style.TextColor(p.muted), style.Width(56), style.TextAlign(style.End))
						})
					}
				})
			})
		})
	})
}

func miniStat(p palette, label, value string) {
	ui.Column().Style(style.Gap(1), style.Width(76)).Children(func() {
		ui.Text(label).Style(style.FontSize(9), style.TextColor(p.faint), style.SingleLine(true))
		ui.Text(value).Style(style.FontSize(11.5), style.FontWeight(style.Bold), style.TextColor(p.text), style.SingleLine(true))
	})
}

func (a *app) findDownload(hash string) (store.Download, bool) {
	for _, d := range a.downloads {
		if d.InfoHash == hash {
			return d, true
		}
	}
	return store.Download{}, false
}

func filesFromSession(files []torrents.File) []store.File {
	out := make([]store.File, 0, len(files))
	for _, f := range files {
		out = append(out, store.File{Index: f.Index, Path: f.Path, Size: f.Size, Selected: f.Selected})
	}
	return out
}

// askRemove asks before removing a download.
func (a *app) askRemove(hash string) {
	if a.confirmRemove {
		a.removeHash = hash
		a.removeData = false
		a.removeDataSig.Set(false)
		a.removeOpen = true
		return
	}
	a.removeDownload(hash, false)
}

// removeDownload stops a download and optionally deletes its files.
func (a *app) removeDownload(hash string, deleteData bool) {
	dir := a.downloadDirFor(hash)
	var freed int64
	if deleteData && dir != "" {
		freed = dirSize(dir)
	}
	if err := a.engine.Remove(hash, dir, deleteData); err != nil {
		a.notify("Could not remove the download: " + err.Error())
		if deleteData {
			// Keep the entry: removing it would hide the files left on disk.
			a.reload()
			return
		}
	}
	_ = a.store.SetDownload(context.Background(), hash, "", "", "")
	delete(a.downloadStatuses, hash)
	delete(a.downloadPeers, hash)
	if a.selectedDownload == hash {
		a.selectedDownload = ""
	}
	switch {
	case !deleteData:
		a.notify("Download removed · the files are still on disk")
	case freed > 0:
		a.notify("Download and " + bytes(freed) + " of files deleted")
	default:
		a.notify("Download removed · no files were found on disk")
	}
	a.reload()
}

// downloadDirFor is the folder a download wrote its files to. The folder
// recorded when the download started wins, so a download from an earlier run
// still deletes the right files; otherwise it is what the engine would name
// the folder for this torrent today.
func (a *app) downloadDirFor(hash string) string {
	if d, ok := a.findDownload(hash); ok && d.Dir != "" {
		return d.Dir
	}
	if t, err := a.store.Get(context.Background(), hash); err == nil && t.Name != "" {
		return a.engine.DirFor(t.Name, hash)
	}
	return ""
}

// pauseDownload pauses an active download.
func (a *app) pauseDownload(d store.Download) {
	if s := a.engine.Get(d.InfoHash); s != nil {
		s.Pause()
	}
	_ = a.store.SetDownload(context.Background(), d.InfoHash, d.Dir, "paused", "")
	a.reload()
}

// resumeDownload resumes a paused download.
func (a *app) resumeDownload(d store.Download) {
	if s := a.engine.Get(d.InfoHash); s != nil {
		s.Resume()
		s.DownloadAll()
	} else {
		if t, err := a.store.Get(context.Background(), d.InfoHash); err == nil {
			go a.startDownload(t, true)
		}
	}
	_ = a.store.SetDownload(context.Background(), d.InfoHash, d.Dir, "downloading", "")
	a.reload()
}
