package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/store"
	"github.com/torre/app/internal/torrents"
)

// detailPanel shows the chosen release.
func (a *app) detailPanel(p palette) {
	if a.selectedIndex < 0 || a.selectedIndex >= len(a.torrents) {
		return
	}
	t := a.torrents[a.selectedIndex]
	files, _ := a.store.Files(context.Background(), t.InfoHash)
	ui.Column().Style(style.Width(352), style.NoShrink(true), style.Height(style.Fill), style.Background(p.sidebar), style.BorderColor(p.border), style.BorderWidth(0, 0, 0, 1)).Children(func() {
		ui.ScrollView().Style(style.Grow(1)).Children(func() {
			ui.Column().Style(style.Padding(20, 20, 26, 20), style.Gap(15)).Children(func() {
				a.detailHeader(p, t)
				a.detailActions(p, t)
				a.detailAvailability(p, t)
				a.detailFields(p, t)
				a.detailFiles(p, t, files)
				a.detailMagnet(p, t)
			})
		})
	})
}

func (a *app) detailHeader(p palette, t store.Torrent) {
	kind := p.accent3
	label := "SHOW"
	if t.Kind == media.Movie {
		kind = style.Hex("#a78bfa")
		label = "MOVIE"
	}
	ui.Column().Style(style.Gap(7)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
			pill(label, kind, kind.Alpha(0.16))
			if t.Quality != "" {
				pill(t.Quality, p.text, p.surface2)
			}
			if t.Codec != "" {
				pill(t.Codec, p.muted, p.surface2)
			}
			if t.DownloadState == "done" {
				pill("ON DISK", p.success, p.success.Alpha(0.15))
			}
		})
		ui.Text(t.Title).Style(style.FontSize(19), style.FontWeight(style.Bold), style.TextColor(p.text))
		if sub := t.Info().Subtitle(); sub != "" {
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted))
		}
		ui.Text(t.Name).Style(style.FontSize(10.5), style.TextColor(p.faint))
	})
}

func (a *app) detailActions(p palette, t store.Torrent) {
	label := "Play"
	if t.PlayPosition > 3 {
		label = "Resume " + clock(t.PlayPosition)
	}
	ui.Row().Style(style.Gap(8)).Children(func() {
		var b ui.Element
		b = accentButton(p, "detail-play", "play", label)
		b.OnClick(func() {
			defer a.touch()
			a.playFromList(t)
		})
		b = textButton(p, "detail-dl", "download", downloadLabel(t))
		b.OnClick(func() {
			defer a.touch()
			switch t.DownloadState {
			case "downloading", "queued", "paused":
				a.selectedDownload = t.InfoHash
				a.goTo("downloads")
			case "done":
				_ = openPath(t.DownloadDir)
			default:
				a.downloadFromList(t)
			}
		})
		b = watchButton(p, "detail-heart", t.Watchlisted, watchLabel(t.Watchlisted))
		b.OnClick(func() {
			defer a.touch()
			a.watchFromList(t)
		})
		if t.Watchlisted {
			b = iconButton(p, "detail-remove", "trash", "Remove from watchlist")
			b.OnClick(func() {
				defer a.touch()
				go a.removeFromWatchlist(t)
			})
		}

	})
	if t.PlayPosition > 0 && t.PlayDuration > 0 {
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.ProgressBar(t.PlayPosition/t.PlayDuration).Style(style.Height(4), style.TextColor(p.accent), style.Background(p.surface2))
			ui.Textf("Watched to %s of %s", clock(t.PlayPosition), clock(t.PlayDuration)).Style(style.FontSize(10), style.TextColor(p.faint))
		})
	}
	if t.DownloadState != "" && t.DownloadState != "done" {
		st, ok := a.downloadStatuses[t.InfoHash]
		if !ok {
			ui.Text("Download queued. See Downloads for peers and files.").Style(style.FontSize(11), style.TextColor(p.muted))
		} else {
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.ProgressBar(st.Progress).Style(style.Height(5), style.TextColor(p.accent), style.Background(p.surface2))
				ui.Textf("%s of %s · %s/s · %d peers", percent(st.Progress), bytes(st.Length), bytes(int64(st.DownloadRate)), st.Peers).
					Style(style.FontSize(10.5), style.TextColor(p.muted))
			})
		}
	}
}

func (a *app) detailAvailability(p palette, t store.Torrent) {
	col := healthColor(p, t.Seeders)
	ui.Column().Style(style.Padding(12, 14), style.Radius(12), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			dot(col, 8)
			ui.Text(availability(t.Seeders)).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(col), style.Grow(1))
			ui.Textf("%d/%d", t.Seeders, t.Leechers).Style(style.FontSize(11), style.TextColor(p.muted))
		})
		ui.Row().Style(style.Height(5), style.Radius(3), style.Background(p.surface2), style.Overflow(style.Clip)).Children(func() {
			ui.Box().Style(style.Height(5), style.Width(style.Percent(swarmWidth(t.Seeders, t.Leechers))), style.Radius(3), style.Background(col))
		})
		ui.Textf("%d seeders · %d leechers · %s", t.Seeders, t.Leechers, bytes(t.Size)).Style(style.FontSize(10.5), style.TextColor(p.faint))
	})
}

func (a *app) detailFields(p palette, t store.Torrent) {
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Text("RELEASE").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1.2), style.TextColor(p.faint))
		fieldRow(p, "Source", t.Source)
		fieldRow(p, "Audio", t.Audio)
		fieldRow(p, "Group", t.Group)
		fieldRow(p, "Container", t.Container)
		fieldRow(p, "Category", t.Category)
		fieldRow(p, "Uploader", t.Uploader)
		fieldRow(p, "Uploaded", uploadedLine(t.UploadedAt))
		fieldRow(p, "First scraped", uploadedLine(t.FirstSeen))
		fieldRow(p, "Last scraped", uploadedLine(t.LastScraped))
		if t.TPBID != "" {
			fieldRow(p, "Torrent ID", t.TPBID)
		}
	})
}

func (a *app) detailFiles(p palette, t store.Torrent, files []store.File) {
	ui.Column().Style(style.Gap(7)).Children(func() {
		ui.Row().Style(style.Align(style.Center)).Children(func() {
			ui.Text("FILES").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1.2), style.TextColor(p.faint), style.Grow(1))
			if len(files) == 0 {
				b := textButton(p, "detail-files", "list", "Load")
				b.OnClick(func() {
					defer a.touch()
					a.prepareFromList(t)
				})
			} else {
				ui.Textf("%d files", len(files)).Style(style.FontSize(10), style.TextColor(p.faint))
			}
		})
		if len(files) == 0 {
			ui.Text("File list comes from the torrent's metadata, fetched from its peers.").Style(style.FontSize(10.5), style.TextColor(p.muted))
			return
		}
		for i, f := range files {
			if i >= 9 {
				ui.Textf("+ %d more files", len(files)-9).Style(style.FontSize(10), style.TextColor(p.faint))
				break
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ic := "film"
				if !media.IsVideo(f.Path) {
					ic = "list"
				}
				ui.Icon(icons[ic]).Style(style.FontSize(12), style.TextColor(p.muted), style.NoShrink(true))
				ui.Text(baseName(f.Path)).Style(style.FontSize(10.5), style.TextColor(p.text), style.Grow(1), style.SingleLine(true))
				ui.Text(bytes(f.Size)).Style(style.FontSize(10), style.TextColor(p.faint), style.NoShrink(true))
			})
		}
	})
}

func (a *app) detailMagnet(p palette, t store.Torrent) {
	c := ui.Current()
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Text("MAGNET").Style(style.FontSize(9.5), style.FontWeight(style.Bold), style.LetterSpacing(1.2), style.TextColor(p.faint))
		ui.Text(truncate(t.Magnet, 90)).Style(style.FontSize(10), style.TextColor(p.muted))
		ui.Row().Style(style.Gap(6)).Children(func() {
			var b ui.Element
			b = textButton(p, "copy-magnet", "copy", "Copy magnet")
			b.OnClick(func() {
				defer a.touch()
				c.Clipboard().SetText(t.Magnet)
				a.notify("Magnet link copied")
			})
			b = textButton(p, "open-tpb", "external", "The Pirate Bay")
			b.OnClick(func() {
				defer a.touch()
				openExternal(t.TPBURL)
			})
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
