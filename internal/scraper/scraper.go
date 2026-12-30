// Package scraper reads the torrents an uploader published, and the films
// and series an RSS, Atom or magnet page lists.
package scraper

import (
	"context"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/torre/app/internal/media"
)

// DefaultBaseURL is the site the app scrapes by default.
const DefaultBaseURL = "https://piratebay.party"

// DefaultUserAgent identifies the app politely.
const DefaultUserAgent = "Torre/0.1 (desktop torrent player)"

// Source kinds. A source with no kind is a Pirate Bay uploader.
const (
	KindPirateBay = "piratebay"
	KindRSS       = "rss"
	KindMagnet    = "magnet"
	KindExtTo     = "extto"
)

// Source is an uploader or feed whose torrents the app follows.
type Source struct {
	ID      string `json:"id"`
	Kind    string `json:"kind,omitempty"`
	User    string `json:"user,omitempty"`
	Label   string `json:"label"`
	BaseURL string `json:"baseUrl,omitempty"`
	URL     string `json:"url,omitempty"`
}

// KindName returns the source's kind, treating the empty kind as the
// Pirate Bay uploader it was before kinds existed.
func (s Source) KindName() string {
	switch kind := strings.ToLower(strings.TrimSpace(s.Kind)); kind {
	case KindRSS, "atom", "feed":
		return KindRSS
	case KindMagnet, "html", "links":
		return KindMagnet
	case KindExtTo, "ext", "exttorrent", "extratorrent":
		return KindExtTo
	}
	return KindPirateBay
}

// PagesFor returns how many pages a scrape asks of this source.
func (s Source) PagesFor(pages int) int {
	if s.KindName() != KindPirateBay {
		return 1
	}
	return max(pages, 1)
}

// DefaultSources are the uploaders Torre follows out of the box.
var DefaultSources = []Source{
	{ID: "jajaja", User: "jajaja", Label: "jajaja"},
	{ID: "donk0013", User: "Donk0013", Label: "Donk0013"},
	{ID: "cybotage", User: "Cybotage", Label: "Cybotage"},
	{ID: "bone", User: ".BONE.", Label: ".BONE."},
	{
		ID:    "extto-uindex",
		Kind:  KindExtTo,
		Label: "UIndex (ext.to)",
		URL:   "https://extto.org/browse/?filter=u=uindex&user_nick=uindex&with_adult=1",
	},
}

// Torrent is one row of an uploader's page.
type Torrent struct {
	InfoHash   string     `json:"infoHash"`
	Name       string     `json:"name"`
	Magnet     string     `json:"magnet"`
	TPBID      string     `json:"tpbId"`
	TPBURL     string     `json:"tpbUrl"`
	Category   string     `json:"category"`
	CategoryID string     `json:"categoryId"`
	Uploader   string     `json:"uploader"`
	UploadedAt time.Time  `json:"uploadedAt"`
	Size       int64      `json:"size"`
	Seeders    int        `json:"seeders"`
	Leechers   int        `json:"leechers"`
	ScrapedAt  time.Time  `json:"scrapedAt"`
	Info       media.Info `json:"-"`
}

// Stats reports what a scrape did.
type Stats struct {
	Source   Source
	Pages    int
	Found    int
	New      int
	Updated  int
	Errors   []error
	Finished time.Time
}

// Scraper fetches uploader pages.
type Scraper struct {
	BaseURL   string
	UserAgent string
	Client    *http.Client
	// Delay is the least time between two requests. Zero means 900 ms.
	Delay time.Duration
	// OnPage, when set, hears each page as it was read.
	OnPage func(source Source, page int, found int)
}

// New returns a scraper with the default site and a browser-like client.
func New() *Scraper {
	return &Scraper{
		BaseURL:   DefaultBaseURL,
		UserAgent: DefaultUserAgent,
		Client: &http.Client{
			Timeout: 30 * time.Second,
		},
		Delay: 900 * time.Millisecond,
	}
}

// ScrapeUser fetches up to pages pages of user's uploads, newest first,
// and calls emit for each torrent. It is polite: one request at a time,
// Delay apart, and it stops on the first page without rows.
func (s *Scraper) ScrapeUser(ctx context.Context, source Source, pages int, emit func(Torrent) error) (Stats, error) {
	if source.KindName() != KindPirateBay {
		return s.scrapeLinkSource(ctx, source, emit)
	}
	stats := Stats{Source: source}
	if pages <= 0 {
		pages = 1
	}
	delay := s.Delay
	if delay <= 0 {
		delay = 900 * time.Millisecond
	}
	seen := map[string]bool{}
	for page := 1; page <= pages; page++ {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		if page > 1 {
			select {
			case <-ctx.Done():
				return stats, ctx.Err()
			case <-time.After(delay):
			}
		}
		rows, err := s.fetchPage(ctx, source, page)
		if err != nil {
			stats.Errors = append(stats.Errors, fmt.Errorf("page %d: %w", page, err))
			// Two failed pages in a row stop the source: the site is down or
			// blocking us, and hammering it helps no one.
			if len(stats.Errors) >= 2 {
				break
			}
			continue
		}
		stats.Pages++
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		if s.OnPage != nil {
			s.OnPage(source, page, len(rows))
		}
		if len(rows) == 0 {
			break
		}
		for _, t := range rows {
			if err := ctx.Err(); err != nil {
				return stats, err
			}
			key := t.InfoHash
			if key == "" {
				key = t.TPBID
			}
			if key != "" && seen[key] {
				continue
			}
			seen[key] = true
			// Uploaders are followed for films and series, even when they
			// also publish audiobooks or games.
			if !keepRelease(t.Name, t.Category, t.Info) {
				continue
			}
			stats.Found++
			if err := emit(t); err != nil {
				return stats, err
			}
		}
		if len(rows) < 30 {
			break // the last page
		}
	}
	stats.Finished = time.Now()
	return stats, nil
}

// pageURL is an uploader's page, newest first.
func (s *Scraper) pageURL(source Source, page int) string {
	base := strings.TrimRight(source.BaseURL, "/")
	if base == "" {
		base = strings.TrimRight(s.BaseURL, "/")
	}
	user := url.PathEscape(source.User)
	// 3 is the site's "uploaded" sort, newest first; 0 is descending.
	return fmt.Sprintf("%s/user/%s/%d/3/0", base, user, page)
}

func (s *Scraper) fetchPage(ctx context.Context, source Source, page int) ([]Torrent, error) {
	u := s.pageURL(source, page)
	body, err := s.fetch(ctx, u)
	if err != nil {
		return nil, err
	}
	rows, err := ParsePage(string(body), s.BaseURL)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range rows {
		rows[i].ScrapedAt = now
		rows[i].Uploader = source.Label
		rows[i].Info = media.Parse(rows[i].Name, rows[i].Category)
	}
	return rows, nil
}

// fetch reads a page of the site, retrying a failed request twice.
func (s *Scraper) fetch(ctx context.Context, u string) ([]byte, error) {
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
		req.Header.Set("Accept", "text/html,application/xhtml+xml")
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
			// A 4xx other than a rate limit is the site's answer; asking
			// again only hammers it. Server errors and 429 are worth a retry.
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				break
			}
			continue
		}
		return body, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%s: no response", u)
	}
	return nil, lastErr
}

// ParsePage reads the torrent rows of an uploader page.
func ParsePage(page, baseURL string) ([]Torrent, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}
	table := findTable(doc)
	if table == nil {
		return nil, nil
	}
	base, _ := url.Parse(baseURL)
	var out []Torrent
	for _, tr := range findElements(table, "tr") {
		if hasClass(tr, "header") {
			continue
		}
		cells := childElements(tr, "td")
		if len(cells) < 7 {
			continue
		}
		t := Torrent{}
		// Category, at the first cell: its link and its text.
		if a := firstElement(cells[0], "a"); a != nil {
			t.Category = strings.TrimSpace(textOf(a))
			if href, ok := attr(a, "href"); ok {
				if id := browseID(href); id != "" {
					t.CategoryID = id
				}
				t.Category = strings.ReplaceAll(t.Category, "&gt;", ">")
			}
		}
		if t.Category == "" {
			t.Category = strings.TrimSpace(textOf(cells[0]))
		}
		// Title and its detail page.
		if a := firstElement(cells[1], "a"); a != nil {
			t.Name = strings.TrimSpace(textOf(a))
			if href, ok := attr(a, "href"); ok {
				if abs := absolute(base, href); abs != "" {
					t.TPBURL = abs
				}
				if id := torrentID(href); id != "" {
					t.TPBID = id
				}
			}
		}
		t.Name = strings.TrimSpace(t.Name)
		if t.Name == "" {
			continue
		}
		// Uploaded, as an age or a date.
		uploaded := strings.TrimSpace(textOf(cells[2]))
		t.UploadedAt = ParseUploaded(uploaded, time.Now())
		// The magnet link, and the info hash in it.
		if a := findMagnet(cells[3]); a != nil {
			if href, ok := attr(a, "href"); ok {
				t.Magnet = html.UnescapeString(href)
				t.InfoHash = infoHashOf(t.Magnet)
			}
		}
		if t.Magnet == "" {
			if a := findMagnet(tr); a != nil {
				if href, ok := attr(a, "href"); ok {
					t.Magnet = html.UnescapeString(href)
					t.InfoHash = infoHashOf(t.Magnet)
				}
			}
		}
		t.Size = ParseSize(strings.TrimSpace(textOf(cells[4])))
		t.Seeders = atoi(textOf(cells[5]))
		t.Leechers = atoi(textOf(cells[6]))
		if len(cells) > 7 {
			// Search pages and uploader pages end with the uploader.
			t.Uploader = strings.TrimSpace(textOf(cells[7]))
		}
		out = append(out, t)
	}
	return out, nil
}

func findTable(n *html.Node) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "table" {
			if id, _ := attr(n, "id"); id == "searchResult" {
				found = n
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return found
}

func childElements(n *html.Node, tag string) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (tag == "" || c.Data == tag) {
			out = append(out, c)
		}
	}
	return out
}

func findElements(n *html.Node, tag string) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == tag {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

func firstElement(n *html.Node, tag string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == tag {
			found = n
			return
		}
		for c := n.FirstChild; c != nil && found == nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return found
}

func findMagnet(n *html.Node) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			if href, ok := attr(n, "href"); ok && strings.HasPrefix(strings.ToLower(href), "magnet:") {
				found = n
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return found
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func attr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val, true
		}
	}
	return "", false
}

func hasClass(n *html.Node, class string) bool {
	v, ok := attr(n, "class")
	if !ok {
		return false
	}
	for _, f := range strings.Fields(v) {
		if f == class {
			return true
		}
	}
	return false
}

var reTorrentID = regexp.MustCompile(`/torrent/(\d+)`)
var reBrowseID = regexp.MustCompile(`/browse/(\d+)`)

func torrentID(href string) string {
	if m := reTorrentID.FindStringSubmatch(href); m != nil {
		return m[1]
	}
	return ""
}

func browseID(href string) string {
	if m := reBrowseID.FindStringSubmatch(href); m != nil {
		return m[1]
	}
	return ""
}

func absolute(base *url.URL, href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if u.IsAbs() {
		return u.String()
	}
	if base == nil {
		return href
	}
	return base.ResolveReference(u).String()
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// ParseSize reads a site size such as "192.27 MiB" or "1.66 GiB".
func ParseSize(s string) int64 {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(fields[0], ",", ""), 64)
	if err != nil {
		return 0
	}
	unit := ""
	if len(fields) > 1 {
		unit = strings.ToLower(fields[1])
	}
	mult := float64(1)
	switch unit {
	case "kib", "kb":
		mult = 1 << 10
	case "mib", "mb":
		mult = 1 << 20
	case "gib", "gb":
		mult = 1 << 30
	case "tib", "tb":
		mult = 1 << 40
	}
	return int64(value * mult)
}

// ParseUploaded reads the age or date a listing shows: "40 mins ago",
// "2 days ago", "11-05 21:22", or "11-05 2019".
func ParseUploaded(s string, now time.Time) time.Time {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", " ")))
	if s == "" {
		return time.Time{}
	}
	switch {
	case s == "today":
		return now
	case s == "yesterday":
		return now.AddDate(0, 0, -1)
	case strings.HasPrefix(s, "today "):
		if t, err := time.Parse("2006-01-02 15:04", now.Format("2006-01-02")+" "+strings.TrimPrefix(s, "today ")); err == nil {
			return t
		}
	}
	// Relative ages.
	if strings.HasSuffix(s, " ago") {
		fields := strings.Fields(strings.TrimSuffix(s, " ago"))
		if len(fields) >= 2 {
			n, err := strconv.Atoi(fields[0])
			if err == nil {
				unit := strings.TrimSuffix(fields[1], "s")
				switch unit {
				case "min", "minute":
					return now.Add(-time.Duration(n) * time.Minute)
				case "hour":
					return now.Add(-time.Duration(n) * time.Hour)
				case "day":
					return now.AddDate(0, 0, -n)
				case "week":
					return now.AddDate(0, 0, -7*n)
				case "month":
					return now.AddDate(0, -n, 0)
				case "year":
					return now.AddDate(-n, 0, 0)
				}
			}
		}
	}
	// "11-05 21:22": month-day and time, this year unless that is ahead.
	if t, err := time.ParseInLocation("01-02 15:04", s, now.Location()); err == nil {
		t = time.Date(now.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
		if t.After(now.Add(24 * time.Hour)) {
			t = t.AddDate(-1, 0, 0)
		}
		return t
	}
	// "11-05 2019".
	if t, err := time.ParseInLocation("01-02 2006", s, now.Location()); err == nil {
		return t
	}
	// "2025-11-10 12:34:56" and dates without times.
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, now.Location()); err == nil {
			return t
		}
	}
	return time.Time{}
}

// infoHashOf reads the btih hash of a magnet, as lowercase hex.
func infoHashOf(magnet string) string {
	u, err := url.Parse(magnet)
	if err != nil {
		return ""
	}
	for _, xt := range u.Query()["xt"] {
		const prefix = "urn:btih:"
		if len(xt) < len(prefix) || !strings.EqualFold(xt[:len(prefix)], prefix) {
			continue
		}
		hash := xt[len(prefix):]
		if len(hash) == 40 {
			if b, err := hex.DecodeString(hash); err == nil {
				return strings.ToLower(hex.EncodeToString(b))
			}
		}
		if len(hash) == 32 {
			if b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(hash)); err == nil && len(b) == 20 {
				return hex.EncodeToString(b)
			}
		}
		return strings.ToLower(hash)
	}
	return ""
}
