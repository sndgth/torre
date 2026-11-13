# Torre

Torre is a native desktop torrent cinema for Linux, written in Go with
[MyGo](https://mygo.run). It scrapes the uploaders you follow, keeps their
releases in SQLite, and streams them with a full BitTorrent client and the
system's video player. No browser, no account, no telemetry.

![Torre's dashboard](docs/screenshot.png)

## What it does

- **Follows uploaders.** Out of the box it scrapes
  [jajaja](https://piratebay.party/user/jajaja/),
  [Donk0013](https://piratebay.party/user/Donk0013/),
  [Cybotage](https://piratebay.party/user/Cybotage/) and
  [.BONE.](https://piratebay.party/user/.BONE./) from The Pirate Bay, page by
  page, and adds more uploaders from Settings.
- **Knows what it found.** Each release is parsed into a film or an episode,
  with its series title, season and episode, year, quality, source, codec,
  audio, release group and container. The site's category is kept too.
- **Keeps a real library.** Torrents, magnets, sizes, seeders, leechers,
  upload dates and the time each was scraped are stored in SQLite. Watchlist,
  resume points, downloads and settings live there as well.
- **Streams without filling the disk.** The built-in
  [anacrolix/torrent](https://github.com/anacrolix/torrent) client keeps a
  bounded window of pieces in RAM and serves it over a loopback HTTP server
  with byte ranges. Pieces behind the playhead are evicted; a 20 GB release
  never has to land on disk. Download is the explicit path that keeps media.
- **Newest uploads first.** The dashboard opens sorted by the upload time on
  The Pirate Bay, newest to oldest. Scraping walks each uploader's pages in that
  same order.
- **Plays in the app.** MyGo's native video element uses AVFoundation on macOS,
  Media Foundation on Windows and GStreamer on Linux. MP4 plays direct; MKV,
  AVI and HEVC are remuxed or converted to HLS with FFmpeg when it is
  installed. Playback speed cycles through 1.0×, 1.5× and 2.0×, and the stream
  URL can be copied into VLC.
- **Shows the whole swarm.** The Downloads page has progress, download and
  upload speed, ETA, connected peers, seeders, pieces, per-file progress and a
  live peer table.
- **Feels like a desktop app.** A dark, rounded native interface with a
  sidebar, an always-visible release panel, keyboard shortcuts, full-screen
  video, a watchlist, continue watching and configurable folders. Settings can
  keep it dark or follow the system appearance.

## Install on Linux

The build produces an executable, a `.deb`, an `.rpm`, an Arch `PKGBUILD`
and an install script:

```sh
go tool mygo build -platform linux/amd64
```

The files land in `build/linux-amd64/`:

```sh
# Debian / Ubuntu
sudo apt install ./build/linux-amd64/torre_0.1.0_amd64.deb

# Fedora / openSUSE
sudo dnf install ./build/linux-amd64/torre-0.1.0-1.x86_64.rpm

# Any distribution, from the archive
tar xzf build/linux-amd64/torre-0.1.0-linux-amd64.tar.gz -C /tmp
sudo /tmp/torre/install.sh

# Or run it in place
./build/linux-amd64/torre
```

Linux needs GTK 3, and GStreamer with the base plugins for playback. FFmpeg is
optional but needed for MKV, AVI, HEVC and AV1:

```sh
sudo apt install libgtk-3-0 gstreamer1.0-plugins-base \
  gstreamer1.0-plugins-good gstreamer1.0-libav ffmpeg
```

## Use it

1. Start Torre. The first launch scrapes the four uploaders in the background;
   the sidebar shows the progress.
2. Click a release to see its metadata. Press **Play** to stream it, **Download**
   to fetch the whole torrent, or the heart to save it to the watchlist.
3. Set the media folder in **Settings**. Streaming keeps a bounded RAM window and
   does not write the playing file; downloading keeps the complete torrent.
   The stream cache can be set from 64 MB to 4 GB.
4. In **Downloads**, watch peers and pieces, pause or resume, open the folder, or
   remove the download and optionally its files.
5. Press **⌘/Ctrl R** to scrape again, or let Torre do it at launch and every
   twenty minutes. The default list order is **Recently uploaded**; choose
   **Recently scraped** in the top bar if you want the newest index entries.

### Playback modes

| Mode | What it does |
| --- | --- |
| **Auto** | Linux plays the original file with GStreamer. Elsewhere: direct for MP4/MOV H.264, remux for other containers, convert HEVC/AV1 to H.264. |
| **Direct** | Serve the original file. Best for VLC and players that support the container and codec. |
| **Remux** | Copy the video into HLS, re-encode only the audio. Fast and lossless for the picture. |
| **Transcode** | Encode H.264/AAC for any system player. Slower and CPU-heavy. |

If the in-app player cannot open a format, copy its stream URL and open it in
VLC, or install FFmpeg and try again.

## Develop

```sh
go tool mygo dev      # runs the app and rebuilds on Go changes
go test ./...         # unit tests; UI screenshots render headlessly
```

The live tests are opt-in because they use the real site and swarm:

```sh
TORRE_LIVE=1 go test ./internal/scraper ./internal/store ./internal/torrents ./internal/stream
```

### Layout

```
main.go              app state, window, services and menu
view.go, theme.go    root layout, palette and helpers
sidebar.go           navigation, uploaders and scrape status
topbar.go            page title and actions
dashboard.go         library list, filters and stats
detail.go            the release panel
downloads.go         download manager and peer table
player.go            native video page and controls
settings.go          preferences
overlays.go          magnet, remove, about, shortcuts and mode dialogs
tasks.go             scraping, downloading and watchlist work
internal/scraper     Pirate Bay uploader scraper
internal/media       release-name and metadata parser
internal/store       SQLite schema and queries
internal/torrents    anacrolix/torrent client and sessions
internal/stream      local range server and FFmpeg HLS conversion
```

## Linux now, everywhere later

The UI and all the services are pure Go and MyGo is cross-platform. This
repository currently ships and tests a Linux build; the same source builds for
Windows and macOS with MyGo's packagers:

```sh
go tool mygo build -platform windows/amd64
go tool mygo build -platform darwin/universal
```

## Notes and limits

- Torre does not host, seed or index anything itself. It reads public uploader
  pages and joins the BitTorrent swarm. Use it only for media you have the
  right to access where you live.
- Streaming uses RAM, not the media folder. The default stream cache is 512 MB
  and is configurable in Settings; downloads are the only path that writes
  media to disk.
- Subtitles are not rendered by the in-app player yet; use VLC with the copied
  stream URL when you need them.
- HEVC and AV1 playback depend on the system's decoders and FFmpeg. Auto mode
  converts them to H.264 when FFmpeg is available.
- The stream server listens only on `127.0.0.1`, on a random port, for the
  lifetime of the app.
