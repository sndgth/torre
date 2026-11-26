package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/anacrolix/torrent/metainfo"

	"github.com/torre/app/internal/scraper"
	"github.com/torre/app/internal/store"
)

// manualTorrent reads an info hash or magnet link and returns the torrent
// from the library, adding it when it is new.
func (a *app) manualTorrent(hashInput, magnetInput string) (store.Torrent, error) {
	t, err := parseManualTorrent(hashInput, magnetInput)
	if err != nil {
		return store.Torrent{}, err
	}
	ctx := context.Background()
	if existing, err := a.store.Get(ctx, t.InfoHash); err == nil {
		return existing, nil
	}
	_, err = a.store.SavePage(ctx, "manual", []scraper.Torrent{{
		InfoHash:   t.InfoHash,
		Name:       t.Name,
		Magnet:     t.Magnet,
		Uploader:   "Manual link",
		UploadedAt: time.Now(),
		ScrapedAt:  time.Now(),
	}})
	if err != nil {
		return store.Torrent{}, fmt.Errorf("could not add the torrent: %w", err)
	}
	t, err = a.store.Get(ctx, t.InfoHash)
	if err != nil {
		return store.Torrent{}, fmt.Errorf("the torrent was added but could not be read back: %w", err)
	}
	return t, nil
}

// parseManualTorrent turns a magnet link, or an info hash in hex or base32,
// into the torrent the app needs. A magnet link wins when both are given.
func parseManualTorrent(hashInput, magnetInput string) (store.Torrent, error) {
	hash := strings.TrimSpace(hashInput)
	magnet := strings.TrimSpace(magnetInput)
	if magnet == "" && strings.HasPrefix(strings.ToLower(hash), "magnet:") {
		magnet, hash = hash, ""
	}
	var m metainfo.Magnet
	var err error
	if magnet != "" {
		m, err = metainfo.ParseMagnetUri(magnet)
		if err != nil {
			return store.Torrent{}, fmt.Errorf("that magnet link is not usable: %w", err)
		}
	} else {
		hash = normalizeInfoHash(hash)
		if hash == "" {
			return store.Torrent{}, fmt.Errorf("paste an info hash or a magnet link")
		}
		m, err = metainfo.ParseMagnetUri("magnet:?xt=urn:btih:" + hash)
		if err != nil {
			return store.Torrent{}, fmt.Errorf("that info hash is not usable: %w", err)
		}
		magnet = m.String()
	}
	name := m.DisplayName
	if name == "" {
		name = m.InfoHash.HexString()
	}
	return store.Torrent{
		InfoHash: m.InfoHash.HexString(),
		Name:     name,
		Magnet:   magnet,
	}, nil
}

// normalizeInfoHash strips what people paste around an info hash.
func normalizeInfoHash(s string) string {
	s = strings.Join(strings.Fields(s), "")
	for _, prefix := range []string{"urn:btih:", "xt=urn:btih:", "btih:"} {
		if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
			s = s[len(prefix):]
			break
		}
	}
	return s
}
