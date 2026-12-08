// Package subs reads subtitle files into timed cues. It understands the
// formats torrents and subtitle sites ship: SubRip (.srt), WebVTT (.vtt),
// Advanced SubStation Alpha (.ass, .ssa), SubViewer and MicroDVD (.sub).
package subs

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// A Cue is one subtitle line, or a small block of lines, shown from Start
// to End.
type Cue struct {
	Start time.Duration
	End   time.Duration
	Text  string
}

// ErrEmpty reports a subtitle file without a single cue.
var ErrEmpty = errors.New("the subtitle file has no subtitles")

// ErrUnsupported reports a subtitle format the app cannot read.
var ErrUnsupported = errors.New("unsupported subtitle format")

// Parse reads a subtitle file. name's extension picks the parser, with the
// contents as a fallback when the extension is missing or strange.
func Parse(name string, data []byte) ([]Cue, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, ErrEmpty
	}
	ext := strings.ToLower(path.Ext(name))
	var cues []Cue
	var err error
	switch ext {
	case ".srt":
		cues, err = parseSRT(data)
	case ".vtt":
		cues, err = parseVTT(data)
	case ".ass", ".ssa":
		cues, err = parseASS(data)
	case ".sub":
		cues, err = parseSUB(data)
	case ".idx":
		return nil, fmt.Errorf("%w: .idx is a binary VobSub index, not a text subtitle", ErrUnsupported)
	default:
		// Some releases name a text subtitle .txt or omit the extension.
		cues, err = parseSRT(data)
		if err != nil {
			cues, err = parseVTT(data)
		}
		if err != nil {
			cues, err = parseASS(data)
		}
		if err != nil {
			cues, err = parseSUB(data)
		}
	}
	if err != nil {
		return nil, err
	}
	cues = normalize(cues)
	if len(cues) == 0 {
		return nil, ErrEmpty
	}
	return cues, nil
}

// At returns the cues shown at pos, in order, including overlapping ones.
func At(cues []Cue, pos time.Duration) []Cue {
	i := sort.Search(len(cues), func(i int) bool { return cues[i].Start > pos })
	// Walk back over a short run: only a handful of cues ever overlap.
	var active []Cue
	for j := i - 1; j >= 0 && j >= i-8; j-- {
		if cues[j].End > pos {
			active = append(active, cues[j])
		} else if cues[j].End <= pos && j < i-1 {
			break
		}
	}
	sort.SliceStable(active, func(a, b int) bool { return active[a].Start < active[b].Start })
	return active
}

func normalize(cues []Cue) []Cue {
	out := cues[:0]
	for _, cue := range cues {
		if cue.Text == "" || cue.End <= cue.Start {
			continue
		}
		out = append(out, cue)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

var (
	reTimeFull  = regexp.MustCompile(`(?i)^\s*(\d{1,3}):(\d{1,2}):(\d{1,2})(?:[,.](\d{1,3}))?`)
	reTimeShort = regexp.MustCompile(`(?i)^\s*(\d{1,2}):(\d{1,2})(?:[,.](\d{1,3}))?`)
	reTags      = regexp.MustCompile(`<[^>]*>`)
	reBraces    = regexp.MustCompile(`\{[^}]*\}`)
	reSpace     = regexp.MustCompile(`[ \t]+`)
	reBlank     = regexp.MustCompile(`\n{3,}`)
)

// parseClock reads HH:MM:SS,mmm, HH:MM:SS.mmm, MM:SS.mmm or HH:MM:SS.cc.
func parseClock(s string) (time.Duration, bool) {
	if m := reTimeFull.FindStringSubmatch(s); m != nil {
		return clock(m[1], m[2], m[3], m[4]), true
	}
	if m := reTimeShort.FindStringSubmatch(s); m != nil {
		return clock("0", m[1], m[2], m[3]), true
	}
	return 0, false
}

func clock(h, m, s, frac string) time.Duration {
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	ss, _ := strconv.Atoi(s)
	ms := 0
	switch len(frac) {
	case 0:
	case 1:
		ms, _ = strconv.Atoi(frac + "00")
	case 2:
		ms, _ = strconv.Atoi(frac + "0")
	default:
		ms, _ = strconv.Atoi(frac[:3])
	}
	return time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute +
		time.Duration(ss)*time.Second + time.Duration(ms)*time.Millisecond
}

func parseSRT(data []byte) ([]Cue, error) {
	return parseTimedBlocks(data, false)
}

func parseVTT(data []byte) ([]Cue, error) {
	return parseTimedBlocks(data, true)
}

// parseTimedBlocks reads SubRip and WebVTT, which share their block layout.
func parseTimedBlocks(data []byte, vtt bool) ([]Cue, error) {
	lines := splitLines(data)
	var cues []Cue
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if vtt {
			if i == 0 && strings.HasPrefix(strings.ToUpper(line), "WEBVTT") {
				continue
			}
			switch {
			case strings.HasPrefix(line, "NOTE"), strings.HasPrefix(line, "STYLE"),
				strings.HasPrefix(line, "REGION"):
				for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
					i++
				}
				continue
			}
		}
		left, right, ok := strings.Cut(line, "-->")
		if !ok {
			// A cue identifier line, or the previous format's numbering.
			continue
		}
		start, okStart := parseClock(left)
		end, okEnd := parseClock(right)
		if !okStart || !okEnd {
			continue
		}
		var text []string
		for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			i++
			text = append(text, lines[i])
		}
		if s := subtitleText(text); s != "" {
			cues = append(cues, Cue{Start: start, End: end, Text: s})
		}
	}
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no SubRip or WebVTT cues", ErrUnsupported)
	}
	return cues, nil
}

func parseASS(data []byte) ([]Cue, error) {
	lines := splitLines(data)
	inEvents := false
	startCol, endCol, textCol := 1, 2, 9
	var cues []Cue
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inEvents = strings.EqualFold(line, "[Events]")
			continue
		}
		if !inEvents {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "format:") {
			fields := strings.Split(strings.TrimSpace(line[len("format:"):]), ",")
			for i, f := range fields {
				switch strings.ToLower(strings.TrimSpace(f)) {
				case "start":
					startCol = i
				case "end":
					endCol = i
				case "text":
					textCol = i
				}
			}
			continue
		}
		if !strings.HasPrefix(strings.ToLower(line), "dialogue:") {
			continue
		}
		body := strings.TrimSpace(line[len("dialogue:"):])
		parts := strings.SplitN(body, ",", max(textCol, max(startCol, endCol))+1)
		if startCol >= len(parts) || endCol >= len(parts) || textCol >= len(parts) {
			continue
		}
		start, okStart := parseClock(parts[startCol])
		end, okEnd := parseClock(parts[endCol])
		if !okStart || !okEnd {
			continue
		}
		text := parts[textCol]
		text = reBraces.ReplaceAllString(text, "")
		text = strings.ReplaceAll(text, `\N`, "\n")
		text = strings.ReplaceAll(text, `\n`, "\n")
		text = strings.ReplaceAll(text, `\h`, " ")
		if s := subtitleText(strings.Split(text, "\n")); s != "" {
			cues = append(cues, Cue{Start: start, End: end, Text: s})
		}
	}
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no ASS or SSA dialogue", ErrUnsupported)
	}
	return cues, nil
}

var (
	reMicroDVD  = regexp.MustCompile(`^\{(\d+)\}\{(\d+)\}(.*)$`)
	reSubViewer = regexp.MustCompile(`(?i)^\s*(\d{1,2}:\d{2}:\d{2}[,.]\d{1,3})\s*,\s*(\d{1,2}:\d{2}:\d{2}[,.]\d{1,3})`)
)

// parseSUB reads MicroDVD and SubViewer, which both use the .sub extension.
func parseSUB(data []byte) ([]Cue, error) {
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("%w: the .sub file is binary (VobSub), not text", ErrUnsupported)
	}
	if cues, err := parseMicroDVD(data); err == nil {
		return cues, nil
	}
	return parseSubViewer(data)
}

func parseMicroDVD(data []byte) ([]Cue, error) {
	lines := splitLines(data)
	fps := 23.976
	var cues []Cue
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		m := reMicroDVD.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		startFrame, _ := strconv.Atoi(m[1])
		endFrame, _ := strconv.Atoi(m[2])
		text := strings.TrimSpace(m[3])
		if startFrame <= 1 && endFrame <= 1 {
			if f, err := strconv.ParseFloat(text, 64); err == nil && f > 1 && f < 121 {
				fps = f
				continue
			}
		}
		if fps <= 0 {
			fps = 23.976
		}
		text = strings.ReplaceAll(text, "|", "\n")
		text = reBraces.ReplaceAllString(text, "")
		if s := subtitleText(strings.Split(text, "\n")); s != "" {
			start := time.Duration(float64(startFrame) / fps * float64(time.Second))
			end := time.Duration(float64(endFrame) / fps * float64(time.Second))
			cues = append(cues, Cue{Start: start, End: end, Text: s})
		}
	}
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no MicroDVD frames", ErrUnsupported)
	}
	return cues, nil
}

func parseSubViewer(data []byte) ([]Cue, error) {
	lines := splitLines(data)
	var cues []Cue
	for i := 0; i < len(lines); i++ {
		m := reSubViewer.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		start, okStart := parseClock(m[1])
		end, okEnd := parseClock(m[2])
		if !okStart || !okEnd {
			continue
		}
		var text []string
		for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			i++
			text = append(text, lines[i])
		}
		if s := subtitleText(text); s != "" {
			cues = append(cues, Cue{Start: start, End: end, Text: s})
		}
	}
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no SubViewer cues", ErrUnsupported)
	}
	return cues, nil
}

func splitLines(data []byte) []string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

// subtitleText removes markup and empty lines from a cue's lines.
func subtitleText(lines []string) string {
	var out []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = html.UnescapeString(line)
		line = reTags.ReplaceAllString(line, "")
		line = reBraces.ReplaceAllString(line, "")
		line = strings.ReplaceAll(line, `\N`, " ")
		line = strings.ReplaceAll(line, `\n`, " ")
		line = strings.ReplaceAll(line, `\h`, " ")
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			out = append(out, line)
		}
	}
	text := strings.Join(out, "\n")
	text = reSpace.ReplaceAllString(text, " ")
	text = reBlank.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

type language struct {
	code  string
	label string
}

var languages = []language{
	{"en", "English"}, {"es", "Spanish"}, {"fr", "French"}, {"de", "German"},
	{"it", "Italian"}, {"pt", "Portuguese"}, {"ru", "Russian"}, {"ja", "Japanese"},
	{"ko", "Korean"}, {"zh", "Chinese"}, {"ar", "Arabic"}, {"nl", "Dutch"},
	{"pl", "Polish"}, {"tr", "Turkish"}, {"sv", "Swedish"}, {"no", "Norwegian"},
	{"da", "Danish"}, {"fi", "Finnish"}, {"cs", "Czech"}, {"el", "Greek"},
	{"he", "Hebrew"}, {"hi", "Hindi"}, {"th", "Thai"}, {"vi", "Vietnamese"},
	{"id", "Indonesian"}, {"uk", "Ukrainian"}, {"ro", "Romanian"},
	{"hu", "Hungarian"}, {"bg", "Bulgarian"}, {"hr", "Croatian"},
	{"sr", "Serbian"}, {"sk", "Slovak"}, {"sl", "Slovenian"},
	{"et", "Estonian"}, {"lv", "Latvian"}, {"lt", "Lithuanian"},
	{"fa", "Persian"}, {"ms", "Malay"}, {"tl", "Filipino"},
}

var languageAliases = map[string]language{}

func init() {
	add := func(code, label string, names ...string) {
		l := language{code, label}
		languageAliases[code] = l
		for _, name := range names {
			languageAliases[name] = l
		}
	}
	for _, l := range languages {
		add(l.code, l.label)
	}
	add("en", "English", "eng", "english", "anglais", "ingles", "inglês")
	add("es", "Spanish", "spa", "spanish", "español", "espanol", "castellano")
	add("fr", "French", "fre", "fra", "french", "français", "francais")
	add("de", "German", "ger", "deu", "german", "deutsch")
	add("it", "Italian", "ita", "italian", "italiano")
	add("pt", "Portuguese", "por", "portuguese", "português", "portugues", "pt-br", "ptbr", "brazilian")
	add("ru", "Russian", "rus", "russian", "русский")
	add("ja", "Japanese", "jpn", "japanese", "日本語")
	add("ko", "Korean", "kor", "korean", "한국어")
	add("zh", "Chinese", "chi", "zho", "chinese", "中文", "zh-hans", "zh-hant", "zh-cn", "zh-tw")
	add("ar", "Arabic", "ara", "arabic", "العربية")
	add("nl", "Dutch", "dut", "nld", "dutch", "nederlands")
	add("pl", "Polish", "pol", "polish", "polski")
	add("tr", "Turkish", "tur", "turkish", "türkçe", "turkce")
	add("sv", "Swedish", "swe", "swedish", "svenska")
	add("no", "Norwegian", "nor", "norwegian", "norsk")
	add("da", "Danish", "dan", "danish", "dansk")
	add("fi", "Finnish", "fin", "finnish", "suomi")
	add("cs", "Czech", "cze", "ces", "czech", "čeština", "cestina")
	add("el", "Greek", "gre", "ell", "greek", "ελληνικά")
	add("he", "Hebrew", "heb", "hebrew", "עברית")
	add("hi", "Hindi", "hin", "hindi", "हिन्दी")
	add("th", "Thai", "tha", "thai", "ไทย")
	add("vi", "Vietnamese", "vie", "vietnamese", "tiếng việt")
	add("id", "Indonesian", "ind", "indonesian", "bahasa indonesia")
	add("uk", "Ukrainian", "ukr", "ukrainian", "українська")
	add("ro", "Romanian", "rum", "ron", "romanian", "română", "romana")
	add("hu", "Hungarian", "hun", "hungarian", "magyar")
	add("bg", "Bulgarian", "bul", "bulgarian", "български")
	add("hr", "Croatian", "hrv", "croatian", "hrvatski")
	add("sr", "Serbian", "srp", "serbian", "српски")
	add("sk", "Slovak", "slo", "slk", "slovak", "slovenčina", "slovencina")
	add("sl", "Slovenian", "slv", "slovenian", "slovenščina", "slovenscina")
	add("et", "Estonian", "est", "estonian", "eesti")
	add("lv", "Latvian", "lav", "latvian", "latviešu")
	add("lt", "Lithuanian", "lit", "lithuanian", "lietuvių")
	add("fa", "Persian", "per", "fas", "persian", "farsi", "فارسی")
	add("ms", "Malay", "may", "msa", "malay", "bahasa melayu")
	add("tl", "Filipino", "fil", "tgl", "filipino", "tagalog")
}

// DetectLanguage reads the language from a subtitle file name, as
// "Movie.2024.en.srt" or "Movie.English.srt". It returns the ISO code and
// the English name, both empty when the name does not say.
func DetectLanguage(name string) (code, label string) {
	base := strings.TrimSuffix(path.Base(name), path.Ext(name))
	tokens := strings.FieldsFunc(strings.ToLower(base), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	// A title such as "It" is a two-letter token too: names and codes of
	// three letters or more come first, so "It.2017.en" finds English.
	for _, token := range tokens {
		if len(token) < 3 {
			continue
		}
		if l, ok := languageAliases[token]; ok {
			return l.code, l.label
		}
	}
	// Names such as "Movie.English.SDH" put the language between dots, and
	// some use "pt-BR"; try the dotted pieces too.
	for _, part := range strings.Split(strings.ToLower(base), ".") {
		part = strings.TrimSpace(part)
		if len(part) >= 3 {
			if l, ok := languageAliases[part]; ok {
				return l.code, l.label
			}
		}
	}
	// Two-letter codes are easily titles ("It", "Up"), so take one only at
	// the end of the name or before flags such as SDH.
	flags := map[string]bool{"sdh": true, "forced": true, "cc": true, "hi": true, "full": true, "default": true}
	for i, token := range tokens {
		l, ok := languageAliases[token]
		if !ok || len(token) != 2 {
			continue
		}
		rest := tokens[i+1:]
		last := true
		for _, r := range rest {
			if !flags[r] {
				last = false
				break
			}
		}
		if last {
			return l.code, l.label
		}
	}
	return "", ""
}

// LanguageLabel names a language from its ISO code, as FFprobe reports it,
// and returns the code in upper case when it does not know it.
func LanguageLabel(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" || code == "und" {
		return ""
	}
	if l, ok := languageAliases[code]; ok {
		return l.label
	}
	return strings.ToUpper(code)
}
