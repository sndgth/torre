# Changelog

All notable changes to Torre are documented in this file.

The format is based on [Keep a Changelog], and the project follows
[Semantic Versioning]. The version in `mygo.json` is the single source of
truth: a release is the Git tag `v` plus that version, and
[`.github/workflows/release.yml`](.github/workflows/release.yml) publishes a
GitHub release, with the installers, from the tag.

Add entries under **Unreleased** as you work, in the section that fits:
`Added`, `Changed`, `Deprecated`, `Removed`, `Fixed` or `Security`. Then run
`scripts/release.sh patch`, `minor` or `major`. It moves the Unreleased
entries under the new version and date, bumps `mygo.json`, commits, tags and
pushes; CI does the rest. See [CONTRIBUTING.md](CONTRIBUTING.md#releasing).

## [Unreleased]

## [0.3.0] - 2026-12-30

### Added

- **Instant library search.** Releases are indexed in SQLite FTS5, with
  prefix matching while you type and relevance ordering on the Search page.
  Typing is debounced, queries run off the UI thread, a newer query cancels
  the old one, and results load 300 rows at a time as you scroll. The empty
  state now explains a search with no matches and offers to clear it.
- **Fresh discoveries.** A "New to Torre" order, a **New** filter, a "Fresh
  from the scrape" strip and NEW badges make releases found by the latest
  scrape easy to explore. Releases whose source gives no upload date are
  ordered by when Torre first saw them, and their row shows that time.
- **Movable list rows.** Search results and filtered lists now glide to their
  places, and the chosen row keeps its accent while the search field has the
  keyboard focus.
- [ROADMAP.md](ROADMAP.md): an audit of MyGo 0.9 → 1.0, the features adopted
  now, and the plan for the retained-view migration and desktop integrations.
- **Subtitles** in the player: a CC menu finds sidecar subtitle files in the
  torrent, reads subtitle tracks embedded in the video with FFprobe/FFmpeg,
  and imports `.srt`, `.vtt`, `.ass`, `.ssa` and text `.sub` files from disk.
  Captions can be turned on and off, delayed by half a second at a time, and
  resized. Press `C` to toggle them.
- `scripts/install-local.sh` builds and installs the app for the current user,
  then checks that the menu entry and icon point at `~/.local/torre.app`
  rather than the project's `build/` directory.
- A **Discover** page that searches The Pirate Bay itself, beyond the
  uploaders Torre follows. Results can be ordered by seeders, newest, oldest
  or largest, filtered to films, HD films, TV or HD TV, and paged through the
  site's results. Playing, downloading, watching or adding a result puts it in
  the library; until then, search results stay out of it, so old releases that
  no scrape ever indexed can be found without flooding the library.
- Search results keep the uploader column the site prints next to each row.
- The application menu adds **Discover Torrents…** (`CmdOrCtrl+8`), and the
  keyboard shortcuts list covers it.
- **Scheduled scrapes** in Settings: repeat a scrape every 30 minutes, hour,
  3, 6 or 12 hours, or day while Torre is open, or keep the repeat off. The
  Scraping card shows when the next one is due.

### Changed

- **Search and the library load incrementally.** The dashboard, Search and
  Watchlist read a page at a time instead of up to 5,000 rows, and the next
  page loads as the list nears its end.
- **The dashboard's sort menu adds "New to Torre"** for the releases the last
  scrape discovered, alongside the existing upload, scrape, seeder, size and
  title orders.
- **MyGo is updated from 0.9.0 to 1.0.0-beta.4**, and the native UI is
  migrated to the retained, signal-based 1.0 API: styles are attribute
  bundles, lists/tables use the 1.0 item APIs, inputs use signals, menus use
  `OnClick`, and clipboard access uses `Context.Clipboard`. The view rebuilds
  through a version signal when app state changes; fine-grained signals are
  the next roadmap step. Linux now needs GTK 4.14.
- **Automatic scraping now happens only at startup.** The Scraping settings
  call the toggle **Scrape at startup**, it can be turned off, and the repeat
  that ran every 20 minutes is now the opt-in schedule above.
- **Remux is the default playback mode.** It copies the video into HLS and
  re-encodes only the audio, for consistent playback across containers. Auto
  and Direct remain available when the extra FFmpeg pass is too heavy.
- The Discover page now has its own search page, with a large field in the
  middle of the page instead of a field in the top bar. Categories and example
  searches sit beneath it, and the same field stays above the results after a
  search.

### Fixed

- **Torre opens on Linux even when the GPU driver cannot draw the 1.0
  renderer.** MyGo 1.0's Vulkan layout path panics on some Intel drivers
  (Ivy Bridge/Mesa hasvk) after opening a white window. Torre now starts on
  the CPU renderer unless `MYGO_GPU` is set explicitly; set it to `1` to opt
  back into Vulkan.
- **The library search field keeps focus while you type.** Rebuilding the
  1.0 view after every keystroke dropped keyboard focus after the first
  character. Text inputs now update their signals in place, and the search
  field restores focus when a debounced result rebuilds the page.
- **Typing in the library search no longer stalls or flickers.** Every
  keystroke and every Delete used to read the whole library on the UI thread;
  now a short debounce and a cancelable background query keep the old rows on
  screen until the new ones are ready.
- **Undated scraped releases no longer sink to the bottom.** The upload sort
  falls back to the time Torre first saw a release, so a source that omits the
  upload date still shows its newest discoveries at the top.
- **Closing the player returns to the page you were on.** Back, Stop, Cancel
  and the error page's Back button used to land on the Dashboard, or on an
  empty Player page, whichever the button was. They now all return to the
  page playback started from, updated to the last page visited while the
  player kept running; only playback started from the empty Player falls back
  to the Dashboard.
- Embedded subtitles now work on a torrent. Listing the tracks looks further
  into the file and is retried once, since a torrent that just started may
  not serve the parts the listing needs yet. Machines with FFmpeg but no
  FFprobe read the track list from FFmpeg's own input report, and a failed
  listing is explained in the subtitle menu instead of being silent. While
  the listing runs the menu says it is still looking, rather than saying no
  tracks were found.
- Extracting an embedded subtitle track no longer stops after three minutes.
  Reading the track demuxes the whole video, so over a torrent the rest of the
  file has to arrive; Torre now waits for it instead of reporting
  `signal: killed`, and stops only when the video is closed or another track is
  picked. Bitmap tracks (PGS, VobSub) get a clear message rather than an
  FFmpeg error.

- **Search stays fast on a big library and while scraping.** SQLite runs in
  WAL mode with a dedicated read connection, a 64 MB page cache and in-memory
  temporary tables; substring fallback uses `instr` instead of a `LIKE` scan.
  One- and two-letter prefixes wait longer before querying, and a cancelled
  search no longer triggers a stale full-window rebuild.
- **Stopping a scrape ends promptly and cleanly.** Cancelling no longer records
  `context canceled` as a source failure, late page updates cannot overwrite
  "Stopping…", and already-fetched rows stop being processed immediately.
- **The torrent engine is more robust.** Runtime seeding toggles take effect
  without restart; pause/resume keeps stream-vs-download mode; choosing a file
  restores its priority; stream-to-download promotion keeps valid v2 piece
  layers and connected peers; storage opening and session state are guarded
  against concurrent use; duplicate peer IDs, hashing concurrency, request
  stealing grace and startup dial rate are tuned.

## [0.2.0] - 2026-11-26

### Added

- A **Sources** page that manages uploaders independently of Settings.
  Sources can be added, edited, enabled, disabled, deleted, opened in the
  browser, or scraped one at a time.
- Source kinds: Pirate Bay uploaders, ext.to uploaders, RSS/Atom feeds, and
  generic magnet pages.
- ext.to uploader support with a dedicated browse-page parser. It reads the
  title, category, size, age, seeders, leechers and magnet link from each row,
  and keeps only films and series.
- The **UIndex (ext.to)** source, using the working extto.org mirror and the
  `filter=u=uindex` browse view.
- RSS and Atom source support:
  - magnet links in item text, links, GUIDs, descriptions and enclosure URLs
  - magnet creation from `torrent/.../<hash>.torrent` enclosure URLs, used by
    feeds such as YTS and LimeTorrents
  - category, size, seeders, leechers and publication dates
  - category and language filtering for a film/TV-only library
  - Atom links and non-standard feed extensions
- Magnet-page source support for any page that lists magnet links, including
  generic button anchors such as “Magnet”.
- A **Stream** page that accepts a hex or base32 info hash or a magnet link,
  fetches the torrent metadata, adds it to the library, and plays the best
  video file without waiting for a scrape.
- The **Open torrent** dialog now accepts an info hash or a magnet link, and
  can either stream immediately or add the torrent to Downloads.
- Manual torrent parsing and insertion reuse an existing library entry when the
  info hash is already present.
- Immediate appearance switching between **System**, **Dark** and **Light**.
  The setting is saved on click, and the native window background follows the
  palette.
- An **accent color** setting with hot pink, violet, blue, teal, green, amber,
  orange, red and graphite presets. Each has dark and light shades, applies on
  click, and is saved immediately.
- Full-screen player chrome that hides three seconds after playback starts and
  returns when the pointer moves or a key is pressed. Clicking the video shows
  the controls when hidden, and pauses or plays otherwise.
- Full-screen playback keeps the display and the computer awake until playback
  stops or the window leaves full screen.
- Per-source page limits, source IDs, source validation, source-kind icons and
  source page URLs.
- Store support for source `kind`, `base_url` and `url`; one-source save and
  delete operations; and one-time seeding of the shipped sources.
- Tests for RSS/Atom/magnet/ext.to parsing, source forms, appearance and
  accent switching, the player Back action, store seeding, and the manual
  torrent parser.

### Removed

- The playback-speed button and the `[` / `]` keyboard shortcuts were removed
  from the video player.

### Changed

- **Remux is now the default playback mode** for new installs and for a
  missing `playback_mode` setting.
- The player **Back** button and Escape now close playback and stay on the
  Player page, showing the empty state and Continue Watching, instead of going
  to the Dashboard.
- Settings no longer contains the inline uploader list; it links to the
  Sources page.
- The application menu adds **Stream a Link…** (`CmdOrCtrl+6`) and
  **Sources & Uploaders…** (`CmdOrCtrl+7`), and renames **Add Magnet Link…** to
  **Open Torrent Link…**.
- The sidebar adds **Stream** and **Sources** entries; source context menus open
  the correct page for every source kind.
- Mixed uploaders are filtered at scrape time so audiobooks, music, games,
  software, sports, XXX and other non-film/TV releases are not saved.
- Feeds are filtered by category, release tags and script; non-English releases
  are kept only when they carry an English, dual-audio or subtitle marker.
- Player seek step is now 15 seconds instead of 10.
- README, About and keyboard-shortcut text reflect the new pages, feeds,
  playback defaults and full-screen behaviour.
- The source form now has kind-specific fields for Pirate Bay uploaders,
  ext.to uploaders, RSS/Atom feeds and magnet pages.

### Fixed

- Removing a download with **Also delete the files from disk** now actually
  deletes them. Torre only deleted files while the torrent was still running in
  the current session, so a completed download, or any download from an earlier
  run, left its media in the download folder even though the entry disappeared
  from Downloads. The folder recorded when the download started is now used,
  the space freed is reported, and a delete that fails keeps the entry in
  Downloads so it can be tried again.
- The player **Back** button no longer closes the whole app. It previously
  cleared `playTorrent` while the same frame was still reading
  `playTorrent.Title`, causing a nil-pointer panic. The close is now queued for
  the next frame.
- Appearance buttons now apply and persist immediately instead of only changing
  an edit value until Save.
- RSS feeds that only publish `.torrent` enclosures now produce magnets from the
  enclosure’s info hash.
- Feed parsing handles non-breaking spaces, “Size”, “Age”, “Seeds” and “Leechs”
  table labels, multiple categories, and publisher/date variants.
- Magnet pages with generic anchor text now fall back to the magnet’s display
  name, and leading site tags such as `[bitsearch.to]` are removed.
- The Pirate Bay scraper honours a per-source mirror URL instead of always
  using the scraper’s default base URL.
- Shipped sources are seeded once, so deleting one does not bring it back on the
  next launch.

## [0.1.0] - 2026-11-13

This release covers commits `d2080c3`, `a5a0b49`, `031ad91`, `85afabb` and
`4c87cd7`.

### Added

- The initial native Torre desktop app built with Go and MyGo, with a dark
  cinema interface, sidebar navigation, dashboard, release detail panel,
  watchlist, continue watching, downloads and settings.
- Pirate Bay uploader scraping for `jajaja`, `Donk0013`, `Cybotage` and
  `.BONE.`, with page-by-page scraping, retries and polite request delays.
- A release-name parser that identifies films, series, season and episode,
  year, quality, source, codec, audio, release group and container.
- A SQLite library storing torrents, magnets, categories, uploaders, sizes,
  swarm counts, upload dates, scrape times, files, downloads, playback
  positions, watchlist state and settings.
- A full `anacrolix/torrent` client with DHT, trackers, peer exchange,
  sequential streaming, download sessions and live status.
- A loopback HTTP stream server with byte ranges and FFmpeg-backed HLS remux
  and transcode modes.
- In-app playback through MyGo’s native video element, with Direct, Remux and
  Transcode modes, copying the stream URL for VLC, full-screen playback and
  playback speed.
- The Downloads page with progress, rates, ETA, peers, seeders, pieces,
  per-file progress and a live peer table.
- A settings page for the media folder, FFmpeg path, playback mode, resume
  position, stream cache, seeding, peer limits, confirmation prompts, automatic
  scraping, pages per uploader and appearance.
- Linux packaging: executable, `.deb`, `.rpm`, Arch `PKGBUILD`, `install.sh`,
  `.desktop` entry, icons and media dependency declarations.
- A GitHub Actions build workflow, README with screenshots and usage notes, and
  unit and live tests.

### Changed

- Polished the visual design, spacing, colours, icons, typography and page
  layout.
- Hardened playback and download error handling, file selection and storage
  management.
- Added RAM-bounded streaming so a large release does not have to land on disk.
- Sorted the dashboard by upload time, newest first, with an option for
  recently scraped.
- Added playback speed cycling and improved the player controls.
- Declared Linux launcher and GStreamer dependencies.

### Fixed

- Playback and download edge cases around missing files, metadata, FFmpeg and
  storage failures.
- Media parsing and release grouping for multi-episode and unusual names.
- Player and download shutdown paths.

[Keep a Changelog]: https://keepachangelog.com/en/1.1.0/
[Semantic Versioning]: https://semver.org/spec/v2.0.0.html
[Unreleased]: https://github.com/sndgth/torre/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/sndgth/torre/releases/tag/v0.3.0
[0.2.0]: https://github.com/sndgth/torre/releases/tag/v0.2.0
[0.1.0]: https://github.com/sndgth/torre/releases/tag/v0.1.0
