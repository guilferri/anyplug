#!/bin/sh
# next-version.sh prints the next semantic version tag for the commits since a
# version tag, derived from Conventional Commit messages, or prints nothing when
# the commits call for no release.
#
# Usage: scripts/next-version.sh [last-tag]
#
# Messages are read from subjects and bodies, so GitHub merge commits carrying
# the PR title in their body work too.
#
#   BREAKING CHANGE / type!:   major (minor while the major version is 0)
#   feat:                      minor
#   fix:, perf:                patch
#   docs:, chore:, ci:, test:, refactor:, style:, build:, revert:
#                              no release on their own
set -eu

last="${1:-}"
if [ -n "$last" ]; then
	range="${last}..HEAD"
	base="${last#v}"
else
	range="HEAD"
	base="0.0.0"
fi

msgs=$(git log "$range" --format='%B' 2>/dev/null || true)
[ -n "$msgs" ] || exit 0

bump=""
if printf '%s\n' "$msgs" | grep -Eq '^[a-z]+(\([^)]*\))?!:|^BREAKING[ -]CHANGE:'; then
	bump="major"
elif printf '%s\n' "$msgs" | grep -Eq '^feat(\([^)]*\))?: '; then
	bump="minor"
elif printf '%s\n' "$msgs" | grep -Eq '^(fix|perf)(\([^)]*\))?: '; then
	bump="patch"
fi

[ -n "$bump" ] || exit 0

base="${base%%-*}"
# shellcheck disable=SC2034 # patch is updated in the arithmetic below
IFS=. read -r major minor patch <<EOF
$base
EOF
major=${major:-0}
minor=${minor:-0}
patch=${patch:-0}

case "$bump" in
major)
	if [ "$major" -eq 0 ]; then
		minor=$((minor + 1))
		patch=0
	else
		major=$((major + 1))
		minor=0
		patch=0
	fi
	;;
minor)
	minor=$((minor + 1))
	patch=0
	;;
patch)
	patch=$((patch + 1))
	;;
esac

printf 'v%s.%s.%s\n' "$major" "$minor" "$patch"
