# Torre release and growth strategy

Torre's pitch is simple: **a native, local-first torrent cinema that streams
without filling your disk, on Linux, macOS and Windows.** The goal is to turn
that into downloads, stars, contributors and word of mouth without paid ads.

## Positioning

- **One sentence:** Torre turns the uploaders you follow into a private,
  searchable cinema and plays releases while they download — no browser, no
  account, no cloud.
- **Proof points to lead with:** instant FTS5 library search, Discover on the
  public site, RAM streaming (512 MB bounded cache), built-in player with
  subtitles, native UI on all three desktops, and a single-command Linux
  installer.
- **Audience:** people who already use torrents and want a cleaner desktop
  experience; self-hosters and Linux desktop users; privacy/local-first
  enthusiasts; Go/MyGo developers curious about native UI without a webview.

## Release checklist (implemented for v0.3.0)

1. All platform builds ship from one tag through
   `.github/workflows/release.yml`: Linux amd64/arm64 (deb, rpm, tarball,
   PKGBUILD), macOS universal `.dmg`, Windows amd64 setup `.exe`, plus
   `SHA256SUMS`.
2. `CHANGELOG.md` has user-facing highlights; the release page is the canonical
   download destination.
3. The site at https://torresite.vercel.app/install/ links every binary
   directly and defaults to the current version. `install.sh` and the site stay
   on the same version.
4. Repository metadata: clear description, homepage, topics and social preview
   point at the site and release page.
5. Issue templates, PR checklist and security policy lower the barrier for
   bug reports and contributions.
6. Commit history and tags follow `scripts/release.sh`: bump `mygo.json`, move
   `Unreleased` notes to the version, test, tag `vX.Y.Z`, push and let CI
   publish.

## Launch plan for v0.3.0

### Before launch

- Run `go test ./...`, build all targets through the release workflow and
  verify every asset URL from the site returns HTTP 200.
- Refresh the site screenshot and hero copy to the neutral Roam theme.
- Pin a GitHub issue titled "Roadmap to 1.0 — what should Torre do next?" and
  label a set of small issues `good first issue`.
- Prepare a 30–60 second screen recording: launch → scrape → search → play →
  subtitles → Discover. Post it on the release and use it as the social card.

### Launch day

- Publish `v0.3.0` as a normal GitHub release (not prerelease) with the
  changelog notes and direct links to all installers.
- Post the release on:
  - Hacker News: **Show HN: Torre – a native torrent cinema that streams without filling the disk** (link to the site/install page, not the raw binary).
  - Reddit: r/selfhosted, r/opensource, r/linux, r/macapps and r/software (tailor titles; check each community's self-promotion rules).
  - Product Hunt with the native cross-platform, no-account, local-first angle.
  - Mastodon/Fediverse and X with the demo clip and one clear CTA.
- Update relevant awesome lists (awesome-selfhosted, awesome-linux-apps,
  awesome-torrent) through normal pull requests.

### First 30 days

- Ship a patch release for any showstopper within 72 hours; keep a public
  `v0.3.x` milestone.
- Convert repeated questions into docs and reply to every issue within 48
  hours. Label `good first issue` and `help wanted` deliberately.
- Add packaging where users already look: Homebrew tap/cask, winget manifest,
  Flatpak/AppImage, and AUR package (PKGBUILD already ships).
- Publish two technical posts with backlinks: "Streaming video from a RAM
  bounded BitTorrent cache in Go" and "Building a native desktop UI in Go with
  MyGo".
- Track weekly: GitHub stars, release download counts, site visits, install
  script runs and issue response time. Double down on the channel that
  produces installs rather than the one with the most upvotes.

## Guardrails

- Never ship telemetry or require an account.
- Keep installers reproducible and checksummed; publish `SHA256SUMS` with every
  release.
- Keep legal/ethical framing clear: Torre is a client, runs locally, and does
  not host or index content.
