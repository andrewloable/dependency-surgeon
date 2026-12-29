# Swift Package Manager fixtures

Small Swift and Objective-C apps that depend on made-up packages. SwiftPM takes packages only from git
repositories, which are not committed, so each fixture has two sides:

- a **committed** side, which the helper's tests read without Swift, Xcode or a network: the manifest or
  the Xcode project, `Package.resolved`, the source of the app, and `packages-static/checkouts/`, a
  stand-in for the folder with the checkouts;
- a **buildable** side for end-to-end runs: the source of each library in `lib/<name>/<version>/`, and
  `prepare.sh`, which makes a git repository with a tag per version and points the copy of the app to it.

## Conventions

- All packages are at `https://github.com/example/<name>`. No fixture refers to a real one.
- An app tests itself with the argument `--self-test`, so XCTest is not needed.
- A folder in `packages-static/checkouts/` is the same as `lib/<name>/1.0.0/`; `prepare.sh` stops when it
  is not. Change both.
- The manifests ask for an old `swift-tools-version`, so that many versions of Swift can build them.
- The revisions in `Package.resolved` are 40 zeros and the origin hash is 64 zeros.
- The packages, their authors and their `LICENSE` files are made up for the tests.
- Fake advisory IDs have the form `GHSA-0000-0000-000N`. In file names `_` stands for `/`.

## Fixtures

| Fixture | `Package.resolved` | What it is for |
|---|---|---|
| `app-mit` | version 3 | `minilib` 1.0.0 (MIT) has 10 public functions; the app uses 2, one of them with the module name in front. The address ends with `.git` |
| `app-gpl` | version 2 | the same library under GPL-3.0-only |
| `app-transitive` | version 1 | the app names `toplib`, which needs `baselib`; `toplib` also has a `Package@swift-5.9.swift` |
| `app-suspicious` | version 3 | `fmtlib` makes a hidden network call in the function the app uses. It is deliberate and harmless: it goes to the loopback address, port 9, where nothing listens |
| `app-vulnerable` | version 3 | `parselib` 1.0.0 with a saved advisory; the fixed 1.0.1 is beside it |
| `app-fixed` | none | a slice of `parselib` already copied into the app, with manifest; saved advisories, one about code that was kept and one about code that was not |
| `app-objc` | version 2 | `MiniObjc` is in Objective-C, with a category on `NSString`, and the app uses it from Objective-C. Needs macOS to build. The identity is in lower case, the folder is not |
| `app-binary` | version 3 | an Xcode project; `BinKit` has a `.binaryTarget`, an `.xcframework` without a library in it. Only for reading |
| `app-macro` | version 3 | `genkit` has a `.macro` and a build tool `.plugin`, and the app uses both. Only for reading |

`parselib` 1.0.0 crashes on an empty text; that bug is deliberate. Both versions also crash when a number is too
large for an `Int`: something for the security check to find. `app-fixed` has no `Package.resolved`
because SwiftPM writes none for an app without packages.

## Running them

`bash tests/test-fixtures.sh swiftpm`, from the root of the repository, works on a copy. It needs `git` and
`swift`; the version of neither matters. Fixtures without `lib/` are left out.

## What SwiftPM writes

These are examples, not a list of what is supported: go by the form of the files, not by a version.

- Recorded by running Swift 6.4.4 and Xcode 27.3, the only ones at hand, with manifests that ask for tools
  version 5.3, 5.5, 5.6, 5.9, 6.0 and 6.4, and with real packages.
- For older tools: the `Package.resolved` files that a public project committed in 2020 (tools version 5.0),
  2022 (5.5) and 2024 (5.9). They have the same forms. No older tool was run.
- What is marked *(read)* comes from the source of SwiftPM and was not seen in a real file.

**`Package.resolved`** is JSON. The form follows the tools version of the app's manifest, not the version of
the tool: Swift 6.4.4 still writes version 1.

| `version` | Seen with tools version | Form |
|---|---|---|
| 1 | 5.0, 5.3, 5.5 | `object.pins[]` with `package`, `repositoryURL`, `state` |
| 2 | 5.6, 5.9 | `pins[]` with `identity`, `kind`, `location`, `state` |
| 3 | 6.0, 6.4, and an Xcode project | as 2, and `originHash` beside `pins` |

- `state` has `revision` and `version`, or `revision` and `branch`, or only `revision`. Version 1 writes the
  missing ones as `null`; the others leave them out.
- An older file stays in its form when a newer tool finds it complete. The tool refuses a version number that
  it does not know (tried with 9).
- `package` in version 1 is the name in the manifest of the package: `FMDB` for the address `.../fmdb.git`.
  It is not the name of the folder. *(read)* It can be missing.
- `identity` is the last part of the address in lower case, without `.git`.
- `location` and `repositoryURL` are the address as it was written, with `.git` or a `/` at the end if it had
  one.
- `kind` is `remoteSourceControl`. *(read)* Also `localSourceControl`, with a path as `location`, and
  `registry`, with an identity `scope.name` and no revision. A pin can also have `originalLocation`, when a
  mirror is set.
- Packages from a folder (`.package(path:)`) are not in the file.
- An app without packages from elsewhere has **no** `Package.resolved`: SwiftPM removes one that is there.
- The file does not say which package needs which, nor which ones the app names itself.

**Where it is**

| App | `Package.resolved` |
|---|---|
| `Package.swift` | beside it |
| `App.xcodeproj` | `App.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/` |
| `App.xcworkspace` | `App.xcworkspace/xcshareddata/swiftpm/`; the project in it gets none |

A checkout can hold a `Package.resolved` of its own. It says nothing about the app.

**The folder with the packages** is `.build/` for a `Package.swift`. For Xcode it is `SourcePackages/` in the
derived data, or the folder given with `-clonedSourcePackagesDirPath`. The form is the same in each:

```
checkouts/<name>/                    the source, read-only, with a .git folder
repositories/<name>-<8 hex digits>/  bare clones
artifacts/<identity>/<target>/       downloaded binary targets
workspace-state.json
```

`<name>` is the last part of the address as it was written, without `.git` or a `/` at the end:
`SwiftyJSON` for the identity `swiftyjson`. The `location` of the pin gives it. When the app and a package
write the same address in different ways, the way of the app counts, so compare without regard to case.

**`workspace-state.json`** has the number 7 as `version`, and an `object` with

- `dependencies[]`: `packageRef` (`identity`, `kind`, `location`, `name`), `state` and `subpath`, the name of
  the folder in `checkouts/`. The `state` of a checkout has `checkoutState` with `revision` and `version` or
  `branch`. A package from a folder is here too, with the kind `fileSystem` and its full path;
- `artifacts[]`: `packageRef`, `targetName`, `kind`, `source` (`type`, `url`, `checksum`) and the full `path`;
- `prebuilts[]`, which was empty.

It has no edges either. It holds paths of the computer: do not commit it. Only the newest form was seen.

**Manifests of the packages** are the only place with the edges. A package can have several:
`Package.swift` and `Package@swift-<version>.swift`, and SwiftPM takes the one that fits the tool. They can
name different packages: `swift-custom-dump` 1.7.3 needs `swift-issue-reporting` in one and
`xctest-dynamic-overlay` in the other, and only the one that was used is in `Package.resolved`. They also name
packages that never reach `Package.resolved`, such as documentation plugins.

**In an Xcode project** the packages that the app names are in `project.pbxproj`, as objects with
`isa = XCRemoteSwiftPackageReference;` and a `repositoryURL`. An object
`isa = XCSwiftPackageProductDependency;` has the `productName` and, in `package`, the reference.
