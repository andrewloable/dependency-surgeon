#!/usr/bin/env bash
# Builds the helper program "surgeon" for every platform, with a file of checksums.
#
# Usage: tools/build-helper.sh [--out DIR] [--only OS/ARCH]
#
#   --out DIR       where the files go (default: dist/ in the repository)
#   --only OS/ARCH  build one platform, such as linux/amd64
#
# The same source and the same Go version give the same bytes on every machine. To check a
# release, build it again with the Go version that its notes name and compare SHA256SUMS.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
out=$root/dist
targets=(linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64)

fail() { echo "build-helper: $1" >&2; exit 2; }

while [ $# -gt 0 ]; do
  case $1 in
    --out) [ $# -ge 2 ] && [ -n "$2" ] || fail "--out needs a folder"; out=$2; shift 2 ;;
    --only)
      [ $# -ge 2 ] || fail "--only needs a platform"
      case " ${targets[*]} " in
        *" $2 "*) targets=("$2") ;;
        *) fail "unknown platform '$2', use one of: ${targets[*]}" ;;
      esac
      shift 2 ;;
    -h|--help) sed -n '2,/^set /{/^#/s/^# \{0,1\}//p;}' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) fail "unknown option '$1', see --help" ;;
  esac
done

command -v go >/dev/null || fail "go is not installed"
if command -v sha256sum >/dev/null; then sum=(sha256sum); else sum=(shasum -a 256); fi

version=$(tr -d '[:space:]' < "$root/dependency-surgeon/VERSION")
mkdir -p "$out"
out=$(cd "$out" && pwd)
rm -f "$out"/surgeon-{linux,darwin,windows}-{amd64,arm64}{,.exe} "$out/SHA256SUMS"

# Settings of this machine that would change the program.
unset GOAMD64 GOARM64 GOEXPERIMENT GOFIPS140
export GOENV=off GOWORK=off CGO_ENABLED=0 GOFLAGS=-mod=readonly

cd "$root/dependency-surgeon/scripts/go"
for target in "${targets[@]}"; do
  os=${target%/*} arch=${target#*/} ext=
  [ "$os" = windows ] && ext=.exe
  # -buildvcs=false: the state of the git folder is not part of the source.
  GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid= -X main.version=$version" -o "$out/surgeon-$os-$arch$ext" .
done

cd "$out"
# Windows builds of sha256sum mark a binary file with "*"; the file always has two spaces.
LC_ALL=C "${sum[@]}" surgeon-* | sed 's/ \*/  /' > SHA256SUMS

echo "surgeon $version, built with $(cd "$root/dependency-surgeon/scripts/go" && go version)"
echo "The Go version is part of the result: another one gives other checksums."
cat SHA256SUMS
