#!/bin/sh
# Collects the files of a GitHub release from the directories of
# `go tool mygo build`, so that no two platforms fight over a name such as
# PKGBUILD or the icons the Arch package needs.
#
#   scripts/collect-assets.sh <build-dir> <assets-dir>
#
# <build-dir> holds the per-platform directories mygo writes, such as
# build/linux-amd64 and build/darwin-universal. The release workflow downloads
# the CI artifacts into such a directory; locally, pass build/ or the out
# directory of mygo.json.
set -eu

if [ $# -ne 2 ]; then
	echo "usage: $0 <build-dir> <assets-dir>" >&2
	exit 2
fi

build=$1
assets=$2
[ -d "$build" ] || {
	echo "collect-assets.sh: no build directory at $build" >&2
	exit 1
}

rm -rf "$assets"
mkdir -p "$assets"

found=
for platform in "$build"/*; do
	[ -d "$platform" ] || continue
	name=$(basename "$platform")
	# The release workflow names its artifacts torre-linux-amd64, and mygo
	# names the directory it built linux-amd64: accept either.
	name=${name#torre-}
	case "$name" in
	linux-amd64)
		cp "$platform"/*.deb "$platform"/*.rpm "$platform"/*.tar.gz "$assets/"
		cp "$platform/PKGBUILD" "$assets/PKGBUILD-x86_64"
		found="$found linux-amd64"
		;;
	linux-arm64)
		cp "$platform"/*.deb "$platform"/*.rpm "$platform"/*.tar.gz "$assets/"
		cp "$platform/PKGBUILD" "$assets/PKGBUILD-aarch64"
		found="$found linux-arm64"
		;;
	darwin-*)
		cp "$platform"/*.dmg "$assets/"
		found="$found $name"
		;;
	windows-*)
		cp "$platform"/*setup*.exe "$assets/"
		found="$found $name"
		;;
	esac
done

[ -n "$found" ] || {
	echo "collect-assets.sh: no platform builds in $build" >&2
	exit 1
}

# The PKGBUILDs install these icons next to the app.
for icon in torre-256x256.png torre-512x512.png; do
	for platform in "$build"/linux-*; do
		if [ -f "$platform/$icon" ]; then
			cp "$platform/$icon" "$assets/"
			break
		fi
	done
done

echo "Collected the release assets:"
ls -l "$assets"
