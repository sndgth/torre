#!/bin/sh
# Cuts a release: bumps the version in mygo.json, moves the Unreleased
# section of CHANGELOG.md under the new version and date, commits, tags and
# pushes. The pushed tag runs .github/workflows/release.yml, which builds
# every platform and publishes the GitHub release.
#
#   scripts/release.sh patch          # 0.1.0 -> 0.1.1
#   scripts/release.sh minor          # 0.1.0 -> 0.2.0
#   scripts/release.sh major          # 0.1.0 -> 1.0.0
#   scripts/release.sh 0.2.0-beta.1   # an explicit version, prerelease
#   scripts/release.sh --dry-run minor
#
# The working tree must be clean and on main; run this after committing the
# changes you are releasing.
set -eu

repository='sndgth/torre'
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

usage() {
	cat <<EOF
usage: scripts/release.sh [--dry-run] [--no-push] [--skip-tests] <version>

version is one of:
  major, minor, patch    bump the version in mygo.json
  X.Y.Z[-PRERELEASE]     use this version, e.g. 0.2.0 or 0.2.0-rc.1

The changelog's Unreleased section becomes the new version's section, dated
today. Then the script runs the tests, commits, tags v<version> and pushes
the branch and the tag. The tag starts the release workflow.

  --dry-run      show the version and changelog changes, change nothing
  --no-push      commit and tag locally, push nothing
  --skip-tests   do not run go test ./...
EOF
}

dry_run=0
push=1
tests=1
target=

for argument in "$@"; do
	case "$argument" in
	-h | --help)
		usage
		exit 0
		;;
	-n | --dry-run) dry_run=1 ;;
	--no-push) push=0 ;;
	--skip-tests) tests=0 ;;
	-*)
		echo "release.sh: unknown flag $argument" >&2
		usage >&2
		exit 2
		;;
	*)
		if [ -n "$target" ]; then
			echo "release.sh: give one version, not $target and $argument" >&2
			exit 2
		fi
		target=$argument
		;;
	esac
done

if [ -z "$target" ]; then
	usage >&2
	exit 2
fi

fail() {
	echo "release.sh: $*" >&2
	exit 1
}

current=$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json | head -n 1)
[ -n "$current" ] || fail "cannot read version from mygo.json"

case "$target" in
major)
	new=$(echo "$current" | awk -F. '{ print ($1 + 1) ".0.0" }')
	;;
minor)
	new=$(echo "$current" | awk -F. '{ print $1 "." ($2 + 1) ".0" }')
	;;
patch)
	new=$(echo "$current" | awk -F. '{ print $1 "." $2 "." ($3 + 1) }')
	;;
*)
	new=$target
	;;
esac

# The version the app reports is the one in mygo.json; it must be a version
# GitHub can tag and users can order, so require Semantic Versioning.
case "$new" in
*[!0-9A-Za-z.+-]* | .* | *. | *..*)
	fail "$new is not a Semantic Versioning version"
	;;
esac
echo "$new" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$' ||
	fail "$new is not a Semantic Versioning version, such as 1.2.3 or 1.2.3-rc.1"

[ "$new" != "$current" ] || fail "mygo.json is already at $current"
if [ "$target" != "$new" ]; then
	: # a bump of the current version, so it is newer
else
	# An explicit version must not go backwards. Compare the numbers only,
	# so that 0.10.0 sorts after 0.9.1 and 1.0.0-rc.1 after 0.9.0.
	newer=$(printf '%s\n%s\n' "${current%%-*}" "${new%%-*}" |
		sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1)
	[ "$newer" = "${new%%-*}" ] || fail "$new is older than $current"
fi

git rev-parse --is-inside-work-tree >/dev/null 2>&1 || fail "not a Git repository"
branch=$(git symbolic-ref --short HEAD 2>/dev/null || true)
[ "$branch" = main ] || fail "release from main, not ${branch:-a detached HEAD}"
if [ "$dry_run" = 1 ]; then
	[ -z "$(git status --porcelain -- mygo.json CHANGELOG.md)" ] ||
		fail "mygo.json or CHANGELOG.md has uncommitted changes; commit them first"
else
	[ -z "$(git status --porcelain)" ] ||
		fail "the working tree has uncommitted changes; commit or stash them first"
fi
if [ -n "$(git rev-parse -q --verify "refs/tags/v$new" || true)" ]; then
	fail "tag v$new already exists"
fi

grep -q '^## \[Unreleased\]' CHANGELOG.md ||
	fail "CHANGELOG.md has no '## [Unreleased]' section"
scripts/changelog-section.sh Unreleased | grep -q '[^[:space:]]' ||
	fail "CHANGELOG.md has no Unreleased entries; write them before releasing"

today=$(date +%Y-%m-%d)

# A dry run edits the files to show the diff, then puts them back byte for
# byte, so a tree with other work in progress is left alone.
backup=$(mktemp -d)
trap 'rm -rf "$backup"' EXIT
if [ "$dry_run" = 1 ]; then
	cp mygo.json CHANGELOG.md "$backup/"
fi

echo "Release $current -> $new ($today)"

# Move the Unreleased entries under the new version, with today's date. The
# blank line after the Unreleased heading is the one the old file had after
# its own heading, so the result keeps the Keep a Changelog spacing.
awk -v version="$new" -v date="$today" '
	!moved && /^## \[Unreleased\]/ {
		print "## [Unreleased]"
		print ""
		print "## [" version "] - " date
		moved = 1
		next
	}
	{ print }
	END { if (!moved) exit 1 }
' CHANGELOG.md >CHANGELOG.md.new
mv CHANGELOG.md.new CHANGELOG.md

# Point the compare link of Unreleased at the new tag and add the tag's own
# link, keeping the links at the bottom of the file.
awk -v version="$new" -v repository="$repository" '
	!linked && /^\[Unreleased\]: / {
		print "[Unreleased]: https://github.com/" repository "/compare/v" version "...HEAD"
		print "[" version "]: https://github.com/" repository "/releases/tag/v" version
		linked = 1
		next
	}
	{ print }
	END {
		if (!linked) {
			print "[Unreleased]: https://github.com/" repository "/compare/v" version "...HEAD"
			print "[" version "]: https://github.com/" repository "/releases/tag/v" version
		}
	}
' CHANGELOG.md >CHANGELOG.md.new
mv CHANGELOG.md.new CHANGELOG.md

sed -i.bak "s/\"version\": \"[^\"]*\"/\"version\": \"$new\"/" mygo.json
rm -f mygo.json.bak

if [ "$dry_run" = 1 ]; then
	git --no-pager diff -- mygo.json CHANGELOG.md
	cp "$backup/mygo.json" "$backup/CHANGELOG.md" .
	trap - EXIT
	rm -rf "$backup"
	echo "Dry run: nothing was changed."
	exit 0
fi

if [ "$tests" = 1 ]; then
	echo "Running the tests…"
	go test ./...
fi

git add mygo.json CHANGELOG.md
git commit -m "Release v$new"
git tag -a "v$new" -m "Torre $new"

if [ "$push" = 1 ]; then
	if ! git remote get-url origin >/dev/null 2>&1; then
		fail "no origin remote; the commit and tag v$new were made locally"
	fi
	git push origin "$branch"
	git push origin "v$new"
	echo
	echo "Released v$new: https://github.com/$repository/releases/tag/v$new"
	echo "The release workflow is building every platform:"
	echo "  gh run list --workflow release.yml --limit 1"
else
	echo
	echo "Committed and tagged v$new. Push with:"
	echo "  git push origin $branch && git push origin v$new"
fi
