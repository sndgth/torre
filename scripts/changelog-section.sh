#!/bin/sh
# Prints the CHANGELOG.md section of a version, without its heading.
#
#   scripts/changelog-section.sh 1.2.0
#   scripts/changelog-section.sh Unreleased
#
# The section runs from "## [<version>]" or "## <version>" to the next "## "
# heading. The release workflow uses it as the notes of a GitHub release, and
# scripts/release.sh uses it to check that there is something to release.
set -eu

if [ $# -ne 1 ] || [ -z "$1" ]; then
	echo "usage: $0 <version>" >&2
	exit 2
fi

cd "$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"

awk -v version="$1" '
	!found && (index($0, "## [" version "]") == 1 || $0 == "## " version) {
		found = 1
		next
	}
	found && /^## / { exit }
	found { print }
' CHANGELOG.md
