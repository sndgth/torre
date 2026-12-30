# Torre

[![CI](https://github.com/sndgth/torre/actions/workflows/ci.yml/badge.svg)](https://github.com/sndgth/torre/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/sndgth/torre?sort=semver)](https://github.com/sndgth/torre/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Torre is a native desktop torrent cinema for Linux, macOS and Windows, written
in Go with [MyGo](https://mygo.run). It scrapes the uploaders you follow, keeps
their releases in SQLite, and streams them with a full BitTorrent client and a
native video player. No browser, no account, no telemetry.

See [CHANGELOG.md](CHANGELOG.md) for the release history,
[ROADMAP.md](ROADMAP.md) for the MyGo 1.0 feature audit and what comes next,
and the [releases page](https://github.com/sndgth/torre/releases) for
installers.

![Torre's dashboard](docs/screenshot.png)

## What it does

- **Follows uploaders and feeds.** Out of the box it scrapes
  [jajaja](https://piratebay.party/user/jajaja/),
  [Donk0013](https://piratebay.party/user/Donk0013/),
  [Cybotage](https://piratebay.party/user/Cybotage/) and
  [.BONE.](https://piratebay.party/user/.BONE./) from The Pirate Bay, page by
  page. It also follows the **UIndex** uploader page on ext.to, through the
  extto.org mirror, and keeps its films and series. The **Sources** page adds
  uploaders from other Pirate Bay-compatible mirrors, ext.to browse pages, RSS
  or Atom feeds whose items carry magnet links, and web pages that list magnet
  links.
- **Knows what it found.** Each release is parsed into a film or an episode,
  with its series title, season and episode, year, quality, source, codec,
  audio, release group and container. The site's category is kept too.
- **Keeps a real library.** Torrents, magnets, sizes, seeders, leechers,
  upload dates and the time each was scraped are stored in SQLite. Sources,
  watchlist, resume points, downloads and settings live there as well.
- **Streams anything by link.** The Stream page takes a magnet link or a raw
  info hash, in hex or base32, fetches its metadata from the swarm, adds it to
  the library, and plays the best video file without waiting for a scrape.
- **Finds anything in the library while you type.** A full-text SQLite
  index, prefix matching and relevance ranking search titles, series,
  episodes, years, groups, qualities, codecs, uploaders and categories.
  Typing is debounced and queried off the UI thread, so typing and deleting
  stay smooth, and results load a page at a time as you scroll.
- **Searches the site itself.** The Discover page queries The Pirate Bay
  directly, beyond the uploaders you follow, so old releases that no scrape
  ever indexed are still there to play, download or save. Results filter to
  films or TV, order by seeders, newest, oldest or size, and page through the
  site's own results. They stay out of your library until you use them.
- **Streams without filling the disk.** The built-in
  [anacrolix/torrent](https://github.com/anacrolix/torrent) client keeps a
  bounded window of pieces in RAM and serves it over a loopback HTTP server
  with byte ranges. Pieces behind the playhead are evicted; a 20 GB release
  never has to land on disk. Download is the explicit path that keeps media.
- **New and newly scraped first.** The dashboard opens sorted by the upload
  time on The Pirate Bay, newest to oldest. A release whose source gives no
  upload date is ordered by when Torre first saw it instead of falling to the
  bottom, so a fresh scrape stays visible. A **New** filter, a "Fresh from
  the scrape" strip, NEW badges and a "New to Torre" order make the latest
  discoveries easy to explore. Scraping walks each uploader's pages in upload
  order; Torre scrapes once at startup when that is left on, and repeats it on
  the interval set in Settings, from every 30 minutes to once a day.
- **Plays in the app.** MyGo's native video element uses AVFoundation on macOS,
  Media Foundation on Windows and GStreamer on Linux. Remux is the default:
  the video is copied into HLS and only the audio is re-encoded, for consistent
  playback. Auto plays the original file on Linux and picks direct play, remux
  or conversion elsewhere. The stream URL can be copied into VLC. In full
  screen, the controls disappear three seconds after playback starts and come
  back when the pointer moves or a key is pressed. The CC menu finds subtitle
  files in the torrent, reads embedded tracks with FFprobe/FFmpeg, and imports
  `.srt`, `.vtt`, `.ass`, `.ssa` and text `.sub` files; captions can be turned
  off, delayed and resized, and `C` toggles them. Full screen playback also
  keeps the display and the computer from going to sleep until it stops or the
  window leaves full screen.
- **Shows the whole swarm.** The Downloads page has progress, download and
  upload speed, ETA, connected peers, seeders, pieces, per-file progress and a
  live peer table.
- **Feels like a desktop app.** A dark, rounded native interface with a
  sidebar, an always-visible release panel, keyboard shortcuts, full-screen
  video, a watchlist, continue watching and configurable folders. Closing the
  player returns to the page playback started from. Settings can
  keep it dark or follow the system appearance, with nine accent colors from
  hot pink to graphite.

## Install

Download the files of the [latest release](https://github.com/sndgth/torre/releases/latest)
into the same directory. Every release ships the installers for each platform
and a `SHA256SUMS` file:

| Platform | File |
| --- | --- |
| Debian, Ubuntu | `torre_<version>_amd64.deb` or `torre_<version>_arm64.deb` |
| Fedora, openSUSE | `torre-<version>-1.x86_64.rpm` or `torre-<version>-1.aarch64.rpm` |
| Any Linux, no root | `torre-<version>-linux-amd64.tar.gz` or `torre-<version>-linux-arm64.tar.gz` |
| Arch Linux | `PKGBUILD-x86_64` or `PKGBUILD-aarch64` |
| macOS (universal) | `torre-<version>.dmg` |
| Windows | `torre-setup-<version>-amd64.exe` |

`<version>` is the version on the release page, such as `0.3.0`. To check a
download before running it:

```sh
sha256sum -c SHA256SUMS
```

On Arch Linux, download the `PKGBUILD` for your architecture, the matching
`torre-<version>-linux-<arch>.tar.gz`, and both icons. Save the PKGBUILD as
`PKGBUILD`, and run `makepkg -si` in that directory.

On Linux, `sudo` installs the Debian or RPM package for every user. The archive
installs for the current user only, in `~/.local/torre.app`, with a `torre`
command in `~/.local/bin` and an entry in the applications menu:

```sh
# Debian / Ubuntu
sudo apt install ./torre_0.3.0_amd64.deb

# Fedora / openSUSE
sudo dnf install ./torre-0.3.0-1.x86_64.rpm

# Any distribution, without root
tar xzf torre-0.3.0-linux-amd64.tar.gz
sh torre/install.sh
```

On macOS, open the disk image and drag Torre into Applications. The app is
ad-hoc signed rather than notarized, so the first launch needs
Control-click → **Open** (or `xattr -dr com.apple.quarantine /Applications/Torre.app`).
On Windows, run the setup program; SmartScreen may ask you to confirm an
unknown publisher.

Linux needs GTK 4.14, and GStreamer with the base plugins for playback. FFmpeg
is optional: Direct playback of MP4/H.264 works without it, but Remux, Transcode
and embedded subtitles need it, and FFprobe lists the subtitle tracks when it is
present:

```sh
sudo apt install libgtk-4-1 gstreamer1.0-plugins-base \
  gstreamer1.0-plugins-good gstreamer1.0-libav ffmpeg
```

On Linux, Torre starts on the CPU renderer unless `MYGO_GPU` is set, which avoids
a Vulkan layout crash on some older Intel drivers. Set `MYGO_GPU=1` to opt into
the Vulkan renderer.

### Build from source

Building needs the Go toolchain from `go.mod`; MyGo comes with it as a Go tool.
The build produces the app and, on Linux, the `.deb`, `.rpm`, Arch `PKGBUILD`,
archive and install script:

```sh
go tool mygo build -platform linux/amd64
```

The files land in `build/linux-amd64/`:

```sh
# Install for the current user, from the archive
sh build/linux-amd64/install.sh

# Or build and install in one step (the installed copy survives deleting build/)
scripts/install-local.sh

# Or run it in place
./build/linux-amd64/torre
```

`go tool mygo dev` runs a development build with live reload. `go test ./...`
runs the unit tests; the opt-in live tests are described under
[Develop](#develop).

## Use it

1. Start Torre. The first launch scrapes the five built-in sources in the
   background; the sidebar shows the progress.
2. Click a release to see its metadata. Press **Play** to stream it, **Download**
   to fetch the whole torrent, or the heart to save it to the watchlist.
3. Set the media folder in **Settings**. Streaming keeps a bounded RAM window and
   does not write the playing file; downloading keeps the complete torrent.
   The stream cache can be set from 64 MB to 4 GB. Add uploaders from other
   sites, feeds or magnet pages in **Sources**.
4. In **Downloads**, watch peers and pieces, pause or resume, open the folder, or
   remove the download and optionally its files.
5. Press **⌘/Ctrl R** to scrape again, or let Torre scrape once at launch. The
   startup scrape can be turned off and a repeat schedule (every 30 minutes up
   to once a day, while Torre is open) set in **Settings → Scraping**. The
   default list order is **Recently uploaded**; choose **Recently scraped** or
   **New to Torre** in the top bar for the newest index entries or the latest
   discoveries.
6. Open **Discover** (**⌘/Ctrl 8**) to search The Pirate Bay itself. Type a
   title, pick a category and an order, then play, download, add to the
   watchlist, or right-click → **Add to library**. Only what you use is saved,
   so a search never floods the library.

### Data and paths

| Path | Contents |
| --- | --- |
| `~/.config/Torre` | The data folder: library, settings and conversion cache. |
| `~/.config/Torre/torre.db` | SQLite library, sources, watchlist, resume points and settings, with the FTS5 index. |
| `~/.config/Torre/transcodes` | Temporary HLS files from Remux and Transcode; clear them from Settings. |
| `~/Downloads/Torre` | Default media folder for complete downloads. Streaming pieces stay in RAM. |
| `~/.local/torre.app` | The user-local install; `~/.local/bin/torre` links to it. |
| `/opt/torre` | The packaged Debian/RPM install. |

Back up `torre.db` to keep the library, sources and resume points. The media
folder can be moved independently.

### Playback modes

**Remux is the default.** The video is copied into HLS without re-encoding, so
MKV and HEVC files play while only the audio is converted. If a release is
choppy, try **Auto** or **Direct** before choosing a smaller or H.264 release:
10-bit HEVC decoding is heavy on older CPUs.

| Mode | What it does |
| --- | --- |
| **Remux** | Copy the video into HLS, re-encode only the audio. Keeps the picture lossless, but uses FFmpeg. |
| **Auto** | Linux plays the original file with GStreamer. Elsewhere: direct for MP4/MOV H.264, remux for other containers, convert HEVC/AV1 to H.264. |
| **Direct** | Serve the original file. Best for VLC and players that support the container and codec. |
| **Transcode** | Encode H.264/AAC for any system player. Slower and CPU-heavy. |

If the in-app player cannot open a format, copy its stream URL and open it in
VLC, or install FFmpeg and try again.

### Subtitles

The player's **CC** menu lists subtitle files that came with the torrent, text
tracks embedded in the video, and subtitle files you import from disk. Press
**C** to turn captions on or off; a release's own subtitle file is selected
automatically when there is one.

- Sidecar files are detected by extension and language in the file name.
- Embedded tracks are listed with FFprobe, or FFmpeg's own input report when
  FFprobe is not installed.
- **Import subtitle file…** reads `.srt`, `.vtt`, `.ass`, `.ssa` and text `.sub`
  files.
- Delay a track by half a second at a time, reset it, or change the text size
  from 12 to 48.

Extracting an embedded track demuxes the whole video, so over a torrent it waits
for the rest of the file to arrive. It runs in the background and stops when the
video closes or another track is picked. Bitmap tracks such as PGS and VobSub
are images and cannot be shown as text.

### Keyboard shortcuts

| Keys | Action |
| --- | --- |
| ⌘/Ctrl 1–8 | Dashboard, Search, Downloads, Player, Watchlist, Stream, Sources, Discover |
| ⌘/Ctrl R | Scrape every enabled source |
| ⌘/Ctrl N | Open a torrent from a magnet link or info hash |
| Space / K | Play or pause in the player |
| ← / → | Rewind or fast forward 15 seconds |
| M | Mute or unmute |
| C | Turn subtitles on or off |
| F | Enter or leave full screen |
| Esc | Leave full screen, or stop the player |

On macOS, **⌘** replaces **Ctrl**. Space and the arrow keys only act while the
player is open and no text field has focus.

## Develop

```sh
go tool mygo dev      # runs the app and rebuilds on Go changes
go test ./...         # unit tests; UI screenshots render headlessly
```

The live tests are opt-in because they use the real site and swarm:

```sh
TORRE_LIVE=1 go test ./internal/scraper ./internal/store ./internal/torrents ./internal/stream
```

## Versioning and releases

Torre follows [Semantic Versioning](https://semver.org): `MAJOR.MINOR.PATCH`, with
pre-release versions such as `0.3.0-rc.1` marked as GitHub prereleases. The
version in [`mygo.json`](mygo.json) is the single source of truth. The Git tag
is `v` plus that version (`v0.3.0`), and the version is what the app reports and
what update checks compare.

[`CHANGELOG.md`](CHANGELOG.md) follows [Keep a Changelog](https://keepachangelog.com):
every change is written under **Unreleased** as it lands.

A maintainer cuts a release with one command:

```sh
scripts/release.sh minor     # or patch, major, or an explicit 1.0.0
```

The script checks that the tree is clean and on `main`, moves the Unreleased
entries under the new version with today's date, bumps `mygo.json`, runs the
tests, commits `Release vX.Y.Z`, tags it and pushes both. The pushed tag runs
[`.github/workflows/release.yml`](.github/workflows/release.yml), which:

1. verifies that the tag matches `mygo.json` and that the changelog has notes
   for the version, then runs the tests;
2. builds Linux amd64, Linux arm64, macOS universal and Windows amd64 on their
   runners, with MyGo's archive, Debian, RPM, PKGBUILD, disk image and Windows
   setup files;
3. writes `SHA256SUMS`, and publishes a GitHub release titled `Torre X.Y.Z`
   whose notes are the changelog section, with every file attached.

Prerelease versions are published as GitHub prereleases, so they are not
`latest`. Re-running a failed release is safe: run **Release** from the Actions
tab with the tag, and the workflow replaces the release's files and notes
instead of making a second release. [CI](.github/workflows/ci.yml) runs the
tests, formatting and packaging checks on every push and pull request.

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full workflow.

### Layout

```
main.go              app state, window, services and menu
view.go, theme.go    root layout, palette and helpers
sidebar.go           navigation, sources and scrape status
topbar.go            page title and actions
dashboard.go         library list, filters, stats and new arrivals
library.go           full-text search, paging and list loading
discover.go          Pirate Bay search page and result handling
detail.go            the release panel
downloads.go         download manager and peer table
player.go            native video page, controls and full screen
subtitles.go         subtitle menu, track loading and captions
stream.go            manual info-hash and magnet streaming page
manual.go            manual torrent parsing and library insertion
sources.go           uploaders, feeds and magnet-page configuration
settings.go          preferences
overlays.go          torrent, remove, about, shortcuts and mode dialogs
tasks.go             scraping, downloading and watchlist work
util.go              formatting, schedules and player helpers
internal/scraper     Pirate Bay, ext.to, RSS/Atom and magnet-page scrapers,
                     plus Pirate Bay search
internal/media       release-name and metadata parser
internal/store       SQLite schema, queries and the FTS5 search index
internal/torrents    anacrolix/torrent client and sessions
internal/stream      local range server, FFmpeg HLS conversion and
                     embedded-subtitle probing
internal/subs        subtitle parsers for SRT, VTT, ASS/SSA and SUB
```

## Cross-platform builds

The UI and all the services are pure Go and MyGo is cross-platform. Releases
ship Linux (amd64 and arm64), macOS (universal) and Windows (amd64) builds;
every platform is cross-compiled in CI from the same tag:

```sh
go tool mygo build -platform linux/amd64,linux/arm64,windows/amd64,darwin/universal
```

macOS disk images are ad-hoc signed unless a Developer ID is configured in
`mygo.json`; see MyGo's [distribution guide](https://mygo.run/docs/distribution)
for signing and notarization.

## Notes and limits

- Torre does not host, seed or index anything itself. It reads public uploader
  pages and feeds and joins the BitTorrent swarm. Use it only for media you have
  the right to access where you live.
- Torre keeps films and series only. Audiobooks, music, games, software and XXX
  are skipped when a feed or uploader also publishes them. A release tagged as
  non-English is skipped unless it also carries an English, dual-audio or
  subtitle tag; titles written mostly in another script are skipped unless they
  carry such a tag too.
- Streaming uses RAM, not the media folder. The default stream cache is 512 MB
  and is configurable in Settings; downloads are the only path that writes
  media to disk.
- Subtitle files in the torrent and text tracks embedded in the video can be
  shown in the player. The track list comes from FFprobe, or from FFmpeg's
  own input report when FFprobe is not installed. Extracting an embedded track
  demuxes the whole video, so on a torrent it ends only after the rest of the
  file has arrived; it runs in the background and can take a while. Bitmap
  subtitles such as PGS or VobSub are images and cannot be shown as text.
- HEVC and AV1 playback depend on the system's decoders and FFmpeg. Remux is
  the default and converts only the audio; Auto mode converts the video to
  H.264 on non-Linux systems when FFmpeg is available.
- The stream server listens only on `127.0.0.1`, on a random port, for the
  lifetime of the app.

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md)
for the development setup, the changelog rule, and how releases are cut.

## License

Torre is released under the [MIT License](LICENSE).
