package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
)

// sourceKindChoice is one type of source the form can add.
type sourceKindChoice struct {
	label string
	kind  string
}

var sourceKinds = []sourceKindChoice{
	{"Pirate Bay uploader", scraper.KindPirateBay},
	{"Ext.to uploader", scraper.KindExtTo},
	{"RSS / Atom feed", scraper.KindRSS},
	{"Magnet page", scraper.KindMagnet},
}

func sourceKindLabel(kind string) string {
	switch (scraper.Source{Kind: kind}).KindName() {
	case scraper.KindExtTo:
		return "Ext.to uploader"
	case scraper.KindRSS:
		return "RSS / Atom feed"
	case scraper.KindMagnet:
		return "Magnet page"
	}
	return "Pirate Bay uploader"
}

func sourceKindFromLabel(label string) string {
	for _, choice := range sourceKinds {
		if choice.label == label {
			return choice.kind
		}
	}
	return scraper.KindPirateBay
}

func sourceKindLabels() []string {
	out := make([]string, len(sourceKinds))
	for i, choice := range sourceKinds {
		out[i] = choice.label
	}
	return out
}

// sourcePageURL is where a source lives on the web.
func sourcePageURL(src scraper.Source) string {
	switch src.KindName() {
	case scraper.KindRSS, scraper.KindMagnet, scraper.KindExtTo:
		return src.URL
	}
	base := strings.TrimRight(src.BaseURL, "/")
	if base == "" {
		base = scraper.DefaultBaseURL
	}
	if src.User == "" {
		return base
	}
	return base + "/user/" + url.PathEscape(src.User) + "/"
}

// sourceDetails describes a source in one line.
func sourceDetails(src store.Source) string {
	switch src.Aggregator().KindName() {
	case scraper.KindRSS:
		return src.URL
	case scraper.KindMagnet:
		return src.URL
	case scraper.KindExtTo:
		return src.URL
	}
	base := strings.TrimRight(src.BaseURL, "/")
	if base == "" {
		base = scraper.DefaultBaseURL
	}
	return src.User + " · " + base
}

func sourceKindIcon(src scraper.Source) string {
	switch src.KindName() {
	case scraper.KindRSS:
		return "globe"
	case scraper.KindMagnet:
		return "magnet"
	case scraper.KindExtTo:
		return "users"
	}
	return "users"
}

// sourcesPage manages uploaders from The Pirate Bay or any compatible
// mirror, RSS and Atom feeds, and pages that list magnet links.
func (a *app) sourcesPage(c *ui.Context, p palette) {
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(24, 26, 30, 26).Gap(16).MaxWidth(900).Children(func() {
			ui.Row(c).Gap(14).AlignItems(ui.End).Children(func() {
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					ui.Text(c, "Sources & uploaders").FontSize(21).Bold().TextColor(p.text)
					ui.Text(c, "Follow uploaders on any Pirate Bay mirror, or bring a film or TV feed or magnet page from another site.").
						FontSize(12).TextColor(p.muted).Wrap()
				})
				if b := accentButton(c, p, "sources-scrape-all", "refresh", "Scrape all"); b.Clicked() {
					a.startScrape()
				}
			})

			ui.Column(c).Gap(8).Children(func() {
				if len(a.sources) == 0 {
					emptyState(c, p, "users", "No sources yet", "Add an uploader, feed or magnet page below.", nil)
				}
				for _, src := range a.sources {
					a.sourceRow(c, p, src)
				}
			})

			settingsCard(c, p, a.sourceFormTitle(), a.sourceFormHint(), func() {
				kindLabel := sourceKindLabel(a.sourceKind)
				ui.Row(c).Gap(12).Wrap().Children(func() {
					ui.Column(c).Gap(5).Width(230).Children(func() {
						ui.Text(c, "Source type").FontSize(11).TextColor(p.muted)
						if ui.Select(c, &kindLabel, sourceKindLabels()).Label("Source type").Changed() {
							a.sourceKind = sourceKindFromLabel(kindLabel)
							a.sourceMsg = ""
						}
					})
					ui.Column(c).Gap(5).Grow(1).MinWidth(220).Children(func() {
						ui.Text(c, "Name").FontSize(11).TextColor(p.muted)
						ui.TextInput(c.Key("source-label"), &a.sourceLabel).Label("Source name").
							Placeholder("What Torre calls it, as in “Nyaa · SubsPlease”")
					})
				})
				switch (scraper.Source{Kind: a.sourceKind}).KindName() {
				case scraper.KindExtTo:
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "Uploader browse URL").FontSize(11).TextColor(p.muted)
						ui.TextInput(c.Key("source-extto"), &a.sourceURL).Label("Ext.to uploader page URL").
							Placeholder("https://extto.org/browse/?filter=u=uindex&with_adult=1")
					})
					ui.Text(c, "Torre reads the page's torrent rows and keeps only films and series.").
						FontSize(10.5).TextColor(p.faint).Wrap()
				case scraper.KindRSS:
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "Feed URL").FontSize(11).TextColor(p.muted)
						ui.TextInput(c.Key("source-feed"), &a.sourceURL).Label("RSS or Atom feed URL").
							Placeholder("https://site.example/uploader/feed.xml")
					})
					ui.Text(c, "The feed must include a magnet link in each item, often in its link, guid or description.").
						FontSize(10.5).TextColor(p.faint).Wrap()
				case scraper.KindMagnet:
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "Page URL").FontSize(11).TextColor(p.muted)
						ui.TextInput(c.Key("source-page"), &a.sourceURL).Label("Magnet page URL").
							Placeholder("https://site.example/uploader/page")
					})
					ui.Text(c, "Torre reads every magnet link on the page. Anchor text names the release when it can.").
						FontSize(10.5).TextColor(p.faint).Wrap()
				default:
					ui.Row(c).Gap(12).Wrap().Children(func() {
						ui.Column(c).Gap(5).Grow(1).MinWidth(240).Children(func() {
							ui.Text(c, "Site URL (optional)").FontSize(11).TextColor(p.muted)
							ui.TextInput(c.Key("source-site"), &a.sourceBaseURL).Label("Pirate Bay site URL").
								Placeholder(scraper.DefaultBaseURL)
						})
						ui.Column(c).Gap(5).Grow(1).MinWidth(180).Children(func() {
							ui.Text(c, "Uploader username").FontSize(11).TextColor(p.muted)
							ui.TextInput(c.Key("source-user"), &a.sourceUser).Label("Uploader username").
								Placeholder("username")
						})
					})
					ui.Text(c, "Use any site that uses the Pirate Bay uploader page layout. Leave the site empty for piratebay.party.").
						FontSize(10.5).TextColor(p.faint).Wrap()
				}
				if a.sourceMsg != "" {
					ui.Text(c, a.sourceMsg).FontSize(10.5).TextColor(p.danger).Wrap()
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					label := "Add source"
					if a.editSourceID != "" {
						label = "Save changes"
					}
					if b := accentButton(c, p, "source-save", "check", label); b.Clicked() {
						a.saveSourceForm()
					}
					if a.editSourceID != "" {
						if b := textButton(c, p, "source-cancel-edit", "x", "Cancel"); b.Clicked() {
							a.resetSourceForm()
						}
					}
					if b := textButton(c, p, "source-reset", "refresh", "Clear"); b.Clicked() {
						a.resetSourceForm()
					}
				})
			})

			ui.Column(c).Padding(16, 18).Radius(14).Background(p.surface2).Border(1, p.border).Gap(8).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons["info"]).FontSize(14).TextColor(p.accent2)
					ui.Text(c, "What Torre can follow").FontSize(12.5).Bold().TextColor(p.text)
				})
				for _, line := range []string{
					"Pirate Bay uploaders: a username and an optional mirror domain.",
					"Ext.to uploaders: a browse page filtered to one user.",
					"RSS or Atom feeds: any feed whose items include magnet links.",
					"Magnet pages: a web page listing magnet links, named by their anchors.",
					"Every source can be enabled, disabled, edited, deleted and scraped on its own.",
				} {
					ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
						dot(c, p.accent, 5)
						ui.Text(c, line).FontSize(11).TextColor(p.muted).Grow(1).Wrap()
					})
				}
			})
		})
	})
}

// sourceRow is one source in the list.
func (a *app) sourceRow(c *ui.Context, p palette, src store.Source) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(12, 14).Radius(13).
		Background(p.surface).Border(1, p.border).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Background(p.surface2).Center().Children(func() {
			ui.Icon(c, icons[sourceKindIcon(src.Aggregator())]).FontSize(17).TextColor(p.accent2)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Text(c, src.Label).FontSize(12.5).Bold().TextColor(p.text).SingleLine()
				pill(c, sourceKindLabel(src.Kind), p.accent3, p.accent3.Alpha(0.14))
			})
			ui.Text(c, sourceDetails(src)).FontSize(10).TextColor(p.faint).SingleLine()
			meta := fmt.Sprintf("%s releases · %d pages · %s", count(a.sourceCounts[src.ID]), src.Pages, agoShort(src.LastScrape))
			if src.LastError != "" {
				meta = "Last scrape failed · " + src.LastError
			}
			ui.Text(c, meta).FontSize(10).TextColor(p.muted).SingleLine()
		})
		if src.LastError != "" {
			ui.Icon(c, icons["alert"]).FontSize(13).TextColor(p.danger).Tooltip(src.LastError)
		}
		enabled := src.Enabled
		if ui.Switch(c, &enabled).Changed() {
			_ = a.store.SetSourceEnabled(context.Background(), src.ID, enabled)
			a.reload()
		}
		if b := iconButton(c, p, "source-run-"+src.ID, "refresh", "Scrape "+src.Label); b.Clicked() {
			a.startScrapeSource(src)
		}
		if b := iconButton(c, p, "source-edit-"+src.ID, "settings", "Edit "+src.Label); b.Clicked() {
			a.editSource(src)
		}
		if b := iconButton(c, p, "source-open-"+src.ID, "external", "Open source page"); b.Clicked() {
			openExternal(sourcePageURL(src.Aggregator()))
		}
		if b := iconButton(c, p, "source-delete-"+src.ID, "trash", "Remove "+src.Label); b.Clicked() {
			a.deleteSource(src)
		}
	})
}

func (a *app) sourceFormTitle() string {
	if a.editSourceID != "" {
		return "Edit source"
	}
	return "Add a source"
}

func (a *app) sourceFormHint() string {
	switch (scraper.Source{Kind: a.sourceKind}).KindName() {
	case scraper.KindExtTo:
		return "Follow an ext.to uploader browse page. Torre reads its rows and keeps films and series."
	case scraper.KindRSS:
		return "Follow any RSS or Atom feed whose items carry magnet links."
	case scraper.KindMagnet:
		return "Follow a page that lists magnet links."
	}
	return "Follow an uploader on The Pirate Bay, or on a mirror with the same page layout."
}

// editSource loads a source into the form.
func (a *app) editSource(src store.Source) {
	agg := src.Aggregator()
	a.editSourceID = src.ID
	a.sourceKind = agg.KindName()
	a.sourceLabel = src.Label
	a.sourceUser = src.User
	a.sourceBaseURL = src.BaseURL
	a.sourceURL = src.URL
	a.sourceMsg = ""
}

// resetSourceForm clears the form for a new source.
func (a *app) resetSourceForm() {
	a.editSourceID = ""
	a.sourceKind = scraper.KindPirateBay
	a.sourceLabel = ""
	a.sourceUser = ""
	a.sourceBaseURL = ""
	a.sourceURL = ""
	a.sourceMsg = ""
}

// saveSourceForm validates and saves the source in the form.
func (a *app) saveSourceForm() bool {
	kind := scraper.Source{Kind: a.sourceKind}.KindName()
	label := strings.TrimSpace(a.sourceLabel)
	user := strings.TrimSpace(a.sourceUser)
	base := strings.TrimRight(strings.TrimSpace(a.sourceBaseURL), "/")
	link := strings.TrimSpace(a.sourceURL)
	switch kind {
	case scraper.KindRSS, scraper.KindMagnet, scraper.KindExtTo:
		if link == "" {
			a.sourceMsg = "Enter the feed or page URL."
			return false
		}
		if !validSourceURL(link) {
			a.sourceMsg = "That URL is not an http or https address."
			return false
		}
		if label == "" {
			label = sourceHost(link)
		}
		user, base = "", ""
	default:
		if user == "" {
			a.sourceMsg = "Enter the uploader username."
			return false
		}
		if base != "" && !validSourceURL(base) {
			a.sourceMsg = "The site URL is not an http or https address."
			return false
		}
		link = ""
		if label == "" {
			label = user
		}
	}
	id := a.editSourceID
	if id == "" {
		id = sourceID(label, a.sources)
	}
	src := scraper.Source{ID: id, Kind: kind, User: user, Label: label, BaseURL: base, URL: link}
	if err := a.store.SaveSource(context.Background(), src); err != nil {
		a.sourceMsg = "Could not save the source: " + err.Error()
		return false
	}
	a.resetSourceForm()
	a.reload()
	a.notify("Saved source " + label)
	return true
}

// deleteSource removes a source, keeping the torrents it already found.
func (a *app) deleteSource(src store.Source) {
	if err := a.store.DeleteSource(context.Background(), src.ID); err != nil {
		a.notify("Could not remove " + src.Label + ": " + err.Error())
		return
	}
	if a.editSourceID == src.ID {
		a.resetSourceForm()
	}
	a.reload()
	a.notify("Removed source " + src.Label)
}

func validSourceURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func sourceHost(s string) string {
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return u.Host
	}
	return "Custom source"
}

// sourceID makes a stable, unique key from a source's name.
func sourceID(label string, existing []store.Source) string {
	var b strings.Builder
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '.':
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "source"
	}
	used := map[string]bool{}
	for _, src := range existing {
		used[src.ID] = true
	}
	if !used[id] {
		return id
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", id, n)
		if !used[candidate] {
			return candidate
		}
	}
}
