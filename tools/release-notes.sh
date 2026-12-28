#!/usr/bin/env bash
# Prints the section of CHANGELOG.md for a tag. Fails when the tag is not "v" and the content
# of dependency-surgeon/VERSION, or when the changelog has no dated section for it.
# Usage: tools/release-notes.sh TAG
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
version=$(tr -d '[:space:]' < dependency-surgeon/VERSION)
if [ "${1:-}" != "v$version" ]; then
  echo "release-notes: the tag is '${1:-}', but VERSION says $version" >&2
  exit 1
fi
notes=$(awk -v start="## [$version] - 2" 'index($0, "## [") == 1 { on = index($0, start) == 1; next } on' CHANGELOG.md)
if [ -z "$(printf %s "$notes" | tr -d '[:space:]')" ]; then
  echo "release-notes: CHANGELOG.md has no dated section for $version" >&2
  exit 1
fi
printf '%s\n' "$notes" | sed '/./,$!d'
