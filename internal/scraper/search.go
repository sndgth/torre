package scraper

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/torre/app/internal/media"
)

var reSearchTotal = regexp.MustCompile(`(?i)(?:approx |about )?([0-9][0-9,]*)\s+found`)

// SearchSort is how the site orders its search results. The site takes an
// orderby number in the URL; these names keep the interface readable.
const (
	SearchSortSeeders = "seeders" // 99, most seeders first
	SearchSortNewest  = "newest"  // 3, newest uploads first
	SearchSortOldest  = "oldest"  // 4, oldest uploads first
	SearchSortLargest = "largest" // 5, largest releases first
)

// SearchOptions is one search of the site itself: what to search for, and
// how to order and narrow the results.
type SearchOptions struct {
	Query string
	// BaseURL is the site to search, defaulting to the scraper's.
	BaseURL string
	// Page is the site's page number, starting at 1.
	Page int
	// Sort is one of the SearchSort constants.
	Sort string
	// Category is the site's category number, such as "201" for films and
	// "205" for TV. Empty or "0" searches every category.
	Category string
}

// SearchResult is a page of the site's search results.
type SearchResult struct {
	Torrents []Torrent
	Query    string
	Page     int
	// Total is the site's approximate number of matches, when the page
	// states it, and 0 when it does not.
	Total   int
	HasNext bool
}

// Search reads the site's own search results. Unlike a scrape it is not
// limited to the uploaders Torre follows, so it finds old releases that no
// scrape ever indexed.
func (s *Scraper) Search(ctx context.Context, opts SearchOptions) (SearchResult, error) {
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		return SearchResult{}, errors.New("type something to search for")
	}
	page := opts.Page
	if page < 1 {
		page = 1
	}
	base := strings.TrimRight(opts.BaseURL, "/")
	if base == "" {
		base = strings.TrimRight(s.BaseURL, "/")
	}
	category := strings.TrimSpace(opts.Category)
	if category == "" {
		category = "0"
	}
	u := fmt.Sprintf("%s/search/%s/%d/%s/%s",
		base, url.PathEscape(query), page, searchOrderBy(opts.Sort), url.PathEscape(category))
	body, err := s.fetch(ctx, u)
	if err != nil {
		return SearchResult{}, fmt.Errorf("searching %s: %w", u, err)
	}
	rows, err := ParsePage(string(body), base)
	if err != nil {
		return SearchResult{}, fmt.Errorf("reading the search results: %w", err)
	}
	now := time.Now()
	out := make([]Torrent, 0, len(rows))
	seen := map[string]bool{}
	for i := range rows {
		key := rows[i].InfoHash
		if key == "" {
			key = rows[i].TPBID
		}
		if key != "" && seen[key] {
			continue
		}
		seen[key] = true
		rows[i].ScrapedAt = now
		rows[i].Info = media.Parse(rows[i].Name, rows[i].Category)
		if rows[i].Uploader == "" {
			rows[i].Uploader = "The Pirate Bay"
		}
		out = append(out, rows[i])
	}
	return SearchResult{
		Torrents: out,
		Query:    query,
		Page:     page,
		Total:    parseSearchTotal(string(body)),
		HasNext:  len(rows) >= 30,
	}, nil
}

// searchOrderBy maps a sort name to the site's orderby number. The
// numbers are the site's own, as its column headings link them.
func searchOrderBy(sort string) string {
	switch sort {
	case SearchSortNewest:
		return "3"
	case SearchSortOldest:
		return "4"
	case SearchSortLargest:
		return "5"
	}
	return "99"
}

// parseSearchTotal reads "approx 2107 found" from a results page.
func parseSearchTotal(page string) int {
	m := reSearchTotal.FindStringSubmatch(page)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	if err != nil {
		return 0
	}
	return n
}
