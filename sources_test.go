package main

import (
	"testing"

	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
)

func TestSaveAndDeleteSource(t *testing.T) {
	a, _ := testApp(t)
	before := len(a.sources)

	a.sourceKind = scraper.KindRSS
	a.sourceLabel = "My Feed"
	a.sourceURL = "https://example.com/uploader/feed.xml"
	if !a.saveSourceForm() {
		t.Fatalf("save failed: %s", a.sourceMsg)
	}
	if len(a.sources) != before+1 {
		t.Fatalf("sources = %d, want %d", len(a.sources), before+1)
	}
	var saved store.Source
	for _, src := range a.sources {
		if src.Label == "My Feed" {
			saved = src
			break
		}
	}
	if saved.ID == "" || saved.Kind != scraper.KindRSS || saved.URL != "https://example.com/uploader/feed.xml" {
		t.Fatalf("saved source = %+v", saved)
	}
	a.deleteSource(saved)
	if len(a.sources) != before {
		t.Fatalf("after delete: %d sources, want %d", len(a.sources), before)
	}
}
