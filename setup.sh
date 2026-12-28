#!/usr/bin/env bash
# dependency-surgeon installer for macOS and Linux (Windows: setup.ps1).
#
#   setup.sh                 install for the current user, in the agents' skills folders
#   setup.sh --project       install into the git project in the current folder
#
# Options:
#   --global      install for the current user (default)
#   --project     install into the git project in the current folder, as a copy to commit
#   --host LIST   comma list of claude, codex, gemini, cursor, opencode, other
#                 (default: claude,codex,gemini,cursor,opencode)
#   --copy        copy instead of linking (always on Windows shells)
#   --upgrade     git pull --ff-only in the clone, then install again
#   --name NAME   install under another folder name (default: dependency-surgeon)
#   --force       replace a target that is not a dependency-surgeon install
#   --helper MODE the helper program "surgeon", put into bin/ of the clone:
#                 none (default), build (needs go), or download (the released program;
#                 checks its checksum and, when gh is installed, where it was built)
#   -h, --help    show this text
#
# DEPENDENCY_SURGEON_RELEASE_BASE replaces the address of the released files, by another
# address or by a folder. It is for testing and mirrors.
#
# Exit codes: 0 done, 2 wrong usage, 3 a target exists that is not ours, 4 no helper installed.
# It never commits, and uses the network only with --upgrade and --helper download.

set -euo pipefail

die() { echo "setup.sh: $1" >&2; exit "${2:-2}"; }

# Prints the real path of a folder, or nothing.
real() { (cd -P -- "$1" 2>/dev/null && pwd -P) || true; }

# True when the target may be written: it does not exist, or it is an earlier install.
ours() {
  if [ ! -e "$1" ] && [ ! -L "$1" ]; then return 0; fi
  [ "$1" -ef "$SRC" ] || grep -qsE '^name: dependency-surgeon[[:space:]]*$' "$1/SKILL.md"
}

# place SOURCE TARGET LINKTEXT: a link when LINKTEXT is given, otherwise a copy.
place() {
  local source=$1 target=$2 link=$3
  if [ "$target" -ef "$source" ]; then # not by name: one folder can have two on Windows
    # Already the right link, or a parent folder is a link and this is the source itself.
    if [ -n "$link" ] || [ ! -L "$target" ]; then echo "  $target (already in place)"; return; fi
  fi
  mkdir -p "$(dirname "$target")"
  rm -rf "$target" # of a link this removes the link, not what it points at
  if [ -n "$link" ]; then
    ln -snf "$link" "$target"
  else
    cp -R "$source" "$target"
    rm -rf "$target/.git"
  fi
  echo "  $target"
}

REPOSITORY=andrewloable/dependency-surgeon
WORKFLOW=$REPOSITORY/.github/workflows/release.yml

# helper_platform: prints OS/ARCH in the words of the released files.
helper_platform() {
  local os arch
  case "$(uname -s)" in
    Linux) os=linux ;; Darwin) os=darwin ;; MINGW*|MSYS*|CYGWIN*) os=windows ;;
    *) die "there is no released helper for $(uname -s)" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;; arm64|aarch64) arch=arm64 ;;
    *) die "there is no released helper for $(uname -m)" ;;
  esac
  echo "$os/$arch"
}

# get_helper MODE ROOT: builds or downloads the helper into ROOT/bin. Runs in a subshell, so
# that its temp folder is always removed: nothing unchecked stays on disk.
get_helper() (
  mode=$1 root=$2
  no() { die "$1: the helper was not installed" 4; }
  platform=$(helper_platform) || exit
  version=$(tr -d '[:space:]' < "$SRC/VERSION")
  file=surgeon-${platform%/*}-${platform#*/} program=surgeon
  if [ "${platform%/*}" = windows ]; then file=$file.exe program=surgeon.exe; fi
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT

  if [ "$mode" = build ]; then
    command -v go > /dev/null || die "--helper build needs go, see https://go.dev/dl/"
    bash "$root/tools/build-helper.sh" --only "$platform" --out "$tmp" > /dev/null || no "the build failed"
  else
    base=${DEPENDENCY_SURGEON_RELEASE_BASE:-https://github.com/$REPOSITORY/releases/download/v$version}
    echo "  getting $file from $base"
    for f in "$file" SHA256SUMS; do
      if [ -d "$base" ]; then
        cp "$base/$f" "$tmp/$f" 2> /dev/null || no "$f is not in $base"
      else
        curl -fsSL --proto '=https' --max-filesize 100000000 "$base/$f" -o "$tmp/$f" || no "$f could not be downloaded from $base"
      fi
    done
    want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/SHA256SUMS")
    if command -v sha256sum > /dev/null; then got=$(sha256sum < "$tmp/$file"); else got=$(shasum -a 256 < "$tmp/$file"); fi
    if [ -z "$want" ] || [ "${got%% *}" != "$want" ]; then no "checksum mismatch"; fi
    echo "  checksum: correct. It proves an intact download, not who made the file"
    if command -v gh > /dev/null; then
      gh attestation verify "$tmp/$file" --repo "$REPOSITORY" --signer-workflow "$WORKFLOW" > /dev/null ||
        no "gh could not confirm where the file was built (it needs a login: gh auth login)"
      echo "  origin: built by the release workflow of $REPOSITORY"
    else
      echo "  origin: not checked. With the program gh: gh attestation verify $root/bin/$program --repo $REPOSITORY --signer-workflow $WORKFLOW"
    fi
  fi
  chmod +x "$tmp/$file"
  got=$("$tmp/$file" version 2>&1 | tr -d '[:space:]') || true
  [ "$got" = "$version" ] || no "it reports version '$got', not $version"
  mkdir -p "$root/bin"
  mv -f "$tmp/$file" "$root/bin/$program"
  echo "  helper: $root/bin/$program"
  if [ "$root" != "$(real "${HOME:-/}/.dependency-surgeon")" ]; then
    echo "  the clone is not in ~/.dependency-surgeon, so set DEPENDENCY_SURGEON_HELPER to that path"
  fi
)

has() { case ",$HOSTS," in *",$1,"*) return 0 ;; esac; return 1; }

# Everything runs from this function, so that --upgrade can replace this file meanwhile.
main() {
  SCOPE=global HOSTS=claude,codex,gemini,cursor,opencode NAME=dependency-surgeon
  local copy="" force="" upgrade="" helper=none script=${BASH_SOURCE[0]} dir h t bad
  while [ -L "$script" ]; do
    dir=$(real "$(dirname "$script")")
    script=$(readlink "$script")
    case "$script" in /*) ;; *) script=$dir/$script ;; esac
  done
  local root; root=$(real "$(dirname "$script")")
  SRC=$root/dependency-surgeon

  while [ $# -gt 0 ]; do
    case "$1" in
      --global) SCOPE=global ;;
      --project) SCOPE=project ;;
      --copy) copy=1 ;;
      --force) force=1 ;;
      --upgrade) upgrade=1 ;;
      --host) [ $# -gt 1 ] || die "--host needs a value"; HOSTS=$2; shift ;;
      --helper) [ $# -gt 1 ] || die "--helper needs a value"; helper=$2; shift ;;
      --name) [ $# -gt 1 ] || die "--name needs a value"; NAME=$2; shift ;;
      -h|--help) sed -n '2,/^$/s/^# \{0,1\}//p' "$script"; exit 0 ;;
      *) die "unknown option: $1" ;;
    esac
    shift
  done
  case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) copy=1 ;; esac

  case "$helper" in
    none) ;;
    build|download) helper_platform > /dev/null ;;
    *) die "unknown helper mode '$helper': use none, build or download" ;;
  esac

  # The name becomes a folder that is deleted and created again: one plain path segment only.
  # A dot at the end is refused because Windows drops it and would use another folder.
  case "$NAME" in
    ""|.*|*.|*[!A-Za-z0-9._-]*)
      die "invalid name '$NAME': use letters, digits, dot, dash and underscore, no dot at the start or end" ;;
  esac
  case "$HOSTS" in ""|,*|*,|*,,*) die "--host needs a comma list of agents" ;; esac
  for h in ${HOSTS//,/ }; do
    case "$h" in claude|codex|gemini|cursor|opencode|other) ;; *) die "unknown host: $h" ;; esac
  done
  [ -f "$SRC/SKILL.md" ] || die "the skill folder is incomplete: dependency-surgeon/SKILL.md is missing"

  local base canonical="" targets=()
  if [ "$SCOPE" = project ]; then
    [ -e .git ] || die "--project must be run in the root of a git project"
    base=$(pwd -P)
    canonical=$base/.agents/skills/$NAME
    targets+=("$canonical")
    if has claude; then targets+=("$base/.claude/skills/$NAME"); fi
  else
    base=$(real "${HOME:-}")
    { [ -n "${HOME:-}" ] && [ -n "$base" ]; } || die "HOME is not set to a folder"
    if has claude; then targets+=("$base/.claude/skills/$NAME"); fi
    # The other four agents all read this folder.
    if has codex || has gemini || has cursor || has opencode; then targets+=("$base/.agents/skills/$NAME"); fi
  fi

  if [ -n "$upgrade" ]; then
    echo "installed version: $(cat "$SRC/VERSION")"
    git -C "$root" pull --ff-only
    echo "new version: $(cat "$SRC/VERSION")"
  fi

  # Check all targets before the first write.
  bad=""
  for t in ${targets[@]+"${targets[@]}"}; do
    dir=$(real "$t")
    if [ -n "$dir" ]; then
      case "$SRC" in "$dir"/*) die "$t holds the source of this install; clone it somewhere else" 3 ;; esac
    fi
    if [ -z "$force" ] && ! ours "$t"; then
      echo "$t exists and is not a dependency-surgeon install" >&2
      bad=1
    fi
  done
  [ -z "$bad" ] || die "nothing was written; use --force to replace it" 3

  echo "dependency-surgeon $(cat "$SRC/VERSION" 2>/dev/null || true), $SCOPE install:"
  local link=$SRC added=()
  if [ -n "$copy" ]; then link=""; fi
  for t in ${targets[@]+"${targets[@]}"}; do
    if [ "$SCOPE" = global ]; then
      place "$SRC" "$t" "$link"
    elif [ "$t" = "$canonical" ]; then
      place "$SRC" "$t" ""; added+=(.agents)
    else
      place "$canonical" "$t" "${link:+../../.agents/skills/$NAME}"; added+=(.claude)
    fi
  done

  if [ "$SCOPE" = global ]; then
    if has other; then echo "  other: agents without skill support need --project --host other"; fi
  else
    if has other; then
      local line="When asked to remove, reduce or vendor dependencies, or to check vendored code for security fixes, read .agents/skills/$NAME/SKILL.md and follow it exactly."
      if ! grep -qsF "$line" AGENTS.md; then printf '\n## dependency-surgeon\n\n%s\n' "$line" >> AGENTS.md; fi
      echo "  AGENTS.md has the pointer"
      added+=(AGENTS.md)
    fi
    echo "Nothing was committed. next: git add ${added[*]}"
  fi
  if [ "$helper" = none ]; then
    echo "The helper program was not touched. To get it: --helper build (needs go) or --helper download"
  else
    get_helper "$helper" "$root"
  fi
  echo "To start, ask your agent: \"Use dependency-surgeon to audit this project's dependencies\""
}

main "$@"; exit
