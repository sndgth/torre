package scraper

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// searchPage is a small Pirate Bay search results page.
const searchPage = `<!DOCTYPE html>
<html><body>
<h2><span>Search results: the matrix</span>&nbsp;Displaying hits from 30 to 60 (approx 2107 found)</h2>
<table id="searchResult">
<tr class="header"><th>Type</th><th>Name</th><th>Uploaded</th><th></th><th>Size</th><th>SE</th><th>LE</th><th>ULed by</th></tr>
<tr>
<td class="vertTh"><a href="/browse/207">Video &gt; HD - Movies</a></td>
<td><a href="/torrent/7349687/The_Matrix">The Matrix (1999) 1080p BrRip x264</a></td>
<td>06-13&nbsp;2012</td>
<td><a href="magnet:?xt=urn:btih:D7A46713EAEE18C746B3254B7D1492A50FD9D6CE&amp;dn=The+Matrix">magnet</a></td>
<td align="right">1.86&nbsp;GiB</td>
<td align="right">887</td>
<td align="right">185</td>
<td><a href="/user/YIFY/">YIFY</a></td>
</tr>
<tr class="alt">
<td class="vertTh"><a href="/browse/205">Video &gt; TV shows</a></td>
<td><a href="/torrent/81783074/Matrix">The Matrix Reloaded S01E01 720p</a></td>
<td>01-12&nbsp;20:39</td>
<td><a href="magnet:?xt=urn:btih:E0593A3DAB881080EFECB54BA6551D4B2D329BF1&amp;dn=Reloaded">magnet</a></td>
<td align="right">2.0&nbsp;GiB</td>
<td align="right">31</td>
<td align="right">4</td>
<td><a href="/user/jajaja/">jajaja</a></td>
</tr>
</table>
</body></html>`

func TestSearchBuildsTheSiteURLAndParsesResults(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(searchPage))
	}))
	defer srv.Close()

	s := New()
	s.BaseURL = srv.URL
	s.Delay = 0
	res, err := s.Search(context.Background(), SearchOptions{
		Query:    "the matrix",
		Page:     2,
		Sort:     SearchSortOldest,
		Category: "205",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "/search/the%20matrix/2/4/205"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if res.Page != 2 || res.Query != "the matrix" {
		t.Errorf("page/query = %d/%q", res.Page, res.Query)
	}
	if res.Total != 2107 {
		t.Errorf("total = %d, want 2107", res.Total)
	}
	if res.HasNext {
		t.Error("HasNext = true with two rows")
	}
	if len(res.Torrents) != 2 {
		t.Fatalf("got %d torrents", len(res.Torrents))
	}
	first := res.Torrents[0]
	if first.Name != "The Matrix (1999) 1080p BrRip x264" {
		t.Errorf("name = %q", first.Name)
	}
	if first.InfoHash != "d7a46713eaee18c746b3254b7d1492a50fd9d6ce" {
		t.Errorf("info hash = %q", first.InfoHash)
	}
	if first.Category != "Video > HD - Movies" || first.CategoryID != "207" {
		t.Errorf("category = %q/%q", first.Category, first.CategoryID)
	}
	if first.Uploader != "YIFY" {
		t.Errorf("uploader = %q", first.Uploader)
	}
	if first.Size != 1997159792 || first.Seeders != 887 || first.Leechers != 185 {
		t.Errorf("size/seeders/leechers = %d/%d/%d", first.Size, first.Seeders, first.Leechers)
	}
	if first.UploadedAt.IsZero() || first.ScrapedAt.IsZero() {
		t.Error("dates are zero")
	}
	if first.Info.Title == "" {
		t.Error("the release name was not parsed")
	}
	second := res.Torrents[1]
	if second.Info.Kind == "" {
		t.Error("the second release has no media kind")
	}
}

func TestSearchNeedsAQuery(t *testing.T) {
	s := New()
	if _, err := s.Search(context.Background(), SearchOptions{Query: "   "}); err == nil {
		t.Fatal("expected an error for an empty query")
	}
}

func TestSearchOrderBy(t *testing.T) {
	cases := map[string]string{
		SearchSortSeeders: "99",
		SearchSortNewest:  "3",
		SearchSortOldest:  "4",
		SearchSortLargest: "5",
		"":                "99",
	}
	for sort, want := range cases {
		if got := searchOrderBy(sort); got != want {
			t.Errorf("searchOrderBy(%q) = %q, want %q", sort, got, want)
		}
	}
}

func TestSearchReportsAHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "blocked", http.StatusForbidden)
	}))
	defer srv.Close()
	s := New()
	s.BaseURL = srv.URL
	if _, err := s.Search(context.Background(), SearchOptions{Query: "matrix"}); err == nil {
		t.Fatal("expected an error for a forbidden response")
	} else if errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	} else if !strings.Contains(err.Error(), "403") {
		t.Errorf("error = %v, want the status", err)
	}
}
