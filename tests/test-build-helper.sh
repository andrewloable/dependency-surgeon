#!/usr/bin/env bash
# Tests of tools/build-helper.sh. Needs go and no network. Prints "ok" or "not ok" per case.
set -u
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
build=$root/tools/build-helper.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0
report() { if [ "$1" -eq 0 ]; then echo "ok $2"; else echo "not ok $2"; failed=1; fi; }

own=$(go env GOHOSTOS)/$(go env GOHOSTARCH)
bash "$build" --only "$own" --out "$tmp/own" > "$tmp/log" 2>&1
program=$(ls "$tmp/own"/surgeon-*)
[ -f "$program" ] && [ "$(ls "$tmp/own" | wc -l)" -eq 2 ] && [ "$(wc -l < "$tmp/own/SHA256SUMS")" -eq 1 ]
report $? builds-own-platform

[ "$("$program" version | tr -d '\r')" = "$(tr -d '[:space:]' < "$root/dependency-surgeon/VERSION")" ]
report $? version-stamped

# From two working folders, and from a copy of the source in another place.
mkdir -p "$tmp/copy/dependency-surgeon/scripts"
cp -r "$root/tools" "$tmp/copy/"
cp "$root/dependency-surgeon/VERSION" "$tmp/copy/dependency-surgeon/"
cp -r "$root/dependency-surgeon/scripts/go" "$tmp/copy/dependency-surgeon/scripts/"
(cd "$root" && bash "$build" --only linux/amd64 --out "$tmp/a") > /dev/null &&
  (cd "$root/tools" && GOFLAGS=-tags=x GOAMD64=v3 bash ./build-helper.sh --only linux/amd64 --out "$tmp/b") > /dev/null &&
  (cd "$tmp" && bash copy/tools/build-helper.sh --only linux/amd64 --out c) > /dev/null &&
  cmp "$tmp/a/SHA256SUMS" "$tmp/b/SHA256SUMS" && cmp "$tmp/a/SHA256SUMS" "$tmp/c/SHA256SUMS"
report $? reproducible

bash "$build" --out "$tmp/all" > /dev/null &&
  [ "$(ls "$tmp/all" | grep -c '^surgeon-')" -eq 6 ] && [ "$(wc -l < "$tmp/all/SHA256SUMS")" -eq 6 ] &&
  [ -f "$tmp/all/surgeon-windows-amd64.exe" ] && [ -f "$tmp/all/surgeon-windows-arm64.exe" ] &&
  ! grep -vqE '^[0-9a-f]{64}  surgeon-(linux|darwin|windows)-(amd64|arm64)(\.exe)?$' "$tmp/all/SHA256SUMS"
report $? all-targets

if command -v sha256sum > /dev/null; then sum=(sha256sum); else sum=(shasum -a 256); fi
(cd "$tmp/all" && "${sum[@]}" -c SHA256SUMS) > /dev/null
report $? checksums-verify

! bash "$build" --only plan9/mips --out "$tmp/none" 2> /dev/null && [ ! -e "$tmp/none" ]
report $? unknown-target

! grep -q '^require' "$root/dependency-surgeon/scripts/go/go.mod"
report $? no-require

exit $failed
