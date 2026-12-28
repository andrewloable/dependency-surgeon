#!/usr/bin/env bash
# Runs the tests of every fixture app in a copy, so that the repository stays clean.
# Usage: tests/test-fixtures.sh [go] [npm] [nuget] [cargo] [pub]    (default: all)
# Needs the tools of each ecosystem. Prints "ok" or "not ok" per app.
set -u
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -r "$root/testdata" "$tmp/"
cd "$tmp/testdata" || exit 1
failed=0
[ $# -gt 0 ] || set -- go npm nuget cargo pub

# try NAME FOLDER COMMAND...: runs the command in the folder.
try() {
  local name=$1 folder=$2
  shift 2
  if (cd "$folder" && "$@") > "$tmp/log" 2>&1; then
    echo "ok $name"
  else
    echo "not ok $name"
    cat "$tmp/log"
    failed=1
  fi
}

for ecosystem in "$@"; do
  case $ecosystem in
    go) for a in app-*; do try "go/$a" "$a/app" env GOPROXY=off go test ./...; done ;;
    npm) for a in npm/app-*; do try "$a" "$a/app" npm test --no-update-notifier; done ;;
    nuget)
      for a in nuget/app-*; do
        try "$a prepare" . bash nuget/prepare.sh "$a"
        try "$a" "$a" dotnet run --no-build --project app -- --self-test
      done ;;
    cargo) for a in cargo/app-*; do try "$a" "$a/app" cargo test --offline --locked; done ;;
    pub)
      for a in pub/app-*; do
        cache=$PWD/$a/pub-cache
        # On Windows dart does not know the paths of Git Bash.
        if command -v cygpath > /dev/null; then cache=$(cygpath -m "$cache"); fi
        try "$a get" "$a/app" env PUB_CACHE="$cache" dart pub get --offline --enforce-lockfile
        try "$a" "$a/app" env PUB_CACHE="$cache" dart run bin/main.dart --self-test
      done ;;
    *) echo "unknown ecosystem '$ecosystem'" >&2; exit 2 ;;
  esac
done
exit $failed
