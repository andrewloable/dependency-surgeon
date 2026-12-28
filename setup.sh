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
#   -h, --help    show this text
#
# Exit codes: 0 done, 2 wrong usage, 3 a target exists that is not ours.
# It builds nothing, never commits, and uses the network only with --upgrade.

set -euo pipefail

die() { echo "setup.sh: $1" >&2; exit "${2:-2}"; }

# Prints the real path of a folder, or nothing.
real() { (cd -P -- "$1" 2>/dev/null && pwd -P) || true; }

# True when the target may be written: it does not exist, or it is an earlier install.
ours() {
  if [ ! -e "$1" ] && [ ! -L "$1" ]; then return 0; fi
  [ "$(real "$1")" = "$SRC" ] || grep -qsE '^name: dependency-surgeon[[:space:]]*$' "$1/SKILL.md"
}

# place SOURCE TARGET LINKTEXT: a link when LINKTEXT is given, otherwise a copy.
place() {
  local source=$1 target=$2 link=$3
  if [ "$(real "$target")" = "$(real "$source")" ]; then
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

has() { case ",$HOSTS," in *",$1,"*) return 0 ;; esac; return 1; }

# Everything runs from this function, so that --upgrade can replace this file meanwhile.
main() {
  SCOPE=global HOSTS=claude,codex,gemini,cursor,opencode NAME=dependency-surgeon
  local copy="" force="" upgrade="" script=${BASH_SOURCE[0]} dir h t bad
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
      --name) [ $# -gt 1 ] || die "--name needs a value"; NAME=$2; shift ;;
      -h|--help) sed -n '2,/^$/s/^# \{0,1\}//p' "$script"; exit 0 ;;
      *) die "unknown option: $1" ;;
    esac
    shift
  done
  case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) copy=1 ;; esac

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
  echo "To start, ask your agent: \"Use dependency-surgeon to audit this project's dependencies\""
}

main "$@"; exit
