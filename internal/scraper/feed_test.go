package scraper

import (
	"strings"
	"testing"

	"github.com/torre/app/internal/media"
)

const (
	feedHash1 = "1111111111111111111111111111111111111111"
	feedHash2 = "2222222222222222222222222222222222222222"
)

func TestParseRSSFeed(t *testing.T) {
	feed := `<?xml version="1.0"?>
<rss version="2.0" xmlns:torrent="https://example.com/torrent">
 <channel>
  <title>Example uploader</title>
  <item>
   <title>Some.Show.S01E01.1080p.WEB-DL</title>
   <link>magnet:?xt=urn:btih:` + feedHash1 + `&amp;dn=Some.Show.S01E01</link>
   <pubDate>Mon, 02 Jan 2006 15:04:05 -0700</pubDate>
  </item>
  <item>
   <title>Another.Film.2024.2160p</title>
   <description><![CDATA[<a href="magnet:?xt=urn:btih:` + feedHash2 + `&amp;dn=Another.Film">download</a>]]></description>
  </item>
  <item><title>No magnet here</title><link>https://example.com/page</link></item>
 </channel>
</rss>`
	rows, err := parseRSSFeed([]byte(feed), Source{Kind: KindRSS, Label: "Example"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
	}
	if rows[0].InfoHash != feedHash1 || rows[0].Name != "Some.Show.S01E01.1080p.WEB-DL" || rows[0].Uploader != "Example" {
		t.Fatalf("first row = %+v", rows[0])
	}
	if rows[0].UploadedAt.IsZero() {
		t.Fatal("pubDate was not read")
	}
	if rows[1].InfoHash != feedHash2 || !strings.Contains(rows[1].Name, "Another.Film") {
		t.Fatalf("second row = %+v", rows[1])
	}
}

func TestParseAtomFeed(t *testing.T) {
	feed := `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
 <title>Example feed</title>
 <entry>
  <title>Show.S02E03.720p</title>
  <link rel="enclosure" href="magnet:?xt=urn:btih:` + feedHash1 + `&amp;dn=Show.S02E03" />
  <updated>2026-01-02T03:04:05Z</updated>
 </entry>
</feed>`
	rows, err := parseRSSFeed([]byte(feed), Source{Kind: KindRSS, Label: "Atom"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1: %+v", len(rows), rows)
	}
	if rows[0].InfoHash != feedHash1 || rows[0].Name != "Show.S02E03.720p" || rows[0].UploadedAt.IsZero() {
		t.Fatalf("row = %+v", rows[0])
	}
}

func TestParseMagnetPage(t *testing.T) {
	page := `<html><body>
		<a href="magnet:?xt=urn:btih:` + feedHash1 + `&amp;dn=Named">The named release</a>
		<a href="magnet:?xt=urn:btih:` + feedHash1 + `&amp;dn=Duplicate">Duplicate</a>
		<p>Extra: magnet:?xt=urn:btih:` + feedHash2 + `&amp;dn=Plain</p>
	</body></html>`
	rows, err := parseMagnetPage([]byte(page), Source{Kind: KindMagnet, Label: "Page"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
	}
	if rows[0].Name != "The named release" || rows[0].Uploader != "Page" {
		t.Fatalf("named row = %+v", rows[0])
	}
	if rows[1].InfoHash != feedHash2 || rows[1].Name != "Plain" {
		t.Fatalf("plain row = %+v", rows[1])
	}
}

func TestParseRSSFeedEnclosureHash(t *testing.T) {
	const hash = "F062CC556F2E06495DE08FE4DA6A5F9602D7681C"
	feed := `<?xml version="1.0"?>
<rss version="2.0"><channel>
 <item>
  <title>Manhood (2026) [720p] [WEBRip] [YTS]</title>
  <pubDate>Thu, 19 Nov 2026 10:28:22 +0100</pubDate>
  <size>842000000</size>
  <enclosure url="https://yts.pw/torrent/download/` + hash + `" length="10000" type="application/x-bittorrent" />
 </item>
</channel></rss>`
	rows, err := parseRSSFeed([]byte(feed), Source{Kind: KindRSS, Label: "YTS"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.InfoHash != strings.ToLower(hash) {
		t.Fatalf("hash = %q", row.InfoHash)
	}
	if !strings.HasPrefix(row.Magnet, "magnet:?xt=urn:btih:"+strings.ToLower(hash)) {
		t.Fatalf("magnet = %q", row.Magnet)
	}
	if row.Name != "Manhood (2026) [720p] [WEBRip] [YTS]" || row.Size != 842000000 {
		t.Fatalf("row = %+v", row)
	}
	if row.UploadedAt.IsZero() {
		t.Fatal("pubDate was not read")
	}
}

func TestParseRSSFeedKeepsOnlyVideo(t *testing.T) {
	feed := `<?xml version="1.0"?>
<rss version="2.0" xmlns:torrent="https://example.com/torrent"><channel>
 <item><title>A.Film.2024.1080p</title><category>Movies</category><link>magnet:?xt=urn:btih:` + feedHash1 + `</link></item>
 <item><title>Some Album</title><category>Music - Music</category><link>magnet:?xt=urn:btih:` + feedHash2 + `</link></item>
 <item><title>A.Show.S01E01.1080p</title><category>TV shows</category>
  <link>magnet:?xt=urn:btih:3333333333333333333333333333333333333333</link>
  <size>374148202</size><torrent:seeds>14</torrent:seeds><torrent:peers>9</torrent:peers></item>
 <item><title>JRiver Media Center 36</title><category>Other - Other</category><link>magnet:?xt=urn:btih:4444444444444444444444444444444444444444</link></item>
</channel></rss>`
	rows, err := parseRSSFeed([]byte(feed), Source{Kind: KindRSS, Label: "Feed"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
	}
	if rows[0].Category != "Movies" || rows[1].Category != "TV shows" {
		t.Fatalf("categories = %q, %q", rows[0].Category, rows[1].Category)
	}
	if rows[1].Size != 374148202 || rows[1].Seeders != 14 || rows[1].Leechers != 9 {
		t.Fatalf("second row = %+v", rows[1])
	}
}

func TestKeepReleaseLanguage(t *testing.T) {
	cases := map[string]bool{
		"Some.Movie.GERMAN.1080p.WEB-DL":              false,
		"Some.Movie.GERMAN.1080p.WEB-DL.SUBS":         true,
		"The.Italian.Job.2003.1080p.BluRay":           true,
		"Amelie.2001.FRENCH.1080p.BluRay.x264.SUBBED": true,
		"닥터X - 하얀 마피아의 시대 E01 720p-NEXT":              false,
		"닥터X - 하얀 마피아의 시대 E01 720p-NEXT.ENG":          true,
	}
	for name, want := range cases {
		if got := keepRelease(name, "Movies", media.Parse(name, "Movies")); got != want {
			t.Errorf("keepRelease(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestParseMagnetPageGenericAnchor(t *testing.T) {
	page := `<html><body>
		<a href="magnet:?xt=urn:btih:` + feedHash1 + `&amp;dn=%5Bbitsearch.to%5D%20Joker.2019.1080p.WEB-DL"><i class="icon"></i> Magnet</a>
	</body></html>`
	rows, err := parseMagnetPage([]byte(page), Source{Kind: KindMagnet, Label: "Page"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1: %+v", len(rows), rows)
	}
	if rows[0].Name != "Joker.2019.1080p.WEB-DL" {
		t.Fatalf("name = %q", rows[0].Name)
	}
}

func TestParseExtToPage(t *testing.T) {
	page := `<html><body><table><tbody>
	<tr>
		<td>
			<a class="torrent-title-link" href="/post-detail/x/"><b>Show S01E01 1080p</b></a>
			<div class="related-posted">Posted by <a href="/browse/?filter=u=uindex">uindex</a> in <a href="/tv/">TV</a> - <a href="/tv/episodes-hd/">Episodes HD</a></div>
			<a href="magnet:?xt=urn:btih:` + feedHash1 + `&amp;dn=Show">magnet</a>
		</td>
		<td><span>Size</span> <span>1.5 GB</span></td>
		<td>2 hours ago</td>
		<td>12</td>
		<td>4</td>
	</tr>
	<tr>
		<td>
			<a class="torrent-title-link" href="/post-detail/y/"><b>Adult Scene XXX 2026 1080p</b></a>
			<a href="/browse/?filter=c=XXX">XXX</a>
			<a href="magnet:?xt=urn:btih:` + feedHash2 + `&amp;dn=Adult">magnet</a>
		</td>
		<td>1 GB</td>
		<td>1 day ago</td>
		<td>1</td>
		<td>0</td>
	</tr>
	</tbody></table></body></html>`
	rows, err := parseExtToPage([]byte(page), Source{Kind: KindExtTo, Label: "UIndex"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Name != "Show S01E01 1080p" || row.Category != "TV" || row.Uploader != "UIndex" {
		t.Fatalf("row = %+v", row)
	}
	if row.Size != 1610612736 || row.Seeders != 12 || row.Leechers != 4 {
		t.Fatalf("size/seeds/leechers = %d/%d/%d", row.Size, row.Seeders, row.Leechers)
	}
	if row.UploadedAt.IsZero() {
		t.Fatal("age was not read")
	}
}

func TestSourceKindName(t *testing.T) {
	cases := map[string]string{
		"":           KindPirateBay,
		"piratebay":  KindPirateBay,
		"rss":        KindRSS,
		"atom":       KindRSS,
		"feed":       KindRSS,
		"magnet":     KindMagnet,
		"html":       KindMagnet,
		"links":      KindMagnet,
		"extto":      KindExtTo,
		"other misc": KindPirateBay,
	}
	for in, want := range cases {
		if got := (Source{Kind: in}).KindName(); got != want {
			t.Errorf("KindName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := (Source{Kind: KindRSS}).PagesFor(5); got != 1 {
		t.Fatalf("feed pages = %d, want 1", got)
	}
	if got := (Source{Kind: KindPirateBay}).PagesFor(5); got != 5 {
		t.Fatalf("uploader pages = %d, want 5", got)
	}
}
