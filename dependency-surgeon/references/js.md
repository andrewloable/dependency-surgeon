# JavaScript and TypeScript: commands for each step, and the traps

## Paths

- Copied code lives in `src/thirdparty/<package>/` when the app has a `src` folder, otherwise in
  `thirdparty/<package>/`. Below, `<copied>` is the folder of one package.
- The manifest is `thirdparty/manifest.json`, in the app's root in both cases.
- Pass `--ecosystem npm` to every `surgeon` command.

`SKILL.md` says what to do in each step. This file says how to do it for an app that uses npm. The
step numbers are the same.

What is different from a compiled language:

- **Nothing catches a deleted function before it is called.** Remove whole files first, then names
  that `surgeon unused` reports, then load every kept file and run the tests.
- **Installing a package can run its code.** Every command below that installs or removes carries
  `--ignore-scripts`.
- A package is CommonJS or an ES module, and so is the app. Copied files take the app's kind.
- Development tools (linters, test runners, the TypeScript compiler) are dependencies too. They can
  rarely be removed. The developer decides, and the ones that stay go on the `kept` list.

Conventions:

- Run the commands in the app's root, the folder with `package.json`, unless a step says otherwise.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make
  it once with `mktemp -d` and delete it at the end of the run.
- `<name>` and `<version>` come from the scan record; the name of a scoped package includes the
  scope (`@scope/name`).
- `<npm options>` stands for `--ignore-scripts --no-audit --no-fund --no-update-notifier`. The first
  keeps package code from running; the others keep npm from contacting the network on its own.
- The commands are written for a POSIX shell (macOS, Linux, Git Bash).

The commands are those of a recent npm and Node. When the installed one does not know a command or an
option, use the form beside it here:

| When this is not known | Use |
|---|---|
| `npm ls --all` | `npm ls`, which then lists everything |
| `npm pkg set` | write the line into `package.json` by hand |
| `npm ci` | `npm install --ignore-scripts`, then `git diff --exit-code package-lock.json` |
| `npm pack --pack-destination <temp>` | the same command without the option, run in `<temp>` |
| `npm audit`, `npm audit signatures` | leave it out and write "not checked" in the report |
| `node --test`, or its coverage option | the project's own test runner; without one, read the tests |

Only npm is supported. When the app has `yarn.lock` or `pnpm-lock.yaml` and no `package-lock.json`,
say so and stop.

## Setup

1. `node --version` and `npm --version`. When one is missing, stop and tell the developer.
2. Get the helper program `surgeon`: see `references/helper.md`.
3. No other tool is needed.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by
  an earlier run, may be listed.
- The installed packages match the lockfile: `npm ls --all` ends with exit code 0. When it does not,
  stop and let the developer run their own install.
- **The baseline**, used again in every later step: `npm test --no-update-notifier`. When
  `package.json` has no `test` script, `node --test`. Add the project's own type check, lint and
  build scripts when `package.json` has them. All must pass.
- Package count, without the app itself: `npm ls --all --parseable | tail -n +2 | wc -l`.
- Size: when the project has a build script that makes a bundle, the size of its output. Otherwise
  "no program is built".
- Permission for lookups. Ask: "May I send the names and versions of your public packages to
  `api.osv.dev` and to the npm registry's audit service, to find known vulnerabilities?" Without a
  yes: do not run `npm audit`, and add `--offline` to every `surgeon scan` and `surgeon check`.
- Vulnerabilities, while every package is still installed (network):
  `npm audit --json > <temp>/audit.json`. Exit code 1 means it found some; read the file.
- When `thirdparty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --ecosystem npm --dir . > <temp>/scan.json
```

It reads `package-lock.json` and the files in `node_modules`, and runs neither `npm` nor `node`.
The lookup of advisories sends names and versions to the OSV database, never those of packages that
do not come from `registry.npmjs.org`. Without the permission from step 1, add `--offline`.

`package-lock.json` has one of two forms, and the scan reads both: a flat list `packages`, or a tree of
`dependencies`, as older versions of npm write it. The tree does not name peer dependencies and commands.
The scan takes them from `node_modules`, and stops when a package that is not optional is missing there. An
install script that only the registry knows about has no flag `install_scripts` with this form. Do not
change the form of the file on your own; when the developer wants the newer one, a newer npm writes it with
`npm install --package-lock-only --ignore-scripts` (network).

One record per package and version. The fields are those in `go.md`, "Scan". What differs:

| Field | Meaning here |
|---|---|
| `direct` | named in the app's `package.json` |
| `used` | imported by the app, run from a script, named in a configuration file, or needed by a used package |
| `test_only` | a development dependency |
| `packages`, `packages_in_build` | the import texts in the app's source, such as `@example/strkit/slug` |
| `symbols` | `<import text>.<name>`; `*` stands for the module as a whole |
| `lines_reachable` | the lines of all files that the imports lead to. It counts whole files, not functions |
| `advisories` | `status` is `affected` when the package is used at all: npm advisories name no functions |

- `reachability` is `files`. `deadcode_available` is always `false` here; ignore it.
- `lines_reachable` equals `lines_total` when an import could not be followed. That is the safe
  answer, not a measured one.
- `used: false` is a hint. Confirm it before you delete anything: search the project for the package
  name, also in `package.json` itself and in file kinds the scan does not read (`.vue`, `.svelte`,
  `.html`, `.md`):

  ```
  git grep -nF '<name>' -- ':!package-lock.json' ':!*node_modules/*'
  ```

- `license: unknown` with 0 lines: the package is in the lockfile but not installed, usually because
  it is for another platform.

## 3. License gate

The license is the `license` field of the package's `package.json`; the files are
`<dir>/<name>` for each name in `license.files`. `spdx` is the field. `multiple` means that the field
and the files disagree. `UNLICENSED` means that no license is granted; it is not the `Unlicense`.
Everything else is in `licenses.md`.

## 4. Complexity gate

- Size to compare with the threshold in `SKILL.md`: `lines_reachable` of the package, plus
  `lines_reachable` of each package in `only_needed_by_this`.
- Flags that forbid copying without asking: `native`, `minified`, `dynamic_require`, `eval`.
- `install_scripts`: always show the developer what the script does, whatever happens to the
  package.
- `types_only` packages go together with the package they describe.
- Flags that call for care. Read the code behind them before you choose a rung:

| Flag | Look for |
|---|---|
| `net`, `exec` | network access and other processes: does the package need them for its purpose? |
| `fs`, `env` | which files and which variables |
| `wasm` | compiled code that nobody can read |
| `bin` | a command used in a script or in CI |

To move to a fixed version before copying (network; ask first):
`npm install <name>@<fixed version> <npm options>`, then the baseline and a new scan.

For rung 2, Node itself now does what many small packages were written for. Check first which Node
versions the app supports (`engines` in `package.json`, the CI files):

| Need | Built in | Since Node |
|---|---|---|
| parse command-line arguments | `util.parseArgs` | 18.3 |
| run tests | `node:test` | 20 |
| HTTP requests | `fetch` | 18 |
| deep copy | `structuredClone` | 17 |
| random ids | `crypto.randomUUID` | 14.17 |
| delete or create folders with their content | `fs.rm` and `fs.mkdir` with `recursive: true` | 14.14, 10.12 |
| read a `.env` file | `node --env-file` | 20.6 |
| coloured text | `util.styleText` | 20.12 |
| pad, flatten, group | `padStart`, `flat`, `Object.groupBy` | 8, 11, 21 |

An app that runs in a browser needs the same check against its browsers.

## 5. Coverage of the call sites

1. Find the call sites: `git grep -nF "<import text>"` lists the files that import the package. In
   them, search for the names in `symbols`.
2. Measure. With Node's own test runner, add `--experimental-test-coverage` to the command of the
   `test` script:

   ```
   node --test --experimental-test-coverage
   ```

   The table at the end has one row per file: the share of lines, branches and functions that ran,
   and in the last column the numbers of the lines that did not. A file that is not in the table was
   never loaded. With another test runner, use that runner's own coverage option.
3. Write a characterization test next to each call site that is not covered. It pins what the
   code does now, wrong input included. Run it against the **original** package: it must pass
   before anything moves.

## 6. Surgery, one dependency at a time

### Rung 1: delete

```
npm uninstall <name> --offline <npm options>
```

The package, and the packages only it needed, must be gone:
`grep -nE '"(node_modules/)?<name>": \{' package-lock.json` prints nothing. In the tree form of the file a line
can also be a copy that is nested in another package, which stays. When npm says it needs the network (`ENOTCACHED`), ask the
developer, then run it without `--offline`.

### Path A: vendor the slice (rung 4)

1. **List the files.** The entry file of each import text is in the package's `package.json`: under
   `exports` (`"."` for the package itself, `"./slug"` for `<name>/slug`), otherwise `main`, otherwise
   `index.js`. From there follow every import that starts with `.`. The line count must agree with
   `lines_imported` in the scan record.
2. **Copy** those files to `<copied>`, with their paths inside the package. Copy the license and
   notice files too. In a TypeScript app also copy the `.d.ts` file next to each copied file.

   ```
   mkdir -p <copied>/<sub-folder> && cp node_modules/<name>/<file> <copied>/<file>
   ```

   When the entry file only passes on other files (`export * from`, `...require()`), you can leave
   it out and import those files directly.
3. **Module kind.** Compare `"type"` in the package's `package.json` with the app's; without it, both
   are CommonJS. When they differ, rename the copied files to `.cjs` (CommonJS in an ES module app)
   or `.mjs` (the reverse) and correct the imports between them. CommonJS code can load an ES module
   only in newer Node versions: when that is needed, ask.
4. **Change the imports** in the app from the package name to the relative path of the copied file.
   Run the baseline.
5. **Packages the copied code itself imports.** They were installed for the package; now the app
   needs them by its own name, until they are copied too. Add each with its exact version, before
   the package is removed:

   ```
   npm pkg set "dependencies.<other>=<version>"
   npm install --package-lock-only --offline <npm options>
   ```

   Then give each the same treatment, deepest first: license gate, copy, imports, prune.
6. **Prune in rounds.**
   1. Delete copied files that no kept file imports.
   2. `surgeon unused --ecosystem npm --dir <copied>` lists functions, classes and constants whose
      name is mentioned nowhere else. It counts words, also inside strings, so it misses some and
      rarely reports a wrong one. Delete each, with its name in the export list, and imports that
      are left unused.
   3. For each changed file `node --check <file>`. Then load each kept file, a CommonJS file with
      the first line, an ES module with the second:

      ```
      node -e "require('./<copied>/<file>')"
      node --input-type=module -e "await import('./<copied>/<file>')"
      ```

   4. Run the baseline.
   5. Repeat until nothing more is reported.
7. **Never delete without asking**: statements at the top level of a file that are not declarations.
   They run when the file is loaded: registrations, changes to global objects. Nor anything in a
   package with the flag `dynamic_require` or `eval`.
8. **Remove the package** as in rung 1. The name must be gone from `package.json` and from
   `package-lock.json`. Remove its `@types/` package in the same way. Run the baseline.

### Path B: replace with the standard library, or reimplement (rungs 2 and 3)

1. Write the replacement from the package's README and type declarations, and from the
   characterization tests. See section 7 of `licenses.md`.
2. Change the call sites and remove the import.
3. Remove the package as in item 8 above, and run the baseline.

### Checkpoint and undo

As in `go.md`, "Checkpoint and undo": `git add -A` after a pass; to undo a failed one,
`git restore --worktree -- .` and `git clean -fd`, with the same warnings. When `node_modules` is
not committed, git does not bring a removed package back: after an undo let the developer run
`npm ci --ignore-scripts` (network).

## 7. Security check of the derived code

The checklist is in `security-check.md`. The JavaScript side of it:

- Search patterns for area 1:

  ```
  grep -rnE "(require|import)\(([^'\"]|[^)]*\+)|eval\(|Function\(|child_process|worker_threads|['\"](node:)?(https?|http2|net|tls|dgram|dns|vm)['\"]|fetch\(|XMLHttpRequest|WebSocket|process\.env|writeFile|appendFile|createWriteStream|unlink|rmSync|\.rm\(|base64|atob\(|fromCharCode|['\"]hex['\"]|[A-Za-z0-9+/=]{120,}" <copied>
  ```

- Tools: `node --check <file>` for each file, and the project's own type check and lint when it has
  them.
- JavaScript weaknesses to read for: keys from outside written into objects (`__proto__`,
  `constructor`); regular expressions with nested repetition on outside input, which can take
  exponential time; `path.join` with outside input; `==` where the types can differ; promises whose
  rejection nobody handles; `Math.random` for secrets.

## 8. Record and report

### The manifest

`thirdparty/manifest.json`. Create the folder when it does not exist. A new file starts as:

```json
{
  "version": 1,
  "skill_version": "<content of the file VERSION>",
  "kept": [],
  "entries": []
}
```

Add one item to `entries` per dependency. `packages` has one item per copied file, with an empty
`symbols` list, because npm advisories name no functions:

```json
{
  "ecosystem": "npm",
  "module": "parselib",
  "version": "1.0.0",
  "origin": "public",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-28",
  "path": "src/thirdparty/parselib",
  "packages": [{"path": "parselib/index.js", "symbols": []}],
  "security_findings": [],
  "applied_fixes": []
}
```

`origin` is `public` when `resolved` of the package in `package-lock.json`, as it was before the
removal, starts with `https://registry.npmjs.org/`; otherwise it is `private`. In the tree form an address can be in
`version` instead of `resolved`; the same rule holds for it. A private name is never
sent anywhere. Without the field an online
`surgeon check` cannot look the entry up, and ends with exit code 2.

For a dependency that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or
folder of the replacement, and `packages` is `[]`. When the file exists, add items to its lists,
leave the other items as they are, and update `skill_version`.

A dependency that stays gets an item in `kept`. It covers the packages that only it needs:

```json
{"ecosystem": "npm", "module": "typescript", "reason": "compiler, runs only on developer machines", "date": "2026-12-28"}
```

Then run `surgeon check --ecosystem npm`. It must accept the manifest, and `unlisted` must hold only
dependencies that are not decided yet.

### Numbers for the report

- Packages: the command of step 1 again.
- Third-party lines before: the sum of `lines_total` of the packages with `used: true` in the first
  scan. After: the same sum from a new scan, plus the copied code:
  `find <copied-code folder> -name '*.*[jt]s*' ! -name '*.json' -type f -exec cat {} + | wc -l`.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| The lockfile is committed | `git ls-files --error-unmatch package-lock.json` | it fails |
| CI installs strictly from it | `git grep -nE -e 'npm ci' -e 'npm i(nstall)?\b' -- ':!*.md' ':!*node_modules/*'` | a CI file or script has `npm install`, or `npm ci` without `--ignore-scripts` |
| Install scripts are off | `npm config get ignore-scripts` | it prints `false`: propose `ignore-scripts=true` in the project's `.npmrc`, and name the packages with the flag `install_scripts` that need theirs |
| The registry is the expected one | `npm config get registry` | it is not `https://registry.npmjs.org/` or the company's own `https` address |
| Every package comes from a registry | `grep -nE -e '"git[+:]' -e '"github:' -e '"file:' -e '"https?:' package.json` | a line inside a dependency list: one given as a git address, a file path or a web address |
| CI runs the checks | read the CI files | one of the four lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge' -- ':!*node_modules/*'` | an update bot merges by itself |

The four lines for CI, as plain shell lines. `npm audit` uses the network:

```
npm ci --ignore-scripts
npm audit signatures
npm audit
<path>/surgeon check --ecosystem npm
```

An npm that is too old stops with `EEXPIREDSIGNATUREKEY`: that is about npm, not about the package.
To run `npm audit signatures` or `npm audit` here, ask first. Ask the developer also before you edit
a CI file or `.npmrc`.

### The report

Write it to `dependency-surgeon-report.md` in the app's root, after the template in `SKILL.md`.

## 9. Upstream fix check

```
surgeon check --ecosystem npm
```

The exit codes and the options are those in `go.md`, "Upstream fix check". The dependency guard reads
only `package.json` and `package-lock.json`, so it works in CI before anything is installed. With the tree
form of the lockfile it can stop with "does not say what needs" a package: then run it after the install.

Every advisory on copied or rewritten code is `check_by_hand`, because npm advisories name no
functions. The exit code does not change for them: always look at the number in `check_by_hand`. Read
each advisory, find the code it is about, and decide from the kept files:

- the vulnerable code was not copied, or was pruned away: say so in the report;
- it was kept: port the fix.

**Get the sources** of the copied version and of the fixed one (network; ask first). `npm pack` only
downloads the archive and runs no script of the package:

```
npm pack <name>@<version> --pack-destination <temp> <npm options>
mkdir <temp>/old && tar -xzf <temp>/<archive>.tgz -C <temp>/old
```

The files are in the folder `package` of the archive. Do the same for the fixed version, then
compare each kept file: `diff -u <temp>/old/package/<file> <temp>/new/package/<file>`.

**Silent fixes**, when the developer asks for them: `npm view <name> versions` lists the versions
(network). Compare the last one in the same way, and list the changes to kept code.

**Port** the fix as in `go.md`: the upstream test first, then the change, the security check, the
baseline, and an item in `applied_fixes`:

```json
{"advisory": "GHSA-0000-0000-0001", "from_version": "1.0.1", "date": "2026-12-28"}
```

## Audit only

Run in audit mode: Setup, step 1, the scan of step 2, the coverage command of step 5, and
`surgeon check --ecosystem npm` when a manifest exists. None of them changes a file of the app, as
long as every output file goes to `<temp>`. Look at `git status --short` afterwards: the project's
own build or test scripts may write files; tell the developer when they do. Write no tests: list the
call sites without coverage. The only file written is the report.

## Pitfalls

**CommonJS against ES modules.** `require` of an ES module, and a named import from CommonJS code,
can fail only when they run. After a change of kind load every kept file.

**Imports only for their effect.** `import 'x'` and a bare `require('x')` have no names, and the code
behind them runs when it is loaded: polyfills, registrations. Removing one breaks nothing until the
effect is missed.

**The `exports` map.** One import text can lead to different files, by condition (`import`,
`require`, `node`, `browser`). The scan follows `import` first. When the app uses `require`, check
which file it really gets, and copy that one:
`node -p "require.resolve('<import text>')"`.

**Peer and optional dependencies.** A peer dependency is used by a package but installed for the app.
An optional one may be missing on this machine and present on another.

**Install scripts that download.** Some packages hold only a script that fetches a program. With
`--ignore-scripts` they are installed but do not work. What they fetch is in no lockfile. Tell the
developer.

**Minified or bundled packages.** The readable source is somewhere else. Taking it from there needs
the developer's agreement, and nothing proves that it matches the published file.

**`@types` packages** hold no code that runs. They leave together with the package they describe.

**Path aliases.** Bundlers and TypeScript can give a folder a name such as `@/util`. The scan does not
take it for a package. An alias can also point an import at another package: read `paths` in
`tsconfig.json` and the alias settings of the bundler.

**`dist` in `.gitignore`.** Many packages have their source in `dist`, and many apps tell git to
ignore that name. Copied files would then be missing from the commit. After the checkpoint
`git status --short --ignored <copied>` must list no line with `!!`. When it does, copy the files
without the `dist` folder and correct the imports between them.

**Workspaces.** One lockfile at the top serves all packages of the repository. Run the commands
there. The workspaces are part of the app, not third-party.

**The `browser` field** gives bundlers other files than Node gets. For an app that runs in a browser,
copy the files the bundler takes.
