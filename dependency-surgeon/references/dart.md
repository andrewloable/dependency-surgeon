# Dart and Flutter: commands for each step, and the traps

## Paths

- Copied code: `lib/src/thirdparty/<package>/` in the app. Below, `<copied>` is that folder of one package.
- The manifest is `thirdparty/manifest.json` in the app's root, the folder with `pubspec.yaml`.
- Pass `--ecosystem pub` to every `surgeon` command. A Flutter project can have a `package.json` or a
  `Cargo.toml` too.

`SKILL.md` says what to do in each step. This file says how to do it for an app that uses pub. The
step numbers are the same.

What is different from Go:

- **Whole files, then declarations.** The scan follows imports from file to file. `dart analyze` finds
  most wrong cuts, but it is silent about public code that nobody uses; `surgeon unused` lists that.
- **Flutter apps have packages that no source file imports**: plugins, icon fonts, code generators.
- **Plugins are native code** for each platform. Expect to keep them.
- Dart advisories name no functions. Step 9 is always a comparison by hand.

Conventions:

- Run the commands in the app's root unless a step says otherwise.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make
  it once with `mktemp -d` and delete it at the end of the run.
- In a Flutter app write `flutter pub` for `dart pub` and `flutter test` for `dart test`. `dart analyze`
  and `dart run` stay as they are.
- `<dir>` is the field `dir` of the scan record: the folder of the package in pub's cache. Never change
  a file there; all projects on the machine share it.
- The commands are written for a POSIX shell (macOS, Linux, Git Bash).
- `--offline` keeps pub off the network.
- The commands are those of a recent Dart. When the installed one does not know a command or an option, use
  the form beside it here:

| When this is not known | Use |
|---|---|
| `dart pub`, `dart analyze`, `dart test` | `pub`, `dartanalyzer .`, `pub run test` |
| `dart pub get --enforce-lockfile` | `dart pub get`, then `git diff --exit-code pubspec.lock`: a difference counts as a failure |
| `dart pub add`, `dart pub remove` | change the line in `pubspec.yaml` by hand, then `dart pub get --offline` |
| `dev:` before a name in `dart pub add` | the option `--dev` |
| `dart pub unpack` | `dart pub cache add <package> --version <version>`; the folder is then in pub's cache |
| `dart compile exe` | `dart2native`; without it write "not checked" |

## Setup

1. `dart --version`, or `flutter --version` when `pubspec.yaml` has `sdk: flutter`. When it is missing,
   stop and tell the developer.
2. Get the helper program `surgeon`: see `references/helper.md`.
3. `dart pub get --offline --enforce-lockfile`. It writes `.dart_tool`, which the helper reads. When it
   fails because a package is not on this machine, ask the developer, then run it without `--offline`
   (network). When it fails because `pubspec.lock` would change, stop and tell the developer.
4. A `pubspec.yaml` with `workspace:` or `resolution: workspace` belongs to a pub workspace. The helper
   does not support these: say so and stop.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by
  an earlier run, may be listed. `.dart_tool` and `build` must be ignored by git; ask before you add
  them to `.gitignore`.
- `git ls-files --error-unmatch pubspec.lock`. When it fails, the lock file is not committed. Ask whether
  you may add it: without it nobody knows which versions are shipped.
- **The baseline**, used again in every later step:

  ```
  dart pub get --offline --enforce-lockfile
  dart analyze
  dart test
  ```

  `dart analyze` ends with 0, 2 for warnings or 3 for errors. There must be no errors. Record the warnings
  and notes that are there now, and accept no new ones; do not ask the developer to fix the old ones.
  Without a `test` folder, use the check the app has.
- Package count: `grep -cE '^    source: "?(hosted|git)' pubspec.lock`. Packages of the SDK and packages
  referred to by folder do not count.
- Program size: `dart compile exe <file in bin> -o <temp>/app`, then its size. For Flutter build what the
  developer ships, such as `flutter build apk`; when that cannot run on this machine, write "not checked".
- Platforms: ask which ones are shipped. It decides which conditional imports and plugins matter.
- Permission for lookups. Ask: "May I send the names and versions of your public packages to
  `api.osv.dev`, to find known vulnerabilities?" Without a yes, add `--offline` to every
  `surgeon scan` and `surgeon check`.
- When `thirdparty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --ecosystem pub --dir . > <temp>/scan.json
```

It reads `pubspec.lock`, `.dart_tool` and the source, and runs nothing. When `.dart_tool` has no
`package_graph.json`, because this version of Dart does not write it, the scan takes the needs of each package
from its `pubspec.yaml` in pub's cache. It stops when it cannot read one. The lookup of advisories sends
names and versions to the OSV database, never those of packages that do not come from pub.dev. Without
the permission from step 1, add `--offline`.

One record per package. The fields are those in `go.md`, "Scan". What differs:

| Field | Meaning here |
|---|---|
| `direct` | named in `pubspec.yaml` of the app, or needed by a package the app refers to by folder |
| `used` | imported by the project, needed by a used package, named in a settings file, or built in without an import (plugin, icon font, assets, build hook) |
| `test_only` | only `dev_dependencies` lead to it |
| `packages` | the import addresses in the project's source |
| `symbols` | only names behind `show`; empty does not mean unused |
| `lines_reachable` | lines of the files that the imports lead to. All files when another package needs it, or when an address cannot be followed |
| `only_needed_by_this` | the packages that leave with it |

- `used: true` with empty `packages` for a direct package: either a tool or the build uses it, or only
  another package needs it. In the second case its line in `pubspec.yaml` can go, and the package stays.
- The SDK's own packages (`flutter`, `flutter_test`, `sky_engine`) are not listed. What they need from
  pub.dev is listed; it leaves only when the SDK does.
- `reachability` is `files`. `deadcode_available` is `false`; ignore it.
- The flag `not_restored`: go back to Setup, point 3.

## 3. License gate

The text is in `<dir>/<name>` for each name in `license.files`. `pubspec.yaml` has no field for the
license, so read the file.

A Flutter app can show the licenses of its packages (`showLicensePage`). It collects them from the
packages. Copied code is not in that list any more: add its license with `LicenseRegistry.addLicense`.

Everything else is in `licenses.md`.

## 4. Complexity gate

- Size for the vendoring limit: `lines_reachable`, plus that of each package that must be copied too.
- Size for a large library: `lines_total` of the package, plus that of each package in
  `only_needed_by_this`. Generated tables count too; say so when they are most of it.
- Many packages have one file that exports all others. An import of it makes `lines_reachable` the whole
  package. When the app uses only a few names, find the files that declare them, follow the imports from
  there, and tell the developer both numbers when you ask. Copying then starts at those files.
- Flags that forbid copying without asking:

| Flag | Meaning |
|---|---|
| `plugin` | a Flutter plugin. It needs code for each platform, and Flutter registers it by its package. Keeping it is the usual answer |
| `native` | source or libraries in another language |
| `build_hook` | `hook/build.dart` runs during every build |
| `builder` | a code generator, see Pitfalls |
| `ffi` | calls native libraries |
| `mirrors` | reflection; does not work in compiled programs |

- Flags that call for care:

| Flag | Look for |
|---|---|
| `net`, `exec` | network access and other processes: does the package need them for its purpose? |
| `fs`, `env` | which files and which variables, and why |
| `assets` | fonts, pictures or other files that must be copied and declared too |
| `generated` | files that a generator wrote; copy them, do not run the generator |
| `conditional_import` | other files for other platforms; copy those for every shipped platform |

To move to a fixed version before copying (network; ask first): `dart pub add <package>:<fixed version>`,
with `dev:` before the name of a dev dependency. `dart pub upgrade <package>` says nothing when `pubspec.yaml`
asks for an exact version, and changes nothing. Then the baseline and a new scan: `version` must be the
fixed one. Check with `git diff pubspec.lock` that no other package moved without need.

For rung 2, Dart itself now does what many small packages were written for:

| Need | Built in |
|---|---|
| first or last element, or null | `firstOrNull`, `lastOrNull`, `elementAtOrNull`; with a condition `where(f).firstOrNull` |
| element with its position | `list.indexed` |
| leave out nulls | `nonNulls` |
| several values in one, compared by value | records: `(a, b)` |
| hash of several fields | `Object.hash`, `Object.hashAll` |
| enum value by name | `MyEnum.values.byName(s)` |
| JSON, UTF-8, Base64 | `dart:convert` |
| random ID | `Random.secure()` with a few lines of own code |
| delay, repeat, debounce | `Timer` of `dart:async` |
| requests on servers, desktop and phones, not on the web | `HttpClient` of `dart:io` |
| compare lists, sets, maps (Flutter) | `listEquals`, `setEquals`, `mapEquals` of `foundation.dart` |
| `@immutable`, `@protected`, `@visibleForTesting` (Flutter) | `foundation.dart` |
| user-visible characters of a text (Flutter) | `text.characters`, through `widgets.dart` |
| pass state down (Flutter) | `InheritedWidget`, `ValueNotifier`, `ListenableBuilder` |

It has no dates in other languages, no YAML and no cryptography.

## 5. Coverage of the call sites

1. **The trial check** finds the call sites, and proves that a package is unused. Start from a state that
   is staged or committed (see "Checkpoint and undo"):

   ```
   dart pub remove <package> --offline
   dart analyze
   ```

   Each `uri_does_not_exist` is an import, and the errors after it are the uses. An error is not the only
   sign: also run the baseline, and for a Flutter app the build. Then undo:

   ```
   git restore --worktree -- .
   dart pub get --offline --enforce-lockfile
   ```

2. Measure: `dart test --coverage-path=<temp>/lcov.info`, in Flutter
   `flutter test --coverage --coverage-path=<temp>/lcov.info`. A line `DA:<line>,0` is not covered. When
   this version of `dart test` does not know the option, read the tests; install nothing without asking.
3. Write a characterization test for each call site that is not covered. It pins what the code does
   now, wrong input included. Run it against the **original** package: it must pass before anything moves.
   For a widget use a widget test.

## 6. Surgery, one dependency at a time

### Rung 1: delete

Only after a trial check without errors. For a package with the flag `assets` or `plugin`, "nothing
imports it" proves nothing; see Pitfalls.

```
dart pub remove <package> --offline
grep -n '^  <package>:' pubspec.lock
git diff pubspec.lock
```

`grep` must print nothing, unless another package needs it: `dart pub deps --style=list` shows which. The
diff must only remove packages. When a version changed, undo and ask. Run the baseline. Remove what only
this package read: its settings file, or its section in `pubspec.yaml`.

### Path A: vendor the slice (rung 4)

1. **Copy** the reachable files from `<dir>/lib` to `<copied>`, with the same folders between them. Start
   with the files in `packages`, and follow `import`, `export` and `part`. Copy the license and notice
   files. Make the files writable: `chmod -R u+w <copied>`.
2. **Rewrite the imports.** Inside the copy `package:<package>/` becomes a relative address. In the app it
   becomes `package:<app>/src/thirdparty/<package>/`. Search for both: `git grep -n 'package:<package>/'`
   and `grep -rn 'package:<package>/' <copied>` must print nothing.
3. **Language version.** The copy now gets the app's version. When the lower bound of `sdk` in the
   package's `pubspec.yaml` is older, code can stop compiling or mean something else. Correct it, or put
   `// @dart=<that version>` before the first line of code of every file, parts included. Dart 3 refuses
   versions before 2.12.
4. **Lints.** When the app's lint rules complain about copied code, add `// ignore_for_file: type=lint`
   to the copied file. Never exclude the folder from the analysis: that would hide errors.
5. **Packages the copied code needs** came with the package; now each needs a line in the app's
   `pubspec.yaml`, with the version from `pubspec.lock`. Then each gets the same treatment, deepest first:
   license gate, copy, prune.
6. **Remove** the package as in rung 1.
7. **Prune in rounds.**
   1. Delete whole files that nothing imports, and `export` lines that nothing needs.
   2. `surgeon unused --ecosystem pub --dir <copied>` lists declarations whose name is mentioned nowhere
      else in the project. It counts words, so it misses some.
   3. Delete them, and what `dart analyze` then warns about (`unused_element`, `unused_import`,
      `unused_field`).
   4. Run the baseline. Repeat until nothing more is reported.

### Never delete without asking

Members with `@override`; `toJson`, `fromJson` and `noSuchMethod`; anything with
`@pragma('vm:entry-point')`; calls that register something, such as `registerWith`; members reached
through a value of type `dynamic`; files behind a conditional import for a shipped platform.

### Path B: replace with the standard library, or reimplement (rungs 2 and 3)

1. Write the replacement from the package's documentation and from the characterization tests. See
   section 7 of `licenses.md`.
2. Change the call sites.
3. Remove the package as in rung 1.

### Checkpoint and undo

As in `go.md`, "Checkpoint and undo": `git add -A` after a pass; to undo a failed one,
`git restore --worktree -- .` and `git clean -fd`, with the same warnings. Then
`dart pub get --offline --enforce-lockfile`, because `.dart_tool` is not in git.

## 7. Security check of the derived code

The checklist is in `security-check.md`. The Dart side of it:

- Search patterns for area 1:

  ```
  grep -rnE "dart:(io|ffi|mirrors|isolate|js|html|js_interop)|package:web/|HttpClient|WebSocket|Socket\b|InternetAddress|\bProcess\b|spawnUri|Platform\.environment|fromEnvironment|\b(File|Directory|Link)\(|\.delete(Sync)?\(|MethodChannel|EventChannel|DynamicLibrary|vm:entry-point|base64|(\\\\x[0-9a-fA-F]{2}){8,}|(0x[0-9a-fA-F]{1,2}, *){16,}|[A-Za-z0-9+/=]{120,}" <copied>
  ```

- Tools: `dart analyze`.
- Dart weaknesses to read for: a `Future` that nobody awaits, whose error is lost or stops the program;
  an empty `catch`; `!` and `as` on outside input; `jsonDecode` results used as `dynamic`; a `RegExp` that
  takes very long on chosen input; `Random` where `Random.secure` is needed; `badCertificateCallback` that
  returns true; `Process` with `runInShell`; paths built from outside input; a web view or `launchUrl` with
  an address from outside; hand-made cryptography.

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
`symbols` list, because Dart advisories name no functions:

```json
{
  "ecosystem": "pub",
  "module": "parselib",
  "version": "1.0.0",
  "origin": "public",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-28",
  "path": "lib/src/thirdparty/parselib",
  "packages": [{"path": "parselib/parselib.dart", "symbols": []}],
  "security_findings": [],
  "applied_fixes": []
}
```

`origin` is `public` when the package has `source: hosted` and the `url` `https://pub.dev` in
`pubspec.lock`, as it was before the removal. For `source: git` and every other address it is `private`.
A private name is never sent anywhere. Without the field an online
`surgeon check` cannot look the entry up, and ends with exit code 2.

For a dependency that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or
folder of the replacement, and `packages` is `[]`. When the file exists, add items to its lists,
leave the other items as they are, and update `skill_version`.

A dependency that stays gets an item in `kept`. It covers the packages that only it needs:

```json
{"ecosystem": "pub", "module": "url_launcher", "reason": "plugin with code for each platform", "date": "2026-12-28"}
```

Packages that the Flutter SDK needs, and that nothing in `kept` covers, are `unlisted` too. They cannot be
removed. Propose one reason for all of them, "needed by the Flutter SDK", and ask. So a Flutter app never gets
to zero: about twenty packages come with the SDK and its test library.

Then run `surgeon check --ecosystem pub`. It must accept the manifest, and `unlisted` must hold only
dependencies that are not decided yet.

### Numbers for the report

- Packages: the command of step 1 again.
- Third-party lines before: the sum of `lines_total` of the packages with `used: true` in the first scan.
  After: the same sum from a new scan, plus the copied code:
  `find lib/src/thirdparty -name '*.dart' -type f -exec cat {} + | wc -l`.
- Program sizes: the commands of step 1 again.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| The lock file is committed | `git ls-files --error-unmatch pubspec.lock` | it fails |
| It matches `pubspec.yaml` and the checksums | `dart pub get --offline --enforce-lockfile` | it fails |
| CI installs strictly from it | `git grep -nE '(dart\|flutter) (pub get\|test\|run\|build)' -- ':!*.md'` | no CI step runs `pub get --enforce-lockfile` before the others |
| Only expected sources | `grep -E '^      url:' pubspec.lock \| sort \| uniq -c` | an address that the developer does not expect, or a `git` source without a reason |
| Nothing is overridden silently | `git grep -n 'dependency_overrides' -- '*pubspec*.yaml'` | a line is printed and the developer gives no reason |
| No open versions | read `pubspec.yaml` | a package has `any` or no version |
| CI runs the checks | read the CI files | one of the lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge'` | an update bot merges by itself |

In the commands, `\|` stands for a plain `|`. The variable `PUB_HOSTED_URL` can send pub to another server;
ask the developer. `dart pub outdated` (network) lists newer versions.

The lines for CI (the first uses the network):

```
dart pub get --enforce-lockfile
dart analyze
dart test
<path>/surgeon check --ecosystem pub
```

The guard reads `.dart_tool`, and pub's cache when there is no `package_graph.json` in it, because
`pubspec.lock` does not say which package needs which. So
`pub get` must run before `surgeon check`. Ask the developer before you edit a CI file.

### The report

Write it to `dependency-surgeon-report.md` in the app's root, after the template in `SKILL.md`.

## 9. Upstream fix check

```
surgeon check --ecosystem pub
```

The exit codes and the options are those in `go.md`, "Upstream fix check".

Every advisory on copied or rewritten code is `check_by_hand`, because Dart advisories name no
functions. The exit code does not change for them: always look at the number in `check_by_hand`. Read
each advisory, find the code it is about, and decide from the kept files:

- the vulnerable code was not copied, or was pruned away: say so in the report;
- it was kept: port the fix.

**Get the sources** of the copied version and of the fixed one (network; ask first). This only downloads
and unpacks:

```
dart pub unpack <package>@<version> --no-resolve -o <temp>
```

**Compare** each kept file: `diff -u <temp>/<package>-<old>/lib/<file> <temp>/<package>-<new>/lib/<file>`.

**Port** the fix as in `go.md`: the upstream test first, then the change, the security check, the
baseline, and an item in `applied_fixes`:

```json
{"advisory": "GHSA-0000-0000-0001", "from_version": "1.0.1", "date": "2026-12-28"}
```

## Audit only

Run in audit mode: Setup, step 1, the scan of step 2, the coverage command of step 5, and
`surgeon check --ecosystem pub` when a manifest exists. The trial check is **not** run: it changes
`pubspec.yaml`. Say in the report that unused packages were not confirmed. `.dart_tool` and `build` are
written, but git ignores them; look at `git status --short` afterwards. Write no tests. The only file
written is the report.

## Pitfalls

**Packages in use without an import.** An icon font is used through its name, `CupertinoIcons` for example
is in the SDK and its font in the package `cupertino_icons`. Without the font every icon is an empty box,
and neither the compiler nor most tests notice. A plugin for one platform registers itself. The scan
marks both as used; look at the running app before you remove one.

**Plugins in several packages.** `name`, `name_android`, `name_web` and `name_platform_interface` belong
together. Only the first is in `pubspec.yaml`, and the others leave with it.

**Code generators.** `build_runner` and the generators can go while the generated files (`*.g.dart`,
`*.freezed.dart`) stay in the project as ordinary code. Ask first: from then on the developer changes
those files by hand, or writes them anew. Remove the "do not modify" line and `build.yaml`. The generated
files often still need a small runtime package, the one with the annotations: search them for names from it,
such as `$enumDecode` or `$checkedCreate`. When there are none, remove the annotations and that package too.
Generated files that git ignores must be committed first.

**Part files** have no imports of their own, and share private names with their library. Copy and move them
together.

**Conditional imports**, `import 'a.dart' if (dart.library.io) 'b.dart'`. `dart analyze` checks only the
first address. Build for each shipped platform.

**Assets of a package** are addressed as `packages/<package>/...` or with `package: '<package>'`. After
copying they belong to the app: declare them in the app's `pubspec.yaml` and change the address.

**`dynamic`.** A call on a `dynamic` value is not checked by the compiler. `surgeon unused` sees the name
when it is written out, `dart analyze` does not see that it is missing.

**Exports.** `export 'package:other/...'` passes another package on. The app may use names of a package
that it never imports; the trial check shows it.

**Extensions** are used without their name. When an import looks unused after a cut, read its extensions.

**Private names** belong to a library, not to a folder. Code that is moved to another file loses access to
names that start with `_`.

**Versions pinned by the SDK.** Flutter fixes the version of some packages, such as `collection` and
`meta`. Removing them from `pubspec.yaml` is right when the app does not import them, but they stay in
`pubspec.lock`.
