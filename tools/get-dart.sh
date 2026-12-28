#!/usr/bin/env bash
# Downloads one fixed version of the Dart SDK for this machine and compares its checksum.
#
# Usage: tools/get-dart.sh DIR
#
# The programs are then in DIR/dart-sdk/bin. DIR must not hold a dart-sdk yet.
# The checksums are those that the Dart archive publishes next to each file:
# https://dart.dev/get-dart/archive
set -euo pipefail

version=3.14.5

fail() { echo "get-dart: $1" >&2; exit 2; }

[ $# -eq 1 ] || fail "usage: tools/get-dart.sh DIR"
dir=$1
[ ! -e "$dir/dart-sdk" ] || fail "$dir/dart-sdk exists already"

case $(uname -s)-$(uname -m) in
  Linux-x86_64) name=linux-x64 sum=a3adc63537fd9b84a3cc53bd3efff002f9360afb73ca9da6c43e1295e1b1051c ;;
  Linux-aarch64) name=linux-arm64 sum=7558b59d3e4c1155a18227a57cbeef7d03169037cb56c08a7e09dca0b80bf8f5 ;;
  Darwin-x86_64) name=macos-x64 sum=3a5bac17aa214cbfa33a0a8ece6152c81a17c39ecb92e1c783c852f6f66fde3c ;;
  Darwin-arm64) name=macos-arm64 sum=d2d889b38065b497a713ec766c88c73e2f057a3f47b0217b003e3aadcecbb57f ;;
  MINGW*-x86_64 | MSYS*-x86_64) name=windows-x64 sum=179396a62dfd606ee357569587fd7a19fdb37a97470394fde0c2130059ad1449 ;;
  *) fail "no Dart SDK known for $(uname -s) $(uname -m)" ;;
esac

mkdir -p "$dir"
zip=$dir/dart-sdk.zip
curl -fsSL --retry 3 -o "$zip" \
  "https://storage.googleapis.com/dart-archive/channels/stable/release/$version/sdk/dartsdk-$name-release.zip"
if command -v sha256sum > /dev/null; then got=$(sha256sum < "$zip"); else got=$(shasum -a 256 < "$zip"); fi
[ "${got%% *}" = "$sum" ] || { rm -f "$zip"; fail "wrong checksum of the Dart SDK $version for $name"; }
# Git Bash has no unzip on every machine; the tar of Windows reads zip files.
case $name in
  windows-*) "$(cygpath -u "$SYSTEMROOT")/System32/tar.exe" -xf "$(cygpath -w "$zip")" -C "$(cygpath -w "$dir")" ;;
  *) unzip -q "$zip" -d "$dir" ;;
esac
rm "$zip"
"$dir/dart-sdk/bin/dart" --version
