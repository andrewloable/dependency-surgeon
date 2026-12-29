#!/usr/bin/env bash
# Makes a git repository with a tag per version from the libraries of a copied fixture, points the
# manifests of the copy to them, and writes Package.resolved anew. Works with any Swift.
# Usage: prepare.sh FIXTURE_FOLDER
# The cache, config and security folders of SwiftPM are in $SWIFTPM_HOME (default: in the fixture),
# so that those of the user stay as they are.
set -eu

if [ $# -ne 1 ] || [ ! -f "$1/app/Package.swift" ] || [ ! -d "$1/lib" ]; then
  echo "usage: prepare.sh FIXTURE_FOLDER (one with app/Package.swift and lib)" >&2
  exit 2
fi
cd "$1"
top=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [ -n "$top" ] && [ -d "$top/testdata/swiftpm" ]; then
  echo "run prepare only on a copy outside the repository" >&2
  exit 2
fi

fixture=$PWD
home=${SWIFTPM_HOME:-$fixture/swiftpm-home}
# The git settings of the user (signing, hooks, addresses) have no effect here.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=Example GIT_AUTHOR_EMAIL=author@example.com
export GIT_COMMITTER_NAME=Example GIT_COMMITTER_EMAIL=author@example.com

# point MANIFEST...: replaces the made-up addresses by those of the local repositories.
point() {
  for file in "$@"; do
    sed -E "s|https://github.com/example/([A-Za-z0-9-]+)(\.git)?\"|file://$fixture/repos/\1\"|" "$file" >"$file.tmp"
    mv "$file.tmp" "$file"
  done
}

for library in lib/*; do
  name=$(basename "$library")
  repo=$fixture/repos/$name
  git init -q "$repo"
  same=
  for folder in "$library"/*; do
    if diff -r "$folder" "packages-static/checkouts/$name" >/dev/null 2>&1; then same=yes; fi
    find "$repo" -mindepth 1 -maxdepth 1 ! -name .git -exec rm -rf {} +
    cp -R "$folder/." "$repo/"
    point "$repo"/Package*.swift
    git -C "$repo" add -A
    git -C "$repo" commit -q -m "$(basename "$folder")"
    git -C "$repo" tag "$(basename "$folder")"
  done
  if [ -d "packages-static/checkouts/$name" ] && [ -z "$same" ]; then
    echo "packages-static/checkouts/$name is not the same as a version in lib/$name" >&2
    exit 1
  fi
done

cd app
point Package.swift
# The committed file has the made-up addresses and revisions.
rm -f Package.resolved
swift package --cache-path "$home/cache" --config-path "$home/config" --security-path "$home/security" resolve
