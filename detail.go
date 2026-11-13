package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/torrents"
)

// detailPanel shows the chosen release.
func (a *app) detailPanel(c *ui.Context, p palette) {
	if a.selectedIndex < 0 || a.selectedIndex >= len(a.torrents) {
		return
	}
	t := a.torrents[a.selectedIndex]
	files, _ := a.store.Files(context.Background(), t.InfoHash)
	ui.Column(c).Width(352).Shrink(0).FillHeight().Background(p.sidebar).
		BorderWidth(0, 0, 0, 1).BorderColor(p.border).Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(20, 20, 26, 20).Gap(15).Children(func() {
				a.detailHeader(c, p, t)
				a.detailActions(c, p, t)
				a.detailAvailability(c, p, t)
				a.detailFields(c, p, t)
				a.detailFiles(c, p, t, files)
				a.detailMagnet(c, p, t)
			})
		})
	})
}

func (a *app) detailHeader(c *ui.Context, p palette, t store.Torrent) {
	kind := p.accent3
	label := "SHOW"
	if t.Kind == media.Movie {
		kind = ui.Hex("#a78bfa")
		label = "MOVIE"
	}
	ui.Column(c).Gap(7).Children(func() {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			pill(c, label, kind, kind.Alpha(0.16))
			if t.Quality != "" {
				pill(c, t.Quality, p.text, p.surface2)
			}
			if t.Codec != "" {
				pill(c, t.Codec, p.muted, p.surface2)
			}
			if t.DownloadState == "done" {
				pill(c, "ON DISK", p.success, p.success.Alpha(0.15))
			}
		})
		ui.Text(c, t.Title).FontSize(19).Bold().TextColor(p.text).Wrap()
		if sub := t.Info().Subtitle(); sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(p.muted)
		}
		ui.Text(c, t.Name).FontSize(10.5).TextColor(p.faint).Wrap()
	})
}

func (a *app) detailActions(c *ui.Context, p palette, t store.Torrent) {
	label := "Play"
	if t.PlayPosition > 3 {
		label = "Resume " + clock(t.PlayPosition)
	}
	ui.Row(c).Gap(8).Children(func() {
		if b := accentButton(c, p, "detail-play", "play", label); b.Clicked() {
			a.playRelease(t)
		}
		if b := textButton(c, p, "detail-dl", "download", downloadLabel(t)); b.Clicked() {
			switch t.DownloadState {
			case "downloading", "queued", "paused":
				a.selectedDownload = t.InfoHash
				a.goTo("downloads")
			case "done":
				_ = openPath(t.DownloadDir)
			default:
				a.downloadTorrent(t)
			}
		}
		if b := iconButton(c, p, "detail-heart", "heart", watchLabel(t.Watchlisted)); b.Clicked() {
			go a.toggleWatchlist(t)
		}

	})
	if t.PlayPosition > 0 && t.PlayDuration > 0 {
		ui.Column(c).Gap(4).Children(func() {
			ui.Progress(c, t.PlayPosition/t.PlayDuration).Height(4).TextColor(p.accent).Background(p.surface2)
			ui.Textf(c, "Watched to %s of %s", clock(t.PlayPosition), clock(t.PlayDuration)).FontSize(10).TextColor(p.faint)
		})
	}
	if t.DownloadState != "" && t.DownloadState != "done" {
		st, ok := a.downloadStatuses[t.InfoHash]
		if !ok {
			ui.Text(c, "Download queued. See Downloads for peers and files.").FontSize(11).TextColor(p.muted)
		} else {
			ui.Column(c).Gap(4).Children(func() {
				ui.Progress(c, st.Progress).Height(5).TextColor(p.accent).Background(p.surface2)
				ui.Textf(c, "%s of %s · %s/s · %d peers", percent(st.Progress), bytes(st.Length), bytes(int64(st.DownloadRate)), st.Peers).
					FontSize(10.5).TextColor(p.muted)
			})
		}
	}
}

func (a *app) detailAvailability(c *ui.Context, p palette, t store.Torrent) {
	col := healthColor(p, t.Seeders)
	ui.Column(c).Padding(12, 14).Radius(12).Background(p.surface).Border(1, p.border).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			dot(c, col, 8)
			ui.Text(c, availability(t.Seeders)).FontSize(12).Bold().TextColor(col).Grow(1)
			ui.Text(c, fmt.Sprintf("%d/%d", t.Seeders, t.Leechers)).FontSize(11).TextColor(p.muted)
		})
		ui.Row(c).Height(5).Radius(3).Background(p.surface2).Clip().Children(func() {
			ui.Box(c).Height(5).WidthPercent(swarmWidth(t.Seeders, t.Leechers)).Radius(3).Background(col)
		})
		ui.Textf(c, "%d seeders · %d leechers · %s", t.Seeders, t.Leechers, bytes(t.Size)).FontSize(10.5).TextColor(p.faint)
	})
}

func (a *app) detailFields(c *ui.Context, p palette, t store.Torrent) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "RELEASE").FontSize(9.5).Bold().LetterSpacing(1.2).TextColor(p.faint)
		fieldRow(c, p, "Source", t.Source)
		fieldRow(c, p, "Audio", t.Audio)
		fieldRow(c, p, "Group", t.Group)
		fieldRow(c, p, "Container", t.Container)
		fieldRow(c, p, "Category", t.Category)
		fieldRow(c, p, "Uploader", t.Uploader)
		fieldRow(c, p, "Uploaded", uploadedLine(t.UploadedAt))
		fieldRow(c, p, "First scraped", uploadedLine(t.FirstSeen))
		fieldRow(c, p, "Last scraped", uploadedLine(t.LastScraped))
		if t.TPBID != "" {
			fieldRow(c, p, "Torrent ID", t.TPBID)
		}
	})
}

func (a *app) detailFiles(c *ui.Context, p palette, t store.Torrent, files []store.File) {
	ui.Column(c).Gap(7).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "FILES").FontSize(9.5).Bold().LetterSpacing(1.2).TextColor(p.faint).Grow(1)
			if len(files) == 0 {
				if b := textButton(c, p, "detail-files", "list", "Load"); b.Clicked() {
					a.prepareTorrent(t)
				}
			} else {
				ui.Textf(c, "%d files", len(files)).FontSize(10).TextColor(p.faint)
			}
		})
		if len(files) == 0 {
			ui.Text(c, "File list comes from the torrent's metadata, fetched from its peers.").FontSize(10.5).TextColor(p.muted).Wrap()
			return
		}
		for i, f := range files {
			if i >= 9 {
				ui.Textf(c, "+ %d more files", len(files)-9).FontSize(10).TextColor(p.faint)
				break
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ic := "film"
				if !media.IsVideo(f.Path) {
					ic = "list"
				}
				ui.Icon(c, icons[ic]).FontSize(12).TextColor(p.muted).Shrink(0)
				ui.Text(c, baseName(f.Path)).FontSize(10.5).TextColor(p.text).Grow(1).SingleLine()
				ui.Text(c, bytes(f.Size)).FontSize(10).TextColor(p.faint).Shrink(0)
			})
		}
	})
}

func (a *app) detailMagnet(c *ui.Context, p palette, t store.Torrent) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "MAGNET").FontSize(9.5).Bold().LetterSpacing(1.2).TextColor(p.faint)
		ui.Text(c, truncate(t.Magnet, 90)).FontSize(10).TextColor(p.muted).Wrap()
		ui.Row(c).Gap(6).Children(func() {
			if b := textButton(c, p, "copy-magnet", "copy", "Copy magnet"); b.Clicked() {
				c.WriteClipboard(t.Magnet)
				a.notify("Magnet link copied")
			}
			if b := textButton(c, p, "open-tpb", "external", "The Pirate Bay"); b.Clicked() {
				openExternal(t.TPBURL)
			}
		})
	})
}

func downloadLabel(t store.Torrent) string {
	switch t.DownloadState {
	case "downloading", "queued":
		return "Downloading"
	case "paused":
		return "Paused"
	case "done":
		return "On disk"
	default:
		return "Download"
	}
}

func availability(seeders int) string {
	switch {
	case seeders >= 50:
		return "Excellent swarm"
	case seeders >= 15:
		return "Healthy swarm"
	case seeders >= 5:
		return "Playable soon"
	case seeders > 0:
		return "Slow, few seeders"
	default:
		return "No seeders right now"
	}
}

func swarmWidth(seeders, leechers int) float32 {
	total := seeders + leechers
	if total <= 0 {
		return 0
	}
	pct := float32(seeders) / float32(total) * 100
	return min(100, max(3, pct))
}

func uploadedLine(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2 Jan 2006, 15:04") + " · " + age(t)
}

// prepareTorrent fetches a torrent's metadata and stores its file list.
func (a *app) prepareTorrent(t store.Torrent) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		s, err := a.engine.Add(ctx, t.Magnet, t.InfoHash, t.Name, "stream")
		if err != nil {
			a.win.Update(func() { a.notify("Could not open torrent: " + err.Error()) })
			return
		}
		if err := s.WaitInfo(ctx); err != nil {
			a.win.Update(func() { a.notify(err.Error()) })
			return
		}
		files, total := a.saveFiles(t.InfoHash, s)
		a.win.Update(func() {
			a.notify(fmt.Sprintf("Loaded %d files (%s)", len(files), bytes(total)))
			a.reload()
		})
	}()
}

// saveFiles stores a session's file list.
func (a *app) saveFiles(infoHash string, s *torrentsSession) ([]store.File, int64) {
	files := s.Files()
	out := make([]store.File, 0, len(files))
	var total int64
	for _, f := range files {
		out = append(out, store.File{InfoHash: infoHash, Index: f.Index, Path: f.Path, Size: f.Size, Selected: f.Selected})
		total += f.Size
	}
	_ = a.store.SetMeta(context.Background(), infoHash, total, out)
	return out, total
}

// torrentsSession aliases the engine's session type for saveFiles.
type torrentsSession = torrents.Session

// baseName is the last part of a torrent file's path.
func baseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}
