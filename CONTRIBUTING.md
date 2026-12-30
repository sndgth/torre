# Contributing to Torre

Thanks for taking the time to help. Torre is a native desktop app in pure Go,
built with [MyGo](https://mygo.run); there is no web frontend to run separately.

## Get set up

You need the Go toolchain version in [`go.mod`](go.mod). MyGo builds and runs as
a Go tool, so there is nothing else to install for the app itself:

```sh
go tool mygo dev      # run the app, and rebuild it when Go files change
go test ./...         # unit tests; UI screens render headlessly
go tool mygo build -platform linux/amd64
```

On Linux, the tests and the packaged app need GTK 4.14 and GStreamer. FFmpeg is
optional, but Remux, Transcode and embedded subtitles need it; FFprobe lists
the embedded subtitle tracks when present:

```sh
sudo apt install libgtk-4-1 libgstreamer1.0-0 gstreamer1.0-plugins-base \
  gstreamer1.0-plugins-good gstreamer1.0-libav ffmpeg
```

The live tests reach the real sites and swarm, so they are off by default.
Run them when you touch scraping, storage or streaming:

```sh
TORRE_LIVE=1 go test ./internal/scraper ./internal/store ./internal/torrents ./internal/stream
```

Before sending a pull request, run:

```sh
gofmt -l .
go test ./...
scripts/changelog-section.sh "$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json)"
```

The last command should print the changelog notes of the current version; CI
fails when they are missing.

## Changes

- Keep a change focused; split unrelated work into separate pull requests.
- Add or update tests for parsing, storage and state changes. The UI tests live
  in `ui_test.go` and render pages headlessly.
- Write the user-facing change in [`CHANGELOG.md`](CHANGELOG.md) under
  **Unreleased**, in the right section: `Added`, `Changed`, `Deprecated`,
  `Removed`, `Fixed` or `Security`. Write it for someone using the app, not for
  someone reading the diff.
- Never bump the version or edit an already released changelog section in a
  pull request. Releases do that.
- Use an imperative commit subject ("Add feed filters", not "Added feed
  filters"). Conventional Commits are welcome but not required.
- Update the README or `docs/` when behaviour, packaging or requirements change.

## Pull requests

A pull request should say what changes, why, and how you tested it. Screenshots
help for UI work. CI must pass: formatting, unit tests, the changelog check and
the Linux build and packages.

## Releasing

Only maintainers cut releases, from `main`. The process is deliberately small:

1. Merge the pull requests for the release. Make sure **Unreleased** in
   `CHANGELOG.md` describes every user-visible change.
2. Run the release script with the kind of bump:

   ```sh
   scripts/release.sh patch    # bug fixes only
   scripts/release.sh minor    # new features, backwards compatible
   scripts/release.sh major    # breaking changes
   scripts/release.sh 1.0.0-rc.1
   ```

   It checks that the tree is clean and on `main`, moves the Unreleased entries
   under the new version with today's date, updates the compare links, bumps
   `mygo.json`, runs `go test ./...`, commits `Release vX.Y.Z`, tags it and
   pushes the branch and the tag. Use `--dry-run` to preview, `--no-push` to
   commit and tag locally, or `--skip-tests` to skip the local test run.
3. The tag starts [`.github/workflows/release.yml`](.github/workflows/release.yml).
   It verifies the tag against `mygo.json` and the changelog, tests, builds
   Linux amd64 and arm64, macOS universal and Windows amd64, writes
   `SHA256SUMS`, and publishes the GitHub release with the changelog as its
   notes. Watch it with:

   ```sh
   gh run list --workflow release.yml --limit 1
   gh run watch
   ```

4. If a build fails, fix the workflow or the code on `main`, then re-run the
   publish from the Actions tab with **Release** → *Run workflow* and the
   existing tag. The workflow updates the existing release instead of creating
   another one.

### Version rules

- `MAJOR` for changes that break settings, the database schema without a
  migration, the CLI or the packaging in a way users must act on.
- `MINOR` for new pages, sources, settings and other backwards-compatible
  features.
- `PATCH` for fixes and small improvements.
- Pre-release suffixes (`-rc.1`, `-beta.2`) are published as GitHub
  prereleases. They never become the `latest` release.

The version in `mygo.json` is the only place the number lives. Tags are `v`
plus that version, so tag and version can never disagree for long: the release
workflow refuses to publish when they do.

## License

By contributing, you agree that your contribution is licensed under the
[MIT License](LICENSE).
