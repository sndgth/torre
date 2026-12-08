#!/bin/sh
# Builds Torre for this machine and installs it for the current user, in
# ~/.local. The installed app is a copy: the build directory can be deleted
# afterwards and the application menu entry keeps working.
#
#   scripts/install-local.sh
#
# Linux only; it uses the archive and install.sh that `go tool mygo build`
# writes in build/linux-<arch>/.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

fail() {
	echo "install-local.sh: $*" >&2
	exit 1
}

[ "$(uname -s)" = Linux ] || fail "this script installs the Linux build; run go tool mygo build for another system"

version=$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json | head -n 1)
[ -n "$version" ] || fail "cannot read the version from mygo.json"

case "$(uname -m)" in
x86_64 | amd64) platform=linux/amd64; target=linux-amd64 ;;
aarch64 | arm64) platform=linux/arm64; target=linux-arm64 ;;
*) fail "Torre is not built for $(uname -m)" ;;
esac

echo "Building Torre $version for $platform"
go tool mygo build -platform "$platform"

dir="build/$target"
archive="$dir/torre-$version-$target.tar.gz"
[ -f "$archive" ] || fail "the build did not write $archive"
[ -f "$dir/install.sh" ] || fail "the build did not write $dir/install.sh"

echo "Installing Torre for $USER"
sh "$dir/install.sh" "$root/$archive"

# Check the two files the menu needs, and that neither points into the build
# directory: deleting build/ must not remove the app from the menu.
app="$HOME/.local/torre.app"
entry="${XDG_DATA_HOME:-$HOME/.local/share}/applications/torre.desktop"
[ -x "$app/torre" ] || fail "the app is not executable at $app/torre"
[ -f "$entry" ] || fail "the menu entry is missing at $entry"
grep -qF "Exec=\"$app/torre\"" "$entry" ||
	fail "$entry does not run $app/torre"
grep -qF "Icon=$app/torre.png" "$entry" ||
	fail "$entry does not use the installed icon"

echo
echo "Installed $app"
echo "Menu entry: $entry"
echo "The app lives outside build/; deleting build/ will not remove it."
