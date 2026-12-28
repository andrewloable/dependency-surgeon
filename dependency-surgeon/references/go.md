# Go: commands for each step, and the traps

## Paths

- Copied code lives in `internal/thirdparty/`.
- The manifest is `internal/thirdparty/manifest.json`.

`SKILL.md` says what to do in each step. This file says how to do it for a Go module. The step
numbers are the same.

Conventions:

- Run the commands in the app's root, the folder with `go.mod`, unless a step says otherwise.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make
  it once with `mktemp -d` and delete it at the end of the run.
- `<module path>`, `<import path>` and `<version>` come from the scan record. `<app module>` is
  the first line of `go.mod` without the word `module`.
- The commands are written for a POSIX shell (macOS, Linux, Git Bash). In PowerShell set a
  variable with `$env:GOOS = "linux"` before the command, and use `NUL` for `/dev/null`.
- Always build with `-o /dev/null`. A plain `go build ./...` writes a binary into the app's
  folder when the app has one `main` package.

## Setup

1. `go version`. When `go` is missing, stop and tell the developer.
2. Build the helper once. Run it as a program, not with `go run`, which hides the exit code.

   ```
   (cd <skill>/scripts/go && go build -o <temp>/surgeon .)
   ```

   On Windows name the file `surgeon.exe`. Below, `surgeon` stands for `<temp>/surgeon`.
3. `deadcode` and `govulncheck` must be on the PATH. Both come from the Go team, run only on
   this machine, and never enter the app. When one is missing, ask the developer, then install
   it. This needs network access once:

   ```
   go install golang.org/x/tools/cmd/deadcode@v0.54.0
   go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
   ```

   `go install` puts them in the folder `bin` under `go env GOPATH`.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by
  an earlier run, may be listed.
- **The baseline**, used again in every later step. All three must pass:

  ```
  go build -o /dev/null ./... && go vet ./... && go test ./... -count=1
  ```

- Module count, without the app itself: `go list -m all | tail -n +2 | wc -l`.
- Binary size of each `main` package. List them, then build each and read the file size:

  ```
  go list -f '{{if eq .Name "main"}}{{.ImportPath}}{{end}}' ./...
  go build -o <temp>/bin <import path of the main package> && wc -c < <temp>/bin
  ```

- Permission for lookups. Ask: "May I send the names and versions of your public modules to
  `api.osv.dev` and ask `vuln.go.dev` about them, to find known vulnerabilities?" Without a yes:
  do not run `govulncheck`, and add `--offline` to every `surgeon scan` and `surgeon check`.
- Vulnerabilities, while every module is still visible: `govulncheck ./... > <temp>/vuln.txt`.
  Exit code 3 means it found some; read the file.
- Targets: the `GOOS/GOARCH` pairs the developer names. Default: `go env GOOS GOARCH`.
- When `internal/thirdparty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --dir . > <temp>/scan.json
```

The lookup of advisories sends module paths and versions to the OSV database, never those that
match `GOPRIVATE`. Without the permission from step 1, add `--offline`. `--osv-dir DIR` reads
saved answers from a folder instead of the network.

With more than one target, run it once per target (`GOOS=<os> GOARCH=<arch> surgeon scan ...`)
and combine the records: a module, package or symbol counts when any target has it.

One record per module, also for indirect ones:

| Field | Meaning |
|---|---|
| `module`, `version`, `dir` | path, pinned version, folder with its source |
| `direct` | required by the app itself |
| `used` | part of the build, tests included |
| `test_only` | only tests need it |
| `packages` | packages the app imports itself |
| `packages_in_build` | all its packages in the build |
| `symbols` | exported names the app refers to |
| `lines_total`, `lines_imported`, `lines_reachable` | whole module; packages in the build; functions that can be reached |
| `only_needed_by_this` | modules that leave together with it |
| `license` | see `licenses.md` |
| `flags` | risk flags, see step 4 |
| `advisories` | known problems, with a `status` |

- `lines_reachable: null`: `deadcode` is missing (`deadcode_available` is `false`) or failed
  (`deadcode_error` says why). Use `lines_imported` as the size and say so.
- `advisories: null`: not looked up (offline, private module, or the request failed). This is
  not "no advisories", which is `[]`. Say so.
- Advisory `status`: `affected`, the build reaches the vulnerable code; `not_affected`, it does
  not; `check_by_hand`, the advisory names no functions, read it.
- `symbols` has names used as `pkg.Name`. Methods called on values are not listed.
- `used: false` holds for this platform and these build tags only. Step 6 shows how to confirm
  it before the module is deleted.

## 3. License gate

The license file is `<dir>/<name>` for each name in `license.files`; notice files are in
`license.notice_files`. Everything else is in `licenses.md`.

## 4. Complexity gate

- Size to compare with the threshold in `SKILL.md`: `lines_reachable` of the module, plus
  `lines_reachable` of each module in `only_needed_by_this`.
- Flags that forbid copying without asking: `cgo`, `asm`, `linkname`.
- Flags that call for care. Read the code behind them before you choose a rung:

| Flag | Look for |
|---|---|
| `init` | registration and other effects at load time |
| `reflect`, `plugin` | uses that `deadcode` cannot see |
| `unsafe` | assumptions about memory layout |
| `build_tags` | files for other platforms |
| `embed` | data files that must be copied too |
| `generated` | code whose source is a generator |
| `net`, `exec` | network access and other processes: does the library need them for its purpose? |

`net` is also set for harmless packages such as `net/url`.

## 5. Coverage of the call sites

1. Find the call sites: `grep -rn --include='*.go' '"<import path>"' .` lists the files that
   import it. In them, search for the names in `symbols`.
2. Measure:

   ```
   go test -coverprofile=<temp>/cover.out ./...
   go tool cover -func=<temp>/cover.out
   ```

   When tests in one package exercise another one, add `-coverpkg=./...`.
3. A line of the profile reads `file:startLine.startCol,endLine.endCol statements count`. A
   call site is not covered when the ranges that hold its line all have the count 0.
4. Write a characterization test next to each call site that is not covered. It pins what the
   code does now, wrong input included. Run it against the **original** library: it must pass
   before anything moves.

## 6. Surgery, one dependency at a time

### Rung 1: delete

`go mod tidy`, then check that the module left `go.mod`. `go mod tidy` looks at every platform
and build tag. When the module stays, something still uses it: `go mod why -m <module path>`
shows what, and a `tool` line in `go.mod` also keeps it. Then it is not unused; go on with the
next rung.

### Path A: vendor the slice (rung 4)

1. **Copy.** For each import path in `packages_in_build`, copy the files of its folder, without
   tests, and make them writable (the module cache is read-only). The folder of a package is
   `dir` plus the part of the import path after the module path.

   ```
   mkdir -p internal/thirdparty/<import path>
   find <package folder> -maxdepth 1 -type f ! -name '*_test.go' ! -name 'go.*' ! -name '.*' \
     ! -name '*.md' -exec cp {} internal/thirdparty/<import path>/ \;
   chmod -R u+w internal/thirdparty
   ```

   For the flag `embed`, also copy the files and folders that the `//go:embed` lines name.
2. **License.** Copy every file in `license.files` and `license.notice_files` from `dir` to
   `internal/thirdparty/<module path>/`.
3. **Rewrite imports**, in the app and in all copied code. Do it for each copied import path,
   with both quotes, so that `example.com/lib` does not also change `example.com/library`:

   ```
   grep -rl --include='*.go' --exclude-dir=vendor '"<import path>"' .
   ```

   In each file listed, change `"<import path>"` to
   `"<app module>/internal/thirdparty/<import path>"`. Then `gofmt -l .` must print nothing
   new, and the baseline must pass. `go vet` now also reads the library's code; a report there
   is input for step 7.
4. **Prune in rounds.**
   1. Once per target:

      ```
      GOOS=<os> GOARCH=<arch> deadcode -test -filter '^<app module>/internal/thirdparty/' ./...
      ```

      It prints `file:line:column: unreachable func: Name`. Delete a function, with its
      comment, only when **every** target reports it. Remove imports that are left unused.
   2. `surgeon unused --dir internal/thirdparty/<module path>` lists types, variables and
      constants that nothing refers to. Delete them. Read the initial value of a variable
      first: when it calls a function that has an effect, treat it as load-time code.
   3. Run the baseline.
   4. Repeat until neither command reports anything new. Then delete files without a
      declaration, and packages that nothing imports any more.
5. **Never delete without asking**: `init` functions, registration calls, anything used through
   `reflect`. Leave files that build only for platforms outside the target list as they are.
6. **Transitive modules.** List the outside modules the copied code still needs:

   ```
   go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}{{end}}{{end}}' \
     ./internal/thirdparty/<module path>/... | sort -u
   ```

   Those that are in `only_needed_by_this` get the same treatment, deepest first: license gate,
   copy, rewrite, prune. A module that other dependencies need too stays until its own turn.
7. **Remove the module.**

   ```
   go mod tidy
   go mod edit -dropreplace=<module path>
   ```

   The second command is needed only when `go.mod` has a `replace` line for the module;
   `go mod tidy` leaves such lines. `go mod tidy` may need the network. Then
   `grep -sn '<module path> ' go.mod go.sum` must print nothing, and the baseline must pass.

### Path B: replace with the standard library, or reimplement (rungs 2 and 3)

1. Write the replacement from the documentation (`go doc <import path>.<Name>` shows it) and
   from the characterization tests. See section 7 of `licenses.md`.
2. Change the call sites and remove the import.
3. Remove the module as in item 7 above, and run the baseline.

### Checkpoint and undo

Both are safe only because the tree was clean at preflight: everything that differs from the
index was made by this pass. Tell the developer before the first checkpoint that you use the
index this way.

- Checkpoint, after a pass is verified, checked and recorded: `git add -A`.
- Undo a failed pass, back to the last checkpoint:

  ```
  git restore --worktree -- .
  git clean -fd
  ```

  Never run these when the preflight did not find a clean tree. `git clean` deletes files that
  are not staged. Look at `git status --short` first. When it lists a file that you did not
  make, stop and ask.

## 7. Security check of the derived code

The checklist is in `security-check.md`. The Go side of it:

- Search patterns for area 1:

  ```
  grep -rnE '"net|net\.Dial|os/exec|os\.(Getenv|LookupEnv|Environ|WriteFile|Create|OpenFile|Remove)|syscall|unsafe\.|base64|hex\.Decode|//go:linkname|func init\(|plugin\.Open' internal/thirdparty/<module path>
  ```

- Tools: the static checker `go vet ./...`, and the race detector `go test -race ./...`. The
  race detector needs cgo and a C compiler. When it cannot run here, say so in the report.
- Go weaknesses to read for: slice indexes and type assertions without a check; conversions
  between integer types; `error` results that are ignored; `filepath.Join` with outside input;
  `math/rand` used for secrets; `io.ReadAll` without a limit; maps used from several
  goroutines.

## 8. Record and report

### The manifest

`internal/thirdparty/manifest.json`. Create the folder when nothing was copied. A new file starts as:

```json
{
  "version": 1,
  "skill_version": "<content of the file VERSION>",
  "kept": [],
  "entries": []
}
```

Add one item to `entries` per dependency. For a vendored one take `packages` from

```
surgeon symbols --dir internal/thirdparty/<module path> --import-path <module path>
```

```json
{
  "ecosystem": "go",
  "module": "example.com/parselib",
  "version": "v1.0.0",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-28",
  "path": "internal/thirdparty/example.com/parselib",
  "packages": [{"path": "example.com/parselib", "symbols": ["ParseSize"]}],
  "security_findings": [],
  "applied_fixes": []
}
```

For a dependency that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or
folder of the replacement, and `packages` is `[]`. When the file exists, add items to its lists,
leave the other items as they are, and update `skill_version`.

A dependency that stays gets an item in `kept`. It covers the modules that only it needs:

```json
{"ecosystem": "go", "module": "example.com/bigcrypto", "reason": "security-sensitive, fixed often", "date": "2026-12-28"}
```

Then run `surgeon check`. It must accept the manifest, and `unlisted` must hold only
dependencies that are not decided yet.

### Numbers for the report

- Modules: the command of step 1 again.
- Third-party lines before: the sum of `lines_total` of the modules with `used: true` in the
  first scan. After: the same sum from a new scan, plus the copied code:
  `find internal/thirdparty -name '*.go' -exec cat {} + | wc -l`.
- Binary sizes: the commands of step 1 again.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| The lockfile is committed | `git ls-files --error-unmatch go.sum` | it fails. An app without downloaded modules has no `go.sum`; then this does not apply. |
| Downloaded modules match it | `go mod verify` | it fails |
| The build does not change `go.mod` | `go build -mod=readonly -o /dev/null ./...` | it fails |
| Checksum verification is on | `go env -json GOFLAGS GOSUMDB GONOSUMDB GONOSUMCHECK GOINSECURE GOPROXY` | `GOSUMDB` is `off`; `GOINSECURE` is not empty; `GONOSUMDB` covers public modules; `GOFLAGS` has `-mod=mod` |
| Nothing in the project turns it off | `git grep -n -e GOSUMDB -e GONOSUM -e GOINSECURE -e GOFLAGS -e '-mod=mod' -- ':!*.md'` | a CI file or script sets one of these values |
| CI runs the checks | read the CI files | one of the four lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge'` | an update bot merges by itself |

The four lines for CI, as plain shell lines:

```
go mod verify
go build -mod=readonly ./...
govulncheck ./...
<path>/surgeon check
```

`surgeon` is built in CI from the copy of the skill in the project, as in Setup. Ask the
developer before you edit a CI file.

### The report

Write it to `dependency-surgeon-report.md` in the app's root, after the template in `SKILL.md`.

## 9. Upstream fix check

```
surgeon check
```

Run it in the app's root. When the manifest is not in the usual place, name it with
`--manifest` and the app's root with `--dir`.

| Exit code | Meaning |
|---|---|
| 0 | nothing found |
| 1 | an advisory affects copied code, or an unlisted module is in use |
| 2 | the check could not run. This is not a clean result: fix the cause and run it again |

A check by hand does not change the exit code. Read `check_by_hand` also when it is 0.

| Advisory status | What to do |
|---|---|
| `affected` | a kept function is vulnerable: port the fix |
| `check_by_hand` | read the advisory and compare it with the code; for a reimplementation, see whether it repeats the mistake |
| `not_affected` | the vulnerable code was pruned away: mention it in the report |
| `fixed_locally` | the fix was ported earlier: nothing to do |

An entry with `skipped` was not looked up. Say so in the report. With `--offline` that is every
entry, and only the dependency guard has run.

**The dependency guard.** `unlisted` holds third-party modules the app uses that no `kept` item
covers. Each is removed again, or the developer decides to keep it and it gets a `kept` item
with a reason. `kept_unused` holds `kept` items that are no longer in the build: offer to delete
them. The guard sees the current platform; with more targets, set `GOOS` and `GOARCH` and run it
for each.

**Get the sources** of the copied version and of the fixed one. `fixed` in the advisory has no
leading `v`. Run this in `<temp>`, so that the app's files do not change; `Dir` in the output is
the folder:

```
go mod download -json <module path>@<version>
go mod download -json <module path>@v<fixed>
```

**Compare** the two, one kept package folder at a time, and look only at functions that were
kept: `diff -ru <old Dir>/<package> <new Dir>/<package>`.

**Silent fixes**, when the developer asks for them: in `<temp>`,
`go list -m -versions <module path>` lists the versions. Download the last one, compare it with
the recorded version in the same way, and list the changes to kept functions.

**Port** the fix by hand:

1. When upstream added a test for the fix, copy that test first. It must fail. When it does not
   compile, add only the declarations it needs, so that it fails because of the vulnerability.
   Leave out tests of functions that were pruned.
2. Make the change in the copied code. The test must pass.
3. Do the security check of step 7 on the change, and show the developer the diff.
4. Run the baseline.
5. Add an item to `applied_fixes` of the entry, then run `surgeon check` again:

   ```json
   {"advisory": "GO-9999-0001", "from_version": "v1.0.1", "date": "2026-12-28"}
   ```

## Audit only

Run in audit mode: Setup, step 1, the scan of step 2, the coverage commands of step 5, and
`surgeon check` when a manifest exists. None of them changes a file of the app, as long as
builds use `-o /dev/null` and every output file goes to `<temp>`. Write no tests: list the call
sites without coverage. The only file written is the report.

## Pitfalls

**`init` and registration.** Database drivers, image formats and codecs register themselves in
`init` when the package is imported, often with a blank import (`_ "..."`). Nothing calls them
by name. Removing one compiles and fails at run time.

**Build tags and platform files.** `deadcode` and the scan see one platform and one set of tags
per run. Code that looks dead here can be alive elsewhere.

**`reflect` and plugins** can call code that no tool sees. Keep what they may reach, and rely on
tests.

**cgo and assembly.** They need a C compiler or per-processor files, and cannot be reviewed like
Go code. Ask before copying.

**`//go:linkname`** ties code to private parts of the Go runtime or of another package. It breaks
when the import path or the Go version changes. Ask before copying.

**`//go:embed`** needs its data files next to the code. A missing file fails the build.

**Generated code.** Copy the output, not the generator. Note the generator in the report.

**`internal` packages of the library** are copied and rewritten like the others. They stay
importable, because the copied parent folder is the same.

**The Go version of the library.** Copied code is compiled with the `go` line of the app. Before
`go 1.22` a loop variable was shared by all rounds of the loop. When the library's `go.mod` says
less than 1.22 and the app's says 1.22 or more, or the reverse, read the loops whose variable is
captured by a function or whose address is taken. When the library needs a newer Go than the app
declares, ask before raising the app's `go` line.

**The `vendor` folder** is reserved for `go mod vendor`; copies go to `internal/thirdparty`. When
the app has a `vendor` folder, run `go mod vendor` after every `go mod tidy`, or the build stops
with "inconsistent vendoring".

**Replaced modules.** A `replace` line makes the build use other code than `module` and `version`
say. The scan's `dir` is the code really used, but advisories are looked up for the original
path and version. Tell the developer.

**A module without a `main` package and without tests** gives `deadcode` no starting point. It
fails with "no main packages". Prune less, and say so in the report.
