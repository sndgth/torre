package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/torrents"
)

// downloadsPage is the download manager: progress, peers and files.
func (a *app) downloadsPage(c *ui.Context, p palette) {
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
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(22, 26, 30, 26).Gap(14).Children(func() {
				ui.Row(c).Gap(10).Children(func() {
					statCard(c, p, "Active", count(active), "downloading or paused", p.accent)
					statCard(c, p, "Down speed", bytes(int64(down))+"/s", "from all torrents", p.accent3)
					statCard(c, p, "Up speed", bytes(int64(up))+"/s", "shared with peers", p.success)
					statCard(c, p, "Completed", count(done), "kept in the library", ui.Hex("#a78bfa"))
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Segmented(c, &a.downloadTab, "Active", "Completed", "All").Width(280)
					ui.Spacer(c)
					ui.Textf(c, "%s in %s", count(len(a.downloads)), a.downloadDir).FontSize(10.5).TextColor(p.faint).SingleLine()
				})
				rows := a.filteredDownloads()
				if len(rows) == 0 {
					emptyState(c, p, "download", "No downloads yet", "Pick a release and press Download. Torre then shows every peer, piece and file while it fetches the media.", func() {
						if b := accentButton(c, p, "dl-empty-browse", "home", "Browse the library"); b.Clicked() {
							a.goTo("dashboard")
						}
					})
					return
				}
				ui.Row(c).Fill().Gap(14).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
						for _, d := range rows {
							a.downloadCard(c, p, d)
						}
					})
					if a.selectedDownload != "" && a.rowWidth > 1220 {
						a.downloadDetail(c, p)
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
func (a *app) downloadCard(c *ui.Context, p palette, d store.Download) {
	st := a.downloadStatuses[d.InfoHash]
	progress := st.Progress
	if d.State == "done" {
		progress = 1
	}
	selected := a.selectedDownload == d.InfoHash
	card := ui.ButtonBase(c.Key("dl-card-"+d.InfoHash)).Height(72).Radius(12).
		Border(1, p.border).Label(d.Name).Cursor(ui.CursorPointer)
	switch {
	case selected:
		card.Background(p.selection).BorderColor(p.accent.Alpha(0.5))
	case card.Hovered():
		card.Background(p.surface2)
	default:
		card.Background(p.surface)
	}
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
	clicked := card.Clicked()
	card.Children(func() {
		ui.Row(c).Fill().Padding(0, 14).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(4).Height(36).Radius(2).Background(col).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, d.Name).FontSize(12.5).Bold().TextColor(p.text).Grow(1).SingleLine().MinWidth(0)
					pill(c, state, col, col.Alpha(0.14))
				})
				ui.Progress(c, progress).Height(4).TextColor(col).Background(p.surface2)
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
				ui.Text(c, strings.Join(meta, " · ")).FontSize(10.5).TextColor(p.muted).SingleLine()
			})
			ui.Row(c).Gap(2).Shrink(0).Children(func() {
				if d.State == "paused" {
					if b := iconButton(c, p, "dl-resume-"+d.InfoHash, "play", "Resume"); b.Clicked() {
						a.resumeDownload(d)
					}
				} else if d.State != "done" {
					if b := iconButton(c, p, "dl-pause-"+d.InfoHash, "pause", "Pause"); b.Clicked() {
						a.pauseDownload(d)
					}
				}
				if b := iconButton(c, p, "dl-play-"+d.InfoHash, "play", "Play"); b.Clicked() {
					if t, err := a.store.Get(context.Background(), d.InfoHash); err == nil {
						a.playRelease(t)
					}
				}
				if d.State == "done" {
					if b := iconButton(c, p, "dl-folder-"+d.InfoHash, "folder", "Show in folder"); b.Clicked() {
						_ = openPath(d.Dir)
					}
				}
				if b := iconButton(c, p, "dl-remove-"+d.InfoHash, "trash", "Remove download"); b.Clicked() {
					a.askRemove(d.InfoHash)
				}
			})
		})
	})
	if clicked {
		a.selectedDownload = d.InfoHash
	}
}

// downloadDetail shows the selected download's peers and files.
func (a *app) downloadDetail(c *ui.Context, p palette) {
	d, ok := a.findDownload(a.selectedDownload)
	if !ok {
		return
	}
	st := a.downloadStatuses[d.InfoHash]
	a.downloadStatuses[d.InfoHash] = st
	tor, _ := a.store.Get(context.Background(), d.InfoHash)
	ui.Column(c).Width(390).Shrink(0).Gap(10).Children(func() {
		card := ui.Column(c).Padding(16, 16).Radius(14).Background(p.surface).Border(1, p.border).Gap(10)
		card.Children(func() {
			ui.Text(c, d.Name).FontSize(14).Bold().TextColor(p.text).Wrap()
			ui.Text(c, truncate(d.Dir, 52)).FontSize(10).TextColor(p.faint).Wrap()
			ui.Progress(c, st.Progress).Height(5).TextColor(p.accent).Background(p.surface2)
			ui.Row(c).Gap(16).Wrap().Children(func() {
				miniStat(c, p, "Downloaded", bytes(st.Completed))
				miniStat(c, p, "Remaining", bytes(max(0, st.Length-st.Completed)))
				miniStat(c, p, "Down", bytes(int64(st.DownloadRate))+"/s")
				miniStat(c, p, "Up", bytes(int64(st.UploadRate))+"/s")
				miniStat(c, p, "Seeders", fmt.Sprint(max(st.Seeders, tor.Seeders)))
				miniStat(c, p, "Peers", fmt.Sprint(st.Peers))
				miniStat(c, p, "Swarm", fmt.Sprint(st.TotalPeers))
				miniStat(c, p, "ETA", duration(st.ETA))
				miniStat(c, p, "Pieces", fmt.Sprintf("%d/%d", st.PiecesComplete, st.Pieces))
			})
			ui.Row(c).Gap(6).Children(func() {
				if d.State == "paused" {
					if b := accentButton(c, p, "dd-resume", "play", "Resume"); b.Clicked() {
						a.resumeDownload(d)
					}
				} else if d.State != "done" {
					if b := textButton(c, p, "dd-pause", "pause", "Pause"); b.Clicked() {
						a.pauseDownload(d)
					}
				}
				if b := textButton(c, p, "dd-folder", "folder", "Folder"); b.Clicked() {
					_ = openPath(d.Dir)
				}
				if b := textButton(c, p, "dd-remove", "trash", "Remove"); b.Clicked() {
					a.askRemove(d.InfoHash)
				}
			})
		})

		if len(st.Files) > 0 {
			card := ui.Column(c).Padding(14, 16).Radius(14).Background(p.surface).Border(1, p.border).Gap(8)
			card.Children(func() {
				ui.Text(c, "FILES").FontSize(9.5).Bold().LetterSpacing(1.2).TextColor(p.faint)
				for i, f := range st.Files {
					if i >= 8 {
						ui.Textf(c, "+ %d more files", len(st.Files)-8).FontSize(10).TextColor(p.faint)
						break
					}
					f := f
					ui.Column(c).Gap(3).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ic := "list"
							if media.IsVideo(f.Path) {
								ic = "film"
							}
							ui.Icon(c, icons[ic]).FontSize(11).TextColor(p.muted).Shrink(0)
							ui.Text(c, baseName(f.Path)).FontSize(10.5).TextColor(p.text).Grow(1).SingleLine()
							ui.Text(c, bytes(f.Size)).FontSize(9.5).TextColor(p.faint)
						})
						if f.Selected && f.Size > 0 {
							ui.Progress(c, float64(f.Completed)/float64(f.Size)).Height(2).TextColor(p.accent3).Background(p.surface2)
						}
					})
				}
			})
		}

		peers := a.downloadPeers[d.InfoHash]
		peersCard := ui.Column(c).Padding(14, 16).Radius(14).Background(p.surface).Border(1, p.border).Gap(8)
		peersCard.Children(func() {
			ui.Row(c).Children(func() {
				ui.Text(c, "PEERS").FontSize(9.5).Bold().LetterSpacing(1.2).TextColor(p.faint).Grow(1)
				ui.Textf(c, "%d connected", len(peers)).FontSize(10).TextColor(p.faint)
			})
			if len(peers) == 0 {
				ui.Text(c, "No peers connected. New peers appear as trackers and DHT answer.").FontSize(10.5).TextColor(p.muted).Wrap()
				return
			}
			cols := []ui.TableColumn{
				{Title: "Peer", MinWidth: 110},
				{Title: "Client", Width: 88},
				{Title: "Down", Width: 78, Align: ui.End},
				{Title: "Have", Width: 56, Align: ui.End},
			}
			a.peerList.Selected = nil
			ui.Table(c, &a.peerList, cols, len(peers), func(row, col int) {
				peer := peers[row]
				switch col {
				case 0:
					ui.Text(c, peer.Address).FontSize(10).TextColor(p.text).SingleLine()
				case 1:
					ui.Text(c, labelOf(peer.Client, "—")).FontSize(9.5).TextColor(p.muted).SingleLine()
				case 2:
					ui.Text(c, bytes(int64(peer.DownloadRate))+"/s").FontSize(9.5).TextColor(p.muted)
				case 3:
					ui.Text(c, percent(peer.Progress)).FontSize(9.5).TextColor(p.muted)
				}
			}).Height(180)
		})
	})
}

func miniStat(c *ui.Context, p palette, label, value string) {
	ui.Column(c).Gap(1).Width(76).Children(func() {
		ui.Text(c, label).FontSize(9).TextColor(p.faint).SingleLine()
		ui.Text(c, value).FontSize(11.5).Bold().TextColor(p.text).SingleLine()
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
		a.removeOpen = true
		return
	}
	a.removeDownload(hash, false)
}

// removeDownload stops a download and optionally deletes its files.
func (a *app) removeDownload(hash string, deleteData bool) {
	if err := a.engine.Remove(hash, deleteData); err != nil {
		a.notify("Could not remove the torrent: " + err.Error())
	}
	_ = a.store.SetDownload(context.Background(), hash, "", "", "")
	delete(a.downloadStatuses, hash)
	delete(a.downloadPeers, hash)
	if a.selectedDownload == hash {
		a.selectedDownload = ""
	}
	a.notify("Download removed")
	a.reload()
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
