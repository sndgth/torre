package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/media"
	"github.com/torre/app/internal/store"
)

// dashboardPage draws the library's list and its filters.
func (a *app) dashboardPage(p palette, title, subtitle string) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
		scroll := ui.ScrollView().Style(style.Grow(1)).TrackScroll(a.pageScrollFor(a.page))
		scroll.Children(func() {
			ui.Column().Style(style.Padding(20, 22, 28, 22), style.Gap(14)).Children(func() {
				a.statsRow(p)
				if len(a.continueWatching) > 0 && a.page != "watchlist" && a.query == "" && a.qualityFilter == "" && a.kindFilter == "" {
					a.continueRow(p)
				}
				if len(a.newArrivals) > 0 && !a.newOnly && a.page == "dashboard" && a.query == "" && a.qualityFilter == "" && a.kindFilter == "" && a.sourceFilter == "" {
					a.freshRow(p)
				}
				a.filters(p)
				a.torrentList(p)
			})
		})
	})
}

// pageScrollFor returns the scroll state of a page, kept across the
// rebuilds a reload makes: toggling the watchlist then leaves the page
// where it was instead of jumping to the top.
func (a *app) pageScrollFor(page string) *ui.ScrollState {
	if a.pageScroll == nil {
		a.pageScroll = map[string]*ui.ScrollState{}
	}
	s := a.pageScroll[page]
	if s == nil {
		s = ui.NewScrollState()
		a.pageScroll[page] = s
	}
	return s
}

// statsRow is the dashboard's summary.
func (a *app) statsRow(p palette) {
	healthy := 0
	for _, t := range a.torrents {
		if t.Seeders > 0 {
			healthy++
		}
	}
	ui.Row().Style(style.Gap(10)).Children(func() {
		statCard(p, "Library", count(a.stats.Total), "releases indexed", p.accent)
		statCard(p, "Shows", count(a.stats.Shows), "in your library", p.accent3)
		statCard(p, "Films", count(a.stats.Movies), "features and docs", p.violet)
		statCard(p, "Healthy", count(healthy), "with live seeders", p.success)
		statCard(p, "Downloading", count(a.stats.Downloads), fmt.Sprintf("%d completed", a.stats.Completed), p.warning)
	})
}

// continueRow shows where the user stopped.
func (a *app) continueRow(p palette) {
	sectionHeading(p, "Continue watching", "pick up where you left off")
	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Children(func() {
		ui.Row().Style(style.Gap(10)).Children(func() {
			for i := range a.continueWatching {
				t := a.continueWatching[i]
				a.continueCard(p, t)
			}
		})
	})
}

// freshRow shows what the latest scrapes found. It is the quickest way to
// explore releases whose uploader page gave no upload time.
func (a *app) freshRow(p palette) {
	ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Text("Fresh from the scrape").Style(style.FontSize(14), style.FontWeight(style.Semibold), style.TextColor(p.text))
		ui.Textf("%s new since your last visit", count(a.newCount)).Style(style.FontSize(11.5), style.TextColor(p.faint))
		ui.Spacer()
		b := chip(p, "fresh-show-all", "Show all new", false)
		b.OnClick(func() {
			defer a.touch()
			a.newOnly = true
			a.reload()
		})
	})
	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Children(func() {
		ui.Row().Style(style.Gap(10)).Children(func() {
			for _, t := range a.newArrivals {
				a.freshCard(p, t)
			}
		})
	})
}

func (a *app) freshCard(p palette, t store.Torrent) {
	b := ui.ButtonBase().Key("fresh-"+t.InfoHash).Style(style.Width(248), style.Height(76), style.Padding(11, 13), style.Radius(10), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Cursor(style.CursorPointer), style.Justify(style.Start), style.Hover(style.Background(p.raised))).Label("Play " + t.Title)
	b.Children(func() {
		ui.Column().Style(style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
				ui.Badge("NEW").Style(style.Background(p.success.Alpha(0.14)), style.TextColor(p.success))
				ui.Text(truncate(t.Title, 24)).Style(style.FontSize(12.5), style.FontWeight(style.Medium), style.TextColor(p.text), style.Grow(1), style.SingleLine(true))
			})
			meta := asLines(t.Uploader, fmt.Sprintf("%d seeders", t.Seeders), bytes(t.Size))
			if t.UploadedAt.IsZero() && !t.FirstSeen.IsZero() {
				meta = asLines(meta, "found "+age(t.FirstSeen))
			}
			ui.Text(meta).Style(style.FontSize(10), style.TextColor(p.faint), style.SingleLine(true))
		})
	})
	b.OnClick(func() {
		defer a.touch()
		a.playRelease(t)
	})
}

func (a *app) continueCard(p palette, t store.Torrent) {
	b := ui.ButtonBase().Key("continue-"+t.InfoHash).Style(style.Width(248), style.Height(76), style.Padding(11, 13), style.Radius(10), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Cursor(style.CursorPointer), style.Justify(style.Start), style.Hover(style.Background(p.raised))).Label("Resume " + t.Title)
	prog := 0.0
	if t.PlayDuration > 0 {
		prog = t.PlayPosition / t.PlayDuration
	}
	b.Children(func() {
		ui.Column().Style(style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(icons["play"]).Style(style.FontSize(12), style.TextColor(p.accent2))
				ui.Text(truncate(t.Title, 28)).Style(style.FontSize(12.5), style.FontWeight(style.Medium), style.TextColor(p.text), style.Grow(1), style.SingleLine(true))
			})
			ui.ProgressBar(prog).Style(style.Height(3), style.TextColor(p.accent), style.Background(p.surface2))
			ui.Textf("Resume at %s · %s", clock(t.PlayPosition), percent(prog)).Style(style.FontSize(10), style.TextColor(p.faint))
		})
	})
	b.OnClick(func() {
		defer a.touch()
		a.playRelease(t)
	})
}

// filters draws the library's chips and counts.
func (a *app) filters(p palette) {
	var b ui.Element
	ui.Row().Style(style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
		if a.rowWidth <= 1120 {
			sf := ui.SearchField(a.querySig).Placeholder("Search…")
			sf.OnChange(func() {
				a.query = a.querySig.Peek()
				a.onSearchChanged()
			})
			sf.OnFocus(func(in bool) { a.searchFocused = in })
			if a.searchFocused {
				sf.AutoFocus()
			}
			sf.Style(style.Width(210)).Label("Search the library")
		}
		b = chip(p, "f-all", "All releases", a.kindFilter == "" && a.qualityFilter == "" && !a.watchOnly && !a.newOnly)
		b.OnClick(func() {
			defer a.touch()
			a.kindFilter, a.qualityFilter, a.watchOnly, a.newOnly = "", "", false, false
			a.reload()
		})
		b = chip(p, "f-shows", "TV shows", a.kindFilter == media.Show && a.qualityFilter == "")
		b.OnClick(func() {
			defer a.touch()
			a.kindFilter, a.qualityFilter = media.Show, ""
			a.reload()
		})
		b = chip(p, "f-movies", "Movies", a.kindFilter == media.Movie && a.qualityFilter == "")
		b.OnClick(func() {
			defer a.touch()
			a.kindFilter, a.qualityFilter = media.Movie, ""
			a.reload()
		})
		ui.Box().Style(style.Width(6))
		for _, q := range []string{"2160p", "1080p", "720p", "480p"} {
			q := q
			b = chip(p, "f-q-"+q, q, a.qualityFilter == q)
			b.OnClick(func() {
				defer a.touch()
				if a.qualityFilter == q {
					a.qualityFilter = ""
				} else {
					a.qualityFilter = q
				}
				a.reload()
			})
		}
		ui.Box().Style(style.Width(6))
		b = chip(p, "f-watch", "Watchlist", a.watchOnly || a.page == "watchlist")
		b.OnClick(func() {
			defer a.touch()
			if a.page == "watchlist" {
				a.goTo("dashboard")
			} else {
				a.watchOnly = !a.watchOnly
				a.reload()
			}
		})
		if a.newCount > 0 || a.newOnly {
			label := "New"
			if a.newCount > 0 {
				label = fmt.Sprintf("New %s", count(a.newCount))
			}
			b = chip(p, "f-new", label, a.newOnly)
			b.OnClick(func() {
				defer a.touch()
				a.newOnly = !a.newOnly
				a.reload()
			})
		}
		if a.sourceFilter != "" {
			label := a.sourceFilter
			for _, s := range a.sources {
				if s.ID == a.sourceFilter {
					label = s.Label
				}
			}
			b = chip(p, "f-source", label+"  ×", true)
			b.OnClick(func() {
				defer a.touch()
				a.sourceFilter = ""
				a.reload()
			})
		}
		ui.Spacer()
		if a.searchLoading || a.listLoading {
			ui.Spinner().Style(style.FontSize(11), style.TextColor(p.accent))
			label := "Loading…"
			if a.searchLoading {
				label = "Searching…"
			}
			ui.Text(label).Style(style.FontSize(11), style.TextColor(p.faint))
		} else {
			n := count(len(a.torrents))
			if !a.listDone {
				n += "+"
			}
			if a.query != "" {
				ui.Textf("%s %s for %q", n, plural(len(a.torrents), "match", "matches"), a.query).Style(style.FontSize(11), style.TextColor(p.faint))
			} else {
				ui.Textf("%s %s", n, plural(len(a.torrents), "release", "releases")).Style(style.FontSize(11), style.TextColor(p.faint))
			}
		}
	})
}

// torrentList draws every release matching the filters.
func (a *app) torrentList(p palette) {
	box := ui.Column().Style(style.Radius(10), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Overflow(style.Clip))
	box.Children(func() {
		ui.Row().Style(style.Height(32), style.Padding(0, 14), style.Gap(12), style.Align(style.Center), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("Release").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(p.muted), style.Grow(1))
			if a.rowWidth > 1180 {
				ui.Text("Type").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(p.muted), style.Width(64))
				ui.Text("Size").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(p.muted), style.Width(76), style.TextAlign(style.End))
				ui.Text("Health").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(p.muted), style.Width(90), style.TextAlign(style.End))
				ui.Text("Uploaded").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(p.muted), style.Width(68), style.TextAlign(style.End))
				actions := float32(106)
				if a.page == "watchlist" {
					actions = 142
				}
				ui.Box().Style(style.Width(actions))
			}
		})
		if len(a.torrents) == 0 && !a.searchLoading {
			if a.query != "" {
				emptyState(p, "search", "No matches", fmt.Sprintf("Nothing in your library matches %q. Try fewer words, a different spelling, or another filter.", a.query), func() {
					b := textButton(p, "empty-clear-search", "x", "Clear search")
					b.OnClick(func() {
						defer a.touch()
						a.query = ""
						a.querySig.Set("")
						a.onSearchChanged()
					})
				})
			} else {
				emptyState(p, "search", "Nothing here yet", "Scrape an uploader, clear a filter, or add a magnet link to start your library.", func() {
					b := accentButton(p, "empty-scrape", "refresh", "Scrape now")
					b.OnClick(func() {
						defer a.touch()
						a.startScrape()
					})
				})
			}
		} else {
			ui.List(a.torrents, func(t store.Torrent) string { return t.InfoHash }, func(t store.Torrent, r ui.ListRow) {
				a.torrentRow(p, t)
			}).Style(style.Grow(1))
			if a.listLoading {
				ui.Row().Style(style.Height(42), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
					ui.Spinner().Style(style.FontSize(12), style.TextColor(p.accent))
					ui.Text("Loading more releases…").Style(style.FontSize(11), style.TextColor(p.faint))
				})
			}
			if !a.listDone {
				more := textButton(p, "load-more", "chevron-down", "Load more releases")
				more.OnClick(func() { a.loadMoreLibrary() })
			}
		}
	})
}

// torrentRow is one release in the library.
func (a *app) torrentRow(p palette, t store.Torrent) {
	c := ui.Current()
	selected := t.InfoHash == a.selectedHash
	attrs := []style.Attr{
		style.Height(58), style.Radius(0), style.Cursor(style.CursorPointer),
		style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0),
		style.Pressed(style.Background(p.press)),
	}
	if selected {
		attrs = append(attrs, style.Background(p.selection))
	} else {
		attrs = append(attrs, style.Hover(style.Background(p.hover)))
	}
	row := ui.ButtonBase().Key("row-" + t.InfoHash).Style(attrs...).Label(t.Title)
	kind := p.accent3
	kindLabel := "SHOW"
	if t.Kind == media.Movie {
		kind = p.violet
		kindLabel = "MOVIE"
	} else if t.Kind != media.Show {
		kind = p.muted
		kindLabel = "OTHER"
	}
	selectRow := func() {
		a.selectedHash = t.InfoHash
		a.selectedIndex = -1
		for i := range a.torrents {
			if a.torrents[i].InfoHash == t.InfoHash {
				a.selectedIndex = i
				break
			}
		}
	}
	row.OnClick(selectRow)
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
			selectRow()
			a.playFromList(t)
		}
	})
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(3), style.Height(24), style.Radius(2), style.Background(kind), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(t.Title).Style(style.FontSize(13), style.FontWeight(style.Medium), style.TextColor(p.text), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
					if t.Quality == "2160p" {
						ui.Badge("4K").Style(style.Background(p.accent.Alpha(0.15)), style.TextColor(p.accent2))
					}
					if !a.newSince.IsZero() && t.FirstSeen.After(a.newSince) {
						ui.Badge("NEW").Style(style.Background(p.success.Alpha(0.14)), style.TextColor(p.success))
					}
					if t.DownloadState == "done" {
						ui.Badge("ON DISK").Style(style.Background(p.success.Alpha(0.14)), style.TextColor(p.success))
					}
				})
				meta := asLines(t.Info().Subtitle(), t.Codec, t.Group, bytes(t.Size), t.Uploader)
				ui.Text(meta).Style(style.FontSize(10.5), style.TextColor(p.muted), style.SingleLine(true))
			})
			if a.rowWidth > 1180 {
				ui.Box().Style(style.Width(64)).Children(func() {
					pill(strings.ToUpper(kindLabel), kind, kind.Alpha(0.14))
				})
				ui.Text(bytes(t.Size)).Style(style.FontSize(11), style.TextColor(p.muted), style.Width(76), style.TextAlign(style.End))
				ui.Row().Style(style.Width(90), style.Gap(8), style.Align(style.Center), style.Justify(style.End)).Children(func() {
					dot(healthColor(p, t.Seeders), 6)
					ui.Text(fmt.Sprint(t.Seeders)).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(healthColor(p, t.Seeders)))
					ui.Text("· "+fmt.Sprint(t.Leechers)).Style(style.FontSize(10.5), style.TextColor(p.faint))
				})
				uploaded := agoShort(t.UploadedAt)
				if t.UploadedAt.IsZero() && !t.FirstSeen.IsZero() {
					uploaded = "~" + age(t.FirstSeen)
				}
				ui.Text(uploaded).Style(style.FontSize(10.5), style.TextColor(p.faint), style.Width(68), style.TextAlign(style.End)).
					Tooltip("The source gave no upload date; ~ is when Torre first saw it.")
			}
			ui.Row().Style(style.Gap(2), style.NoShrink(true)).Children(func() {
				var b ui.Element
				b = iconButton(p, "row-play-"+t.InfoHash, "play", "Play "+t.Title)
				b.OnClick(func() {
					defer a.touch()
					a.playFromList(t)
				})
				b = iconButton(p, "row-dl-"+t.InfoHash, "download", "Download "+t.Title)
				b.OnClick(func() {
					defer a.touch()
					a.downloadFromList(t)
				})
				b = watchButton(p, "row-heart-"+t.InfoHash, t.Watchlisted, watchLabel(t.Watchlisted))
				b.OnClick(func() {
					defer a.touch()
					a.watchFromList(t)
				})
				if a.page == "watchlist" {
					b = iconButton(p, "row-remove-"+t.InfoHash, "trash", "Remove from watchlist")
					b.OnClick(func() {
						defer a.touch()
						go a.removeFromWatchlist(t)
					})
				}
			})
		})
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item("Play").OnClick(func() {
			defer a.touch()
			a.playFromList(t)
		})
		m.Item("Download").OnClick(func() {
			defer a.touch()
			a.downloadFromList(t)
		})
		m.Item(watchLabel(t.Watchlisted)).OnClick(func() {
			defer a.touch()
			a.watchFromList(t)
		})
		m.Separator()
		m.Item("Copy magnet link").OnClick(func() {
			defer a.touch()
			c.Clipboard().SetText(t.Magnet)
			a.notify("Magnet link copied")
		})
		m.Item("Copy stream URL").OnClick(func() {
			defer a.touch()
			c.Clipboard().SetText(a.stream.StreamURL(t.InfoHash, t.PlayedFile))
			a.notify("Stream URL copied — paste it into VLC or another player")
		})
		m.Item("Open on The Pirate Bay").OnClick(func() {
			defer a.touch()
			openExternal(t.TPBURL)
		})
		if t.DownloadState == "done" {
			m.Item("Show in folder").OnClick(func() {
				defer a.touch()
				mygo.Shell.ShowItemInFolder(t.DownloadDir)
			})
		}
		m.Separator()
		if a.page == "discover" {
			m.Item("Add to library").OnClick(func() {
				defer a.touch()
				if _, err := a.saveSearched(t); err != nil {
					a.notify(err.Error())
				} else {
					a.mergeDiscoverLibrary()
					a.notify("Added " + t.Title + " to your library")
				}
			})
		} else {
			m.Item("Hide from library").OnClick(func() {
				defer a.touch()
				_ = a.store.SetHidden(context.Background(), t.InfoHash, true)
				a.reload()
			})
		}
	})
}

func watchLabel(on bool) string {
	if on {
		return "Remove from watchlist"
	}
	return "Add to watchlist"
}
