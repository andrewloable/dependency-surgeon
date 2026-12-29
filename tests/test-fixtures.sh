#!/usr/bin/env bash
# Runs the tests of every fixture app in a copy, so that the repository stays clean.
# Usage: tests/test-fixtures.sh [go] [npm] [nuget] [cargo] [pub] [gradle] [swiftpm] [cocoapods]
# (default: all)
# Needs the tools of each ecosystem. Prints "ok" or "not ok" per app, and "skip" with the
# reason when gradle or swift is missing, or when CocoaPods apps would need macOS. With
# FIXTURES_REQUIRED=1 a group that is skipped counts as failed.
set -u
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
cleanup() {
  # The home folder names the daemons that this script started; no other is stopped.
  if [ -d "$tmp/gradle-home" ]; then GRADLE_USER_HOME=$tmp/gradle-home gradle --stop > /dev/null 2>&1; fi
  rm -rf "$tmp"
}
trap cleanup EXIT
cp -r "$root/testdata" "$tmp/"
cd "$tmp/testdata" || exit 1
failed=0
[ $# -gt 0 ] || set -- go npm nuget cargo pub gradle swiftpm cocoapods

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

# skip NAME REASON: a missing tool. It is a failure when FIXTURES_REQUIRED is set.
skip() {
  echo "skip $1: $2"
  if [ -n "${FIXTURES_REQUIRED:-}" ]; then failed=1; fi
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
    gradle)
      if ! command -v gradle > /dev/null; then
        skip gradle "no gradle"
        continue
      fi
      mkdir "$tmp/gradle-home"
      for a in gradle/app-*; do
        try "$a prepare" . env GRADLE_USER_HOME="$tmp/gradle-home" bash gradle/prepare.sh "$a"
        try "$a" "$a/app" env GRADLE_USER_HOME="$tmp/gradle-home" gradle --offline -q run --args=--self-test
      done ;;
    swiftpm)
      # On macOS /usr/bin/swift is there even when no Swift is.
      if ! swift --version > /dev/null 2>&1; then
        skip swiftpm "no swift"
        continue
      fi
      home=$tmp/swiftpm-home
      for a in swiftpm/app-*; do
        # Without lib the fixture is only for reading.
        [ -d "$a/lib" ] || continue
        if [ "$a" = swiftpm/app-objc ] && [ "$(uname)" != Darwin ]; then
          echo "skip $a: needs macOS"
          continue
        fi
        try "$a prepare" . env SWIFTPM_HOME="$home" bash swiftpm/prepare.sh "$a"
        try "$a" "$a/app" swift run --cache-path "$home/cache" --config-path "$home/config" \
          --security-path "$home/security" App --self-test
      done ;;
    cocoapods)
      if [ "$(uname)" != Darwin ]; then
        skip cocoapods "needs macOS"
        continue
      fi
      for a in cocoapods/app-*; do
        # The compiled file of its pod is only a stand-in.
        [ "$a" != cocoapods/app-binary ] || continue
        try "$a build" . bash cocoapods/build.sh "$a"
        try "$a" "$a" build/app --self-test
      done ;;
    *) echo "unknown ecosystem '$ecosystem'" >&2; exit 2 ;;
  esac
done
exit $failed
