package main

import (
	"encoding/base32"
	"encoding/hex"
	"strings"
	"testing"
)

func TestParseManualTorrent(t *testing.T) {
	const hexHash = "0123456789abcdef0123456789abcdef01234567"
	raw, err := hex.DecodeString(hexHash)
	if err != nil {
		t.Fatal(err)
	}
	base32Hash := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)

	for _, input := range []string{
		hexHash,
		strings.ToUpper(hexHash),
		"urn:btih:" + hexHash,
		base32Hash,
	} {
		got, err := parseManualTorrent(input, "")
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if got.InfoHash != hexHash {
			t.Fatalf("%q: info hash = %q, want %q", input, got.InfoHash, hexHash)
		}
		if !strings.HasPrefix(got.Magnet, "magnet:?xt=urn:btih:"+hexHash) {
			t.Fatalf("%q: magnet = %q", input, got.Magnet)
		}
	}

	magnet := "magnet:?xt=urn:btih:" + hexHash + "&dn=Example.Release&tr=udp%3A%2F%2Ftracker.example%3A1337"
	got, err := parseManualTorrent("not-a-hash", magnet)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Example.Release" {
		t.Fatalf("name = %q, want Example.Release", got.Name)
	}
	if got.InfoHash != hexHash || got.Magnet != magnet {
		t.Fatalf("magnet input parsed as %+v", got)
	}

	if _, err := parseManualTorrent("", ""); err == nil {
		t.Fatal("empty input parsed without an error")
	}
	if _, err := parseManualTorrent("too-short", ""); err == nil {
		t.Fatal("bad info hash parsed without an error")
	}
	if _, err := parseManualTorrent("", "https://example.com/file.torrent"); err == nil {
		t.Fatal("non-magnet link parsed without an error")
	}
}
