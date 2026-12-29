# .NET (C#): commands for each step, and the traps

## Paths

- Copied code lives in `ThirdParty/<PackageId>/`, in the folder of the project that uses it. A file
  outside every project folder is not compiled. Below, `<copied>` is the folder of one package.
- The manifest is `ThirdParty/manifest.json` in the app's root: the folder of the solution file or,
  without one, of the project file.
- Pass `--ecosystem nuget` to every `surgeon` command.
- Add `--packages-dir <folder>` to `surgeon scan` and to an online `surgeon check` when a
  `nuget.config` moves the global packages folder. `dotnet nuget locals global-packages --list`
  prints it.

`SKILL.md` says what to do in each step. This file says how to do it for an app that uses NuGet. The
step numbers are the same.

What is different from Go:

- **There is usually no source in a package**, only compiled code. The ladder becomes: delete, use
  the base class library, reimplement, and only then copy. Copying is possible when the scan shows
  `source_available`; the source then comes from the repository and commit that the package names.
- **The scan's usage is a hint.** Which package a `using` line belongs to cannot be read from source
  alone. The trial build in step 5 is the proof.
- **The helper needs lock files.** A project without them has to turn them on first.
- C# is compiled: delete, build, test is safe, except for what is found by name while the program
  runs. See "Pitfalls".
- Test frameworks and analyzers are packages too. They rarely go. The developer decides, and the
  ones that stay go on the `kept` list.

Conventions:

- Run the commands in the app's root unless a step says otherwise. `<project>` is a project file.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make
  it once with `mktemp -d` and delete it at the end of the run.
- `<id>` and `<version>` come from the scan record. Package ids ignore case.
- The commands are written for a POSIX shell (macOS, Linux, Git Bash).
- When the SDK does not know `dotnet list package` or `dotnet add <project> package`, use `dotnet package list` and
  `dotnet package add`, or the other way round. When it does not know the option `--vulnerable`, write "not
  checked".
- `-p:NuGetAudit=false` keeps `dotnet restore` from fetching vulnerability data on its own. A restore
  still contacts the package source for every package that is not on this machine yet.

Only C# is supported. For a project in F# or Visual Basic, and for `packages.config`, say so and
stop.

**Any .NET version works**, also later ones than this file names: the helper takes the framework names
from the lock files as they are. Take the versions from the project, never from this file, and never
change a target framework, a `global.json` or the installed SDK to make a step pass. A program built from
a single `.cs` file (`#:package` lines) has no project file and is not supported: say so and stop.

## Setup

1. `dotnet --version`, in the app's root, because a `global.json` there chooses the SDK. When it is
   missing, stop and tell the developer. The SDK must be at least as new as the newest target
   framework (error `NETSDK1045` when it is not). An older target framework builds with a newer SDK, but
   its reference package may have to be downloaded, and its programs and tests need the runtime of that
   version (`dotnet --list-runtimes`). When one is missing, tell the developer which, and stop.
2. Get the helper program `surgeon`: see `references/helper.md`.
3. Lock files: `git ls-files '*packages.lock.json'`. When it prints nothing, ask the developer for
   permission to turn them on. Then add this to a `PropertyGroup` of each project file, or of
   `Directory.Build.props`, and restore (network, when packages are missing):

   ```xml
   <RestorePackagesWithLockFile>true</RestorePackagesWithLockFile>
   ```

   ```
   dotnet restore -p:NuGetAudit=false
   ```

   The new `packages.lock.json` files belong in the repository. This is a change of the project; say
   so in the report. In audit mode do not do it: say that the scan needs lock files, and stop.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by
  an earlier run, may be listed.
- The lock files match the project files: `dotnet restore --locked-mode -p:NuGetAudit=false` ends
  with exit code 0. When it does not, stop and tell the developer.
- **The baseline**, used again in every later step: `dotnet build --no-restore`, then
  `dotnet test --no-restore`, or the test command the developer names. `dotnet test` also succeeds
  when there is not one test: read its output.
- Package count: the number of records in the scan of step 2.
- Size: the size of the output folder of `dotnet publish`, when the app is published. Otherwise the
  size of the app's own files in `bin`.
- Target frameworks: `git grep -nE '<TargetFrameworks?>' -- '*.csproj' '*.props'`. They decide what
  rung 2 can use.
- Permission for lookups. Ask: "May I send the names and versions of your public packages to
  `api.osv.dev`, and fetch vulnerability data from your package source?" Without a yes: skip the next
  item, and add `--offline` to every `surgeon scan` and `surgeon check`.
- Vulnerabilities, while every package is still referenced (network):
  `dotnet list package --vulnerable --include-transitive > <temp>/vulnerable.txt`. The exit code is 0
  also when it found some; read the file. It asks only the sources in `nuget.config`, and a source
  without such data looks like a clean result.
- When `ThirdParty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --ecosystem nuget --dir . > <temp>/scan.json
```

It reads the lock files, the source and the global packages folder, and does not run `dotnet`. The
lookup of advisories sends names and versions to the OSV database, never those of packages that did
not come from `https://api.nuget.org/v3/index.json`. Without the permission from step 1, add
`--offline`.

One record per package and version. The fields are those in `go.md`, "Scan". What differs:

| Field | Meaning here |
|---|---|
| `direct` | named in a project file |
| `used` | one of its namespaces is mentioned in the app's source, or a used package needs it |
| `test_only` | always `false`: read the project files to see what only tests use |
| `packages`, `packages_in_build`, `symbols` | the namespaces of the package that the app mentions |
| `lines_total`, `lines_imported` | the C# files in the package, usually 0 |
| `lines_reachable` | always `null` |
| `advisories` | `status` is `affected` when the package is used at all: NuGet advisories name no functions |

- `usage_confidence` is `low`, `reachability` is `none`. `deadcode_available` is always `false`; ignore
  it.
- `used: false` proves nothing. The scan reads only `.cs` and `.csproj` files: a package used in
  `.razor`, `.cshtml` or `.xaml` files, by name while the program runs, or by the build looks unused.
- `binary_only` and `source_available` decide which rungs exist. See step 4.
- `not_restored`: the package is not in the packages folder. Restore first, or name the right folder
  with `--packages-dir`.

## 3. License gate

The license is the one the package's `.nuspec` file names. `<dir>/<id in lower case>.nuspec` shows it.

- An SPDX expression such as `MIT`: the text is at `https://licenses.nuget.org/<ID>`. The copyright
  line is in the license file of the source repository, and in the element `copyright`.
- A file in the package: `<dir>/<name>` for the name in `license.files`.
- `unknown` for a package that gives only a web address. The page can change at any time. Ask.
- `multiple`: the `.nuspec` and a license file in the package disagree.

The source repository can have another license than the package. When you copy from there, read its
license file too. Everything else is in `licenses.md`.

## 4. Complexity gate

- The scan has no line counts. For a package with `source_available`, size is known only after
  its source is fetched: count the files you would copy, then compare with the threshold in
  `SKILL.md`. Before that, judge by the number of types and methods the app uses.
- `binary_only` without `source_available`: copying is impossible. Rungs 1 to 3, or keep.
- Flags that forbid copying without asking: `native`, `build_targets`. Show the developer what the
  files under `build` do, whatever happens to the package.
- Flags that call for care:

| Flag | Look for |
|---|---|
| `analyzers` | code that runs inside the compiler, sometimes to generate source the app needs |
| `tools` | scripts and programs; does the build or CI call them? |

To move to a fixed version before copying (network; ask first):
`dotnet add <project> package <id> --version <fixed version>`, then the baseline and a new scan.

For rung 2, the base class library now does what many small packages were written for. Check it
against the target frameworks from step 1:

| Need | Built in | Since |
|---|---|---|
| JSON | `System.Text.Json` | .NET Core 3.0 |
| HTTP requests | `System.Net.Http.HttpClient` | all |
| hash a text or file in one call | `SHA256.HashData` | .NET 5 |
| bytes to hexadecimal text and back | `Convert.ToHexString`, `Convert.FromHexString` | .NET 5 |
| derive a key from a password | `Rfc2898DeriveBytes.Pbkdf2` | .NET 6 |
| zip, gzip, brotli | `System.IO.Compression` | .NET Core 2.1 |
| tar archives | `System.Formats.Tar` | .NET 7 |
| split a list, distinct or largest by a key | `Chunk`, `DistinctBy`, `MaxBy` | .NET 6 |
| parallel asynchronous loop | `Parallel.ForEachAsync` | .NET 6 |
| dates and times without the other half | `DateOnly`, `TimeOnly` | .NET 6 |
| text helpers | `string.Join`, `PadLeft`, `Split` with options | all |

`System.Text.Json` writes some characters as escapes, such as those outside the basic plane, that other
serializers write as they are. Pin the exact output first. When only escapes differ, the JSON means the
same; tell the developer.

It has no parser for command-line options; for a few of them a small loop is enough.

## 5. Coverage of the call sites

1. **The trial build** finds the call sites, and proves that a package is unused. Start from a state
   that is staged or committed (see "Checkpoint and undo"):

   ```
   dotnet remove <project> package <id>
   dotnet restore -p:NuGetAudit=false
   dotnet build --no-restore 2>&1 | grep -E 'error CS(0246|0234|0103)' | sort -u
   ```

   Each line has a file, a line and a column. No error at all, in every project and target framework:
   the compiler does not need the package. The first build often names only the `using` lines: the
   compiler reports the code below them only when those are gone. Put `//` before the lines it
   named and build again; now it names the calls. Then undo, also when a command failed on the way:

   ```
   git restore --worktree -- .
   dotnet restore -p:NuGetAudit=false
   ```

   `git status --porcelain` must be as before, and the baseline must pass.
2. Measure. `dotnet test --collect:"XPlat Code Coverage" --results-directory <temp>/coverage` needs
   the package `coverlet.collector`: use it only when the project already has it. The result is an XML
   file with one `line` element per line and the number of `hits`. Without the package, read the tests.
3. Write a characterization test for each call site that is not covered, with the project's own test
   framework. Without one, a small console check in the project is enough; do not add a package for
   it. It pins what the code does now, wrong input included. Run it against the **original** package:
   it must pass before anything moves.

## 6. Surgery, one dependency at a time

### Rung 1: delete

Only after a trial build without errors, and after a search for the id and its namespaces in files
the compiler does not check: `git grep -niF '<id>' -- ':!*packages.lock.json'`.

```
dotnet remove <project> package <id>
dotnet restore -p:NuGetAudit=false
```

`git grep -niF '"<id>"'` must print nothing in the project files and lock files. Run the baseline.

### Path A: vendor the slice (rung 4)

Only with `source_available`, and only after the developer agreed. Say to the developer: the source
comes from `<repository address>` at commit `<commit>`, a place the project has not taken code from
before; and nothing proves that the compiled package was built from it. Take both values from the
element `repository` in the `.nuspec`.

1. **Get the source** into the temp folder (network):

   ```
   git clone --no-checkout <repository address> <temp>/source
   git -C <temp>/source checkout <commit>
   ```

   When the commit is not there, stop and ask. Do not take another one. Do not build this repository.
2. **Copy** the files of the types that the app uses to `<copied>`, with the license and notice files.
   The trial build named the types. Keep header comments.
3. **Fit them in.** Make the copied types `internal`, and give them a namespace of the app, such as
   `<App>.ThirdParty.<Name>`. Change the app's `using` lines. Then remove the package as in rung 1 and
   build. When the compiler names a missing type, copy the file it is in; do not guess.
4. **Packages the copied code needs** came with the package; now the app needs a reference of its
   own, with the exact version from the lock file: `dotnet add <project> package <other> --version
   <version>`. Then give each the same treatment, deepest first: license gate, copy, prune.
5. **Prune in rounds.**
   1. `surgeon unused --ecosystem nuget --dir <copied>` lists types, constants and methods whose name
      is mentioned nowhere else. It counts words, so it misses some. Methods with `override` are never
      listed.
   2. Delete them, each with the attributes and comments above it, and what the compiler warns about: `dotnet build --no-restore --no-incremental`
      shows fields and variables that are never used.
   3. Run the baseline. Look at the build first: after a failed build the old program is still there,
      and its tests pass.
   4. Repeat until nothing more is reported.
6. **Never delete without asking**: static constructors; methods with `[ModuleInitializer]`; types
   that are found by name, through reflection, attributes, dependency injection or serialization.
7. The id must be gone from the project files and the lock files. Run the baseline.

### Path B: replace with the base class library, or reimplement (rungs 2 and 3)

1. Write the replacement from the package's documentation and from the characterization tests. See
   section 7 of `licenses.md`. Do not decompile the package.
2. Change the call sites and the `using` lines.
3. Remove the package as in rung 1.

### Checkpoint and undo

As in `go.md`, "Checkpoint and undo": `git add -A` after a pass; to undo a failed one,
`git restore --worktree -- .` and `git clean -fd`, with the same warnings. Then
`dotnet restore -p:NuGetAudit=false`. Before the first checkpoint look at `git status --short`: `bin` and
`obj` must be ignored.

## 7. Security check of the derived code

The checklist is in `security-check.md`. The .NET side of it:

- Search patterns for area 1:

  ```
  grep -rnE "System\.Net|HttpClient|Socket|Process\.Start|ProcessStartInfo|GetEnvironmentVariable|File\.(Write|Append|Delete|Create|Open)|Directory\.Delete|Assembly\.Load|DllImport|LibraryImport|\bunsafe\b|FromBase64String|FromHexString|Activator\.CreateInstance|ModuleInitializer|Registry|[A-Za-z0-9+/=]{120,}" <copied>
  ```

- Tools: the compiler, and the analyzers that come with the SDK:

  ```
  dotnet build --no-restore --no-incremental -p:EnableNETAnalyzers=true -p:AnalysisLevel=latest
  ```

- .NET weaknesses to read for: indexes and casts without a check; `BinaryFormatter` and other
  deserialization that lets the input choose the type; `Path.Combine` with outside input, which drops
  the first part when the second is an absolute path; SQL or command lines built from text; `Random`
  for secrets; exceptions that are caught and ignored; XML readers that resolve outside entities.

## 8. Record and report

### The manifest

`ThirdParty/manifest.json`. Create the folder when it does not exist. A new file starts as:

```json
{
  "version": 1,
  "skill_version": "<content of the file VERSION>",
  "kept": [],
  "entries": []
}
```

Add one item to `entries` per dependency. `packages` has one item per copied file, with an empty
`symbols` list, because NuGet advisories name no functions. The finding of severity `info` records
where the source came from:

```json
{
  "ecosystem": "nuget",
  "module": "Example.ParseLib",
  "version": "1.0.0",
  "origin": "public",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-28",
  "path": "ThirdParty/Example.ParseLib",
  "packages": [{"path": "Example.ParseLib/Parse.cs", "symbols": []}],
  "security_findings": [
    {"severity": "info", "file": "ThirdParty/Example.ParseLib/Parse.cs", "line": 1,
     "summary": "source from <repository address> at commit <commit>", "resolution": "accepted by the developer"}
  ],
  "applied_fixes": []
}
```

`origin` depends on `source` in `<dir>/.nupkg.metadata`:

- `https://api.nuget.org/v3/index.json`: `public`.
- A local folder, such as an offline feed: the folder does not say where the package comes from. Ask the
  developer whether it is a public package from nuget.org, and record `public` or `private` as they answer.
- Any other address, or no such file: `private`.

A private name is never sent anywhere. Without the field an online `surgeon check` cannot look the entry
up, and ends with exit code 2.

For a dependency that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or
folder of the replacement, and `packages` is `[]`. When the file exists, add items to its lists,
leave the other items as they are, and update `skill_version`.

A dependency that stays gets an item in `kept`. It covers the packages that only it needs:

```json
{"ecosystem": "nuget", "module": "xunit", "reason": "test framework, not part of the program", "date": "2026-12-28"}
```

Then run `surgeon check --ecosystem nuget`. It must accept the manifest, and `unlisted` must hold only
dependencies that are not decided yet.

### Numbers for the report

- Packages: the number of records in a new scan.
- Third-party lines: before, "not known, the packages are compiled". After, the copied code, and "not
  known" for the packages that stay:
  `find <copied-code folder> -name '*.cs' -type f -exec cat {} + | wc -l`.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| Lock files are on and committed | `git ls-files '*packages.lock.json'` | a project with packages has none |
| CI restores strictly from them | `git grep -nE -e 'dotnet restore' -e 'dotnet build' -e 'dotnet publish' -- ':!*.md'` | the first of these in a CI file is not `dotnet restore --locked-mode` |
| The sources are in the repository | `git ls-files ':(icase)*nuget.config'` | it prints nothing: each machine then uses its own sources |
| Only the expected sources | `dotnet nuget list source` | it lists one that is not expected, or `nuget.config` has no `<clear />` before its sources |
| Each id has one source | `git grep -niF 'packageSourceMapping'` | there are several sources and it prints nothing |
| Versions are exact | `git grep -nE -e 'PackageReference.*Version="[^"]*[*,]' -e 'PackageVersion.*Version="[^"]*[*,]' -- '*.csproj' '*.props'` | a line is printed: a version with `*` or a range |
| CI runs the checks | read the CI files | one of the three lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge'` | an update bot merges by itself |

The three lines for CI, as plain shell lines. The first two use the network. The second ends with
exit code 0 whatever it finds, so CI must look at its output:

```
dotnet restore --locked-mode
dotnet list package --vulnerable --include-transitive
<path>/surgeon check --ecosystem nuget
```

When the team relies on signed packages, `dotnet nuget verify <file.nupkg>` checks one; it fails for
a package without a signature. Ask the developer before you edit a CI file or `nuget.config`.

### The report

Write it to `dependency-surgeon-report.md` in the app's root, after the template in `SKILL.md`.

## 9. Upstream fix check

```
surgeon check --ecosystem nuget
```

The exit codes and the options are those in `go.md`, "Upstream fix check". The dependency guard reads
only the lock files, so it works in CI before a restore.

Every advisory on copied or rewritten code is `check_by_hand`, because NuGet advisories name no
functions. The exit code does not change for them: always look at the number in `check_by_hand`. Read
each advisory, find the code it is about, and decide from the kept files:

- the vulnerable code was not copied, or was pruned away: say so in the report;
- it was kept: port the fix.

**Get the sources** of the copied version and of the fixed one (network; ask first). The commit of the
copied version is in the manifest. The one of the fixed version is in the `.nuspec` of that
version, or behind a tag of the repository. Clone as in step 6, once for each, and compare every kept
file: `diff -u <temp>/old/<file> <temp>/new/<file>`.

**Port** the fix as in `go.md`: the upstream test first, then the change, the security check, the
baseline, and an item in `applied_fixes`:

```json
{"advisory": "GHSA-0000-0000-0001", "from_version": "1.0.1", "date": "2026-12-28"}
```

## Audit only

Run in audit mode: Setup without step 3, step 1, the scan of step 2, and
`surgeon check --ecosystem nuget` when a manifest exists. The trial build is **not** run: it changes a
project file. Say in the report that usage is a hint and was not confirmed. The build writes to `bin`
and `obj`, which git ignores; look at `git status --short` afterwards and tell the developer when
anything else changed. Write no tests. The only file written is the report.

## Pitfalls

**Packages without source.** `binary_only` without `source_available` leaves only delete, replace,
reimplement or keep.

**Source that does not match the package.** The commit in a `.nuspec` is a claim of its author. Read
the source with the security check like any copied code, and let the tests compare the behaviour.

**Uses the compiler does not see.** Reflection (`Type.GetType`, `Assembly.Load`), dependency injection
that registers all types of an assembly, serializers and configuration files find types by name. The
build stays green and the program fails later. Search for the names as text before you delete.

**Source generators and analyzers** run inside the compiler. Without the package the generated code is
missing and the build fails, although no `using` line named it. Keep such a package or write the
generated code by hand.

**`build` targets and props** run in every build. After the removal compare the output folder with the
one before: a package can copy files there.

**Native files** under `runtimes` are chosen by platform. A test on one platform proves nothing for
another.

**Several target frameworks.** A reference can have a condition, and each framework has its own
section in the lock file. Build and test all of them.

**Central package management.** With `Directory.Packages.props` the versions are there, not in the
project files. After `dotnet remove package` delete the `PackageVersion` line too, when no other project
needs it. With transitive pinning (`CentralPackageTransitivePinningEnabled`) such a line can also hold
back a package that no project names: ask before you delete it.

**`InternalsVisibleTo` and strong names.** Copied code that used the internals of a sibling package needs
that code too. A signed app can only refer to signed assemblies; copied source takes the app's key.

**Packages that are only tools.** Entries in `.config/dotnet-tools.json` are not in a lock file and not in
the scan. List them in the report.
