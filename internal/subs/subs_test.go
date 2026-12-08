package subs

import (
	"strings"
	"testing"
	"time"
)

func TestParseSRT(t *testing.T) {
	in := "\uFEFF1\r\n00:00:01,500 --> 00:00:03,000\r\n<i>Hello</i> &amp; welcome\r\n\r\n2\r\n00:00:04,000 --> 00:00:05,250\r\nSecond line\r\nwith two rows\r\n"
	cues, err := Parse("Movie.en.srt", []byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("got %d cues, want 2", len(cues))
	}
	if cues[0].Start != 1500*time.Millisecond || cues[0].End != 3*time.Second {
		t.Fatalf("cue 0 times = %v - %v", cues[0].Start, cues[0].End)
	}
	if cues[0].Text != "Hello & welcome" {
		t.Fatalf("cue 0 text = %q", cues[0].Text)
	}
	if cues[1].Text != "Second line\nwith two rows" {
		t.Fatalf("cue 1 text = %q", cues[1].Text)
	}
}

func TestParseTimesWithoutMilliseconds(t *testing.T) {
	cues, err := Parse("Movie.srt", []byte("1\n00:00:01 --> 00:00:03\nHello\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 1 || cues[0].Start != time.Second || cues[0].End != 3*time.Second {
		t.Fatalf("cues = %+v", cues)
	}
}

func TestParseVTT(t *testing.T) {
	in := "WEBVTT\n\nNOTE this is a note\n\n00:01.000 --> 00:03.500 align:center\n<v Speaker>Hi</v> there\n\nid-2\n00:00:04.000 --> 00:00:05.000\nBye\n"
	cues, err := Parse("captions.vtt", []byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("got %d cues, want 2", len(cues))
	}
	if cues[0].Start != time.Second || cues[0].Text != "Hi there" {
		t.Fatalf("cue 0 = %v %q", cues[0].Start, cues[0].Text)
	}
	if cues[1].Start != 4*time.Second {
		t.Fatalf("cue 1 start = %v", cues[1].Start)
	}
}

func TestParseASS(t *testing.T) {
	in := `[Script Info]
Title: Test

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.50,0:00:03.00,Default,,0,0,0,,{\an8}Hello\Nworld
Dialogue: 0,0:00:04.00,0:00:05.00,Default,,0,0,0,,Comma, inside
`
	cues, err := Parse("Movie.en.ass", []byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("got %d cues, want 2", len(cues))
	}
	if cues[0].Text != "Hello\nworld" {
		t.Fatalf("cue 0 text = %q", cues[0].Text)
	}
	if cues[1].Text != "Comma, inside" {
		t.Fatalf("cue 1 text = %q", cues[1].Text)
	}
}

func TestParseMicroDVD(t *testing.T) {
	in := `{1}{1}25.0
{25}{50}Hello|world
{75}{100}{\y:i}Styled
`
	cues, err := Parse("Movie.sub", []byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("got %d cues, want 2", len(cues))
	}
	if cues[0].Start != time.Second || cues[0].End != 2*time.Second {
		t.Fatalf("cue 0 times = %v - %v", cues[0].Start, cues[0].End)
	}
	if cues[0].Text != "Hello\nworld" {
		t.Fatalf("cue 0 text = %q", cues[0].Text)
	}
	if cues[1].Text != "Styled" {
		t.Fatalf("cue 1 text = %q", cues[1].Text)
	}
}

func TestParseSubViewer(t *testing.T) {
	in := "[INFORMATION]\n[END INFORMATION]\n\n00:00:01.00,00:00:03.50\nHello\n\n00:00:04.00,00:00:05.00\nBye\n"
	cues, err := Parse("Movie.sub", []byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("got %d cues, want 2", len(cues))
	}
	if cues[0].End != 3500*time.Millisecond {
		t.Fatalf("cue 0 end = %v", cues[0].End)
	}
}

func TestParseRejectsBinaryAndEmpty(t *testing.T) {
	if _, err := Parse("Movie.idx", []byte("anything")); err == nil {
		t.Fatal("a .idx should be unsupported")
	}
	if _, err := Parse("Movie.sub", []byte{0, 1, 2, 3}); err == nil {
		t.Fatal("binary .sub should be unsupported")
	}
	if _, err := Parse("Movie.srt", []byte(" \n\n ")); err == nil {
		t.Fatal("empty file should be empty")
	}
}

func TestAt(t *testing.T) {
	cues := []Cue{
		{Start: time.Second, End: 2 * time.Second, Text: "one"},
		{Start: 1500 * time.Millisecond, End: 3 * time.Second, Text: "two"},
		{Start: 3 * time.Second, End: 4 * time.Second, Text: "three"},
	}
	for pos, want := range map[time.Duration]string{
		500 * time.Millisecond:  "",
		1500 * time.Millisecond: "one|two",
		2500 * time.Millisecond: "two",
		3500 * time.Millisecond: "three",
		5 * time.Second:         "",
	} {
		var got []string
		for _, cue := range At(cues, pos) {
			got = append(got, cue.Text)
		}
		if strings.Join(got, "|") != want {
			t.Errorf("At(%v) = %q, want %q", pos, strings.Join(got, "|"), want)
		}
	}
}

func TestDetectLanguage(t *testing.T) {
	cases := map[string]string{
		"Movie.2024.1080p.BluRay.x264-GROUP.en.srt": "English",
		"Show.S01E01.English.srt":                   "English",
		"Film.2020.FRENCH.vtt":                      "French",
		"Filme.2020.pt-BR.ass":                      "Portuguese",
		"It.2017.en.srt":                            "English",
		"Movie.2020.1080p.mkv":                      "",
	}
	for name, want := range cases {
		_, got := DetectLanguage(name)
		if got != want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", name, got, want)
		}
	}
}
