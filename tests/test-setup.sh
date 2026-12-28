#!/usr/bin/env bash
# Tests of setup.sh. They use temp folders only and never the real home folder.
# Run: bash tests/test-setup.sh
set -u

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
FAILED=0 COUNT=0 PROBLEM=""
NAME=dependency-surgeon

# begin NAME: starts a case with a fresh fake repository, home and project folder.
begin() {
  CASE=$1 PROBLEM=""
  COUNT=$((COUNT + 1))
  HOME_DIR=$TMP/$COUNT/${2:-home} PROJECT=$TMP/$COUNT/project REPO=$TMP/$COUNT/repo
  mkdir -p "$HOME_DIR" "$PROJECT/.git" "$REPO/$NAME"
  cp "$HERE/setup.sh" "$REPO/"
  echo 0.1.0 > "$REPO/$NAME/VERSION"
  printf -- '---\nname: dependency-surgeon\n---\n' > "$REPO/$NAME/SKILL.md"
  SKILLS=$HOME_DIR/.claude/skills
  cd "$PROJECT" || exit 1
}
# setup CODE OPTIONS...: runs the installer and checks its exit code.
setup() {
  local want=$1; shift
  OUT=$(HOME=$HOME_DIR bash "$REPO/setup.sh" "$@" 2>&1)
  local got=$?
  [ "$got" = "$want" ] || PROBLEM="$PROBLEM; exit code $got, want $want: $OUT"
}
yes() { "$@" || PROBLEM="$PROBLEM; failed: $*"; }
no() { if "$@"; then PROBLEM="$PROBLEM; should not hold: $*"; fi; }
prints() { case "$OUT" in *"$1"*) ;; *) PROBLEM="$PROBLEM; output lacks '$1': $OUT" ;; esac; }
end() {
  if [ -z "$PROBLEM" ]; then echo "ok $CASE"; else echo "not ok $CASE$PROBLEM"; FAILED=1; fi
}

# --- names ---
bad_name() {
  begin "$1"
  mkdir -p "$SKILLS/other-skill"; echo keep > "$SKILLS/other-skill/file.txt"
  setup 2 --force --name "$2"
  yes test -f "$SKILLS/other-skill/file.txt"
  no test -e "$HOME_DIR/.agents"
  end
}
bad_name name-empty ''
bad_name name-dot .
bad_name name-dotdot ..
bad_name name-parent-path ../skills
bad_name name-slash a/b
bad_name name-space 'my skill'
bad_name name-leading-dot .hidden
bad_name name-trailing-dot other-skill.

begin name-plain-ok
setup 0 --name my-skill_2.0 --host claude
yes test -f "$SKILLS/my-skill_2.0/SKILL.md"
end

# --- global install ---
global_all() {
  setup 0
  for d in .claude .agents; do yes test -f "$HOME_DIR/$d/skills/$NAME/SKILL.md"; done
  for d in .codex .gemini .config .cursor; do no test -e "$HOME_DIR/$d"; done
}
begin global-all; global_all; end
begin home-with-space "my home"; global_all; end

begin global-shared-alone
for h in codex gemini cursor opencode; do
  rm -rf "$HOME_DIR/.agents"
  setup 0 --host $h
  yes test "$(ls -A "$HOME_DIR")" = .agents
  yes test -f "$HOME_DIR/.agents/skills/$NAME/SKILL.md"
done
end

begin global-host-subset
setup 0 --host claude
yes test -f "$SKILLS/$NAME/SKILL.md"
for d in .agents .codex; do no test -e "$HOME_DIR/$d"; done
end

begin global-idempotent
setup 0
setup 0
if [ -L "$SKILLS/$NAME" ]; then prints "already in place"; fi
yes diff -r "$REPO/$NAME" "$SKILLS/$NAME"
end

begin global-copy
mkdir "$REPO/$NAME/.git"
setup 0 --copy --host claude
yes test -f "$SKILLS/$NAME/SKILL.md"
no test -L "$SKILLS/$NAME"
no test -e "$SKILLS/$NAME/.git"
end

# --- targets that exist ---
foreign() { begin "$1"; mkdir -p "$SKILLS/$NAME"; echo mine > "$SKILLS/$NAME/mine.txt"; }
foreign foreign-refused
setup 3
prints "exists and is not a dependency-surgeon install"
yes test -f "$SKILLS/$NAME/mine.txt"
no test -e "$HOME_DIR/.agents/skills"
end

foreign foreign-forced
setup 0 --force
yes test -f "$SKILLS/$NAME/SKILL.md"
end

begin own-replaced
mkdir -p "$SKILLS/$NAME"
cp "$REPO/$NAME/SKILL.md" "$SKILLS/$NAME/"; echo old > "$SKILLS/$NAME/old.txt"
setup 0 --copy
yes test -f "$SKILLS/$NAME/SKILL.md"
no test -e "$SKILLS/$NAME/old.txt"
end

begin target-is-file
mkdir -p "$SKILLS"; echo mine > "$SKILLS/$NAME"
setup 3
yes test -f "$SKILLS/$NAME"
end

# Links need rights that a Windows shell may not have.
if MSYS=winsymlinks:nativestrict ln -s "$TMP" "$TMP/link" 2>/dev/null && [ -L "$TMP/link" ]; then
  export MSYS=winsymlinks:nativestrict
  begin target-is-link-elsewhere
  mkdir -p "$SKILLS" "$HOME_DIR/precious"; echo keep > "$HOME_DIR/precious/file.txt"
  ln -s "$HOME_DIR/precious" "$SKILLS/$NAME"
  setup 3
  yes test -f "$HOME_DIR/precious/file.txt"
  setup 0 --force
  yes test -f "$SKILLS/$NAME/SKILL.md"
  yes test -f "$HOME_DIR/precious/file.txt"
  no test -e "$HOME_DIR/precious/SKILL.md"
  end

  begin project-link-to-source
  mkdir -p .agents/skills; ln -s "$REPO/$NAME" ".agents/skills/$NAME"
  setup 0 --project --host codex
  no test -L ".agents/skills/$NAME"
  yes test -f ".agents/skills/$NAME/SKILL.md"
  yes test -f "$REPO/$NAME/SKILL.md"
  end

  # Some people link one skills folder to the other.
  begin project-linked-folders
  mkdir -p .agents/skills .claude; ln -s ../.agents/skills .claude/skills
  setup 0 --project --host claude
  setup 0 --project --host claude
  yes test -f ".agents/skills/$NAME/SKILL.md"
  no test -L ".agents/skills/$NAME"
  end
else
  echo "skipped the cases with links: this shell cannot create links"
fi

begin source-inside-target
mkdir -p "$SKILLS"; mv "$REPO" "$SKILLS/$NAME"; REPO=$SKILLS/$NAME
setup 3 --force
yes test -f "$REPO/$NAME/SKILL.md"
end

# --- project install ---
project_all() {
  setup 0 --project
  yes test -f ".agents/skills/$NAME/SKILL.md"
  no test -L ".agents/skills/$NAME"
  yes test -f ".claude/skills/$NAME/SKILL.md"
  for f in .cursor .opencode AGENTS.md; do no test -e "$f"; done
}
begin project-all; project_all; project_all; prints "git add .agents .claude"; end

begin project-other-once
setup 0 --project --host other
setup 0 --project --host other
yes test "$(grep -c "read .agents/skills/$NAME/SKILL.md and follow it exactly" AGENTS.md)" = 1
end

begin project-other-keeps-content
echo "keep me" > AGENTS.md
setup 0 --project --host other
yes grep -q "^keep me$" AGENTS.md
yes grep -q "read .agents/skills/$NAME/SKILL.md" AGENTS.md
end

begin project-foreign-refused
mkdir -p ".claude/skills/$NAME"; echo mine > ".claude/skills/$NAME/mine.txt"
setup 3 --project
yes test -f ".claude/skills/$NAME/mine.txt"
no test -e .agents
end

begin project-not-git
rmdir .git
setup 2 --project
yes test -z "$(ls -A)"
end

begin project-no-commit
rmdir .git; git init -q .
project_all
no git rev-parse -q --verify HEAD
yes test -z "$(git diff --cached --name-only)"
end

# --- options ---
begin unknown-option; setup 2 --bogus; no test -e "$HOME_DIR/.claude"; end
begin unknown-host; setup 2 --host claude,notanagent; no test -e "$HOME_DIR/.claude"; end

begin no-home
HOME_DIR=""
setup 2
end

# --- the helper program ---
# A fake gh comes first on the PATH, so that no test uses the network. GH_RESULT is its answer.
mkdir -p "$TMP/fake"
printf '#!/bin/sh\nexit "${GH_RESULT:-0}"\n' > "$TMP/fake/gh"
chmod +x "$TMP/fake/gh"
export PATH="$TMP/fake:$PATH"

begin helper-none-default; setup 0; prints "--helper download"; no test -e "$REPO/bin"; end
begin helper-unknown-mode; setup 2 --helper fast; no test -e "$HOME_DIR/.claude"; end
begin helper-no-network-by-default
yes test "$(grep -c '^ *curl ' "$HERE/setup.sh")" = 1
yes test "$(grep -c 'curl' "$HERE/setup.sh")" = 1
end

if command -v go > /dev/null; then
  # The stand-in for a released helper prints the version it was built with.
  PLATFORM=$(go env GOHOSTOS)-$(go env GOHOSTARCH) EXE=$(go env GOEXE)
  mkdir -p "$TMP/stub"
  printf 'package main\n\nimport "fmt"\n\nvar version string\n\nfunc main() { fmt.Println(version) }\n' > "$TMP/stub/main.go"
  printf 'module stub\n\ngo 1.22\n' > "$TMP/stub/go.mod"
  for v in 0.1.0 0.0.0; do
    (cd "$TMP/stub" && CGO_ENABLED=0 go build -ldflags "-X main.version=$v" -o "../helper-$v$EXE" .)
  done
  hash_of() { if command -v sha256sum > /dev/null; then sha256sum < "$1"; else shasum -a 256 < "$1"; fi | cut -c1-64; }
  # helper_case NAME VERSION: a case with a release folder that holds the stand-in.
  helper_case() {
    begin "$1"
    RELEASE=$TMP/$COUNT/release FILE=surgeon-$PLATFORM$EXE
    mkdir -p "$RELEASE" "$TMP/$COUNT/tmp"
    cp "$TMP/helper-$2$EXE" "$RELEASE/$FILE"
    echo "$(hash_of "$RELEASE/$FILE")  $FILE" > "$RELEASE/SHA256SUMS"
    export DEPENDENCY_SURGEON_RELEASE_BASE=$RELEASE TMPDIR=$TMP/$COUNT/tmp
  }
  nothing_left() { no test -e "$REPO/bin"; yes test -z "$(ls -A "$TMPDIR")"; unset TMPDIR; end; }

  helper_case helper-download-good 0.1.0
  setup 0 --helper download
  yes test "$("$REPO/bin/surgeon$EXE" version | tr -d '\r')" = 0.1.0
  prints "checksum: correct"; prints "origin: built by"
  yes test -z "$(ls -A "$TMPDIR")"; unset TMPDIR
  end

  helper_case helper-download-announces-custom-base 0.1.0
  setup 0 --helper download; prints "getting $FILE from $RELEASE"; unset TMPDIR
  end

  helper_case helper-download-bad-checksum 0.1.0
  echo "$(printf '0%.0s' $(seq 64))  $FILE" > "$RELEASE/SHA256SUMS"
  setup 4 --helper download; prints "checksum mismatch: the helper was not installed"; nothing_left

  helper_case helper-download-missing-sums-line 0.1.0
  sed -i.old "s/surgeon-/other-/" "$RELEASE/SHA256SUMS"
  setup 4 --helper download; prints "checksum mismatch"; nothing_left

  helper_case helper-download-duplicate-sums-lines 0.1.0
  echo "$(printf '0%.0s' $(seq 64))  $FILE" >> "$RELEASE/SHA256SUMS"
  setup 4 --helper download; prints "checksum mismatch"; nothing_left

  helper_case helper-download-missing-file 0.1.0
  rm "$RELEASE/$FILE"
  setup 4 --helper download; nothing_left

  helper_case helper-download-wrong-version 0.0.0
  setup 4 --helper download; prints "0.0.0"; nothing_left

  helper_case helper-download-bad-origin 0.1.0
  export GH_RESULT=1
  setup 4 --helper download; prints "could not confirm"; nothing_left
  unset GH_RESULT

  begin helper-build
  mkdir "$REPO/tools"; cp "$HERE/tools/build-helper.sh" "$REPO/tools/"; cp -r "$HERE/$NAME/scripts" "$REPO/$NAME/"
  setup 0 --helper build
  yes test "$("$REPO/bin/surgeon$EXE" version | tr -d '\r')" = 0.1.0
  end
else
  echo "skip helper-download and helper-build: go is not installed"
fi

begin help
setup 0 --help
for o in --global --project --host --copy --upgrade --name --force --helper --help; do prints "$o"; done
end

begin incomplete-source
rm "$REPO/$NAME/SKILL.md"
setup 2
no test -e "$HOME_DIR/.claude"
end

cd "$HERE" || exit 1
exit $FAILED
