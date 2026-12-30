package scraper

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/net/html"

	"github.com/torre/app/internal/media"
)

// reMagnet finds a magnet link in a feed's text or attributes.
var reMagnet = regexp.MustCompile(`(?i)magnet:\?[^\s"'<>]+`)

// scrapeLinkSource reads a feed or a page that lists magnet links.
func (s *Scraper) scrapeLinkSource(ctx context.Context, source Source, emit func(Torrent) error) (Stats, error) {
	stats := Stats{Source: source}
	rows, err := s.fetchLinkSource(ctx, source)
	if err != nil {
		stats.Errors = append(stats.Errors, err)
		stats.Finished = time.Now()
		return stats, err
	}
	stats.Pages = 1
	if err := ctx.Err(); err != nil {
		stats.Finished = time.Now()
		return stats, err
	}
	if s.OnPage != nil {
		s.OnPage(source, 1, len(rows))
	}
	for _, t := range rows {
		if err := ctx.Err(); err != nil {
			stats.Finished = time.Now()
			return stats, err
		}
		if t.InfoHash == "" {
			continue
		}
		if !keepRelease(t.Name, t.Category, t.Info) {
			continue
		}
		stats.Found++
		if err := emit(t); err != nil {
			stats.Finished = time.Now()
			return stats, err
		}
	}
	stats.Finished = time.Now()
	return stats, nil
}

// fetchLinkSource fetches and parses a feed or magnet page.
func (s *Scraper) fetchLinkSource(ctx context.Context, source Source) ([]Torrent, error) {
	u := strings.TrimSpace(source.URL)
	if u == "" {
		return nil, fmt.Errorf("no feed URL")
	}
	body, err := s.fetchURL(ctx, u)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var rows []Torrent
	switch source.KindName() {
	case KindRSS:
		rows, err = parseRSSFeed(body, source)
		if err != nil || len(rows) == 0 {
			// A page of magnet links is a useful fallback for a feed URL
			// that turns out to be HTML, as some sites serve both.
			if links, linkErr := parseMagnetPage(body, source); linkErr == nil && len(links) > 0 {
				rows = links
				err = nil
				break
			}
		}
	case KindExtTo:
		rows, err = parseExtToPage(body, source)
	default:
		rows, err = parseMagnetPage(body, source)
	}
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].ScrapedAt = now
		if rows[i].Uploader == "" {
			rows[i].Uploader = source.Label
		}
		rows[i].Info = media.Parse(rows[i].Name, rows[i].Category)
	}
	return rows, nil
}

// fetchURL reads a page for a custom source, retrying a transient failure.
func (s *Scraper) fetchURL(ctx context.Context, u string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", s.UserAgent)
		req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml, text/html;q=0.9, */*;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		resp, err := s.Client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("%s: %s", u, resp.Status)
			continue
		}
		return body, nil
	}
	return nil, lastErr
}

// rawFeedItem is one item or entry of an RSS or Atom feed, before its
// magnet links are read.
type rawFeedItem struct {
	title      strings.Builder
	date       strings.Builder
	categories strings.Builder
	author     strings.Builder
	size       strings.Builder
	seeds      strings.Builder
	peers      strings.Builder
	body       strings.Builder
	links      []string
}

// parseXMLFeed reads the items or entries of an RSS or Atom feed,
// whatever its extensions, keeping their fields, text and link attributes.
func parseXMLFeed(data []byte) ([]rawFeedItem, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var items []rawFeedItem
	var cur *rawFeedItem
	depth, itemDepth := 0, 0
	capture, captureDepth := "", 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			name := strings.ToLower(t.Name.Local)
			if name == "item" || name == "entry" {
				cur = &rawFeedItem{}
				itemDepth = depth
				capture, captureDepth = "", 0
				continue
			}
			if cur == nil {
				continue
			}
			for _, a := range t.Attr {
				if strings.EqualFold(a.Name.Local, "href") || strings.EqualFold(a.Name.Local, "url") {
					cur.links = append(cur.links, a.Value)
				}
			}
			switch name {
			case "title":
				if cur.title.Len() == 0 {
					capture, captureDepth = "title", depth
				}
			case "pubdate", "published", "updated", "date":
				if cur.date.Len() == 0 {
					capture, captureDepth = "date", depth
				}
			case "category":
				if cur.categories.Len() > 0 {
					cur.categories.WriteString(" / ")
				}
				capture, captureDepth = "category", depth
			case "author":
				if cur.author.Len() == 0 {
					capture, captureDepth = "author", depth
				}
			case "size", "contentlength":
				if cur.size.Len() == 0 {
					capture, captureDepth = "size", depth
				}
			case "seeds", "seeders":
				if cur.seeds.Len() == 0 {
					capture, captureDepth = "seeds", depth
				}
			case "peers", "leechers":
				if cur.peers.Len() == 0 {
					capture, captureDepth = "peers", depth
				}
			}
		case xml.CharData:
			if cur == nil {
				continue
			}
			cur.body.Write(t)
			switch capture {
			case "title":
				cur.title.Write(t)
			case "date":
				cur.date.Write(t)
			case "category":
				cur.categories.Write(t)
			case "author":
				cur.author.Write(t)
			case "size":
				cur.size.Write(t)
			case "seeds":
				cur.seeds.Write(t)
			case "peers":
				cur.peers.Write(t)
			}
		case xml.EndElement:
			if cur != nil {
				if capture != "" && depth == captureDepth {
					capture, captureDepth = "", 0
				}
				name := strings.ToLower(t.Name.Local)
				if depth == itemDepth && (name == "item" || name == "entry") {
					items = append(items, *cur)
					cur = nil
					capture, captureDepth = "", 0
				}
			}
			depth--
		}
	}
	return items, nil
}

// parseRSSFeed turns an RSS or Atom feed into torrents. Items without a
// magnet link are read for an info hash in their enclosure first, as YTS
// and LimeTorrents publish .torrent links rather than magnets.
func parseRSSFeed(data []byte, source Source) ([]Torrent, error) {
	items, err := parseXMLFeed(data)
	if err != nil {
		return nil, fmt.Errorf("reading feed: %w", err)
	}
	seen := map[string]bool{}
	var out []Torrent
	for _, item := range items {
		title := strings.TrimSpace(item.title.String())
		category := strings.TrimSpace(item.categories.String())
		candidates := magnetsIn(item.body.String())
		for _, link := range item.links {
			candidates = append(candidates, magnetsIn(link)...)
		}
		type candidate struct{ hash, magnet, name string }
		var rows []candidate
		for _, raw := range candidates {
			m, err := metainfo.ParseMagnetUri(raw)
			if err != nil {
				continue
			}
			hash := m.InfoHash.HexString()
			name := title
			if name == "" {
				name = m.DisplayName
			}
			rows = append(rows, candidate{hash: hash, magnet: raw, name: name})
		}
		if len(rows) == 0 {
			if hash := infoHashIn(item.links); hash != "" {
				name := title
				if name == "" {
					name = hash
				}
				rows = append(rows, candidate{hash: hash, magnet: magnetFromHash(hash, name), name: name})
			}
		}
		uploaded := parseFeedDate(item.date.String())
		size := parseFeedInt(item.size.String())
		if size == 0 {
			size = feedTextSize(item.body.String())
		}
		seeds := atoi(item.seeds.String())
		if seeds == 0 {
			seeds = feedTextInt(item.body.String(), reFeedSeeds)
		}
		peers := atoi(item.peers.String())
		if peers == 0 {
			peers = feedTextInt(item.body.String(), reFeedPeers)
		}
		for _, row := range rows {
			if seen[row.hash] {
				continue
			}
			name := strings.TrimSpace(row.name)
			if name == "" {
				name = row.hash
			}
			info := media.Parse(name, category)
			if !keepRelease(name, category, info) {
				continue
			}
			seen[row.hash] = true
			out = append(out, Torrent{
				InfoHash:   row.hash,
				Name:       name,
				Magnet:     row.magnet,
				Category:   category,
				Uploader:   source.Label,
				UploadedAt: uploaded,
				Size:       size,
				Seeders:    seeds,
				Leechers:   peers,
			})
		}
	}
	return out, nil
}

// keepRelease drops everything a cinema library cannot use. A release is
// kept when its title is a film or an episode, or when its category says it
// is a film, series or other video. XXX and non-video categories go.
func keepRelease(name, category string, info media.Info) bool {
	cat := strings.ToLower(strings.TrimSpace(category))
	for _, bad := range []string{
		"xxx", "porn", "adult", "hentai", "music", "audio", "audiobook",
		"ebook", "books", "software", "game", "android", "ios", "console",
		"nintendo", "playstation", "xbox", "sport", "news", "podcast", "radio",
		"other - other", "other/other",
	} {
		if strings.Contains(cat, bad) {
			return false
		}
	}
	if !englishOrSubbed(name) {
		return false
	}
	if info.Kind == media.Movie || info.Kind == media.Show {
		return true
	}
	// A feed without categories is trusted: the sources Torre ships all
	// describe films or episodes even when an item's name is unusual.
	if cat == "" {
		return true
	}
	return strings.Contains(cat, "movie") || strings.Contains(cat, "film") ||
		strings.Contains(cat, "tv") || strings.Contains(cat, "series") ||
		strings.Contains(cat, "documentary") || strings.Contains(cat, "cam") ||
		strings.Contains(cat, "video")
}

// englishOrSubbed rejects a release that is tagged as a non-English
// language without an English, dual-audio or subtitle marker. Title words
// such as "The Italian Job" are not language tags; only all-capitals tags
// such as GERMAN, FRENCH, ITA or VOSTFR are treated as such.
func englishOrSubbed(name string) bool {
	hasForeign, hasEnglish := false, false
	for _, token := range strings.FieldsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) {
		upper := strings.ToUpper(token)
		if englishReleaseTags[upper] {
			hasEnglish = true
		}
		if nonEnglishReleaseTags[upper] && (token == upper || upper == "TRUEFRENCH" || upper == "VOSTFR") {
			hasForeign = true
		}
	}
	if hasForeign && !hasEnglish {
		return false
	}
	// A title written mostly in another script is not an English release
	// unless it also says it has English audio or subtitles.
	return hasEnglish || latinMajority(name)
}

// latinMajority reports whether a name is mostly written in the Latin
// alphabet, so a Korean, Chinese, Japanese or Cyrillic-only title is left
// out when it carries no English marker.
func latinMajority(name string) bool {
	latin, other := 0, 0
	for _, r := range name {
		if !unicode.IsLetter(r) {
			continue
		}
		if unicode.Is(unicode.Latin, r) {
			latin++
		} else {
			other++
		}
	}
	if other == 0 {
		return true
	}
	return latin >= other*2
}

// englishReleaseTags are tokens that promise English audio or subtitles.
var englishReleaseTags = map[string]bool{
	"ENG": true, "ENGLISH": true, "MULTI": true, "DUAL": true,
	"SUB": true, "SUBS": true, "SUBBED": true, "SUBTITLE": true,
	"SUBTITLES": true,
}

// nonEnglishReleaseTags are language tags that mark a release as foreign.
var nonEnglishReleaseTags = map[string]bool{
	"GERMAN": true, "FRENCH": true, "ITALIAN": true, "ITA": true,
	"SPANISH": true, "SPA": true, "ESP": true, "RUSSIAN": true, "RUS": true,
	"HINDI": true, "HIN": true, "TAMIL": true, "TAM": true,
	"TELUGU": true, "TEL": true, "KOREAN": true, "KOR": true,
	"JAPANESE": true, "JPN": true, "CHINESE": true, "CHI": true,
	"MANDARIN": true, "CANTONESE": true, "POLISH": true, "POL": true,
	"TURKISH": true, "TUR": true, "ARABIC": true, "ARA": true,
	"PORTUGUESE": true, "POR": true, "DUTCH": true, "NLD": true,
	"SWEDISH": true, "SWE": true, "DANISH": true, "DAN": true,
	"NORWEGIAN": true, "NOR": true, "FINNISH": true, "FIN": true,
	"GREEK": true, "GRE": true, "HEBREW": true, "HEB": true,
	"CZECH": true, "CZE": true, "HUNGARIAN": true, "HUN": true,
	"ROMANIAN": true, "ROM": true, "THAI": true, "THA": true,
	"VIETNAMESE": true, "VIE": true, "INDONESIAN": true, "IND": true,
	"MALAY": true, "MAL": true, "TAGALOG": true, "TAG": true,
	"FILIPINO": true, "FIL": true, "VOSTFR": true, "TRUEFRENCH": true,
	"VF": true, "VO": true,
}

// parseFeedInt reads a byte count or a human size from a feed field.
func parseFeedInt(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	return ParseSize(s)
}

var (
	reFeedSize   = regexp.MustCompile(`(?i)\bSize:\s*([0-9]+(?:\.[0-9]+)?\s*[KMGT]i?B)\b`)
	reFeedSeeds  = regexp.MustCompile(`(?i)\b(?:Seeds|Seeders):\s*([0-9]+)`)
	reFeedPeers  = regexp.MustCompile(`(?i)\b(?:Peers|Leechers):\s*([0-9]+)`)
	reSizeInText = regexp.MustCompile(`(?i)[0-9]+(?:\.[0-9]+)?\s*[KMGT]i?B\b`)
)

// feedTextSize reads a "Size: 2.24 GB" line from a feed description.
func feedTextSize(body string) int64 {
	if m := reFeedSize.FindStringSubmatch(body); m != nil {
		return ParseSize(m[1])
	}
	return 0
}

// feedTextInt reads a "Seeds: 14" or "Leechers: 9" line from a description.
func feedTextInt(body string, re *regexp.Regexp) int {
	if m := re.FindStringSubmatch(body); m != nil {
		return atoi(m[1])
	}
	return 0
}

// reInfoHash finds a bare 40-character SHA-1 in a link.
var reInfoHash = regexp.MustCompile(`(?i)\b[0-9a-f]{40}\b`)

// infoHashIn returns the first info hash a list of links carries. YTS and
// LimeTorrents put it in the path of their .torrent enclosure.
func infoHashIn(links []string) string {
	for _, link := range links {
		if hash := reInfoHash.FindString(link); hash != "" {
			return strings.ToLower(hash)
		}
	}
	return ""
}

// feedTrackers keep a magnet built from an enclosure discoverable when the
// feed does not publish a magnet of its own.
var feedTrackers = []string{
	"udp://tracker.opentrackr.org:1337/announce",
	"udp://open.stealth.si:80/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://exodus.desync.com:6969/announce",
	"udp://tracker.openbittorrent.com:6969/announce",
}

// magnetFromHash builds a magnet for a feed item that only linked its
// .torrent file.
func magnetFromHash(hash, name string) string {
	var b strings.Builder
	b.WriteString("magnet:?xt=urn:btih:")
	b.WriteString(strings.ToLower(hash))
	if name != "" {
		b.WriteString("&dn=")
		b.WriteString(url.QueryEscape(name))
	}
	for _, tracker := range feedTrackers {
		b.WriteString("&tr=")
		b.WriteString(url.QueryEscape(tracker))
	}
	return b.String()
}

// parseMagnetPage reads every magnet link of a web page, naming each with
// the nearest anchor text when it has one.
func parseMagnetPage(data []byte, source Source) ([]Torrent, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	seen := map[string]int{}
	var out []Torrent
	add := func(raw, name string) {
		raw = trimMagnet(raw)
		m, err := metainfo.ParseMagnetUri(raw)
		if err != nil {
			return
		}
		hash := m.InfoHash.HexString()
		name = magnetRowName(name, m.DisplayName, hash)
		if i, ok := seen[hash]; ok {
			// A named anchor is better than a bare link from the page text.
			if weakMagnetName(out[i].Name, hash) && !weakMagnetName(name, hash) {
				out[i].Name = name
			}
			return
		}
		seen[hash] = len(out)
		out = append(out, Torrent{
			InfoHash: hash,
			Name:     name,
			Magnet:   raw,
			Uploader: source.Label,
		})
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				value := strings.TrimSpace(a.Val)
				if strings.HasPrefix(strings.ToLower(value), "magnet:") {
					name := ""
					if n.Data == "a" {
						name = textOf(n)
					}
					add(value, name)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	for _, raw := range magnetsIn(textOf(doc)) {
		add(raw, "")
	}
	return out, nil
}

// magnetRowName picks the best name a magnet link offers: its anchor text,
// then its display name, then the hash. Generic anchors such as "Magnet" and
// site tags left by an indexer are cleaned away.
func magnetRowName(anchor, displayName, hash string) string {
	name := strings.TrimSpace(anchor)
	if isGenericMagnetName(name) {
		name = strings.TrimSpace(displayName)
	}
	name = stripSiteTag(name)
	if name == "" {
		name = hash
	}
	return name
}

// weakMagnetName reports whether a name says nothing about the release.
func weakMagnetName(name, hash string) bool {
	name = strings.TrimSpace(name)
	return name == "" || strings.EqualFold(name, hash) || isGenericMagnetName(name)
}

// isGenericMagnetName is true for button text that is not a release name.
func isGenericMagnetName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "magnet", "magnet link", "magnet uri", "download", "download magnet",
		"download torrent", "torrent", "dl", "get", "get torrent":
		return true
	}
	return false
}

// reSiteTag matches an indexer's leading tag such as "[bitsearch.to]".
var reSiteTag = regexp.MustCompile(`^\s*\[[a-z0-9][a-z0-9.-]*\.[a-z]{2,}\]\s*`)

// stripSiteTag removes the site tag some indexers prepend to a display name.
func stripSiteTag(name string) string {
	if loc := reSiteTag.FindStringIndex(name); loc != nil {
		return strings.TrimSpace(name[loc[1]:])
	}
	return name
}

// parseExtToPage reads the torrent rows of an ext.to browse page. The page
// gives the title, category, size, age, seeds and leechers in a table row,
// with the magnet link beside the title.
func parseExtToPage(data []byte, source Source) ([]Torrent, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	seen := map[string]bool{}
	var out []Torrent
	for _, tr := range findElements(doc, "tr") {
		cells := childElements(tr, "td")
		if len(cells) < 5 {
			continue
		}
		title, category := "", ""
		for _, a := range findElements(cells[0], "a") {
			href, _ := attr(a, "href")
			if hasClass(a, "torrent-title-link") {
				title = strings.TrimSpace(textOf(a))
				continue
			}
			if extToCategoryHref(href) {
				category = strings.TrimSpace(textOf(a))
				break
			}
		}
		if title == "" || category == "" {
			continue
		}
		a := findMagnet(cells[0])
		if a == nil {
			continue
		}
		href, ok := attr(a, "href")
		if !ok {
			continue
		}
		magnet := html.UnescapeString(href)
		hash := infoHashOf(magnet)
		if hash == "" || seen[hash] {
			continue
		}
		info := media.Parse(title, category)
		if !keepRelease(title, category, info) {
			continue
		}
		seen[hash] = true
		t := Torrent{
			InfoHash: hash,
			Name:     title,
			Magnet:   magnet,
			Category: category,
			Uploader: source.Label,
		}
		if len(cells) > 1 {
			t.Size = sizeInText(cellValue(textOf(cells[1]), "Size"))
		}
		if len(cells) > 2 {
			t.UploadedAt = ParseUploaded(cellValue(textOf(cells[2]), "Age"), now)
		}
		if len(cells) > 3 {
			t.Seeders = atoi(cellValue(textOf(cells[3]), "Seeds"))
		}
		if len(cells) > 4 {
			t.Leechers = atoi(cellValue(textOf(cells[4]), "Leechs"))
		}
		out = append(out, t)
	}
	return out, nil
}

// extToCategoryHref reports whether an ext.to link points at a top-level
// category, as "/tv/" or "/movies/", or a category filter.
func extToCategoryHref(href string) bool {
	u, err := url.Parse(href)
	if err != nil {
		return false
	}
	if strings.HasPrefix(u.Path, "/browse/") && strings.HasPrefix(u.Query().Get("filter"), "c=") {
		return true
	}
	p := strings.Trim(u.Path, "/")
	if p == "" || strings.Contains(p, "/") {
		return false
	}
	switch p {
	case "tv", "movies", "anime", "xxx", "music", "games", "software", "books", "other", "sport":
		return true
	}
	return false
}

// cellValue collapses a table cell's whitespace and drops its heading, as in
// "Size\u00a0 202.0 MB" becoming "202.0 MB".
func cellValue(text, heading string) string {
	text = strings.ReplaceAll(text, "\u00a0", " ")
	text = strings.Join(strings.Fields(text), " ")
	if strings.HasPrefix(strings.ToLower(text), strings.ToLower(heading)) {
		text = strings.TrimSpace(text[len(heading):])
	}
	return text
}

// sizeInText finds the first human size in a page cell.
func sizeInText(s string) int64 {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	if m := reSizeInText.FindString(s); m != "" {
		return ParseSize(m)
	}
	return 0
}

// magnetsIn returns the magnet links in values, without duplicates.
func magnetsIn(values ...string) []string {
	var out []string
	for _, value := range values {
		for _, m := range reMagnet.FindAllString(value, -1) {
			out = append(out, trimMagnet(m))
		}
	}
	return out
}

// trimMagnet drops punctuation that followed a magnet link in prose.
func trimMagnet(s string) string {
	return strings.TrimRight(strings.TrimSpace(s), ".,;:)]}")
}

// parseFeedDate reads the date an RSS or Atom item shows.
func parseFeedDate(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
