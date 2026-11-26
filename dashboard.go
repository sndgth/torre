package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/store"
)

// dashboardPage draws the library's list and its filters.
func (a *app) dashboardPage(c *ui.Context, p palette, title, subtitle string) {
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(22, 26, 30, 26).Gap(16).Children(func() {
				a.statsRow(c, p)
				if len(a.continueWatching) > 0 && a.page != "watchlist" && a.query == "" && a.qualityFilter == "" && a.kindFilter == "" {
					a.continueRow(c, p)
				}
				a.filters(c, p)
				a.torrentList(c, p)
			})
		})
	})
}

// statsRow is the dashboard's summary.
func (a *app) statsRow(c *ui.Context, p palette) {
	healthy := 0
	for _, t := range a.torrents {
		if t.Seeders > 0 {
			healthy++
		}
	}
	ui.Row(c).Gap(10).Children(func() {
		statCard(c, p, "Library", count(a.stats.Total), "releases indexed", p.accent)
		statCard(c, p, "Shows", count(a.stats.Shows), "in your library", p.accent3)
		statCard(c, p, "Films", count(a.stats.Movies), "features and docs", ui.Hex("#a78bfa"))
		statCard(c, p, "Healthy", count(healthy), "with live seeders", p.success)
		statCard(c, p, "Downloading", count(a.stats.Downloads), fmt.Sprintf("%d completed", a.stats.Completed), p.warning)
	})
}

// continueRow shows where the user stopped.
func (a *app) continueRow(c *ui.Context, p palette) {
	sectionHeading(c, p, "Continue watching", "pick up where you left off")
	ui.ScrollHorizontal(c).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			for i := range a.continueWatching {
				t := a.continueWatching[i]
				a.continueCard(c, p, t)
			}
		})
	})
}

func (a *app) continueCard(c *ui.Context, p palette, t store.Torrent) {
	b := ui.ButtonBase(c.Key("continue-"+t.InfoHash)).Width(248).Height(78).Padding(12, 14).Radius(12).
		Background(p.surface).Border(1, p.border).Label("Resume " + t.Title).Cursor(ui.CursorPointer).
		Justify(ui.Start)
	if b.Hovered() {
		b.Background(p.surface2)
	}
	prog := 0.0
	if t.PlayDuration > 0 {
		prog = t.PlayPosition / t.PlayDuration
	}
	b.Children(func() {
		ui.Column(c).Gap(5).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["play"]).FontSize(12).TextColor(p.accent2)
				ui.Text(c, truncate(t.Title, 28)).FontSize(12.5).Bold().TextColor(p.text).Grow(1).SingleLine()
			})
			ui.Progress(c, prog).Height(3).TextColor(p.accent).Background(p.surface2)
			ui.Textf(c, "Resume at %s · %s", clock(t.PlayPosition), percent(prog)).FontSize(10).TextColor(p.faint)
		})
	})
	if b.Clicked() {
		a.playRelease(t)
	}
}

// filters draws the library's chips and counts.
func (a *app) filters(c *ui.Context, p palette) {
	ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
		if a.rowWidth <= 1120 {
			if sf := ui.SearchField(c, &a.query).Width(210).Label("Search the library").Placeholder("Search…"); sf.Changed() {
				a.selectedIndex = -1
				a.reload()
			}
		}
		if b := chip(c, p, "f-all", "All releases", a.kindFilter == "" && a.qualityFilter == "" && !a.watchOnly); b.Clicked() {
			a.kindFilter, a.qualityFilter, a.watchOnly = "", "", false
			a.reload()
		}
		if b := chip(c, p, "f-shows", "TV shows", a.kindFilter == media.Show && a.qualityFilter == ""); b.Clicked() {
			a.kindFilter, a.qualityFilter = media.Show, ""
			a.reload()
		}
		if b := chip(c, p, "f-movies", "Movies", a.kindFilter == media.Movie && a.qualityFilter == ""); b.Clicked() {
			a.kindFilter, a.qualityFilter = media.Movie, ""
			a.reload()
		}
		ui.Box(c).Width(6)
		for _, q := range []string{"2160p", "1080p", "720p", "480p"} {
			q := q
			if b := chip(c, p, "f-q-"+q, q, a.qualityFilter == q); b.Clicked() {
				if a.qualityFilter == q {
					a.qualityFilter = ""
				} else {
					a.qualityFilter = q
				}
				a.reload()
			}
		}
		ui.Box(c).Width(6)
		if b := chip(c, p, "f-watch", "Watchlist", a.watchOnly || a.page == "watchlist"); b.Clicked() {
			if a.page == "watchlist" {
				a.goTo("dashboard")
			} else {
				a.watchOnly = !a.watchOnly
				a.reload()
			}
		}
		if a.sourceFilter != "" {
			label := a.sourceFilter
			for _, s := range a.sources {
				if s.ID == a.sourceFilter {
					label = s.Label
				}
			}
			if b := chip(c, p, "f-source", label+"  ×", true); b.Clicked() {
				a.sourceFilter = ""
				a.reload()
			}
		}
		ui.Spacer(c)
		ui.Textf(c, "%s %s", count(len(a.torrents)), plural(len(a.torrents), "release", "releases")).FontSize(11).TextColor(p.faint)
	})
}

// torrentList draws every release matching the filters.
func (a *app) torrentList(c *ui.Context, p palette) {
	box := ui.Column(c).Radius(14).Background(p.surface).Border(1, p.border).Clip()
	box.Children(func() {
		ui.Row(c).Height(34).Padding(0, 14).Gap(12).AlignItems(ui.Center).
			Background(p.surface2).BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
			ui.Text(c, "RELEASE").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Grow(1)
			if a.rowWidth > 1180 {
				ui.Text(c, "TYPE").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(64)
				ui.Text(c, "SIZE").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(76).TextAlign(ui.End)
				ui.Text(c, "HEALTH").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(90).TextAlign(ui.End)
				ui.Text(c, "UPLOADED").FontSize(9.5).Bold().LetterSpacing(1).TextColor(p.faint).Width(68).TextAlign(ui.End)
				ui.Box(c).Width(96)
			}
		})
		a.list.Key = func(i int) any { return a.torrents[i].InfoHash }
		a.list.Label = func(i int) string { return a.torrents[i].Title }
		ui.List(c, &a.list, len(a.torrents), func(i int) { a.torrentRow(c, p, i) }).Grow(1).Children(func() {
			if len(a.torrents) == 0 {
				emptyState(c, p, "search", "Nothing here yet", "Scrape an uploader, clear a filter, or add a magnet link to start your library.", func() {
					if b := accentButton(c, p, "empty-scrape", "refresh", "Scrape now"); b.Clicked() {
						a.startScrape()
					}
				})
			}
		})
	})
}

// torrentRow is one release in the library.
func (a *app) torrentRow(c *ui.Context, p palette, i int) {
	t := a.torrents[i]
	selected := i == a.selectedIndex
	row := ui.ButtonBase(c.Key("row-"+t.InfoHash)).Height(62).Radius(0).Label(t.Title).
		Cursor(ui.CursorPointer).BorderWidth(0, 0, 1, 0).BorderColor(p.border)
	switch {
	case selected:
		row.Background(p.selection)
	case row.Hovered():
		row.Background(p.hover)
	}
	kind := p.accent3
	kindLabel := "SHOW"
	if t.Kind == media.Movie {
		kind = ui.Hex("#a78bfa")
		kindLabel = "MOVIE"
	} else if t.Kind != media.Show {
		kind = p.muted
		kindLabel = "OTHER"
	}
	clicked := row.Clicked()
	double := row.DoubleClicked()
	row.Children(func() {
		ui.Row(c).Fill().Padding(0, 14).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(3).Height(28).Radius(2).Background(kind).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, t.Title).FontSize(13).Bold().TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
					if t.Quality == "2160p" {
						ui.Badge(c, "4K").Background(p.accent.Alpha(0.18)).TextColor(p.accent2)
					}
					if t.DownloadState == "done" {
						ui.Badge(c, "ON DISK").Background(p.success.Alpha(0.16)).TextColor(p.success)
					}
				})
				meta := asLines(t.Info().Subtitle(), t.Codec, t.Group, bytes(t.Size), t.Uploader)
				ui.Text(c, meta).FontSize(10.5).TextColor(p.muted).SingleLine()
			})
			if a.rowWidth > 1180 {
				ui.Box(c).Width(64).Children(func() {
					pill(c, strings.ToUpper(kindLabel), kind, kind.Alpha(0.16))
				})
				ui.Text(c, bytes(t.Size)).FontSize(11).TextColor(p.muted).Width(76).TextAlign(ui.End)
				ui.Row(c).Width(90).Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					dot(c, healthColor(p, t.Seeders), 6)
					ui.Text(c, fmt.Sprint(t.Seeders)).FontSize(11).Bold().TextColor(healthColor(p, t.Seeders))
					ui.Text(c, "· "+fmt.Sprint(t.Leechers)).FontSize(10.5).TextColor(p.faint)
				})
				ui.Text(c, agoShort(t.UploadedAt)).FontSize(10.5).TextColor(p.faint).Width(68).TextAlign(ui.End)
			}
			ui.Row(c).Gap(2).Shrink(0).Children(func() {
				if b := iconButton(c, p, "row-play-"+t.InfoHash, "play", "Play "+t.Title); b.Clicked() {
					a.playFromList(t)
				}
				if b := iconButton(c, p, "row-dl-"+t.InfoHash, "download", "Download "+t.Title); b.Clicked() {
					a.downloadFromList(t)
				}
				if b := iconButton(c, p, "row-heart-"+t.InfoHash, heartIcon(t.Watchlisted), watchLabel(t.Watchlisted)); b.Clicked() {
					a.watchFromList(t)
				}
			})
		})
	})
	if clicked {
		a.selectedIndex = i
		a.selectedHash = t.InfoHash
	}
	if double {
		a.selectedIndex = i
		a.selectedHash = t.InfoHash
		a.playFromList(t)
	}
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("Play").Chosen() {
			a.playFromList(t)
		}
		if m.Item("Download").Chosen() {
			a.downloadFromList(t)
		}
		if m.Item(watchLabel(t.Watchlisted)).Chosen() {
			a.watchFromList(t)
		}
		m.Separator()
		if m.Item("Copy magnet link").Chosen() {
			c.WriteClipboard(t.Magnet)
			a.notify("Magnet link copied")
		}
		if m.Item("Copy stream URL").Chosen() {
			c.WriteClipboard(a.stream.StreamURL(t.InfoHash, t.PlayedFile))
			a.notify("Stream URL copied — paste it into VLC or another player")
		}
		if m.Item("Open on The Pirate Bay").Chosen() {
			openExternal(t.TPBURL)
		}
		if t.DownloadState == "done" {
			if m.Item("Show in folder").Chosen() {
				mygo.Shell.ShowItemInFolder(t.DownloadDir)
			}
		}
		m.Separator()
		if a.page == "discover" {
			if m.Item("Add to library").Chosen() {
				if _, err := a.saveSearched(t); err != nil {
					a.notify(err.Error())
				} else {
					a.mergeDiscoverLibrary()
					a.notify("Added " + t.Title + " to your library")
				}
			}
		} else if m.Item("Hide from library").Chosen() {
			_ = a.store.SetHidden(context.Background(), t.InfoHash, true)
			a.reload()
		}
	})
}

func heartIcon(on bool) string {
	if on {
		return "heart"
	}
	return "heart"
}

func watchLabel(on bool) string {
	if on {
		return "Remove from watchlist"
	}
	return "Add to watchlist"
}
