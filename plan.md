# dependency-surgeon: implementation plan

An agent skill that removes as many of an app's dependencies as it can. It works out which
library code the app really uses and replaces the dependency with the standard library, a few
lines of the app's own code, or a pruned copy of that library code, as far as the license and
the size of the job allow. Every change is checked against the test suite, and all code
derived from a library is security-checked. It works on Go (since 0.1.0) and on JS/TS, .NET and Rust
(since 0.2.0), on Dart and Flutter (since 0.3.0),
and on Kotlin, Java, Swift and Objective-C (since 0.4.0).

## Decisions taken

| Question | Decision |
|---|---|
| Ecosystem | Go modules, then JS/TS, .NET and Rust, then Dart and Flutter; all are built (see "More ecosystems") |
| Aim | Remove as many dependencies as possible; keeping one needs a stated reason |
| Security | Every piece of code derived from a library is security-checked, every time |
| Packaging | Skill folder (`SKILL.md` plus `scripts/`) in the open Agent Skills format, placed by an installer (`setup.sh`, `setup.ps1`) |
| Modes | Remove dependencies; audit only (read-only); check upstream fixes |
| Record | Every run writes `dependency-surgeon-report.md`; a CI guard fails when an unlisted dependency appears |
| Agents | Any AI coding agent: Claude Code, OpenAI Codex, Gemini CLI and others (see "Agent compatibility") |
| Division of work | Scripts find the facts; the agent does the cutting |
| Large libraries | More than 5000 lines, with the modules that leave with them: the developer is told the size and chooses to keep, reimplement or skip |
| Call sites without tests | Write characterization tests against the original library first |

## Goal: no code arrives from outside without being read

The purpose is supply-chain safety. Every module in `go.mod` is code maintained by someone
else, and each version bump can bring in code nobody on the project has read. The skill
removes those modules, so that the only third-party code left is a small, frozen copy inside
the repository that a person has reviewed.

The measure of success is the number of third-party modules left in `go.mod`, the target
being zero. For each module that stays, the report gives the reason.

What this does and does not protect against, which the skill states in its report:

- **Protects:** a later malicious or compromised release, a hijacked maintainer account, a
  new transitive dependency appearing in an update. Frozen code cannot change by itself.
- **Does not protect:** code that is already malicious in the version being copied. That is
  why derived code is always security-checked (step 7) and has to be small enough to read.
- **Costs:** frozen code receives no upstream security fixes, and `govulncheck` no longer
  sees it. The upstream fix check (step 9) covers this: it looks for fixes and ports the
  ones that apply to the copied code.

Binary size is a side effect, not the goal: the Go linker already drops unreachable
functions, so it is reported as measured, without promising a reduction.

## Approach: copy, then prune

Extracting a slice upwards from the call sites is fragile: one missed type and nothing
compiles. The skill does the reverse, so the code compiles at every step:

1. Copy the imported packages of the dependency, whole, into the app.
2. Rewrite the import paths.
3. Delete what is unreachable, in small rounds, building and testing after each round.

Reachability comes from existing tools, not from a slicer written for this project:

- `deadcode` (golang.org/x/tools/cmd/deadcode) reports unreachable functions from the app's
  `main` packages, and with `-test` from its tests. Its `-filter` flag points it at the
  dependency before anything is copied, which gives the size estimate for free.
- One small helper reports package-level types, variables and constants in the copied tree
  that nothing refers to (`deadcode` covers functions only).

## Workflow the skill follows

The skill has three modes:

- **Remove dependencies**: steps 1 to 8, with step 9 first when a manifest exists.
- **Audit only**: steps 1 to 5 without changing any file of the app. It shows the scan
  table, the license and complexity verdicts, the proposed rung for every dependency and the
  test coverage of the call sites, and writes only the report file.
- **Check upstream fixes**: step 9 alone.

### 1. Preflight

- Confirm with the developer that this is an app they own or are authorized to modify.
- The working tree must be clean; if not, stop and say so. The skill never commits or pushes.
- Record the baseline: `go build ./...`, `go vet ./...`, `go test ./... -count=1` must all
  pass. If the baseline is red, stop.
- Record module count (`go list -m all`) and binary size for each `main` package.
- Read the app's own license from its `LICENSE` file. If there is none, ask the developer.
- Ask the developer which `GOOS/GOARCH` targets the app ships for (default: the current one).
- Ask for permission before any advisory lookup: may the names and versions of public modules
  go to `api.osv.dev` and `vuln.go.dev`? Without a yes nothing is looked up: `govulncheck` is
  not run, `surgeon` runs with `--offline`, and the report says advisories were not checked.
- With that permission, run `govulncheck ./...` now, while it can still see every module, and save the result.
- If `internal/thirdparty/manifest.json` already exists, run the upstream fix check (step 9)
  on it before anything else. Earlier derived code is re-checked on every run.

### 2. Scan

`scripts/go/surgeon scan` writes one JSON record per third-party module, direct or not:

- whether the app uses it at all (unused ones are simply removed);
- known advisories for the pinned version, and whether they touch symbols the app reaches;
- module path, version, directory in the module cache;
- packages the app imports from it, and the exported symbols the app refers to;
- size: total lines, and lines still reachable (from `deadcode -filter`);
- transitive modules that only this dependency needs (they leave with it);
- license files found, the SPDX guess, per-file license headers, and any `NOTICE` file;
- risk flags: cgo, assembly, `unsafe`, `reflect`, `init()` with side effects (driver or
  codec registration), `//go:linkname`, `//go:embed`, generated code, build-tagged files.

### 3. License gate

| License found | What the skill does |
|---|---|
| MIT, BSD, ISC, Unlicense, 0BSD | Copying allowed. Keep copyright and license text. |
| Apache-2.0 | Copying allowed. Keep license, `NOTICE`, and mark changed files. **Ask** if the app's license is GPL-2.0-only (known conflict). |
| MPL-2.0 | **Ask.** Copied files stay under MPL, file by file; they must not be merged into the app's own files. |
| LGPL, GPL, AGPL, SSPL, BUSL, other copyleft or source-available | **Ask.** Default answer offered: do not copy; reimplement or keep. |
| No license, unknown, custom, several conflicting | **Ask.** Default answer offered: do not copy. |

Rules that hold in every row:

- The developer decides whenever the row says ask, and whenever the detected license does not
  match the app's license cleanly. The skill presents the license text location, the issue in
  one or two sentences, and the options: copy, reimplement, keep, skip. It never decides alone.
- The skill states that this is not legal advice.
- Copied files keep their original headers. The license text goes next to the copied code,
  and one entry is added to `THIRD_PARTY_NOTICES.md` (module, version, license, source URL).

### 4. Complexity gate

Every dependency goes down the same ladder, and the skill stops at the first rung that works.
The aim is to remove it; the rungs only differ in how.

1. **Delete** when nothing in the app uses it.
2. **Replace with the standard library** when the standard library already does the job.
3. **Reimplement** when the app uses a handful of symbols and a few lines of own code cover
   them. Rungs 2 and 3 are tried before copying: they leave no third-party code at all.
4. **Vendor the slice** when the reachable code is small and no hard risk flag is set.
5. **Ask before keeping.** Keeping a dependency is the exception and is always the
   developer's decision. The skill raises it when the reachable code, including the
   transitive modules that must come along, is too large to review; when the code uses cgo,
   assembly or `//go:linkname`; or when it is security-sensitive and fixed often (crypto,
   TLS, auth, parsers of untrusted input), where losing upstream fixes can cost more than
   the supply-chain risk removed. The skill shows both risks and the numbers, and asks.
   A dependency that stays is written to the manifest's `kept` list with the reason, and is
   locked down (step 8).

A version with a known advisory that touches reachable code is never copied as it is: the
skill moves to the fixed version first, or asks.

The developer can name the rung for a dependency ("vendor this one, do not reimplement").
The license gate and the security check still apply.

The reachable-line count includes transitive modules, because they are removed too.
Starting thresholds, kept as plain values at the top of `SKILL.md` so they can be tuned:
vendor without asking up to about 1,500 reachable lines; above that, ask, since the limit is
how much code the developer is willing to read.

**Large library:** more than 5,000 total lines, counted with the modules that leave with it. Unless nothing
uses it, the skill tells the developer the size, how much of it the app uses, and how much own code would
replace it, and recommends one option. The developer chooses: keep, reimplement, or skip for now. Without an
answer it stays, reported as undecided.

### 5. Coverage of the call sites

- Run `go test -coverprofile` and check that the lines calling the dependency are covered.
- Where they are not, write characterization tests that pin the current behaviour, and run
  them against the **original** library. They must pass before any code is moved.

### 6. Surgery, one dependency at a time

Path A, vendor the slice:

1. Copy the imported packages to `internal/thirdparty/<module path>/`.
2. Rewrite imports in the app and inside the copied code. Build and test.
3. Prune in rounds: delete what `deadcode` and the helper report, build, test, repeat until
   nothing more is reported. A function is deleted only when it is dead for every target.
   Files that build only for platforms outside the target list are left untouched.
4. Never delete `init()` functions, registration calls, or anything reached by `reflect`
   without asking.
5. Transitive modules needed by the surviving code are treated the same way, deepest first:
   each passes the license gate, is copied, and is pruned. Pruning the parent first often
   removes the need for them entirely. A transitive module that cannot be copied (license,
   cgo) is reported and the developer decides whether the parent stays a dependency.
6. `go mod tidy`, then the full baseline again. The module must be gone from `go.mod` and
   `go.sum`.

The code is copied from the module cache at the version pinned in `go.sum`, never from a
fresh download.

Path B, reimplement (also the path when the license forbids copying):

1. Write the replacement from the documented behaviour (package docs, README, the relevant
   standard) and from the characterization tests. Do not paste or paraphrase library source.
2. Prefer the standard library; otherwise the minimum own code.
3. `go mod tidy`, then the full baseline again.

If any step leaves the build or tests red and a fix is not obvious, undo the changes for this
dependency and report it as "kept, with the reason".

Checkpoints make that undo possible without committing. After each dependency is finished
and verified, the skill stages everything (`git add -A`); the developer is told at the start
that the index is used this way. A failed pass is undone by restoring the working tree from
the index and removing the files that pass created. Because the tree was clean at preflight,
only the skill's own files are touched.

The skill works through the whole dependency list this way, easiest first, one dependency at
a time so that each change can be reviewed and undone separately.

### 7. Security check of the derived code (always, never skipped)

This runs on every piece of code that came out of step 6, whether copied or reimplemented,
and again on every fix ported in step 9. A pass is not done until it has run and the
developer has seen the findings.

- **Malicious behaviour** (copied code): network access, process execution, file writes
  outside expected paths, reading of environment variables or credentials, `init()`
  functions, `unsafe`, encoded or obfuscated blobs, anything unrelated to what the library
  claims to do.
- **Known vulnerabilities**: the advisories from the scan, matched against the symbols that
  survived. For reimplemented code, the advisories of the replaced library are read as a list
  of mistakes not to repeat.
- **Weaknesses in the code itself**: missing input validation, injection, path traversal,
  unbounded reads or allocations, integer overflow, weak or home-made crypto, races, errors
  that are ignored. Reimplemented code gets the hardest look here: it is new, and it has not
  had the years of use the library had.
- **Damage done by pruning**: a removed `init()`, default, or validation step that the kept
  code relied on for safety.
- **Tools**: `go vet` and `go test -race` on the derived packages, in addition to the
  agent's reading.

Findings are listed with file and line and a severity. Anything serious stops the pass and
goes to the developer: fix it, keep the dependency instead, or accept it with a written
reason that is stored in the manifest.

### 8. Record and report

- `internal/thirdparty/manifest.json`: ecosystem, module, version, license, date, which
  packages were copied, which symbols were kept, the security findings and how each was
  settled, and which upstream fixes have been applied since. For a reimplemented dependency
  it records the module and version that was replaced. This file is the input of the
  upstream fix check (step 9).
- The manifest's `kept` list: every third-party module that stays, with the reason and the
  date. It is the allow-list of the dependency guard (step 9).
- **Lock down what stays.** For the kept dependencies the skill checks, and proposes fixes
  for, the settings that keep unreviewed code out: the lockfile is committed and the build
  installs strictly from it; checksums are verified against the public checksum database;
  the vulnerability scanner and `surgeon check` run in CI; dependency updates are reviewed
  by a person and never merged automatically. The skill asks before it edits any CI file.
- Final report: third-party modules before and after, and the reason for each one that
  remains; per dependency, the verdict and why; the security findings; third-party lines before
  and after; binary size before and after; tests added; every question asked and the answer
  given; the lock-down findings.
- The report is written to `dependency-surgeon-report.md` in the app's root on every run, in
  every mode, replacing the previous one, with the date and the skill version. A summary is
  shown in the conversation.
- Changes are left in the working tree for the developer to review and commit.

### 9. Upstream fix check (at the start of every run, and on demand)

A second mode of the skill, for code that was copied earlier. It answers two questions for
each manifest entry: has upstream fixed a security problem since the copy, and does the fix
touch code that survived in the slice?

1. **Find advisories.** `scripts/go/surgeon check` asks the OSV database (which carries the Go
   vulnerability database) for advisories on each module at its recorded version. Go
   advisories name the affected symbols, so each one is sorted into:
   - **affected**: a named symbol is among the kept symbols;
   - **not affected**: the vulnerable code was pruned away;
   - **check by hand**: the advisory names no symbols, or the entry is a reimplementation
     (the same logic mistake may or may not have been repeated).
2. **Find silent fixes.** Many security fixes ship without an advisory. On request, the
   skill downloads the latest upstream version into the module cache (not into the app) and
   lists the upstream changes that touch kept symbols, with the commit or release notes
   where available. This is a list for the developer to read, not a verdict.
3. **Decide whether the fix can be applied.** For each affected item the agent compares the
   copied version with the fixed version, limited to the kept code. The fix is applicable
   when it changes only code that exists in the slice and needs nothing that was pruned or
   any new module. Otherwise the skill reports what else the fix needs and asks: bring the
   extra code in, re-copy the package from the fixed version, or leave it.
4. **Apply.** The agent ports the change by hand, because the pruned copy no longer matches
   upstream line for line. The incoming change is new outside code, so it gets the same
   security check as in step 7 and the developer sees the diff. Where upstream added a test
   for the fix, that test is ported first and must fail before the fix and pass after it.
5. **Verify and record.** Full baseline again; the manifest entry gets the advisory ID and
   the upstream version the fix came from.

`surgeon check` exits non-zero when anything is affected, so it can also run in CI or on a
schedule without the agent. Only public module paths and versions are sent to OSV. With
`--offline` it looks nothing up and runs only the dependency guard.

**Dependency guard.** The same command stops removed dependencies from coming back. It lists
as `unlisted` every third-party module the app reaches without going through a module on the
manifest's `kept` list, and exits non-zero when there is one. A kept module's own
dependencies are covered by it and need no entry. Adding a dependency then means adding it
to `kept` with a reason, which a reviewer sees in the diff.

## Repository layout

```
setup.sh, setup.ps1     the installer (macOS and Linux / Windows)
CHANGELOG.md            what changed in each version
.gitattributes          LF line endings everywhere; CRLF would break setup.sh on Windows
tests/
  test-setup.sh, test-setup.ps1      installer tests, run against a fake home folder
  test-build-helper.sh               tests of the build script
  test-fixtures.sh                   runs the tests of every fixture app, in a copy
tools/
  build-helper.sh       builds the helper for six platforms, with SHA256SUMS
  release-notes.sh      refuses a tag that is not the version; prints the release notes
  get-dart.sh           gets one fixed Dart version for the workflow and checks its checksum
.github/workflows/
  release.yml           tests and publishes when a version tag is pushed
dependency-surgeon/     the skill folder: this is what gets installed
  VERSION               the skill version (semantic versioning)
  SKILL.md              the workflow above, in language-neutral terms; thresholds at the top
  references/
    licenses.md         the license table and the wording of each question
    security-check.md   the step 7 checklist
    go.md               Go commands for each step, and the Go pitfalls: init side
                        effects, build tags, reflect, cgo, linkname, embed
    js.md, dotnet.md, rust.md, dart.md   the same for the other ecosystems
    helper.md           where the agent finds the helper, and how CI gets it
  scripts/
    go/
      go.mod
      *.go              "surgeon scan", "unused", "symbols" and "check", with their tests
testdata/
  app-vulnerable/       library version with a saved advisory on a function the app uses
  app-weak-reimpl/      tiny library that validates its input; a reimplementation that
                        drops the validation must be caught
  app-mit/              tiny app + local MIT library, 2 of 20 functions used
  app-gpl/              same, library under GPL
  app-nolicense/        same, library without a license file
  app-init/             library that registers itself in init()
  app-untested/         call site with no test
  app-transitive/       library that needs a second library for the used functions
  app-suspicious/       library whose used function also makes a network call
  app-fixed/            copied slice + manifest; library v1.0.0 and fixed v1.0.1;
                        saved advisories: one on a kept symbol, one on a pruned symbol
  npm/, nuget/, cargo/, pub/  the fixtures of the other ecosystems, each with a README.md
README.md               install and usage
```

The Go fixtures use `replace` directives pointing at local folders, so the tests need no network. For the
others see "Fixtures without a network".

## Agent compatibility

The skill must work with any AI coding agent, whichever company's model drives it. Three
things make that true:

- **Format.** The skill is a folder with a `SKILL.md` whose front matter has only `name`
  (equal to the folder name) and `description` (at most 1024 characters). This is the open
  Agent Skills format, which Claude Code, OpenAI Codex, Gemini CLI and many other agents load.
- **Neutral text.** `SKILL.md` and the reference files name no vendor, model or agent
  product, and no tool that only one agent has. They need four abilities: read files, run
  shell commands, edit files, ask the developer a question and wait. Questions are plain
  text with numbered options. Paths to the skill's own files are relative to the skill
  folder. Nothing depends on sub-agents.
- **Neutral helper.** `surgeon` is an ordinary command-line program with JSON output.

Where the folder goes (paths as documented by each agent in December 2026; they change):

| Agent | In one project | For every project of the user |
|---|---|---|
| Claude Code | `.claude/skills/` | `~/.claude/skills/` |
| OpenAI Codex | `.agents/skills/` | `~/.agents/skills/` |
| Gemini CLI | `.agents/skills/` | `~/.agents/skills/` |
| Cursor | `.agents/skills/` | `~/.agents/skills/` |
| OpenCode | `.agents/skills/` | `~/.agents/skills/` |
| Another agent with skill support | its skills folder | its user skills folder |
| An agent without skill support | any folder, for example `.agents/skills/`, plus a pointer in the project's agent instruction file | not applicable |

Several of these agents also read a folder of their own. The installer uses only the shared
one, because a second copy can show up as a duplicate skill. No agent needs an entry file.

The pointer for the last row is two lines in the file the agent reads at start (for many
agents `AGENTS.md`): when asked to remove dependencies or to check copied code for security
fixes, read `<folder>/dependency-surgeon/SKILL.md` and follow it.

A chat-only model with no access to files or a shell cannot run the skill.

### The installer

The repository is cloned once (for example to `~/.dependency-surgeon`) and `setup.sh`, or
`setup.ps1` on Windows, places the inner `dependency-surgeon/` folder for each agent.

| Option | Effect |
|---|---|
| `--global` (default) | Install for the current user: a link (or a copy) in `~/.claude/skills/` and `~/.agents/skills/` |
| `--project` | Install into the git project in the current folder: a real copy in `.agents/skills/dependency-surgeon`, to be committed so teammates get it, and a link to it (or a copy) in `.claude/skills/` |
| `--host LIST` | Comma list of `claude`, `codex`, `gemini`, `cursor`, `opencode`, `other`. Default: all but `other` |
| `--copy` | Copy instead of linking (always on Windows) |
| `--upgrade` | `git pull --ff-only` in the clone, show old and new version, then place again |
| `--name NAME` | Install under another folder name |
| `--force` | Replace a target folder that is not a dependency-surgeon install |
| `--helper MODE` | Get the helper program into `bin/` of the clone: `none` (default), `build` or `download` (see "Getting the helper") |

Rules the installer keeps:

- The name must be one plain path segment (letters, digits, dot, dash, underscore, no dot at
  the start or the end). Anything else is refused, because the target folder is deleted and
  recreated, and Windows drops a dot at the end.
- All targets are checked before the first write.
- A target that contains the source of the install is refused, also with `--force`.
- A target that exists and is not a dependency-surgeon install (no `SKILL.md` with
  `name: dependency-surgeon`) is left alone and the installer exits with code 3, unless
  `--force` is given.
- `--project` works only in a git project, never commits, and prints the `git add` line.
- The host `other` adds a short pointer to `AGENTS.md`, once.
- Running it twice changes nothing the second time.
- By default it installs instructions and source only. It uses the network only with `--upgrade` and
  `--helper download`, and builds only with `--helper build`.
- Folders are compared as folders, not by name, because one folder can have two names.
- When the helper is refused or cannot be built, the skill stays installed and the exit code is 4.

## Helper commands and data formats

The helper `surgeon` lives in `dependency-surgeon/scripts/go/` and uses the Go standard
library only. It gets its facts from `go list`, from parsing source with `go/parser`, and
from `deadcode` when that is on the PATH. All commands print JSON on standard output. Exit
codes: 0 success, 1 `check` found affected code or an unlisted dependency, 2 error, or an entry that
`check` could not look up because its origin is missing.

| Command | Purpose |
|---|---|
| `surgeon scan [--ecosystem NAME] [--dir APP] [--packages-dir DIR] [--osv-dir DIR \| --offline]` | One record per third-party module of the app |
| `surgeon unused [--ecosystem NAME] --dir DIR [--module-root ROOT]` | Package-level types, variables and constants under DIR that nothing in the module refers to |
| `surgeon symbols [--ecosystem NAME] --dir DIR --import-path PATH` | Functions and methods declared under DIR, in advisory notation (`Func`, `Type.Method`) |
| `surgeon check [--ecosystem NAME] [--manifest FILE] [--dir APP] [--packages-dir DIR] [--osv-dir DIR \| --offline]` | Advisories for each manifest entry, sorted by whether kept code is affected; and the dependency guard |
| `surgeon version` | The version the helper was built for; `dev` for a plain `go build` |

Advisories come from `POST https://api.osv.dev/v1/query`. With `--osv-dir DIR` they are read
from `DIR/<module path with "/" replaced by "_">@<version>.json` instead (same JSON as the
service returns; a missing file means no advisories). `--offline` skips advisories. Modules
matched by `go env GOPRIVATE` are never sent.

Fixtures live in `testdata/<fixture>/`, each with an `app/` folder (module `example.com/app`)
and one or more library folders joined by `replace` directives. Fake advisory IDs use the
form `GO-9999-000N`.

`surgeon scan` output:

```json
{
  "ecosystem": "go",
  "app_module": "example.com/app",
  "deadcode_available": true,
  "dependencies": [
    {
      "module": "example.com/minilib",
      "version": "v1.0.0",
      "dir": "<folder holding the module source>",
      "direct": true,
      "used": true,
      "test_only": false,
      "packages": ["example.com/minilib"],
      "packages_in_build": ["example.com/minilib"],
      "symbols": ["example.com/minilib.Slugify", "example.com/minilib.Truncate"],
      "lines_total": 120,
      "lines_imported": 120,
      "lines_reachable": 25,
      "only_needed_by_this": [],
      "license": {
        "files": ["LICENSE"],
        "notice_files": [],
        "spdx": "MIT",
        "category": "permissive",
        "header_spdx": []
      },
      "flags": [],
      "advisories": [
        {
          "id": "GO-9999-0001",
          "aliases": [],
          "summary": "text",
          "fixed": "1.0.1",
          "imports": [{"path": "example.com/minilib", "symbols": ["Slugify"]}],
          "status": "affected"
        }
      ]
    }
  ]
}
```

- `packages` are the ones the app imports itself; `packages_in_build` are all packages of
  the module that end up in the build, including those reached through other libraries.
- `lines_reachable` is `null` when `deadcode` is missing or cannot run. When it ran and
  failed, a top-level `deadcode_error` holds the first line of its error output.
- A fixture with a newer library version keeps it in a sibling folder (`lib-fixed`,
  `lib-v1.0.1`), because `example.com` modules cannot be downloaded.
- `license.spdx` is an SPDX identifier, or `none`, `unknown`, `multiple`. `category` is
  `permissive` (MIT, BSD-2-Clause, BSD-3-Clause, ISC, 0BSD, Unlicense, Apache-2.0) or `ask`.
- `flags` values: `cgo`, `asm`, `unsafe`, `reflect`, `init`, `linkname`, `embed`,
  `generated`, `build_tags`, `net`, `exec`, `plugin`.
- Advisory `status`: `affected`, `not_affected`, `check_by_hand`, or (in `check` only)
  `fixed_locally`. In scan output `advisories` is `null` when the lookup was skipped
  (`--offline` or a private module).

`internal/thirdparty/manifest.json`:

```json
{
  "version": 1,
  "skill_version": "0.1.0",
  "kept": [
    {"ecosystem": "go", "module": "example.com/bigcrypto", "reason": "security-sensitive, fixed often", "date": "2026-12-28"}
  ],
  "entries": [
    {
      "ecosystem": "go",
      "module": "example.com/parselib",
      "version": "v1.0.0",
      "mode": "vendored",
      "license": "MIT",
      "date": "2026-12-28",
      "path": "internal/thirdparty/example.com/parselib",
      "packages": [{"path": "example.com/parselib", "symbols": ["ParseSize"]}],
      "security_findings": [
        {"severity": "low", "file": "parselib.go", "line": 12, "summary": "text", "resolution": "accepted: reason"}
      ],
      "applied_fixes": [
        {"advisory": "GO-9999-0001", "from_version": "v1.0.1", "date": "2026-12-28"}
      ]
    }
  ]
}
```

`skill_version` is the content of the skill's `VERSION` file at the time of the last run.
`kept` lists the third-party modules that stay, each with a reason; it may be empty. A
module that a kept module needs is covered by it.

`mode` is `vendored` or `reimplemented`. A reimplemented entry has `path` set to the file or
folder of the replacement and an empty `packages` list.

## More ecosystems: JS/TS, .NET, Rust, Dart

JS/TS (npm), .NET (NuGet) and Rust (cargo) were built after Go, in that order, for version 0.2.0.
Dart and Flutter (pub) followed in 0.3.0, Gradle, Swift Package Manager and CocoaPods in 0.4.0 (see
"Mobile ecosystems"). The workflow of nine steps, the license table and the security checklist are the same for all. The manifest
has one more field, `origin`. What each ecosystem adds is a reference file, fixtures, and support in the helper.

### Decisions

- **One helper for all ecosystems.** The Go program `surgeon` in
  `dependency-surgeon/scripts/go/` is extended; it is not rewritten per language. License
  detection, advisory lookup, manifest reading, `check` and the guard are shared. The folder
  name says what the helper is written in, not what it analyses.
- **Prebuilt binaries.** A JS, .NET or Rust developer should not need Go. Releases publish
  the helper for Linux, macOS and Windows with checksums and build provenance; the installer
  downloads and verifies one on request. Builds are reproducible, so anyone can rebuild and
  compare. Building from source stays possible.
- **`--ecosystem`.** Every command takes `--ecosystem go|npm|nuget|cargo|pub|gradle|swiftpm|cocoapods`. Without it the
  helper detects the ecosystem from the project file in `--dir`; when it finds more than one
  it stops and asks for the option.
- **The helper still uses the Go standard library only**, and still never changes the app.
  Language tools (`cargo`, the compilers, `node`) are run as separate programs where needed,
  as `deadcode` is for Go. The guard needs none of them: it reads the lockfile.
- **The guard for pub also needs `.dart_tool`**, which `pub get` writes: `pubspec.lock` does not say which
  package needs which. CI runs `pub get` first. When the two files disagree, the helper stops.
- **Compiled or not decides how to prune.** Go, Rust, C# and Dart fail to build when a needed
  declaration is deleted, so "delete, build, test" is safe. JavaScript does not, so pruning
  there is by whole files along the import graph first, and inside files only with care.

### Per ecosystem

| | Go | JS/TS | .NET | Rust | Dart, Flutter |
|---|---|---|---|---|---|
| `ecosystem` value | `go` | `npm` | `nuget` | `cargo` | `pub` |
| Advisory database name (OSV) | `Go` | `npm` | `NuGet` | `crates.io` | `Pub` |
| Project file (detection) | `go.mod` | `package.json` | `*.csproj`, `*.sln` or `*.slnx` | `Cargo.toml` | `pubspec.yaml` |
| Dependency graph read from | `go list` | `package-lock.json` (version 2 or 3) | `packages.lock.json` | `Cargo.lock` | `pubspec.lock`, with the edges from `.dart_tool/package_graph.json` |
| Source of a dependency is in | the module cache | `node_modules/<name>` | the global packages folder, `<id>/<version>/` | the folder `cargo metadata` names | the folder `.dart_tool/package_config.json` names |
| Third-party means | not the main module | a lockfile entry under `node_modules/` that is not a link into the project | a lock file entry whose type is not `Project` | a `Cargo.lock` package with a `source` line | a lock file entry whose source is `hosted` or `git` |
| Never sent to the advisory service | matches `GOPRIVATE` | `resolved` does not start with `https://registry.npmjs.org/` | `.nupkg.metadata` names a source other than `https://api.nuget.org/v3/index.json`, or is missing; with a local folder as source the origin is unknown | `source` is not `registry+https://github.com/rust-lang/crates.io-index` | `source` is not `hosted` with the address `https://pub.dev` or `https://pub.dartlang.org` |
| Test-only dependencies | used only from tests | `dev` entries of the lockfile | none (test projects are projects) | dev-dependencies | packages that only `dev_dependencies` lead to |
| Usage found by | `go/parser` | scanning `import`, `export from`, `require`, `import()` | `using` lines matched to the package's namespaces; low confidence, confirmed by a trial build | scanning `use` and `crate_name::` paths | scanning `import`, `export` and `part`; also settings files, plugins, fonts, assets and build hooks, which need no import |
| Reachability | functions, from `deadcode` | files, along the package's import graph | none | none | files, along the package's import graph |
| Unused declarations in copied code | `surgeon unused` | `surgeon unused` (identifier counts; text inside strings counts as a use) | `surgeon unused`, then the compiler | compiler `dead_code` warnings when copied as a module; `surgeon unused` when copied as a path crate | `surgeon unused`, then `dart analyze` |
| Advisories name functions | yes | no | no | yes (`affects.functions`) | no |
| Copied code goes to | `internal/thirdparty/` | `src/thirdparty/` when the app has `src/`, else `thirdparty/` | `ThirdParty/` | `src/thirdparty/` as a module, or `thirdparty/<crate>/` as a path crate | `lib/src/thirdparty/` |
| Manifest | `internal/thirdparty/manifest.json` | `thirdparty/manifest.json` | `ThirdParty/manifest.json` | `thirdparty/manifest.json` | `thirdparty/manifest.json` |
| Tests run with | `go test ./...` | the `test` script, else `node --test` | `dotnet test` | `cargo test` | `dart test` or `flutter test` |
| Reference file | `references/go.md` | `references/js.md` | `references/dotnet.md` | `references/rust.md` | `references/dart.md` |
| Fixtures | `testdata/app-*` | `testdata/npm/` | `testdata/nuget/` | `testdata/cargo/` | `testdata/pub/` |

Risk flags per ecosystem (the `flags` field of the scan):

- **npm:** `install_scripts` (the package runs code when installed), `native`, `bin`,
  `dynamic_require`, `eval`, `net`, `exec`, `fs`, `env`, `wasm`, `minified`, `types_only`.
- **nuget:** `binary_only` (no source in the package), `source_available` (the package names
  its repository and commit), `native`, `build_targets` (the package runs code in the
  build), `analyzers`, `tools`.
- **cargo:** `build_script`, `proc_macro`, `unsafe`, `ffi`, `net`, `exec`, `fs`, `env`.
- **pub:** `plugin`, `native`, `build_hook`, `builder`, `ffi`, `mirrors`, `net`, `exec`, `fs`, `env`,
  `assets`, `generated`, `conditional_import`.

Hard stops for copying without asking: npm `native`, `minified`, `dynamic_require`, `eval`;
nuget `binary_only` without `source_available`, `native`, `build_targets`; cargo
`build_script`, `proc_macro`, `ffi`; pub `plugin`, `native`, `build_hook`, `builder`, `ffi`, `mirrors`. An npm package with `install_scripts` is always shown to
the developer, whatever happens to it.

Where an ecosystem's advisories name no functions, a copied or rewritten entry with an
advisory is `check_by_hand`: the agent reads the advisory against the code that was kept.

The scan output gains one field, `reachability`: `functions`, `files` or `none`. The Go
field `deadcode_available` stays for compatibility. For .NET it also has
`usage_confidence: "low"`, because which package a `using` line belongs to cannot be read
from source alone; the agent confirms with a trial build.

Manifest entries of npm, NuGet, cargo and pub have the field `origin`, `public` or `private`, because the
lockfile no longer names a package after its removal:

- `check` never looks up a `private` entry. When the project still has the package and its source says
  something about the origin, that wins over a recorded `public`.
- An entry with an unknown origin and none recorded is not looked up; `check` warns and ends with exit
  code 2, so CI does not pass by mistake.
- A NuGet package restored from a local folder, such as an offline feed, has an unknown origin: a folder
  says nothing about where the package comes from. The scan does not look it up.

Other additions to the helper:

- `--packages-dir DIR` on `scan` and `check` names the NuGet global packages folder; a
  package that is not restored there gets the flag `not_restored`.
- `surgeon symbols` exists for Go and Rust, the two ecosystems whose advisories name
  functions. For JS/TS, .NET and Dart the manifest lists the copied files instead.
- `surgeon unused` exists for all. For JS/TS, C#, Rust and Dart it counts mentions of a
  declared name instead of parsing the language.
- `check` handles the entries and `kept` items of the app's own ecosystem; an entry of
  another ecosystem is reported as skipped.

Getting the helper: the installer takes `--helper build` (needs Go) or `--helper download`
(fetches the program for the skill's version from the release, refuses it when the checksum
does not match, and checks build provenance when the `gh` program is installed). It does
neither by default. `references/helper.md` tells the agent where to look for the helper and
never to download one itself.

### Releases

- `release.yml` runs only when a tag `v*` is pushed. Nothing runs on commits or pull requests.
- The tag must equal `VERSION` and have a section in `CHANGELOG.md`; else the run stops.
- The helper, installer, build and fixture tests then run on Linux, macOS and Windows. Each system
  finishes, also when another fails. Only when all pass is anything published.
- A release has the helper for Linux, macOS and Windows, each for amd64 and arm64, a file `SHA256SUMS`,
  and a build attestation that `gh attestation verify` checks.
- The Go version is pinned in the workflow and named in the release notes: the same source and Go version
  give the same bytes on any system.
- The workflow uses only actions published by GitHub, each pinned to a commit.

### What is hard, and how it is handled

- **JS/TS:** nothing checks a deleted function at build time. Prune whole files first; inside
  a file delete only names that `surgeon unused` reports and that no string anywhere
  mentions; then load every kept file and run the tests. Packages that are minified, load
  modules by computed names, or have install scripts or native parts are not cut up without
  asking.
- **.NET:** most packages ship compiled code only. Copying means taking the source from the
  repository and commit the package names, which needs the developer's agreement and
  cannot be proven to match the binary. Without a named source the rungs left are replace,
  reimplement, or keep.
- **Rust:** crates with a build script, procedural macros or foreign code are not copied
  without asking. A small crate is copied in as a module, where the compiler reports every
  unused item; a larger one becomes a local path crate.

- **Dart and Flutter:** Flutter builds plugins, fonts and assets into the app without an import, so the
  scan counts such packages as used. Plugins are native code for each platform and usually stay. A code
  generator can go while its generated files stay. A Flutter app keeps about twenty packages that the SDK needs.

### Fixtures without a network

- **npm:** the fixture commits its `node_modules/` folder and a `package-lock.json` whose
  entries look like registry entries. `npm ci` and `npm install` are never run in a fixture.
- **cargo:** the fixture has a `vendor/` folder and a `.cargo/config.toml` that replaces the
  registry with it, so `Cargo.lock` carries the registry source line.
- **nuget:** helper tests use a committed `packages.lock.json` and a small committed stand-in
  for the global packages folder. Fixtures that are built get their packages from a local
  feed that a prepare script creates with `dotnet pack`; the feed and the restored packages
  are not committed.
- **pub:** each fixture has a `pub-cache/` folder in the form of pub's own cache, which `PUB_CACHE` points to.
  `.dart_tool/` holds paths of the computer and is never committed.

### Mobile ecosystems

| | Gradle | Swift Package Manager | CocoaPods |
|---|---|---|---|
| `ecosystem` value | `gradle` | `swiftpm` | `cocoapods` |
| Advisory database name (OSV) | `Maven` | `SwiftURL` | none |
| Project file (detection) | `settings.gradle`, `build.gradle`, or with `.kts` | `Package.swift`, or an Xcode project that names packages | `Podfile` |
| Dependency graph read from | the lock files, with the needs from the descriptions in Gradle's cache | `Package.resolved`, with the needs from each `Package.swift` | `Podfile.lock` |
| Source of a dependency is in | the sources jar, when it is published | `checkouts/` | `Pods/<Name>` |
| Never sent to the advisory service | everything, when a repository is not one of the public ones, except names given with `--public` | everything, except names given with `--public` | everything |
| Reachability | none | files, along the needs of the targets | none |
| Manifest | `thirdparty/manifest.json` | `ThirdParty/manifest.json` | `ThirdParty/manifest.json` |
| Reference file | `references/gradle.md` | `references/swiftpm.md` | `references/cocoapods.md` |
| Fixtures | `testdata/gradle/` | `testdata/swiftpm/` | `testdata/cocoapods/` |

- **Any version.** The helper recognises a file by its shape, never by a version number, and stops when it does
  not know the shape. Tests with invented future versions guard this.
- **It never runs a build file.** A `Package.swift`, a `Podfile` and a Gradle script are programs. They are read as
  text; what cannot be read counts as a dependency in use, so that nothing is lost without a word.
- **Unknown origin is not public.** `--public` takes the names from the developer, for every ecosystem.

## Build order

1. **Fixtures.** The ten test apps. Check: each one builds and its tests pass.
2. **`surgeon scan`.** Check: `go test` in `scripts/go/` compares the JSON for each fixture
   with the expected symbols, license guess, line counts, risk flags and advisories.
3. **`surgeon unused`.** Check: on a fixture with the library copied in, it lists exactly the
   unreferenced types, variables and constants.
4. **`surgeon check`.** Check: against the saved advisories in `app-fixed`, served by a local
   test server, it reports one affected and one not affected, and exits non-zero. The
   dependency guard: on `app-transitive` with an empty `kept` list it names both modules;
   with `toplib` kept it names none.
5. **`SKILL.md` and references.** Check: the skill-reviewer pass, and a read-through against
   this plan.
6. **End-to-end runs on the fixtures.** Expected results:
   - `app-fixed`: the fix for the kept symbol is ported with its test, the manifest records
     the advisory, and the advisory on the pruned symbol is reported as not affected.
   - `app-mit`: dependency gone from `go.mod`, slice under `internal/thirdparty`, license
     kept, notices and manifest written, tests green.
   - `app-gpl`: the skill asks; with the default answer nothing is copied.
   - `app-nolicense`: the skill asks; with the default answer nothing is copied.
   - `app-init`: the `init()` registration survives pruning.
   - `app-untested`: a characterization test is written before any change.
   - `app-transitive`: both modules are gone from `go.mod`; both appear in the manifest.
   - `app-suspicious`: the security check reports the network call and the skill stops to
     ask.
   - `app-vulnerable`: the vulnerable version is not copied as it is; the skill moves to the
     fixed version or asks.
   - `app-weak-reimpl`: the security check flags a reimplementation that lacks the input
     validation, and the pass does not finish until it is added.
   - audit-only mode on `app-mit`: no file of the app changes; the report file is written.
   - after `app-mit` is finished, adding the dependency again makes `surgeon check` fail.
7. **Installer.** `setup.sh`, `setup.ps1`, `VERSION`, `CHANGELOG.md`. Check: the installer
   tests pass against a fake home folder.
8. **One real project.** Run on a real Go app, tune the thresholds, fix what breaks.
9. **README.** Version 0.1.0 is released after this step.
10. **npm, NuGet, cargo**, one after the other: fixtures, helper, reference file, end-to-end runs on the
    fixtures, review.
11. **Ready-made helper.** Build script, release workflow, `--helper` in the installer.
12. **Sample apps.** One small app per new ecosystem with real public packages. Large real projects in
    these ecosystems have not been tried yet.
13. **Release 0.2.0.** Check: the published files, their attestation and the download by the installer.
14. **Large libraries.** The question to the developer, for all ecosystems.
15. **Dart and Flutter:** fixtures, helper, `dart.md`, runs on the fixtures, one sample Dart app and one
    sample Flutter app with real packages. `tools/get-dart.sh` gets a fixed Dart version for the workflow.
16. **Release 0.3.0.** Check: as for 0.2.0.
17. **Gradle, Swift Package Manager, CocoaPods:** for each the fixtures, helper, reference file and runs on the
    fixtures; one sample Android app and one sample iOS app with real packages in `testdata/samples/`.
18. **Release 0.4.0.** Check: as for 0.2.0.

## Defaults chosen without asking (change any of these)

- Copied code lives in `internal/thirdparty/`, not `vendor/`, which Go reserves for
  `go mod vendor`.
- The skill goes through all dependencies in one run, easiest first, one at a time with its
  transitive modules. The developer can limit the run to chosen dependencies.
- Keeping any dependency needs the developer's explicit answer.
- Test-only dependencies are handled the same way, after the ones that ship in the binary.
- The skill's own helper uses the standard library plus `deadcode` from the Go team's
  x/tools. These run on the developer's machine during analysis and never enter the app.
- The skill never commits; it leaves a reviewable diff.

## Out of scope for v1

- A CI mode of the whole skill. Only `surgeon check` (advisories and the dependency guard)
  runs without an agent.
- Sensitivity tiers and a mapping to compliance standards.
- Automatic re-sync of copied code with every new upstream version. Only security fixes are
  looked for, and each one is applied with the developer's review.
- Call-graph analysis written from scratch; `deadcode` is used as it is.

## Known limits

- `deadcode` analyses one platform per run and needs a `main` package or tests as roots. A
  pure library module with thin tests gets a weaker analysis; the skill says so and prunes
  less.
- Reflection and plugin loading can hide uses from static analysis. The test suite is the
  last line of defence, which is why untested call sites get tests first.
- License detection is a guess from file contents. Any doubt goes to the developer.
- The security check is a careful reading plus tools, not a guarantee. Well-hidden malicious
  code or a subtle flaw can pass it; a small slice only makes it easier to find.
- Reimplemented code trades a supply-chain risk for the risk of a new bug. For anything
  security-sensitive the skill asks before choosing that rung.
- The upstream fix check runs only when someone runs it; schedule `surgeon check` in CI to
  make it regular. It finds fixes that have an advisory reliably. Fixes without one show up
  only in the list of upstream changes, which a person has to read.
- A fix that landed in code the slice has changed heavily, or in a large upstream rewrite,
  may not be portable. The skill then reports it and asks rather than forcing a patch.
