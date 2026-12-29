# Swift Package Manager (Swift, Objective-C): commands for each step, and the traps

## Paths

- Two kinds of app are meant here. A **package app** has a `Package.swift` in its root folder. An **Xcode app** has an
  `.xcodeproj` or `.xcworkspace` there and no `Package.swift`. Where the commands differ, both are given.
- Copied code: `Sources/<target>/ThirdParty/<name>/` in a package app, `<app folder>/ThirdParty/<name>/` in an Xcode
  app, where `<app folder>` holds the source of the app's target. Code that has to stay a module of its own goes to
  `ThirdParty/<name>/` in the root; step 6 says when. Below, `<copied>` is the folder of one library.
- The manifest is `ThirdParty/manifest.json` in the root folder.
- Pass `--ecosystem swiftpm` to every `surgeon` command. An Xcode app whose last package is gone is not recognised
  without it. Pass `--module-root .` to `surgeon unused`.
- For an Xcode app add `--packages-dir <temp>/packages` to `surgeon scan` and `surgeon check`: see Setup.

`SKILL.md` says what to do in each step. This file says how to do it for an app that gets its libraries from the
Swift Package Manager. The step numbers are the same.

What is different from Go:

- **The build runs code of others.** `swift build`, `swift package` and `xcodebuild` run the `Package.swift` of every
  package, and macros and build plugins, on the developer's computer. The helper runs nothing: it reads the files.
- **A module is a border.** Code that moves into the app loses its module name, and with it `public`, `Module.name`,
  `Bundle.module` and the settings in its manifest.
- **The scan goes by imports, not by names.** Swift does not say which name comes from which module.
- **Objective-C is linked by name at run time.** A missing category or class compiles and then crashes. Only tests
  and the running app show it.

Conventions:

- Run the commands in the root folder, unless a step says otherwise.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make it once with
  `mktemp -d` and delete it at the end of the run.
- `<Module>` is the name behind `import`, `<product>` the name in the target's dependencies, `<name>` the last part of
  the package's address without `.git`. They can all differ: `swift-argument-parser` has the module `ArgumentParser`.
- `<dir>` is the field `dir` of the scan record: the checkout of the package. Never change a file there.
- `<xcode>` stands for this, always with the same folders:

  ```
  xcodebuild -scheme <scheme> -destination '<destination>' -derivedDataPath <temp>/derived -clonedSourcePackagesDirPath <temp>/packages CODE_SIGNING_ALLOWED=NO
  ```

  With several projects in the root add `-project <file>`; with an `.xcworkspace` add `-workspace <file>`.

**Any version of Swift and Xcode works**, also later ones than this file knows. Take the versions from the project, and
never raise `swift-tools-version`, a language mode or a deployment target to make a step pass. When the installed tool
does not know an option, `swift build --help` or `xcodebuild -help 2>&1` lists what it has:

| When this is not known | Use |
|---|---|
| `swift build --force-resolved-versions` | `--only-use-versions-from-resolved-file` or `--disable-automatic-resolution` |
| `xcodebuild -onlyUsePackageVersionsFromResolvedFile` | `-disableAutomaticPackageResolution` |
| `exact: "1.0.1"` in a manifest | `.exact("1.0.1")`; the tools version in line 1 decides, not the tool |

Out of scope: libraries from Carthage and frameworks that were added by hand. `not_covered` in the scan lists a `Cartfile`
and the frameworks. Name them in the report; do not count them as removed or kept. Libraries from CocoaPods are not in
this scan: a `Podfile` is another ecosystem, with its own run (`cocoapods.md`).

## Setup

1. `swift --version`, and for an Xcode app `xcodebuild -version`. When one is missing, stop and tell the developer.
2. Before the first build tell the developer: "Building runs the `Package.swift` files, macros and build plugins of your
   packages on this computer, and may download packages. May I?"
3. Get the helper program `surgeon`: see `references/helper.md`.
4. Get the packages (network, unless they are in the cache):

   - Package app: `swift package resolve`. They are then in `.build/checkouts`. When the project builds in another folder
     (`--scratch-path`), pass that folder with `--packages-dir`.
   - Xcode app. When it also has a `Podfile`, run `pod install --deployment` first: it does not build without `Pods/`.

     ```
     xcodebuild -resolvePackageDependencies -scheme <scheme> -derivedDataPath <temp>/derived -clonedSourcePackagesDirPath <temp>/packages
     ```

     **With a workspace always add `-workspace <file>`**, here and in rung 1. Without it Xcode reads the project
     alone, ends with 0, and writes a second lock file into the `.xcodeproj`. The first command under "The baseline"
     lists the schemes.

     `--packages-dir` gets `<temp>/packages`, the folder that has `checkouts` in it, not `checkouts` itself.
5. `Package.resolved` must be there now, and `git status --porcelain` must still print nothing. When `Package.resolved` is new or changed, it did not match the
   project: show the developer the difference and stop.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by an earlier run, may
  be listed. `.build` and `xcuserdata` must be ignored by git; ask before you add them to `.gitignore`.
- `git ls-files '*Package.resolved'` prints the lock file: beside `Package.swift`, or in the `.xcodeproj` or
  `.xcworkspace` under `xcshareddata/swiftpm`. When it prints nothing and the app has packages, ask whether you may add
  it: without it nobody knows which versions are shipped. With a workspace, the file in the workspace counts, and one
  that is left in the project says nothing. The helper stops when the two disagree.
- **The baseline**, used again in every later step.

  Package app:

  ```
  swift build --build-tests --force-resolved-versions
  swift test
  ```

  Xcode app. The first two commands list the schemes and the destinations; ask which scheme is shipped:

  ```
  xcodebuild -list -clonedSourcePackagesDirPath <temp>/packages
  xcodebuild -scheme <scheme> -showdestinations -derivedDataPath <temp>/derived -clonedSourcePackagesDirPath <temp>/packages
  <xcode> build test > <temp>/build.txt 2>&1; echo $?
  grep -E -e 'Executed [0-9]+ test' -e 'Test run with' <temp>/build.txt
  ```

  A destination is `platform=macOS`, or `platform=iOS Simulator,name=<name>`. Write the output to a file: after a pipe
  the exit code is that of the last program. Leave out `CODE_SIGNING_ALLOWED=NO` when tests need the keychain, an app
  group or another entitlement.
- **Count the tests that ran.** XCTest writes `Executed <n> tests`, Swift Testing `Test run with <n> tests`; an app can
  have both, and each says nothing about the other. A scheme can pass without running any. `swift test` ends with 1 and
  `no tests found` when there are none: that is not a red baseline. Leave `swift test` out, ask how the app is tested,
  and take that command instead: a self-test, a run with a known result.
- A package app for iOS only does not build with `swift build`, which builds for this computer. Use `<xcode>` in its
  folder: `xcodebuild -list` shows its schemes.
- Package count: the number of records in the scan of step 2 with `test_only` false, and the number of all.
- Size. Package app: `swift build -c release`, then `ls -l "$(swift build -c release --show-bin-path)/<program>"`.
  Xcode app: `du -sk <temp>/derived/Build/Products/<configuration>/<app>.app`, after a build with
  `-configuration Release`.
- Lowest platform: `platforms:` in `Package.swift`, or `<xcode> -showBuildSettings 2>/dev/null | grep DEPLOYMENT_TARGET`.
  It decides what rung 2 can use. Ask which platforms are shipped; run the baseline for each.
- Permission for lookups. Ask: "Which of your packages are public? May I send their addresses and versions, such as
  `github.com/apple/swift-log` 1.0.0, to `api.osv.dev`, to find known vulnerabilities?" Without a yes, add `--offline`
  to every `surgeon scan` and `surgeon check`.
- When `ThirdParty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --ecosystem swiftpm --dir . > <temp>/scan.json
```

An address does not say whether everybody can read the repository. So the scan looks up nothing by itself:
`advisories` is `null`, which is not a clean result. With the developer's yes, name the public ones before you choose a
rung, for example `--public 'github.com/apple/*,github.com/owner/name'`. It cannot be used together with `--offline`.
A package that is pinned to a branch or a revision, or that comes from a repository in a local folder, is never looked
up, and `advisories` stays `null`. Few advisories
exist for Swift packages: an empty list says little. Look at the releases page too, when the developer allows it.

One record per package. The fields are those in `go.md`, "Scan". What differs:

| Field | Meaning here |
|---|---|
| `module` | the address without `https://` and `.git`, such as `github.com/owner/name`; for a repository in a local folder only its name |
| `version` | the version, or the revision when the package is pinned to a branch or a revision |
| `direct` | the app's own `Package.swift` or Xcode project names it |
| `used` | an import, header, storyboard, property list or class name in a text leads to it; or a used package needs it; or it can be used without being named, see below |
| `test_only` | a guess: only folders whose name ends in `Tests`, and test targets, lead to it |
| `packages` | the modules that the app imports |
| `packages_in_build` | all targets of the package that these lead to |
| `symbols` | `<Module>.*` for an import, `<Module>.<name>` only where the app writes the module's name |
| `lines_reachable` | whole files of the targets in `packages_in_build`. The app really uses less |
| `only_needed_by_this` | the packages that leave with it |

- `reachability` is `files`. `deadcode_available` is `false`; ignore it.
- To see which names the app uses, read the files that import the module, and do the trial of step 5.
- **`used: true` with empty `packages`** on a direct package: no import was found. Another package needs it, or the helper
  cannot tell: the package has a program or a command plugin, is a library without source, has Objective-C code that
  starts by itself, or a manifest that it cannot read. Look at the scripts and the CI files, and ask, before you remove
  one.
- `used: false` on a direct package is a good candidate for rung 1. The build decides.
- The flags are for the targets in use, and for the whole package when it is unused.
- Why a package is there: `swift package show-dependencies`. For an Xcode app search the manifests:
  `grep -nE '[.]package *[(]' <temp>/packages/checkouts/*/Package*.swift`.

## 3. License gate

The text is in `<dir>/<file>` for each file in `license.files`. Only the root folder of the checkout is looked at:
`none` means that there is no such file there. Look in the folders below, and in the file headers, before you ask.
`unknown` also stands for a license file that is a link out of the checkout.

An app that shows the licenses of its libraries, in a settings bundle for example, needs an entry for copied code too.

Everything else is in `licenses.md`.

## 4. Complexity gate

- Size for the vendoring limit: `lines_reachable`, plus that of each package that must be copied too. It counts whole
  targets. When the app uses a few names only, find the files that declare them and what those need, and tell the
  developer both numbers.
- Size for a large library: `lines_total`, plus that of each package in `only_needed_by_this`.
- Flags that forbid copying without asking:

| Flag | Meaning |
|---|---|
| `binary` | a library without source, so its number of lines is unknown, also when it is given as 0. It cannot be copied as a slice: rungs 1 to 3, or keep |
| `macro` | a program that runs inside the compiler. It brings `swift-syntax`. Write out by hand what it generates, see Pitfalls |
| `build_plugin` | a program that runs during the build. Its result can be committed instead, see Pitfalls |
| `c_code`, `asm` | C, C++ or assembler: memory errors are possible. In a package app it needs a module of its own |
| `unsafe_flags` | the manifest passes flags to the compiler past the checks |
| `dynamic_lookup` | looks for classes or methods by name: search the texts too |

- Flags that call for care:

| Flag | Look for |
|---|---|
| `objc` | Objective-C: categories, `+load`, headers. It needs a module of its own in a package app |
| `resources` | pictures, texts, a privacy manifest, found through `Bundle.module` |
| `net`, `exec`, `fs` | does the package need them for its purpose? `Data(contentsOf:)` gives both `net` and `fs`, because the address can be either |
| `computed_manifest` | the manifest builds its targets in code: sizes and flags are for the whole package |
| `not_restored` | a binary target was not downloaded: go back to Setup, point 4 |

To move to a fixed version before copying (network; ask first). Package app: change the version in `Package.swift`,
then `swift package update <name>`. With a name it moves only that package and what it needs. Xcode app: change
`minimumVersion` or `version` of the package in `project.pbxproj` (see "Changing an Xcode project"), then the resolve
command of Setup. Look at `git diff -- '*Package.resolved'`: no other package may move without need. Then the baseline
and a new scan.

For rung 2, the platform now does what many packages were written for. Check it against the lowest platform of step 1:

| Need | Built in | iOS | macOS |
|---|---|---|---|
| requests with `await` | `URLSession.shared.data(from:)` | 13 | 10.15 |
| JSON | `Codable`, `JSONDecoder` | all | all |
| hashes, HMAC, AES, signatures | `CryptoKit` | 13 | 10.15 |
| secrets on the device | `SecItemAdd` and the others of `Security` | all | all |
| logging | `os.Logger` | 14 | 11 |
| is there a network? | `NWPathMonitor` of `Network` | 12 | 10.14 |
| concurrent work, promises | `async`, `Task`, actors | 13 | 10.15 |
| streams of values | `Combine` | 13 | 10.15 |
| a picture from the network (SwiftUI) | `AsyncImage` | 15 | 12 |
| navigation by value (SwiftUI) | `NavigationStack` | 16 | 13 |
| tell views of a change | `@Observable` of `Observation` | 17 | 14 |
| charts | `Charts` | 16 | 13 |
| patterns in text | `Regex`, `RegexBuilder` | 16 | 13 |
| dates and numbers for people | `formatted()` | 15 | 12 |
| Markdown in one line | `AttributedString(markdown:)` | 15 | 12 |
| a lock | `OSAllocatedUnfairLock`; `Mutex` of `Synchronization` | 16; 18 | 13; 15 |
| store objects | `SwiftData` | 17 | 14 |

The Swift compiler reports a call that needs a later platform as an error, Objective-C only as a warning. `AsyncImage`
keeps no pictures on disk, and `Codable` is stricter than most JSON libraries: pin the behaviour first.

## 5. Coverage of the call sites

1. **Find the imports:**

   ```
   git grep -nE -e 'import +([a-z]+ +)?<Module>([^A-Za-z0-9_]|$)' -e '# *import +[<"]<Module>/' -- '*.swift' '*.h' '*.m' '*.mm' '*.pch'
   ```

2. **The trial** finds the call sites. Start from a state that is staged or committed (see "Checkpoint and undo"). Put `//`
   before each of these import lines, then build into a file, `swift build --build-tests > <temp>/trial.txt 2>&1` or
   `<xcode> build-for-testing > <temp>/trial.txt 2>&1`, and sort the output:

   ```
   sed $'s/\x1b\\[[0-9;]*m//g' <temp>/trial.txt | grep -E '[.](swift|m|mm|h|c|cpp):[0-9]+:[0-9]+' | grep 'error' | sort -u
   ```

   Each line is a use: `cannot find 'slugify' in scope`, or in Objective-C `no visible @interface`. The compiler stops
   early and does not always name all of them: change what it names, or put `//` before it, and build again. When nothing
   is printed, look at the exit code and the end of the file. A build that failed for another reason proves nothing. Then
   undo, also when a command failed on the way:

   ```
   git restore --worktree -- .
   ```

   `git status --porcelain` must be as before, and the baseline must pass.
3. **What the compiler does not see.** Search for the module as a word:

   ```
   git grep -nw '<Module>' -- ':!*Package.resolved'
   ```

   `customModule` in a storyboard or `.xib`, a class name in a property list, texts such as `"<Module>.Name"`, and
   `#if canImport(<Module>)` are uses. The last is the worst: without the package the other branch is built, and
   nothing is reported. Search for the class names of an Objective-C library in the same way.
4. Measure. Package app: `swift test --enable-code-coverage`, then `swift test --show-codecov-path` prints a JSON file; or,
   on macOS, read it with the line numbers, where a `0` marks a line that did not run:

   ```
   xcrun llvm-cov show -instr-profile "$(find .build -name default.profdata | head -1)" "$(find .build -path '*.xctest/Contents/MacOS/*' -type f | head -1)" <file>
   ```

   Package app without a test target, with its self-test. `<bin>` is what
   `swift build --scratch-path <temp>/cov --show-bin-path` prints:

   ```
   swift build --enable-code-coverage --scratch-path <temp>/cov
   LLVM_PROFILE_FILE=<temp>/self.profraw <bin>/<program> <self-test arguments>
   xcrun llvm-profdata merge <temp>/self.profraw -o <temp>/self.profdata
   xcrun llvm-cov show -instr-profile <temp>/self.profdata <bin>/<program> <file>
   ```

   Xcode app: `<xcode> -enableCodeCoverage YES -resultBundlePath <temp>/tests.xcresult test`, then
   `xcrun xccov view --report <temp>/tests.xcresult` lists every function. The folder must not exist before.
5. Write a characterization test for each call site that is not covered, with the framework that the app's tests use
   already, XCTest or Swift Testing. Without tests extend the self-test that the app has. When it has none, ask whether a
   test target may be added; in an Xcode app the developer adds it. The test pins what the code does now, wrong input
   included. Run it against the **original** package: it must pass before anything moves.

## 6. Surgery, one dependency at a time

### Rung 1: delete

First the search of step 5, point 3. Then remove the package from the project.

**Package app.** Delete the `.package(...)` entry, and its product from the `dependencies` of every target, in
`Package.swift` and in each `Package@swift-*.swift`. Then:

```
swift package clean
swift build --build-tests
git diff -- '*Package.resolved'
git grep -niw '<name>' -- '*Package*.swift' '*Package.resolved'
```

`swift package clean` matters. Without it the module of the removed package is still in `.build`: an import that you
forgot still compiles, and only the linker fails, or nothing does. The difference must only remove packages.
`Package.resolved` disappears with the last package; that is right. The last command must print nothing but the path of
the copied code.

**Xcode app.** See "Changing an Xcode project". Then:

```
xcodebuild -resolvePackageDependencies -scheme <scheme> -derivedDataPath <temp>/derived -clonedSourcePackagesDirPath <temp>/packages
<xcode> clean
<xcode> build test > <temp>/build.txt 2>&1; echo $?
git grep -niw -e '<name>' -e '<product>' -- '*.pbxproj' '*Package.resolved'
```

The first command takes the package out of `Package.resolved`. The build alone does not, also not with
`-onlyUsePackageVersionsFromResolvedFile`. **When it was the last package, Xcode can leave the old file as it is**: delete
it, or `surgeon check` goes on asking for the package. The last command must print nothing but
the path of the copied code and names of the app's own.

When the lock file still has the package, another one needs it: then the app's own line could go, and the package stays.
Run the baseline. For an app with a user interface, start it.

### Changing an Xcode project

`project.pbxproj` belongs to Xcode. Ask:

```
The package <name> has to leave the Xcode project. Who does it?
1. You, in Xcode: the project, tab "Package Dependencies", select it, "-". Tell me when it is done (default)
2. I edit project.pbxproj. Close the project in Xcode first
```

For 2, `grep -n -e '<product>' -e '<name>' <project>.xcodeproj/project.pbxproj` shows the places. Remove, for the package:

- the object with `isa = XCRemoteSwiftPackageReference`, and its line in `packageReferences`;
- each object with `isa = XCSwiftPackageProductDependency` that refers to it, and its line in
  `packageProductDependencies` of every target;
- each `PBXBuildFile` with that object as `productRef`, and its line in `files` of a build phase.

An object without a comment is found by its ID of 24 characters. Then `plutil -lint <file>` must say `OK`, no removed ID
may be left in the file, and `git diff` must show nothing else.

**Adding files.** `grep -c PBXFileSystemSynchronizedRootGroup <file>`: when it is not 0, and the folder of the app is one
of these groups, Xcode takes every file in the folder by itself. That includes the license, which then lies in the app as
a resource; harmless, and the developer can take it out of the target in Xcode. In a project without such groups each file
needs an entry: ask the developer to add the folder in Xcode, to the target that uses it. When you may edit the project
and CocoaPods is installed, use the Ruby script in `cocoapods.md`, "Path A", with the folder of the copied code.

### Path A: vendor the slice (rung 4)

**Where the code goes.** The default is **files in the app's own target**. It needs no change of the project beyond the
removal, everything can be `internal`, and no module is left. Make it a **module of its own**, a local target or
package, when one of these is true:

- it has resources that it finds through `Bundle.module`;
- it has C or Objective-C code and the app is a package app. In an Xcode app such files can go into the app's target:
  `#import <Module/X.h>` becomes `#import "X.h"`, and Swift sees them through the app's bridging header;
- several targets of the app use it, such as an app and its extension;
- its names clash with those of the app, or its class names are stored or looked up as `<Module>.Name`;
- it needs its own compiler settings or language mode.

| | Files in the app's target | Module of its own |
|---|---|---|
| `import <Module>` in the app | goes, in every file | stays as it is |
| `<Module>.name` in the app | becomes `name` | stays as it is |
| `public` | becomes `internal`; leave the word out | must stay on what the app uses |
| resources | `Bundle.module` has to be replaced in an Xcode app | `Bundle.module` still works |
| class names at run time | `<App>.Name` | `<Module>.Name`, as before |

**Files in the app's target:**

1. **Copy** the files with the names from the trial, from `<dir>`, with the license and notice files:
   `chmod -R u+w <copied>` afterwards, because checkouts are read-only. Copy more files when the compiler names what is
   missing; do not guess. Two files of one target may not have the same name, in whatever folder (`Filename ... used
   twice`): rename the copied one, to `<name>+Text.swift` for example.
2. **Rewrite.** Remove the import lines. Remove `<Module>.` only where it stands for the module, not for a type of the
   same name. In the copy leave out `public`, turn `open` into nothing, and delete `@frozen`, `@inlinable`,
   `@usableFromInline` and `@_exported import`. An `internal` struct gets an initializer from the compiler that a
   `public` one had to write.
3. **Clashes.** `invalid redeclaration` or `ambiguous use`: the app has the same name, often in an extension of `String`
   or `View`. Rename the copied one. When both do the same, use the app's.
4. **Settings that stayed behind.** Read the package's manifest for `swiftSettings`, `cSettings`, `linkerSettings` and
   `swiftLanguage...`. Names from `define` have to be defined in the app or their `#if` resolved. **`SWIFT_PACKAGE` is
   defined only in a package**: in an Xcode app `#if SWIFT_PACKAGE` takes the other branch.
5. In a package app, SwiftPM warns about the license file: add it to `exclude` of the target, with its path below the
   folder of the target.
6. **Remove the package** as in rung 1.

**A module of its own, package app.** Copy the target's folder to `ThirdParty/<name>/`, add it to `Package.swift`, and
put its name into the `dependencies` of the targets that use it. Then remove the package as in rung 1:

```swift
.target(name: "<Module>", path: "ThirdParty/<name>", exclude: ["LICENSE"]),
```

Take `resources`, `publicHeadersPath`, `sources` and the settings of the target over from the package's manifest.

**A module of its own, Xcode app.** `ThirdParty/<name>/` becomes a small package: a `Package.swift` of your own with one
library and one target, and the source in `Sources/<Module>/`. The developer adds it in Xcode ("Add Package
Dependencies", "Add Local"), after the remote one is removed. In `project.pbxproj` it is an
`XCLocalSwiftPackageReference` with a `relativePath`. The helper counts it as the app's own code.

**Packages the copied code needs** came with it; now the app needs a line of its own for each, with the exact version from
`Package.resolved`. Finish the package that needs the others first, its pruning included: that often removes the need for
some of them. Then give each one that is still needed the same treatment: license gate, copy, prune.

**Prune in rounds.**

1. `surgeon unused --ecosystem swiftpm --dir <copied> --module-root .` lists types, functions, methods and variables
   whose name is mentioned nowhere else in the app. It counts words, so it misses some: a method `reverse` stays as long
   as anything has that name.
2. Delete them, each with the comment above it. In Objective-C delete the declaration in the header and the code.
3. Run the baseline. Repeat until nothing more is reported: each round makes others unused.
4. Then read what is left. The compiler warns about unused local values and about nothing else.

### Never delete without asking

Anything with `@objc`, `@IBAction`, `@IBOutlet`, `@IBInspectable`, `dynamic` or `override`; what a protocol asks for;
`+load`, `+initialize` and functions with `constructor`; categories in Objective-C; `init(coder:)`, `CodingKeys`,
`encode` and `init(from:)`; stored properties of a type that is `Codable`, `Equatable` or `Hashable`, or that `Mirror`
reads; classes that a storyboard, a property list or a text names; `#if` branches for a platform that is shipped. The
helper leaves out most of them; that it lists something is no proof.

### Path B: use the platform, or reimplement (rungs 2 and 3)

1. Write the replacement from the package's documentation and from the characterization tests. See section 7 of
   `licenses.md`.
2. Change the call sites and the imports.
3. Remove the package as in rung 1.

### Checkpoint and undo

As in `go.md`, "Checkpoint and undo": `git add -A` after a pass; to undo a failed one, `git restore --worktree -- .` and
`git clean -fd`, with the same warnings. Then clean the build, `swift package clean` or `<xcode> clean`, and resolve as in
Setup, point 4. Ask the developer to close the project in Xcode first: it writes files back.

## 7. Security check of the derived code

The checklist is in `security-check.md`. The Swift and Objective-C side of it:

- Search patterns for area 1:

  ```
  grep -rnE "import +(Network|CFNetwork|WebKit|JavaScriptCore)|URLSession|URLRequest|NSURLConnection|NWConnection|CFSocket|CFStream|WebView|contentsOf|\bProcess\b|NSTask|posix_spawn|dlopen|dlsym|NSClassFromString|NSSelectorFromString|performSelector|method_exchangeImplementations|class_(add|replace)Method|\+ *\(void\) *(load|initialize)|constructor|unsafeBitCast|Unsafe[A-Z]|FileManager|FileHandle|ProcessInfo|getenv|UserDefaults|UIPasteboard|NSPasteboard|SecItem|kSec|identifierForVendor|ASIdentifierManager|base64|(\\\\x[0-9a-fA-F]{2}){8,}|(0x[0-9a-fA-F]{1,2}, *){16,}|[A-Za-z0-9+/=]{120,}" <copied>
  ```

- Tools: the compiler without new warnings. Package app: `swift test --sanitize=address` and
  `swift test --sanitize=thread`; without a test target
  `swift run --sanitize=address <program> <self-test arguments>`. Xcode app: `<xcode> analyze`, which reads C and Objective-C, and
  `<xcode> -enableAddressSanitizer YES test`. Use SwiftLint only when the project already has it.
- Weaknesses to read for: `!`, `try!`, `as!` and an index without a check on outside input, which stop the app; `try?`
  that hides an error; arithmetic on outside numbers, which stops the app on overflow; `Unsafe...Pointer` without a check
  of the length; `NSKeyedUnarchiver` without secure coding; a `URLSession` delegate that accepts every certificate;
  exceptions in `NSAppTransportSecurity`; a file name from outside joined to a path; an `NSPredicate`, a format string or
  JavaScript made from outside text; `==` on secrets; secrets in `UserDefaults` or in the log; `@unchecked Sendable` and
  `nonisolated(unsafe)`.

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

Add one item to `entries` per dependency. `module` and `version` are those of the scan record. `packages` has one item per
copied file, with its path in the package, and an empty `symbols` list, because the advisories name no functions:

```json
{
  "ecosystem": "swiftpm",
  "module": "github.com/example/parselib",
  "version": "1.0.0",
  "origin": "public",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-29",
  "path": "Sources/App/ThirdParty/parselib",
  "packages": [{"path": "Sources/Parselib/Parse.swift", "symbols": []}],
  "security_findings": [],
  "applied_fixes": []
}
```

`origin` is `public` or `private`, as the developer said in step 1. A private name is never sent anywhere. Without the
field an online `surgeon check` cannot look the entry up, and ends with exit code 2.

For a dependency that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or folder of the replacement,
and `packages` is `[]`. When the replacement is in several files, name the folder that holds them, or the most
important file. When the file exists, add items to its lists, leave the other items as they are, and update
`skill_version`.

A dependency that stays gets an item in `kept`, with the name from the scan record. It covers the packages that only it
needs:

```json
{"ecosystem": "swiftpm", "module": "github.com/example/genkit", "reason": "macro, needs swift-syntax", "date": "2026-12-29"}
```

Then run `surgeon check --ecosystem swiftpm`, for an Xcode app with `--packages-dir <temp>/packages`. It must accept the
manifest, and `unlisted` must hold only dependencies that are not decided yet. When it asks for the packages although none
is left, an old `Package.resolved` is still there: see rung 1.

### Numbers for the report

- Packages: the numbers of step 1 from a new scan.
- Third-party lines before: the sum of `lines_total` of the records with `used: true` in the first scan. After: the same
  sum from a new scan, plus the copied code:
  `find <copied> \( -name '*.swift' -o -name '*.[hmc]' -o -name '*.mm' -o -name '*.cpp' \) -type f -exec cat {} + | wc -l`.
- Sizes: the commands of step 1 again.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| The lock file is committed | `git ls-files '*Package.resolved'` | the app has packages and it prints nothing |
| It matches the project | `swift build --force-resolved-versions`, or `<xcode> -onlyUsePackageVersionsFromResolvedFile build` | it fails |
| CI builds strictly from it | `git grep -nE -e 'swift +build' -e 'swift +test' -e 'swift +run' -e xcodebuild -- ':!*.md'` | a line without the option above |
| Versions, not branches | `git grep -nE -e 'branch: *"' -e '[.]branch[(]' -e 'revision: *"' -e '[.]revision[(]' -e 'kind = branch' -e 'kind = revision' -- '*Package*.swift' '*.pbxproj'` | a line is printed and the developer gives no reason |
| Only expected sources | `git grep -hE -e '"location"' -e '"repositoryURL"' -- '*Package.resolved'` | an address that the developer does not expect, or one with `http:` |
| No check is turned off | `git grep -nE -e skipMacroValidation -e skipPackagePluginValidation -e disable-sandbox -e unsafeFlags -- ':!*.md'` | a line is printed and the developer gives no reason |
| Libraries without source | `git grep -n binaryTarget -- '*Package*.swift'`, and the flag `binary` in the scan | one has a `url` and no `checksum`, or no reason to stay |
| CI runs the checks | read the CI files | one of the lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge'` | an update bot merges by itself |

`Package.resolved` has the revision of each package, and git checks that the content belongs to it. A tag that is moved
later changes nothing as long as the file is kept.

The lines for CI (they use the network). Package app:

```
swift build --build-tests --force-resolved-versions
swift test --force-resolved-versions
<path>/surgeon check --ecosystem swiftpm
```

Xcode app, with a `<packages>` folder of the CI machine:

```
xcodebuild -scheme <scheme> -destination '<destination>' -clonedSourcePackagesDirPath <packages> -onlyUsePackageVersionsFromResolvedFile build test
<path>/surgeon check --ecosystem swiftpm --packages-dir <packages>
```

`surgeon check` reads the checkouts, because `Package.resolved` does not say which package needs which. So it runs after
the build. Ask the developer before you edit a CI file.

### The report

Write it to `dependency-surgeon-report.md` in the root folder, after the template in `SKILL.md`.

## 9. Upstream fix check

```
surgeon check --ecosystem swiftpm
```

For an Xcode app that still has packages do Setup, point 4, first, and add `--packages-dir <temp>/packages`. The exit codes
and the options are those in `go.md`, "Upstream fix check".

In `surgeon check` every advisory on copied or rewritten code is `check_by_hand`, because these advisories name no functions. The exit code
does not change for them: always look at the number in `check_by_hand`. Read each advisory, find the code it is about, and
decide from the kept files:

- the vulnerable code was not copied, or was pruned away: say so in the report;
- it was kept: port the fix.

An advisory about code that was not copied comes back as `check_by_hand` in every run. Repeat the reason in each report.

**Get the sources** of the copied version and of the fixed one (network; ask first). This only downloads and runs nothing.
The first command shows how the tags are written, `1.0.1` or `v1.0.1`:

```
git ls-remote --tags https://<module>
git clone -q --depth 1 --branch <old tag> https://<module> <temp>/old
git clone -q --depth 1 --branch <fixed tag> https://<module> <temp>/new
```

**Compare** each kept file: `diff -u <temp>/old/<file> <temp>/new/<file>`, with the paths from `packages`.

**Port** the fix as in `go.md`: the upstream test first, then the change, the security check, the baseline, and an item in
`applied_fixes`:

```json
{"advisory": "GHSA-0000-0000-0001", "from_version": "1.0.1", "date": "2026-12-29"}
```

## Audit only

Run in audit mode: Setup, step 1, the scan of step 2, the coverage commands of step 5, and
`surgeon check --ecosystem swiftpm` when a manifest exists. The trial is **not** run: it changes source files. Say in the
report that usage is a hint and was not confirmed. The build writes to `.build`, which git ignores, or to `<temp>`; look at
`git status --short` afterwards. Write no tests. The only file written is the report.

## Pitfalls

**Old build results.** After a removal the module can still be found in the build folder. Clean before you believe a green
build, and before you believe a strange red one.

**Categories and `-ObjC`.** A category adds methods to a class of the system, and nothing names the library where they are
called. The linker leaves out a category of a static library unless the app has `-ObjC` in "Other Linker Flags"; then the
app stops with `unrecognized selector`. Copied into the app's own target, categories are always there. Leave `-ObjC` in
place while other libraries are there.

**`@objc` and selectors.** `#selector` is checked by the compiler; `Selector("name:")`, `NSSelectorFromString`,
`performSelector`, key paths as text and bindings in a `.xib` are not. Search for the name without its colons.

**Class names in data.** A Swift class is called `<Module>.Name` at run time. After it moved into the app it is
`<App>.Name`. Storyboards with `customModule`, `NSClassFromString`, Core Data models, and above all archives that users
already have on disk (`NSKeyedArchiver`) hold the old name. Keep the module, or give the class its old name with
`@objc(...)` or `NSKeyedUnarchiver.setClass`, and test with an old file.

**`Codable` and `Mirror`.** The names of stored properties are the keys in the JSON, and the names of enum cases can be
values. A renamed or deleted one compiles and changes the data. Test with saved data.

**Resources.** `Bundle.module` is made by the build only for a package target with `resources`. In an Xcode app the files
go into the app and the code uses `Bundle.main`, in a framework `Bundle(for:)`. Look at each picture, text and font in the
running app: a missing one is no error.

**Privacy manifests.** A package can bring a `PrivacyInfo.xcprivacy`. When its code moves into the app, what the file
declares (reasons for `UserDefaults`, file dates and others, and collected data) has to be in the app's own file. Ask the
developer; the App Store checks it.

**Macros.** They cannot be copied like other code. In Xcode "Expand Macro" shows what one generates. Put that text in place
of the macro, one use at a time, and the package and `swift-syntax` leave together. For `@Observable` and others of the
platform nothing has to be done.

**Build plugins.** A generator can go while its output stays in the project as ordinary code. Ask first: from then on the
developer changes these files by hand, or makes them anew. Xcode refuses to run a macro or plugin that nobody has
approved, and `xcodebuild` fails with a line such as "Validate plug-in". Tell the developer; do not pass
`-skipPackagePluginValidation` or `-skipMacroValidation` without a yes.

**Binary targets.** An `.xcframework` has no source to read or prune. Rungs 1 to 3, or keep.

**Packages that pass others on.** With `@_exported import` the app uses names of a module that it never imports. An app can
also import a module of a package that it does not name, because another package brought it. Both show only after the
removal: do the build again from clean.

**Members without an import.** Extensions that a package adds can be visible in a file that does not import it, when
another file of the app does. The trial shows them only when all imports are out.

**Several platforms.** A build checks only the `#if os(...)` branches of its destination. Build for each shipped platform,
and in the release configuration too: `#if DEBUG` hides code.

**Several targets.** An extension, a widget, a watch app and the tests can share a package. Each target has its own line
for the product. Files that are copied into the app's target are missing in the others: that is a reason for a module of
its own.

**`Package@swift-<version>.swift`.** Swift takes the manifest that fits its version. Change all of them.

**The app's modules in local packages.** Many Xcode apps keep most of their code in packages in their own folders. Their
`Package.swift` files name the remote packages, not the project. The helper reads them; edit the one that has the line.
