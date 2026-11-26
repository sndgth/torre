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

### Added

- A **Discover** page that searches The Pirate Bay itself, beyond the
  uploaders Torre follows. Results can be ordered by seeders, newest, oldest
  or largest, filtered to films, HD films, TV or HD TV, and paged through the
  site's results. Playing, downloading, watching or adding a result puts it in
  the library; until then, search results stay out of it, so old releases that
  no scrape ever indexed can be found without flooding the library.
- Search results keep the uploader column the site prints next to each row.
- The application menu adds **Discover Torrents…** (`CmdOrCtrl+8`), and the
  keyboard shortcuts list covers it.

### Changed

- **Auto is the default playback mode again.** On Linux it plays the original
  file directly, avoiding an FFmpeg remux pass that competes with video
  decoding. Remux stays available for containers the player cannot open. If a
  release is choppy, Auto or Direct is the first thing to try.
- The Discover page now has its own search page, with a large field in the
  middle of the page instead of a field in the top bar. Categories and example
  searches sit beneath it, and the same field stays above the results after a
  search.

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
[Unreleased]: https://github.com/sndgth/torre/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/sndgth/torre/releases/tag/v0.2.0
[0.1.0]: https://github.com/sndgth/torre/releases/tag/v0.1.0
