# Torre and MyGo 1.0: feature audit and roadmap

This audit covers everything MyGo added between the version Torre used
(`v0.9.0`) and MyGo 1.0 (`v1.0.0-beta.4`, the 1.0 release currently
published). It records what is useful to Torre, what was adopted in this
change, and the order the rest should follow.

## Where Torre is now

- Torre runs on MyGo `v1.0.0-beta.4` and its view uses the 1.0 API. The view
  keeps the app's existing state fields and rebuilds through a version signal
  when an event changes them, so the large existing UI could move without a
  page-by-page state rewrite.
- The mechanical 1.0 conversion is complete: constructors take no context,
  styles are `style.Attr` bundles, list/table/dialog/slider/select/text APIs
  use signals and handlers, menus use `OnClick`, and clipboard access uses
  `Context.Clipboard`.
- The next refinement is idiomatic fine-grained signals: state fields become
  `ui.Signal` values, and bindings replace whole-view rebuilds. That is
  tracked below, not a blocker for running 1.0.

## Adopted in this change

| Feature | MyGo version | What Torre does now |
|---|---|---|
| Retained, signal-based native UI | 1.0 | Torre's view is a 1.0 view driven by a version signal; all UI constructors, styles, lists, menus, dialogs, inputs and clipboard calls use the 1.0 API. |
| Migrated components | 1.0 | `ui.List`, signal-backed `SearchField`, `Select`, `Slider`, `NumberInput`, `Switch`, `Checkbox`, `TextInput`, `TextArea`, `Segmented`, `Modal` replacement overlays and `Menu.OnClick`. |
| SQLite FTS5 | 0.10 | `torrents_fts` indexes every release, with triggers and a one-time rebuild for existing libraries. Search uses prefix terms and BM25 relevance instead of `LIKE '%word%'`. |
| Search off the UI thread | app change | Typing is debounced for 160 ms, queries run in a goroutine, and a newer query cancels the one before it. Old rows stay visible, so typing and deleting do not stall or flicker. |
| Incremental list loading | 0.9.2 (`ListState.EndReached`) | The library loads 300 rows at a time and appends the next page near the end, instead of reading up to 5,000 rows for every filter. |
| Animated row moves | 0.9.2 (`ListState.MoveAnimation`) | Rows glide to their new positions as search results or filters change. |
| Accent selection under a search field | 0.11 (`ListState.KeepAccent`) | The selected row stays accented while the user is typing in the search box. |
| Fresh-arrival ordering | app change | Uploaded-at order falls back to `first_seen` when a source gives no upload date, and a new "New to Torre" order and "New" filter show what the last scrape found. |
| Fresh arrivals row and NEW badges | app change | The dashboard shows the newest discoveries first, with a "Fresh from the scrape" strip and a "Show all new" filter. |

## MyGo 0.9 → 1.0 audit

### 1.0 native UI engine

- Views run once. State lives in `ui.Signal`, `ui.NewSignalFunc`, memos and
  effects. Only properties bound to changed signals update, lay out and paint.
- `ui.Show`, `ui.For`, `ui.ForStore`, `ui.Dynamic` and `ui.Reconcile` replace
  plain `if`/`for` structure in a view.
- Style attributes replace fluent style methods (`s.Padding`, `s.Background`,
  `s.Hover`, `s.Focused`, `s.Disabled`, `s.Of`, `s.Dynamic`).
- Interactive states are style attributes, not `if row.Hovered()` checks.
- `ui.NewAsync` plus `ui.Loading` and `ui.Errored` boundaries keep blocking
  work, cancellation and errors out of the view.
- Goroutines capture `c := ui.Current()` and return with `c.Post(...)`.
- `ui.Effect`/`ui.OnCleanup` replace `ui.Local` lifetime tricks.
- The retained engine is the main performance win: MyGo reports up to 117×
  faster static frames, 9.3× faster 100k-row lists and a much smaller retained
  heap. Torre's large search/filter page should benefit most.
- New accessibility tree, focus rings, screen-reader coverage, `mygo vet`, and
  test tooling (`Tester`, `ui/golden`, `TakeTurn`) come with the engine.

**Torre plan:** migrate after the search and fresh-arrival work settles. Split
the view into page-level retained views, move `app` fields into signals, keep
SQLite reads in effects/async values, retain the native menus and background
services, then run the existing `ui_test.go` suite against the new view.

### Components and widgets added around 1.0

- `ui/command` command palette: searchable commands with shortcuts.
- `ui.PreviewCard`: hover preview for a link, card or row.
- `ui.Scrub`: draggable number; `ui/DateRangeInput`, `ui.RangeCalendar`.
- `ui.OneTimeCodeInput`, `ui.ShortcutRecorder`, multi-select `SelectBase`.
- `ui.List`: `MoveAnimation`, `EndReached`, `SelectionColor`, `KeepAccent`,
  `DragRows`, `Reorder`, `RowHeight`, `FollowAnimation`, `Header`.
- `ui.Table`: virtualized columns and frozen columns.
- `ui.AlertDialogWith` destructive buttons; popover/menu item styles.
- Text: `NoWrap`, `TruncateStart`, `TruncateMiddle`, `BreakAll`, span padding,
  strikethrough/underline/outline, selection and caret improvements.
- Better focus, tooltips for disabled items, overflow handling, keyboard
  navigation and screen-reader roles.

**Torre plan:** use the command palette for library commands and global
search; use `PreviewCard` for release previews on hover; replace the custom
detail panel pieces with table/outline widgets where they fit; use
`TruncateStart` for download paths; use `ShortcutRecorder` if shortcuts become
configurable; use `AlertDialogWith` for destructive remove/download actions.
`DateRangeInput` can power a "scraped between" filter later.

### Desktop and platform features

- Linux moved to GTK 4.14, WebKitGTK 6.0 for web pages, and a Vulkan renderer
  for native UI (CPU fallback without Vulkan). Tray icons are served over
  D-Bus without AppIndicator. AT-SPI accessibility is included.
- Better X11/Wayland behavior: window positions, always-on-top, layer shell.
- Now Playing / MPRIS / media keys (`mygo.NowPlaying`), including commands and
  seek. Already available in 0.9 but not used by Torre.
- Clipboard change notifications (`Clipboard.OnChanged`).
- Notifications with images, senders, click handlers and support queries.
- Tray, global shortcuts with descriptions and key reporting, jump lists,
  window thumb bars, app badges.
- Power/battery, device and display APIs.
- Single-instance and deep-link improvements; documents and file watches;
  crash logs written to the logs directory.
- Session restore: `mygo.KeepState`, window state, mobile save/restore.
- Updater: custom HTTP client, numeric version compare, delta updates, update
  window, signed feeds.
- Data transfer: typed clipboard/drag data, file lists, lazy providers.
- i18n: ICU catalogs, plural forms, pseudo-locales, typed Go/TS functions.

**Torre plan:** add MPRIS/Now Playing for the video player and media keys;
offer "paste magnet from clipboard" when a magnet is copied; notify when a
scrape finds new releases (with a click that opens the New filter); add an
optional tray with scrape/now-playing status; restore the last page and search
with `KeepState` after the 1.0 move; write crash logs; ship localised UI via
i18n once the view is stable.

### SQLite, data and plugins

- SQLite FTS5, RTree and JSON are enabled, with cancellation and transactions.
- `plugins/fetch`, WebSocket, terminal, glass, render, automation, SF Symbols,
  loading indicators, permission flow and updater.
- `plugins/render` records native UI to MP4/MOV/WebM with several workers.
- `plugins/automation` drives a running app for end-to-end tests and agents.
- `ui/netimage` loads and caches network images with a fade-in and disk cache.
- `ui/markdown`/`richtext` gained tables, front matter, task lists, links and
  better round-tripping. `ui/editor` gained find queries, multi-cursor,
  scroll margins and diff tools.

**Torre plan:** FTS5 is adopted now. Later, use `netimage` for release artwork
and posters (watched uploaders/feeds rarely carry images), `automation` for
end-to-end smoke tests of scrape → search → stream, and `render` for release
demo clips. Fetch is only relevant if scraping moves into a page frontend;
Torre's scraper is already Go.

### Other additions considered

- `ui.DynamicOn` and `ui.ForStore`, `Reconcile`, `Set`, `Selector` and
  fine-grained stores for the retained migration.
- `FitContent`, `AutoMargin`, physical padding/margin edges, aspect ratios,
  grid sizing and `Split` pane options.
- `Painter.RepaintAfter`, `Color.Over`, image insets, transforms in order,
  span decorations, `BreakAll`, `NoWrap`, `TruncateStart`/`TruncateMiddle`.
- `PassThrough`, group hover/pressed/focus states, focus-visible styles,
  `AutoFocus` options and `SelectAll`.
- `ui.Table` column virtualization/frozen columns, `OutlineState.Generation`,
  row dragging/reordering, list headers and `FollowEnd`.
- Editor: find query, multi-cursor modifier, `ScrollX`, `OffsetAt`, diff
  patches, Markdown tables/front matter, popups below the caret, line styles.
- Rich text: tables, front matter, link colors, task lists, attachments,
  Markdown/HTML/RTF round-trip fixes.
- Plugins: WebSocket, fetch redirect policy, terminal themes and Windows
  paths, glass scroll edges, render workers, automation commands, camera QR
  codes, permission flow, SF Symbols, loading indicators.
- Data transfer: typed clipboard/drag representations, file lists, lazy
  providers, drag-move coordinates.
- App APIs: window positions/corner radius/ignore-mouse-events, thumb bars,
  taskbar badges, app badges, jump lists, global shortcut descriptions,
  clipboard change events, notification senders/images/clicks, battery,
  device/display APIs, start-at-login detection, trash result paths.
- Documents: save-as off the main thread, replace confirmation, recovery
  after rename, file watch polling and hints.
- Updater: custom HTTP clients, numeric version compare, delta archives,
  retries, update window and signature checks.
- CLI/build: `mygo vet` JSON diagnostics, `-max-size`, `-version`, Windows
  package identity/NSIS hooks, macOS/iOS app extensions, signing diagnostics,
  mobile builds and publish flows.
- i18n: ICU catalogs, plural/quarter formatting, pseudo-locales, typed
  Go/TypeScript catalog access.
- Mobile-only features (tabs, stacks, sheets, haptics, sharing, camera,
  maps, sensors, push, purchases, background tasks) are not used by Torre's
  desktop app; they are noted so a future companion app starts from the
  same codebase.

### Packaging, CLI and performance work

- `mygo build` gained `-version`, `-max-size`, delta updates, retries, signing
  diagnostics, NSIS hooks, Windows package identity, macOS extensions.
- `mygo vet` reports diagnostics and JSON; `mygo migrate-ui` handles the
  mechanical 1.0 migration.
- Linux packages now depend on GTK 4.14/WebKitGTK 6.0 where needed. Torre's
  native-UI-only Linux package needs GTK 4 but not WebKitGTK.
- Rendering, layout, text shaping, lists and idle power improved repeatedly
  across 0.10, 0.11 and 1.0.

**Torre plan:** update `mygo.json`/packaging notes for GTK 4.14 at the 1.0
move; keep `mygo vet` in CI; use `-max-size` for release builds; verify the
installer dependencies (`gstreamer` stays required for playback).

## Roadmap

### 1. Search overhaul — **done in this change**

- FTS5 index with triggers and backfill.
- Prefix search that works while deleting or retyping.
- BM25 relevance on the Search page.
- Debounced, cancelable, off-thread search.
- 300-row pages with append-on-scroll.
- Better empty state, match counts and retained old results while searching.

Follow-ups: typo tolerance, search history and suggestions, field filters
(`year:2026`, `quality:2160p`, `uploader:jajaja`), saved searches, and a
command-palette entry for "Search library".

### 2. Fresh discoveries — **done in this change**

- Upload date falls back to first-seen, so undated scraped rows are not at the
  bottom.
- "New to Torre" ordering, "New" filter, fresh-arrivals strip, NEW badges and
  "found …" metadata.

Follow-ups: unseen count in the sidebar, per-source freshness, a scrape diff
("17 new, 4 updated"), notification/desktop badge when a scrape finds new
releases, and a "hide until next scrape" action for items already seen.

### 3. Migrate the UI to MyGo 1.0 — **done at the API level**

- Pinned `github.com/egoist/mygo@v1.0.0-beta.4`, ran `mygo migrate-ui`, and
  fixed the non-mechanical view, list, menu, input, dialog and clipboard
  conversions until `go build ./...` and the test suite passed.
- Follow-up: replace the version-signal rebuild with fine-grained
  `ui.Signal`/memo bindings, `ui.Show`/`ui.For` structure, and
  `ui.NewAsync` for SQLite reads. Port `ui_test.go` to golden screenshots
  and run `mygo vet` plus the Linux X11/Wayland and macOS/Windows matrix.

### 4. Desktop integration

- Now Playing/MPRIS and media keys for the player.
- Clipboard watch for magnet links.
- Scrape notifications, tray status, app badge.
- Remember the last page/search/scroll position.
- Crash log and an in-app "report a problem" entry.
- Optional i18n and localised packaging metadata.

### 5. Performance and polish

- `ui.Table` with virtual columns for the Downloads page.
- `PreviewCard` for detail previews; `netimage` for artwork.
- Use retained views to stop rebuilding the whole dashboard every second.
- Benchmark FTS/search latency on a 100k-release library; add a search
  benchmark to CI.
- Move scrape diffing and stats updates to batched signals.

### 6. Platform and release work

- Re-evaluate Linux requirements at 1.0 (GTK 4.14; Vulkan recommended).
- Update CI to run `mygo vet`, tests and a packaged smoke test.
- Add delta updates and signed update feeds.
- Add `plugins/automation` smoke tests: launch, scrape fixture, search,
  open detail, start stream.

## Constraints and risks

- 1.0 is still published as `v1.0.0-beta.4`; pin a beta deliberately and
  review API changes before the final 1.0.
- MyGo 1.0's Vulkan path panics in its Linux layout callback on Ivy Bridge
  Mesa hasvk, leaving a white window. Torre defaults to `MYGO_GPU=0` on Linux
  unless the user sets `MYGO_GPU`; remove that workaround when MyGo fixes the
  driver path.
- The retained migration touches every view. Keep it separate from behavior
  changes so regressions in layout, focus and input can be tested.
- FTS5 matching is token-based; CJK and punctuation-only queries need
  dedicated tests and possibly a fallback path.
- The one-time FTS rebuild happens on the first launch after upgrade. Large
  libraries index in the background of startup today; if that becomes slow,
  move it to a background job with a progress state.
