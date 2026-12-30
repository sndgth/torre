package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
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
func (a *app) sourcesPage(p palette) {
	ui.ScrollView().Style(style.Grow(1)).Children(func() {
		ui.Column().Style(style.Padding(20, 22, 28, 22), style.Gap(14), style.MaxWidth(900)).Children(func() {
			ui.Row().Style(style.Gap(14), style.Align(style.End)).Children(func() {
				ui.Column().Style(style.Gap(4), style.Grow(1)).Children(func() {
					ui.Text("Sources & uploaders").Style(style.FontSize(18), style.FontWeight(style.Semibold), style.TextColor(p.text))
					ui.Text("Follow uploaders on any Pirate Bay mirror, or bring a film or TV feed or magnet page from another site.").
						Style(style.FontSize(12), style.TextColor(p.muted))
				})
				b := accentButton(p, "sources-scrape-all", "refresh", "Scrape all")
				b.OnClick(func() {
					defer a.touch()
					a.startScrape()
				})
			})

			ui.Column().Style(style.Gap(8)).Children(func() {
				if len(a.sources) == 0 {
					emptyState(p, "users", "No sources yet", "Add an uploader, feed or magnet page below.", nil)
				}
				for _, src := range a.sources {
					a.sourceRow(p, src)
				}
			})

			settingsCard(p, a.sourceFormTitle(), a.sourceFormHint(), func() {
				kindLabel := ui.NewSignal(sourceKindLabel(a.sourceKind))
				ui.Row().Style(style.Gap(12), style.Wrap(true)).Children(func() {
					ui.Column().Style(style.Gap(5), style.Width(230)).Children(func() {
						ui.Text("Source type").Style(style.FontSize(11), style.TextColor(p.muted))
						ui.Select(kindLabel, sourceKindLabels()).OnChange(func() {
							a.sourceKind = sourceKindFromLabel(kindLabel.Peek())
							a.sourceMsg = ""
						}).Label("Source type")
					})
					ui.Column().Style(style.Gap(5), style.Grow(1), style.MinWidth(220)).Children(func() {
						ui.Text("Name").Style(style.FontSize(11), style.TextColor(p.muted))
						a.sourceTextField(&a.sourceLabel, "What Torre calls it, as in “Nyaa · SubsPlease”", "source-label", "Source name")
					})
				})
				switch (scraper.Source{Kind: a.sourceKind}).KindName() {
				case scraper.KindExtTo:
					ui.Column().Style(style.Gap(5)).Children(func() {
						ui.Text("Uploader browse URL").Style(style.FontSize(11), style.TextColor(p.muted))
						a.sourceTextField(&a.sourceURL, "https://extto.org/browse/?filter=u=uindex&with_adult=1", "source-extto", "Ext.to uploader page URL")
					})
					ui.Text("Torre reads the page's torrent rows and keeps only films and series.").
						Style(style.FontSize(10.5), style.TextColor(p.faint))
				case scraper.KindRSS:
					ui.Column().Style(style.Gap(5)).Children(func() {
						ui.Text("Feed URL").Style(style.FontSize(11), style.TextColor(p.muted))
						a.sourceTextField(&a.sourceURL, "https://site.example/uploader/feed.xml", "source-feed", "RSS or Atom feed URL")
					})
					ui.Text("The feed must include a magnet link in each item, often in its link, guid or description.").
						Style(style.FontSize(10.5), style.TextColor(p.faint))
				case scraper.KindMagnet:
					ui.Column().Style(style.Gap(5)).Children(func() {
						ui.Text("Page URL").Style(style.FontSize(11), style.TextColor(p.muted))
						a.sourceTextField(&a.sourceURL, "https://site.example/uploader/page", "source-page", "Magnet page URL")
					})
					ui.Text("Torre reads every magnet link on the page. Anchor text names the release when it can.").
						Style(style.FontSize(10.5), style.TextColor(p.faint))
				default:
					ui.Row().Style(style.Gap(12), style.Wrap(true)).Children(func() {
						ui.Column().Style(style.Gap(5), style.Grow(1), style.MinWidth(240)).Children(func() {
							ui.Text("Site URL (optional)").Style(style.FontSize(11), style.TextColor(p.muted))
							a.sourceTextField(&a.sourceBaseURL, scraper.DefaultBaseURL, "source-site", "Pirate Bay site URL")
						})
						ui.Column().Style(style.Gap(5), style.Grow(1), style.MinWidth(180)).Children(func() {
							ui.Text("Uploader username").Style(style.FontSize(11), style.TextColor(p.muted))
							a.sourceTextField(&a.sourceUser, "username", "source-user", "Uploader username")
						})
					})
					ui.Text("Use any site that uses the Pirate Bay uploader page layout. Leave the site empty for piratebay.party.").
						Style(style.FontSize(10.5), style.TextColor(p.faint))
				}
				if a.sourceMsg != "" {
					ui.Text(a.sourceMsg).Style(style.FontSize(10.5), style.TextColor(p.danger))
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
					label := "Add source"
					if a.editSourceID != "" {
						label = "Save changes"
					}
					var b ui.Element
					b = accentButton(p, "source-save", "check", label)
					b.OnClick(func() {
						defer a.touch()
						a.saveSourceForm()
					})
					if a.editSourceID != "" {
						b = textButton(p, "source-cancel-edit", "x", "Cancel")
						b.OnClick(func() {
							defer a.touch()
							a.resetSourceForm()
						})
					}
					b = textButton(p, "source-reset", "refresh", "Clear")
					b.OnClick(func() {
						defer a.touch()
						a.resetSourceForm()
					})
				})
			})

			ui.Column().Style(style.Padding(14, 16), style.Radius(10), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Icon(icons["info"]).Style(style.FontSize(14), style.TextColor(p.muted))
					ui.Text("What Torre can follow").Style(style.FontSize(13), style.FontWeight(style.Semibold), style.TextColor(p.text))
				})
				for _, line := range []string{
					"Pirate Bay uploaders: a username and an optional mirror domain.",
					"Ext.to uploaders: a browse page filtered to one user.",
					"RSS or Atom feeds: any feed whose items include magnet links.",
					"Magnet pages: a web page listing magnet links, named by their anchors.",
					"Every source can be enabled, disabled, edited, deleted and scraped on its own.",
				} {
					ui.Row().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
						dot(p.accent, 5)
						ui.Text(line).Style(style.FontSize(11), style.TextColor(p.muted), style.Grow(1))
					})
				}
			})
		})
	})
}

// sourceRow is one source in the list.
func (a *app) sourceRow(p palette, src store.Source) {
	ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Padding(11, 13), style.Radius(10), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.border)).Children(func() {
		ui.Box().Style(style.Width(32), style.Height(32)).Style(style.Radius(8), style.Background(p.surface2), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icons[sourceKindIcon(src.Aggregator())]).Style(style.FontSize(15), style.TextColor(p.muted))
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
				ui.Text(src.Label).Style(style.FontSize(12.5), style.FontWeight(style.Medium), style.TextColor(p.text), style.SingleLine(true))
				pill(sourceKindLabel(src.Kind), p.accent3, p.accent3.Alpha(0.14))
			})
			ui.Text(sourceDetails(src)).Style(style.FontSize(10), style.TextColor(p.faint), style.SingleLine(true))
			meta := fmt.Sprintf("%s releases · %d pages · %s", count(a.sourceCounts[src.ID]), src.Pages, agoShort(src.LastScrape))
			if src.LastError != "" {
				meta = "Last scrape failed · " + src.LastError
			}
			ui.Text(meta).Style(style.FontSize(10), style.TextColor(p.muted), style.SingleLine(true))
		})
		if src.LastError != "" {
			ui.Icon(icons["alert"]).Style(style.FontSize(13), style.TextColor(p.danger)).Tooltip(src.LastError)
		}
		enabled := ui.NewSignal(src.Enabled)
		ui.Switch(enabled, "").OnChange(func() {
			_ = a.store.SetSourceEnabled(context.Background(), src.ID, enabled.Peek())
			a.reload()
		})
		var b ui.Element
		b = iconButton(p, "source-run-"+src.ID, "refresh", "Scrape "+src.Label)
		b.OnClick(func() {
			defer a.touch()
			a.startScrapeSource(src)
		})
		b = iconButton(p, "source-edit-"+src.ID, "settings", "Edit "+src.Label)
		b.OnClick(func() {
			defer a.touch()
			a.editSource(src)
		})
		b = iconButton(p, "source-open-"+src.ID, "external", "Open source page")
		b.OnClick(func() {
			defer a.touch()
			openExternal(sourcePageURL(src.Aggregator()))
		})
		b = iconButton(p, "source-delete-"+src.ID, "trash", "Remove "+src.Label)
		b.OnClick(func() {
			defer a.touch()
			a.deleteSource(src)
		})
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

func (a *app) sourceTextField(value *string, placeholder, key, label string) {
	sig := ui.NewSignal(*value)
	ui.TextInput(sig).OnChange(func() {
		defer a.touch()
		*value = sig.Peek()
	}).Placeholder(placeholder).Key(key).Label(label)
}
