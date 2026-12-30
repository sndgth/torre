package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/torre/app/internal/store"
)

// searchDebounce is how long typing settles before the library is queried.
// A short pause keeps every keystroke and every Delete from hitting SQLite.
// Short prefixes match huge swathes of the index, so they wait longer.
const searchDebounce = 220 * time.Millisecond

// searchDelay is the settle time for a query. One- and two-letter prefixes
// return too many FTS matches to be useful, so typing through them should
// not start a query at every key.
func searchDelay(query string) time.Duration {
	switch len([]rune(query)) {
	case 0:
		return 0
	case 1:
		return 450 * time.Millisecond
	case 2:
		return 320 * time.Millisecond
	default:
		return searchDebounce
	}
}

// libraryFilter is the filter the current library page shows.
func (a *app) libraryFilter(limit int) store.Filter {
	f := store.Filter{
		Query:     a.query,
		Kind:      a.kindFilter,
		Quality:   a.qualityFilter,
		SourceID:  a.sourceFilter,
		Watchlist: a.page == "watchlist" || a.watchOnly,
		Sort:      a.sortBy,
		Limit:     limit,
	}
	if a.page == "watchlist" {
		f.Kind = ""
		f.Watchlist = true
		f.Sort = "recent"
	}
	if a.page == "search" {
		f.Sort = "relevance"
	}
	if a.newOnly {
		f.NewSince = a.newSince
	}
	return f
}

// cancelListLoad invalidates the list query in flight. Its answer is
// ignored, so a stale query can never land on top of a newer filter.
func (a *app) cancelListLoad() {
	a.listGen++
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
	}
	a.searchLoading = false
	a.listLoading = false
}

// onSearchChanged debounces typing and queries the library off the UI
// thread. The old rows stay on screen while the new ones are read, so
// typing and deleting never stall the window.
func (a *app) onSearchChanged() {
	a.cancelListLoad()
	a.selectedIndex = -1
	a.selectedHash = ""

	page := a.page
	gen := a.listGen
	filter := a.libraryFilter(a.listPageSize)
	query := strings.TrimSpace(a.query)
	delay := searchDelay(query)

	// Tests and headless callers have no window to post to. Answer in the
	// caller so the result is deterministic instead of racing a goroutine.
	if a.win == nil {
		a.searchLoading = true
		list, err := a.store.List(context.Background(), filter)
		a.searchLoading = false
		if err != nil {
			a.notify("Could not search the library: " + err.Error())
			return
		}
		a.torrents = list
		a.listDone = len(list) < a.listPageSize
		a.syncSelection()
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.searchCancel = cancel
	a.searchLoading = true
	go func() {
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
		list, err := a.store.List(ctx, filter)
		a.win.Update(func() {
			if gen != a.listGen || page != a.page {
				return
			}
			a.searchCancel = nil
			a.searchLoading = false
			if err != nil {
				if errors.Is(err, context.Canceled) || ctx.Err() != nil {
					return
				}
				a.notify("Could not search the library: " + err.Error())
				return
			}
			a.torrents = list
			a.listDone = len(list) < a.listPageSize
			a.syncSelection()
			a.touch()
		})
	}()
}

// loadMoreLibrary appends the next page when the list nears its end. The
// library no longer has to read thousands of rows just to show the first
// screen, and scrolling keeps working on a very large collection.
func (a *app) loadMoreLibrary() {
	if a.listLoading || a.listDone || a.searchLoading {
		return
	}
	switch a.page {
	case "dashboard", "search", "watchlist":
	default:
		return
	}
	if len(a.torrents) == 0 {
		return
	}
	page := a.page
	gen := a.listGen
	filter := a.libraryFilter(a.listPageSize)
	filter.Offset = len(a.torrents)
	if a.win == nil {
		list, err := a.store.List(context.Background(), filter)
		if err != nil {
			a.listDone = true
			a.notify(fmt.Sprintf("Could not load more releases: %v", err))
			return
		}
		a.torrents = append(a.torrents, list...)
		a.listDone = len(list) < a.listPageSize
		a.syncSelection()
		return
	}
	a.listLoading = true
	go func() {
		list, err := a.store.List(context.Background(), filter)
		a.onUI(func() {
			if gen != a.listGen || page != a.page {
				return
			}
			a.listLoading = false
			if err != nil {
				a.listDone = true
				a.notify(fmt.Sprintf("Could not load more releases: %v", err))
				return
			}
			a.torrents = append(a.torrents, list...)
			a.listDone = len(list) < a.listPageSize
			a.syncSelection()
		})
	}()
}
