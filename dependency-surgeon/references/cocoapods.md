# CocoaPods (Swift, Objective-C): commands for each step, and the traps

## Paths

- Copied code lives in `ThirdParty/<pod>/` in the root folder: the one with the `Podfile`. Below, `<copied>` is
  the folder of one pod.
- The manifest is `ThirdParty/manifest.json`.
- Pass `--ecosystem cocoapods` to every `surgeon` command, and `--module-root .` to `surgeon unused`. When the
  last pod is gone, little is left by which the ecosystem could be found.

`SKILL.md` says what to do in each step. This file says how to do it for an iOS or macOS app that gets its
libraries from CocoaPods. The step numbers are the same.

What is different from Go:

- **The public registry is read-only.** It is named `trunk`. It takes no new pods and no new versions, so a pod
  from there gets no more fixes this way. Existing versions can still be installed. Tell the developer once,
  before the table of step 2: it changes what "keep" means.
- **There is no advisory database for pods.** The helper never looks one up: `advisories` is always `null`,
  which means "not checked" and not "none".
- **The source is there.** `Pods/<pod>/` has it, unless the pod is a compiled library.
- **The scan's usage is a hint.** The trial build in step 5 is the proof for the compiler. For what acts by itself
  or is found by name, only tests and the running app are.
- **Installing runs programs.** The `Podfile` is a Ruby program, with its hooks such as `post_install`. A pod can
  have a `prepare_command` that runs while it is installed, and script phases that run in every build. The
  helper runs none of them: it reads files.

An app that also has Swift packages is done in two runs, one per ecosystem, with a commit of the developer in between.
Both write the same manifest. `surgeon` takes `--packages-dir` only for the Swift packages, not for the pods.

Conventions:

- Run the commands in the root folder. When the project has a `Gemfile` that names `cocoapods`, write
  `bundle exec pod` wherever this file says `pod`.
- `<pod>` is the name of the pod without subspec: `Moya`, not `Moya/Core`. It is `module` in the scan record.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make it once
  with `mktemp -d` and delete it at the end of the run.
- The commands need macOS with Xcode.

**Any version of CocoaPods, Swift and Xcode works**, also later ones than exist today. Use the versions the project
has, and never change one to make a step pass. Where an option may be missing, `pod install --help` shows it.

Libraries that were added by hand (`.framework`, `.xcframework`, `.a`) have no name and no version. The scan
lists them in `not_covered`. Name them in the report; do not count them as removed or kept.

**Flutter and React Native.** Their own tools write the `Podfile` and add pods for plugins. Remove such a pod where the
plugin is named (`pubspec.yaml`, `package.json`), in a run for that ecosystem.

## Setup

1. `pod --version` and `xcodebuild -version`. When one is missing, stop and tell the developer.
2. Get the helper program `surgeon`: see `references/helper.md`.
3. Read the `Podfile` before anything runs it, and search it for what runs more:

   ```
   git grep -nE -e script_phase -e pre_install -e post_install -e pre_integrate -e post_integrate -e plugin -- Podfile
   ```

   Tell the developer that `pod install` runs this file and the `prepare_command` of the pods, and that it can
   download code. Wait for a yes.
4. `pod install --deployment`. It installs what `Podfile.lock` says and fails when the lock file would have to change.
   Then stop: the project is not in order. Without that option, use `pod install` and look at
   `git diff --stat -- Podfile.lock`: it must print nothing.

   The helper needs `Podfile.lock` and `Pods/`. It stops with exit code 2 when the `Podfile`, the lock file and
   `Pods/Manifest.lock` do not belong together.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by an earlier
  run, may be listed. `git ls-files Pods | head -3` shows whether `Pods/` is committed. When it is, every removal also
  shows up as deleted files there; that is right.
- **The baseline**, used again in every later step. Use the **workspace**, not the project: the project alone does
  not know the pods.

  ```
  xcodebuild -list -workspace <name>.xcworkspace
  xcodebuild -workspace <name>.xcworkspace -scheme <scheme> -destination '<destination>' \
    -derivedDataPath <temp>/derived CODE_SIGNING_ALLOWED=NO build test
  ```

  Leave out `CODE_SIGNING_ALLOWED=NO` when tests need the keychain or another entitlement. When the app also has Swift
  packages, add `-clonedSourcePackagesDirPath <temp>/packages` to both commands.

  The first lists the schemes. `xcodebuild -showdestinations` with the same workspace and scheme lists the
  destinations. Build every scheme and platform that ships. Leave out `test` for a scheme that has no tests.
- **No tests.** Then a green baseline says only that the app compiles. Ask how the app is tested, and add
  that command (a self-test, a run with a known result) to the baseline. The built programs are below
  `<temp>/derived/Build/Products`.
- A build with many lines: save it, look at the exit code first, then at the sorted errors.

  ```
  <build command> > <temp>/build.txt 2>&1; echo $?
  grep -E 'error:' <temp>/build.txt | sed 's/^ *//' | sort -u
  ```

  A build that failed for another reason, such as signing, may print no such line.
- Pod count: the number of records in the scan of step 2. Pods with `:path:` are the app's own code and are not in it.
- Size: the built `.app` or program of a Release build.
- Lowest platform: the `platform` line of the `Podfile` and the deployment target of the app. It decides what
  rung 2 can use.
- Permission for lookups: ask only when you want to do the check by hand in step 2.
- When `ThirdParty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --ecosystem cocoapods --dir . > <temp>/scan.json
```

One record per pod; its subspecs are counted with it. The fields are those in `go.md`, "Scan". What differs:

| Field | Meaning here |
|---|---|
| `module` | the name of the pod |
| `direct` | the `Podfile` names it, or nothing else explains it |
| `used` | the app names it, or a used pod needs it, or it can act without being named, see below |
| `test_only` | always `false`. Read in the `Podfile` which pods only test targets have, or only `:configurations => ['Debug']` |
| `packages`, `packages_in_build` | what the app names: a module, a header, or `Pods/<pod>` in a script |
| `symbols` | only classes named in a storyboard, a plist or a text, and resources. Find the used API by hand |
| `lines_total`, `lines_imported` | lines of source and headers; the second is the same number, or 0 for an unused pod |
| `lines_reachable` | always `null`: use `lines_total` as the size |
| `advisories` | always `null`: there is no database |

- **`used: true` with empty `packages` and `symbols`** on a direct pod: the app does not name it, but it could act
  by itself. It changes a class of somebody else, has `+load` or a constructor, is compiled, or is not
  installed. `usage_confidence` is then `low`. Look at it by hand before you propose to remove or to keep it.
- When this is so for **every** direct pod, a prefix or bridging header that the project names is missing. Some
  apps commit only an example of it. Ask the developer for the real one and scan again.
- A resource with a common name, such as `default`, can make a pod look used. Look at `symbols`.
- `used: false` on a direct pod is a good candidate for rung 1. The trial build decides.
- Why a pod is there: under `PODS` in `Podfile.lock`, each pod is followed by what it needs.

**Advisories by hand.** Offer this when the pod's repository is on github.com. Ask: "May I look up the
repository addresses of these public pods at `osv.dev`, to find known vulnerabilities?" With a yes, search there for
`github.com/<owner>/<repo>` in the ecosystem `SwiftURL`, and look at the repository's own security page. An empty answer
is not a clean result: many libraries never had an advisory written for Swift. Without a yes, or for a private pod,
report "not checked".

## 3. License gate

The files in `license.files` are in `Pods/<pod>/`. `none` can mean that only the podspec names the license. CocoaPods
collects those texts: look for the pod in `Pods/Target Support Files/Pods-<target>/*-acknowledgements.plist`. A license
that is a link or very large gives `unknown`: read it. Everything else is in `licenses.md`.

## 4. Complexity gate

- Size: `lines_total` of the pod and of each pod in `only_needed_by_this`.
- Flags that forbid copying without asking: `binary`, `load_method`, `category`, `dynamic_lookup`, `arc_off`, `asm`.
  `binary` means that there is no source for a part of it: rungs 1 to 3, or keep. Never decompile.

| Flag | Look for |
|---|---|
| `category` | methods added to a class. On a class of Apple they change the whole app |
| `load_method` | `+load`, `+initialize` or a constructor: code that runs without being called |
| `dynamic_lookup` | classes and methods found by name, or swapped at run time |
| `arc_off` | files without automatic reference counting: each needs `-fno-objc-arc` in the app's target |
| `resources` | pictures, texts, layouts: they must be copied too, and the code looks for them in the pod's bundle |
| `c_code`, `objc` | the languages; Swift needs a bridging header to call them |
| `net`, `exec`, `fs` | network, other processes, files: does the pod need them for its purpose? |
| `trunk_read_only` | it comes from the public registry: no new versions |
| `not_restored` | its folder is missing: `pod install`, then scan again |

**When a pod stays**, the fixes have to come from somewhere. Give the developer the choices, and record the answer in
the reason: the same library as a Swift package, when it has a `Package.swift`; an own spec repository with a fork
that somebody maintains; or the frozen version, with nobody fixing it.

For rung 2, check the platform against the lowest version from step 1. Foundation and the system frameworks now do
what many small pods were written for: `URLSession` for requests, `Codable` and `NSJSONSerialization` for JSON,
`NSLayoutAnchor` for layout, `CryptoKit` for hashes, `os_log` for logging, `NSRegularExpression` for patterns. The compiler
reports a call that needs a newer system; never raise the deployment target for it without asking.

**To move to a fixed version** before copying: write that version into the line of the `Podfile`, as in
`pod '<pod>', '1.0.1'`, and run `pod install`. With a requirement such as `'~> 1.0'` it would keep the version of the lock
file. In `git diff -- Podfile.lock` only this pod may have changed.

## 5. Coverage of the call sites

1. **The trial build** finds the call sites, and proves for the compiler that a pod is unused. Start from a state
   that is staged or committed (see "Checkpoint and undo"). Delete the line of the pod in the `Podfile`, run
   `pod install`, and build as in step 1, with `-IDEBuildingContinueBuildingAfterErrors=YES` at the end. Without that
   option the build ends at the first error and names only some of the files. The compiler stops a file at the
   first missing import: put `//` before those lines and build again, now it names the calls. Compare the files
   with the text search in point 2. Then undo, also when a command failed on the way:

   ```
   git restore --worktree -- .
   pod install --deployment
   ```

   `git status --porcelain` must be as before, and the baseline must pass. When the pod is unused and is to be deleted
   anyway, do point 2 now, and keep the result in place of the undo.
2. **What the compiler does not see.** Objective-C calls methods by name, so a call to a missing category compiles
   when the value has the type `id`, and fails while the app runs. Search for the module, the classes and the
   method names of the pod as text:

   ```
   git grep -nF -e '<name>' -- ':!Pods' ':!Podfile.lock'
   ```

   Storyboards, `.xib` and `.plist` files, build scripts and texts in the source are uses.
3. Measure the coverage with the tests that exist: `-enableCodeCoverage YES` for `xcodebuild test`, then
   `xcrun xccov view --report <path of the .xcresult>`. The path is printed at the end of the test run.
4. Write a characterization test for each call site that is not covered, with the project's own test framework.
   Without one, do not add one yourself: extend the self-test that the app has. When it has none, ask whether a
   test target may be added. The test pins what the code does now, wrong input included. For a pod with `load_method` or
   `category`, also pin an effect that is seen **without naming the pod**. Run it against the **original** pod:
   it must pass before anything moves.

## 6. Surgery, one dependency at a time

### Rung 1: delete

Only after a trial build without errors and the text search. Delete the line in the `Podfile`, for every target that
has it, and what names the pod in `post_install`. Then:

```
pod install
git grep -nwF -e '<pod>' -- Podfile Podfile.lock
```

The second must print nothing. When the lock file still has the pod, another one needs it: then its line could go,
and the pod stays. Never use `pod update` here: it changes the versions of other pods. Look at `git diff -- Podfile.lock`:
only the pod and what left with it may differ. Run the baseline and start the app.

### Path A: vendor the slice (rung 4)

1. **Copy** from `Pods/<pod>/` to `<copied>`: the source files and headers the app needs, with the license and notice
   files. Keep the header comments. When the compiler names something that is missing, copy the file it is in; do
   not guess. CocoaPods makes the files in `Pods/` read-only, and `cp` keeps that: `chmod -R u+w <copied>`.
2. **Remove the pod** as in rung 1, without the baseline. With both in the build, every class is there twice.
3. **Add the files to the app's target.** A project whose folders are kept in step with the disk has
   `PBXFileSystemSynchronizedRootGroup` in `<name>.xcodeproj/project.pbxproj`; there a file in such a folder belongs to
   the target by itself. `ThirdParty/` in the root folder is not in such a folder, and do not make it one: its
   `LICENSE` files and the manifest would be copied into the app, and two files named `LICENSE` stop the build with
   "Multiple commands produce". So in every project, each `.swift`, `.m`, `.mm` and `.c` file and each resource must be
   added: ask the developer to drag the files into Xcode, or edit the project after `pod install` with the Ruby
   library `xcodeproj` that comes with CocoaPods:

   ```ruby
   require 'xcodeproj'
   project = Xcodeproj::Project.open('<name>.xcodeproj')
   target = project.targets.find { |t| t.name == '<target>' }
   group = project.main_group.find_subpath('ThirdParty', true)
   Dir['<copied>/**/*.{h,swift,m,mm,c}'].sort.each do |path|
     file = group.new_file(path)
     target.add_file_references([file]) unless path.end_with?('.h')
   end
   project.save
   ```

   Run it once per pod, with the Ruby that `pod` uses: `bundle exec ruby` with a `Gemfile`. Otherwise read the file that
   `command -v pod` names. It can be a shell script that sets `GEM_HOME` and starts another file; the first line of
   that one names the Ruby. Set `GEM_HOME` as the script does, and not `GEM_PATH`. Check it: every copied source file must show up in the build output.
4. **Fit them in.**
   - Swift: the code is now part of the app's module. Delete `import <module>` in the app and in the copied files, and
     `<module>.` in front of names. Two types of the same name now collide: rename the copied one. Change `public` and
     `open` to nothing.
   - Objective-C: change `#import <Module/Header.h>` and `@import Module;` to `#import "Header.h"`. When the compiler
     does not find it, use the path from the file with the line. **Keep the prefixes of the names.** When Swift
     calls the code, add the header to the app's bridging header. When the app has none, create
     `<target>-Bridging-Header.h` and name it in the build setting `SWIFT_OBJC_BRIDGING_HEADER` of the target.
   - `arc_off`: set `-fno-objc-arc` as a compiler flag for each such file. Which ones: they have it in
     `Pods/Pods.xcodeproj/project.pbxproj`, so look before step 2.
   - Categories and `+load` stay as they are. Compiled into the app itself they need no linker flag; in a static
     library of their own they need `-ObjC`.
   - Resources: the code looks in the pod's bundle. Change that to the bundle of the app.
5. **Pods the copied code needs** left the lock file with their parent. Give each the same treatment, deepest first:
   license gate, copy, prune. One that cannot be copied gets its own line in the `Podfile`, with the version that
   the lock file had.
6. **Prune in rounds.**
   1. `surgeon unused --ecosystem cocoapods --dir <copied> --module-root .` lists types, functions, methods, variables and
      macros whose name is mentioned nowhere else. It counts words, so it misses some, and every result is a candidate.
   2. Delete them. In Objective-C one result stands for the declaration in the header **and** its code: delete both;
      for a class also its categories and its `@class` lines. In Swift delete the extensions of a type with it. Methods
      whose selectors start the same are told apart only by the line.
   3. Run the baseline for all targets and platforms: code inside `#if os(iOS)` is not looked at by a build for
      macOS. Repeat until nothing more is reported.
   4. Then read what is left. Never reported: `@property`, enum cases, C constants and typedefs, `init`, operators, C++, and
      whatever a protocol, an attribute or an `override` could call.
7. Run the baseline.

### Never delete without asking

`+load`, `+initialize` and constructors; categories on classes of others; `@objc`, `dynamic`, `@IBAction` and
`@IBOutlet`; `init(coder:)` and `initWithCoder:`; anything named in a storyboard, `.xib`, `.plist` or Core Data model. Before you delete
a method or class, search for names that are put together while the app runs:

```
git grep -nE -e NSSelectorFromString -e NSClassFromString -e performSelector -e valueForKey -e 'value[(]forKey' -- ':!Pods'
```

### Path B: use the platform, or reimplement (rungs 2 and 3)

1. Write the replacement from the pod's documentation and from the characterization tests. See section 7 of
   `licenses.md`.
2. Change the call sites and the `import` lines. Add the new files to the target as in Path A.
3. Remove the pod as in rung 1.

### When the last pod is gone

Run `pod install` once more after the last line is deleted. It writes a `Podfile.lock` without pods that fits the
`Podfile`. Then ask the developer:

```
No pod is left. "pod deintegrate" takes CocoaPods out of the Xcode project. It changes the project file, deletes the
folder Pods, and removes the script phases that the Podfile added. What should I do?
1. Leave it as it is, for now
2. Run pod deintegrate
```

After a yes: `pod deintegrate <name>.xcodeproj`, look at `git diff --stat`, and run the baseline with
`-project <name>.xcodeproj` in place of `-workspace`. The workspace stays and still names the `Pods` project.
Offer to delete it when it holds nothing but the app and `Pods`.

**When the app also has Swift packages, move their lock file first.** `Package.resolved` is in the workspace. A build with
`-project` does not read it there, takes newer versions without a word, and ends with 0. So before the first such build:

```
mkdir -p <name>.xcodeproj/project.xcworkspace/xcshareddata/swiftpm
git mv <name>.xcworkspace/xcshareddata/swiftpm/Package.resolved <name>.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/
```

Then build with `-onlyUsePackageVersionsFromResolvedFile`, and `git diff HEAD -M --stat` must show the file as moved and not
changed. Advise the developer to delete the workspace: who still opens it builds without a lock file.

**`Podfile` and `Podfile.lock` go together.** Either keep both, committed and without a pod in them, or, after
deintegrate and with the developer's yes, delete both and the folder `Pods`. `surgeon check --ecosystem cocoapods` works in
both cases and goes on checking the manifest; with only one of them it ends with exit code 2. When they stay, do not
edit the `Podfile` afterwards: the lock file has a checksum of it. Nobody may run `pod install` again after deintegrate,
because that puts CocoaPods back into the project: take it out of CI and of the setup scripts, and say so in the
report.

### Checkpoint and undo

As in `go.md`, "Checkpoint and undo": `git add -A` after a pass; to undo a failed one,
`git restore --worktree -- .` and `git clean -fd`, with the same warnings, and then `pod install --deployment`, because
`Pods/` is often ignored by git. Before the first checkpoint look at `git status --short`: `DerivedData`, `xcuserdata` and
build output must be ignored.

## 7. Security check of the derived code

The checklist is in `security-check.md`. The Swift and Objective-C side of it:

- Search patterns for area 1:

  ```
  grep -rnE "URLSession|NSURLConnection|NSURLRequest|NWConnection|CFSocket|CFStream|sockaddr|socket\(|getaddrinfo|WebView|[cC]ontentsOf(URL)?:|Process\(|NSTask|posix_spawn|popen|system\(|dlopen|dlsym|NSClassFromString|NSSelectorFromString|performSelector|method_exchange|method_setImpl|class_(add|replace)Method|\+ *\(void\) *(load|initialize)|constructor|processInfo|getenv|SecItem|Pasteboard|UserDefaults|FileManager|writeToFile|writeToURL|\.write\(|[bB]ase64|[uU]nsafe|[A-Za-z0-9+/=]{120,}" <copied>
  ```

- Tools: the compiler with its warnings, and `xcodebuild ... analyze` for Objective-C and C. The tests can run with
  `-enableAddressSanitizer YES`, and in another run with `-enableThreadSanitizer YES`. Use a tool such as SwiftLint only when
  the project already has it.
- Weaknesses to read for: `!`, `try!` and `as!` on outside input; an index or range that is not checked;
  `NSKeyedUnarchiver` without secure coding; a `URLSession` delegate that accepts every certificate; `stringWithFormat:` with an outside
  format; file paths and SQL built from text; `rand` or `random` used for secrets; secrets in `UserDefaults` or in the
  log; a missing `nil` check around `NSError **`; C buffers and `memcpy`; blocks that keep `self` alive.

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

Add one item to `entries` per pod. `packages` has one item per copied file, with its path in the pod and an empty
`symbols` list:

```json
{
  "ecosystem": "cocoapods",
  "module": "ExampleParseLib",
  "version": "1.0.0",
  "origin": "public",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-29",
  "path": "ThirdParty/ExampleParseLib",
  "packages": [{"path": "Sources/Parse.swift", "symbols": []}],
  "security_findings": [],
  "applied_fixes": []
}
```

`module` is the name of the pod, never of a subspec. `origin` is `public` for a pod from the public registry, else
`private`. For a pod that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or folder of the
replacement, and `packages` is `[]`. When the file exists, add items to its lists, leave the other items as they
are, and update `skill_version`.

A pod that stays gets an item in `kept`. It covers the pods that only it needs, so name the one that is in the
`Podfile`, without its subspec:

```json
{"ecosystem": "cocoapods", "module": "ExampleBigLib", "reason": "frozen version accepted, move to its Swift package planned", "date": "2026-12-29"}
```

Then run `surgeon check --ecosystem cocoapods`. It must accept the manifest, and `unlisted` must hold only pods that
are not decided yet.

### Numbers for the report

- Pods: the number of records of a new scan.
- Third-party lines: the sum of `lines_total` in the first scan. After: the same sum from a new scan, plus the copied code:
  `find <copied-code folder> \( -name '*.swift' -o -name '*.[mh]' -o -name '*.mm' -o -name '*.c' \) -type f -exec cat {} + | wc -l`.
- Sizes as in step 1, and the libraries in `not_covered`.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| The lock file is committed | `git ls-files --error-unmatch Podfile.lock` | it fails |
| It fits the `Podfile` | `surgeon check --ecosystem cocoapods` | it says that the `Podfile` was changed |
| CI installs strictly from it | `git grep -nE -e 'pod install' -e 'pod update' -- ':!*.md' ':!*.pbxproj' ':!Pods'` | a CI file has `pod update`, or `pod install` without `--deployment` |
| Nothing follows a branch | `git grep -nE -e ':branch' -e 'branch:' -e ':head' -- Podfile` | a line is printed |
| Pods from Git are fixed | `git grep -nE -e ':git' -e 'git:' -- Podfile` | a line has no `:commit`. A tag can be moved |
| Sources are encrypted | `git grep -n 'http://' -- Podfile Podfile.lock` | a line is printed |
| Only the expected programs run | the command of step 3 in Setup | a hook, plugin or script phase that nobody can explain |
| CI runs the checks | read the CI files | one of the lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge' -- ':!Pods'` | an update bot merges by itself |

`SPEC CHECKSUMS` in the lock file are checksums of the podspecs, not of the source. Say so in the report. Committing `Pods/`
closes this gap, because a changed source then shows up in the diff; propose it when pods stay.

The lines for CI, as plain shell lines:

```
pod install --deployment
<path>/surgeon check --ecosystem cocoapods
```

When no pod is left, only the second. `references/helper.md` says how CI gets `surgeon`. Ask the developer before you
edit a CI file.

### The report

Write it to `dependency-surgeon-report.md` in the root folder, after the template in `SKILL.md`. Write under advisories:
"not checked, because there is no advisory database for CocoaPods", and what was looked up by hand.

## 9. Upstream fix check

```
surgeon check --ecosystem cocoapods
```

The exit codes and the options are those in `go.md`, "Upstream fix check". What differs: every entry has
`"skipped": "no advisory database"`, and that does not change the exit code. **Exit code 0 says only that the
dependency guard found nothing.** It is not a clean result for the copied code.

So look for fixes by hand, for each entry (network; ask first): the advisories as in step 2, and the releases and
commits of the library's repository after the copied version. Fixes can be there although the public registry has
no new version. Get both states with `git clone` into `<temp>`, and compare every kept file:
`diff -u <old folder>/<file> <new folder>/<file>`.

**Port** the fix as in `go.md`: the upstream test first, then the change, the security check, the baseline, and an
item in `applied_fixes`. Without an advisory, write the commit in its place:

```json
{"advisory": "GHSA-0000-0000-0001", "from_version": "1.0.1", "date": "2026-12-29"}
```

## Audit only

Run in audit mode: Setup, step 1, the scan of step 2, and `surgeon check --ecosystem cocoapods` when a manifest exists.
When `Pods/` is there and the scan accepts it, leave out `pod install`. When `Pods/` is committed and does not fit, do
not install: say so and stop. The trial build is **not** run: it changes the `Podfile`. Say in the report that usage is
a hint and was not confirmed. The only file written is the report.

## Pitfalls

**Methods that are swapped at load time.** A pod with `+load` can change what a class of Apple does. The app then
depends on it without naming it. In a test, a copy without its `+load` compiled without a warning, and only the self-test failed.

**`use_frameworks!`.** With it every pod is a module of its own; without it Objective-C pods are found by their headers.
Adding or removing the line changes the imports of the whole app. Leave it as it is.

**`post_install` hooks** often change build settings of one pod by its name. After a removal the hook does nothing or
fails. Read it at every removal.

**Resource bundles.** `Bundle(for:)` and `bundleForClass:` return the bundle of the framework. For copied code that is the
app. A missing picture is no error: look at the screen.

**Test targets** with `inherit! :search_paths` see the pods of the app without a line of their own. Build the tests too
before you call a pod unused.

**Subspecs.** All subspecs of a pod share one folder and one version. When the app needs only one, naming it as
`<pod>/<subspec>` is a way to have less code without removing the pod.

**Pods for other platforms** are named as needs in the lock file but are not installed. The scan leaves them out.

**The module has another name than the pod.** `import` uses the module: look in `packages` of the scan record, or in the
`.modulemap` below `Pods/Target Support Files/<pod>/`.
