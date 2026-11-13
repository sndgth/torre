// Package media reads what a torrent's name says about the media in it:
// whether it is a film or an episode of a series, the series and episode,
// the year, the picture and sound, and the group that released it.
package media

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Kind is what a torrent holds.
type Kind string

const (
	Movie Kind = "movie"
	Show  Kind = "show"
	Other Kind = "other"
)

// Label is the kind as the interface says it.
func (k Kind) Label() string {
	switch k {
	case Movie:
		return "MOVIE"
	case Show:
		return "SHOW"
	default:
		return "OTHER"
	}
}

// Info is what a torrent's name says about it.
type Info struct {
	Kind      Kind
	Title     string
	Year      int
	Season    int
	Episode   int
	Episode2  int // the last episode of a multi-episode release
	Quality   string
	Source    string
	Codec     string
	Audio     string
	Group     string
	Container string
	// Category is the site's category, as "Video > HD - TV shows".
	Category string
}

// EpisodeLabel is the season and episode as "S02E05", and an empty string
// when the name does not say.
func (i Info) EpisodeLabel() string {
	if i.Season == 0 && i.Episode == 0 {
		return ""
	}
	if i.Episode == 0 {
		return "S" + pad(i.Season, 2)
	}
	if i.Season == 0 {
		return "E" + pad(i.Episode, 2)
	}
	s := "S" + pad(i.Season, 2) + "E" + pad(i.Episode, 2)
	if i.Episode2 > i.Episode {
		s += "-E" + pad(i.Episode2, 2)
	}
	return s
}

// Subtitle is the second line of a row: the episode and year, the
// quality and the source.
func (i Info) Subtitle() string {
	var parts []string
	if e := i.EpisodeLabel(); e != "" {
		parts = append(parts, e)
	}
	if i.Year > 0 {
		parts = append(parts, strconv.Itoa(i.Year))
	}
	if i.Quality != "" {
		parts = append(parts, i.Quality)
	}
	if i.Source != "" {
		parts = append(parts, i.Source)
	}
	return strings.Join(parts, " · ")
}

func pad(n, width int) string {
	s := strconv.Itoa(n)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

var (
	// The patterns of an episode, most specific first.
	reSeasonEpisode = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])S(\d{1,2})[\s._-]?E(\d{1,3})\b(?:[\s._-]?E(\d{1,3})\b)?`)
	reXEpisode      = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(\d{1,2})x(\d{2,3})\b(?:[\s._-]?x?(\d{2,3})\b)?`)
	reSeason        = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(?:S|Season[\s._-]?)(\d{1,2})\b`)
	reEpisode       = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(?:E|Episode[\s._-]?)(\d{1,3})\b`)
	reYear          = regexp.MustCompile(`(?:^|[\s._\-\[\(])((?:19|20)\d{2})(?:$|[\s._\-\]\)])`)
	reGroup         = regexp.MustCompile(`-([A-Za-z0-9][A-Za-z0-9._]*)$`)
)

var qualityTags = []struct {
	tag   string
	label string
}{
	{"2160p", "2160p"}, {"4k", "2160p"}, {"uhd", "2160p"},
	{"1080p", "1080p"}, {"1080i", "1080i"},
	{"720p", "720p"}, {"576p", "576p"}, {"480p", "480p"}, {"360p", "360p"},
	{"hdrip", "HDRip"}, {"webrip", "WEBRip"}, {"web-dl", "WEB-DL"}, {"webdl", "WEB-DL"},
	{"bluray", "BluRay"}, {"blu-ray", "BluRay"}, {"bdrip", "BDRip"}, {"brrip", "BRRip"},
	{"dvdrip", "DVDRip"}, {"dvdscr", "DVDScr"}, {"hdtv", "HDTV"}, {"pdtv", "PDTV"},
	{"hdrip", "HDRip"}, {"cam", "CAM"}, {"ts", "TS"}, {"tc", "TC"},
	{"remux", "REMUX"}, {"proper", "PROPER"}, {"repack", "REPACK"}, {"extended", "EXTENDED"},
	{"imax", "IMAX"}, {"hdr", "HDR"}, {"hdr10+", "HDR10+"}, {"hdr10", "HDR10"}, {"dv", "DV"},
	{"10bit", "10bit"}, {"8bit", "8bit"},
}

var codecTags = []struct {
	tag   string
	label string
}{
	{"x265", "x265"}, {"hevc", "x265"}, {"h.265", "x265"}, {"h265", "x265"},
	{"x264", "x264"}, {"h.264", "x264"}, {"h264", "x264"}, {"avc", "x264"},
	{"av1", "AV1"}, {"vp9", "VP9"}, {"xvid", "XviD"}, {"divx", "DivX"},
}

var audioTags = []struct {
	tag   string
	label string
}{
	{"ddp5.1", "DDP 5.1"}, {"ddp7.1", "DDP 7.1"}, {"dd5.1", "DD 5.1"}, {"dd7.1", "DD 7.1"},
	{"dts-hd", "DTS-HD"}, {"dtsx", "DTS:X"}, {"dts", "DTS"},
	{"truehd", "TrueHD"}, {"atmos", "Atmos"}, {"ac3", "AC3"}, {"eac3", "E-AC3"},
	{"aac5.1", "AAC 5.1"}, {"aac", "AAC"}, {"flac", "FLAC"}, {"mp3", "MP3"},
	{"opus", "Opus"}, {"5.1", "5.1"}, {"7.1", "7.1"}, {"2.0", "2.0"},
}

// lower normalises a torrent name for matching, keeping the words apart.
func lower(s string) string {
	return strings.ToLower(s)
}

// Parse reads name, a torrent's display name, and category, the site's
// category ("" when unknown).
func Parse(name, category string) Info {
	original := strings.TrimSpace(name)
	info := Info{Category: category, Kind: Other}
	clean := cleanName(original)
	lc := lower(clean)
	cat := lower(category)

	if strings.Contains(cat, "tv") || strings.Contains(cat, "series") {
		info.Kind = Show
	}
	if strings.Contains(cat, "movie") || strings.Contains(cat, "film") {
		info.Kind = Movie
	}

	// Episode patterns. A name with one is a show whatever the category.
	if m := reSeasonEpisode.FindStringSubmatch(clean); m != nil {
		info.Kind = Show
		info.Season, _ = strconv.Atoi(m[1])
		info.Episode, _ = strconv.Atoi(m[2])
		if m[3] != "" {
			if n, _ := strconv.Atoi(m[3]); n > info.Episode {
				info.Episode2 = n
			}
		}
	} else if m := reXEpisode.FindStringSubmatch(clean); m != nil {
		info.Kind = Show
		info.Season, _ = strconv.Atoi(m[1])
		info.Episode, _ = strconv.Atoi(m[2])
	} else if m := reSeason.FindStringSubmatch(clean); m != nil {
		info.Kind = Show
		info.Season, _ = strconv.Atoi(m[1])
	} else if m := reEpisode.FindStringSubmatch(clean); m != nil {
		info.Kind = Show
		info.Episode, _ = strconv.Atoi(m[1])
	}

	// A year, and the title before it for a film. Titles that are a year,
	// as "1923", keep it.
	year := 0
	yearAt := -1
	for _, m := range reYear.FindAllStringSubmatchIndex(clean, -1) {
		y, _ := strconv.Atoi(clean[m[2]:m[3]])
		// Ignore a year that is part of an episode marker, a quality or a
		// resolution.
		if y < 1900 || y > 2100 {
			continue
		}
		year, yearAt = y, m[2]
	}
	info.Year = year

	// The title: what comes before the episode marker, or the year, or the
	// release tags.
	cut := len(clean)
	if m := reSeasonEpisode.FindStringSubmatchIndex(clean); m != nil {
		cut = min(cut, m[0])
	} else if m := reXEpisode.FindStringSubmatchIndex(clean); m != nil {
		cut = min(cut, m[0])
	} else if m := reSeason.FindStringSubmatchIndex(clean); m != nil {
		cut = min(cut, m[0])
	}
	if yearAt > 0 {
		// A year at the start is part of the title, as "1923".
		cut = min(cut, yearAt)
	}
	if cut <= 0 {
		// The name starts with an episode or a year, a series such as
		// "1923". Keep the words before the release tags.
		cut = len(clean)
	}
	title := strings.Trim(clean[:cut], " ._-[](){}")
	title = collapse(title)
	if title == "" {
		title = collapse(clean)
	}
	info.Title = title

	// The remaining words say how the release is made.
	tail := clean
	if cut > 0 && cut < len(clean) {
		tail = clean[cut:]
	}
	tailLower := lower(tail)

	info.Quality = firstTag(tailLower, qualityTags)
	if info.Quality == "" {
		info.Quality = firstTag(lc, qualityTags)
	}
	info.Source = sourceOf(tailLower)
	if info.Source == "" {
		info.Source = sourceOf(lc)
	}
	info.Codec = firstTag(tailLower, codecTags)
	if info.Codec == "" {
		info.Codec = firstTag(lc, codecTags)
	}
	info.Audio = firstTag(tailLower, audioTags)
	if info.Audio == "" {
		info.Audio = firstTag(lc, audioTags)
	}
	if m := reGroup.FindStringSubmatch(strings.TrimSpace(clean)); m != nil {
		g := strings.Trim(m[1], "[](){}")
		// A group is a name, not a quality or a codec.
		if g != "" && firstTag(lower(g), qualityTags) == "" && firstTag(lower(g), codecTags) == "" &&
			!strings.EqualFold(g, "srt") && !strings.EqualFold(g, "mkv") && !strings.EqualFold(g, "mp4") {
			info.Group = g
		}
	}
	for _, candidate := range []string{original, clean} {
		ext := strings.TrimPrefix(lower(path.Ext(candidate)), ".")
		if isContainer(ext) {
			info.Container = ext
			break
		}
	}

	if info.Kind == Other {
		// A video category's rows are films when nothing says a show.
		if strings.Contains(cat, "video") && !strings.Contains(cat, "music") {
			info.Kind = Movie
		}
	}
	return info
}

// isContainer reports whether ext names a video container.
func isContainer(ext string) bool {
	switch ext {
	case "mkv", "mp4", "m4v", "avi", "mov", "webm", "ts", "m2ts", "mpg", "mpeg", "wmv", "flv", "ogv", "3gp":
		return true
	}
	return false
}

func firstTag(s string, tags []struct{ tag, label string }) string {
	// Longer tags first, so "ddp5.1" wins over "5.1".
	for _, t := range tags {
		if containsWord(s, t.tag) {
			return t.label
		}
	}
	return ""
}

// containsWord reports whether s contains tag as a word or tag, not as
// part of a longer word: "1080p" in "movie.1080p.web", not "ts" in "dts".
func containsWord(s, tag string) bool {
	for at := 0; at < len(s); {
		i := strings.Index(s[at:], tag)
		if i < 0 {
			return false
		}
		i += at
		before := byte(' ')
		if i > 0 {
			before = s[i-1]
		}
		after := byte(' ')
		if i+len(tag) < len(s) {
			after = s[i+len(tag)]
		}
		if !isTagByte(before) && !isTagByte(after) {
			return true
		}
		// "hevc" in "x265-hevc" is fine: a hyphen is a boundary; dts in
		// "dts-hd" is also fine.
		if before == '-' || after == '-' {
			return true
		}
		at = i + 1
	}
	return false
}

func isTagByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func sourceOf(s string) string {
	// The source tags in order of specificity.
	for _, t := range []struct{ tag, label string }{
		{"web-dl", "WEB-DL"}, {"webdl", "WEB-DL"}, {"webrip", "WEBRip"}, {"web", "WEB"},
		{"bluray", "BluRay"}, {"blu-ray", "BluRay"}, {"bdrip", "BDRip"}, {"brrip", "BRRip"},
		{"remux", "REMUX"}, {"hdtv", "HDTV"}, {"pdtv", "PDTV"}, {"dvdrip", "DVDRip"},
		{"dvdscr", "DVDScr"}, {"hdrip", "HDRip"}, {"hdcam", "HDCam"}, {"cam", "CAM"},
	} {
		if containsWord(s, t.tag) {
			return t.label
		}
	}
	return ""
}

var reSeparators = regexp.MustCompile(`[._]+`)

// cleanName turns a torrent name into words.
func cleanName(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	s = reSeparators.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "[", " ")
	s = strings.ReplaceAll(s, "]", " ")
	s = strings.ReplaceAll(s, "{", " ")
	s = strings.ReplaceAll(s, "}", " ")
	// Keep a year's parentheses in the title out of the way.
	s = strings.ReplaceAll(s, "(", " ")
	s = strings.ReplaceAll(s, ")", " ")
	return collapse(s)
}

func collapse(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// IsVideo reports whether a file name has a video extension.
func IsVideo(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".m4v", ".mkv", ".avi", ".mov", ".webm", ".ts", ".m2ts", ".mpg", ".mpeg", ".wmv", ".flv", ".ogv", ".3gp":
		return true
	}
	return false
}

// IsSubtitle reports whether a file name has a subtitle extension.
func IsSubtitle(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".srt", ".vtt", ".ass", ".ssa", ".sub", ".idx":
		return true
	}
	return false
}

// IsDirectPlayable reports whether the system players can probably open a
// file without remuxing. MP4 and MOV with H.264 and AAC play everywhere.
func IsDirectPlayable(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".mp4" || ext == ".m4v" || ext == ".mov"
}

// NeedsTranscode reports whether a video's codec is unlikely to play in
// the system's player without converting it.
func NeedsTranscode(name, codec string) bool {
	if strings.EqualFold(codec, "x265") || strings.EqualFold(codec, "AV1") || strings.EqualFold(codec, "VP9") {
		return true
	}
	return false
}

// VideoRank scores a file for playing: the largest, best named video wins.
func VideoRank(name string, size int64) int64 {
	score := size
	info := Parse(name, "")
	switch info.Quality {
	case "2160p":
		score += 1 << 40
	case "1080p":
		score += 1 << 39
	case "720p":
		score += 1 << 38
	}
	// A sample or trailer is not the feature.
	l := lower(name)
	if strings.Contains(l, "sample") || strings.Contains(l, "trailer") || strings.Contains(l, "featurette") {
		score -= 1 << 42
	}
	return score
}

// BestVideo picks the file to play from a list of names and sizes, or -1.
func BestVideo(names []string, sizes []int64) int {
	type candidate struct {
		index int
		score int64
	}
	var cs []candidate
	for i, n := range names {
		if !IsVideo(n) {
			continue
		}
		cs = append(cs, candidate{i, VideoRank(n, sizes[i])})
	}
	if len(cs) == 0 {
		return -1
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].score > cs[j].score })
	return cs[0].index
}
