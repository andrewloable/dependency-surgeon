# CocoaPods fixtures

Small macOS programs in Swift and Objective-C that depend on made-up pods. They are committed as `pod install`
leaves an app: `Podfile`, `Podfile.lock`, and in `Pods/` the sources of each pod and `Manifest.lock`. The
helper's tests read them without CocoaPods, Ruby, Xcode or a network.

`pod install` cannot be run on them, because the pods are in no spec repository. For end-to-end runs `build.sh`
compiles the sources of the pods and of the app directly.

## Conventions

- The app is in `<fixture>/app/`, its own code in `<fixture>/app/App/`. An app tests itself with the argument
  `--self-test`.
- All pods have names that start with `Example`. No fixture refers to a real one.
- CocoaPods wrote the lock files and `Pods/`, from a spec repository on the disk. After that two things were
  changed by hand: the address of that repository became `trunk`, and `PODFILE CHECKSUM` fits the committed
  `Podfile`.
- Of `Pods/Target Support Files/` only the `.modulemap` and the umbrella header of each pod are here. The Xcode
  projects are left out.
- `app-mit`, `app-gpl` and `app-swizzle` have pods in Objective-C, the others in Swift. `app-mit` and `app-gpl`
  use the pod from both languages; the app of `app-swizzle` is in Objective-C only.
- A version that is not in `Pods/` is in `lib/<name>/<version>/`.
- **Build only on a copy outside the repository.** `build.sh` refuses to run inside it.
- The pods, their authors and their `LICENSE` files are made up for the tests.
- Fake advisory IDs have the form `GHSA-0000-0000-000N`. OSV has no database for CocoaPods; the ecosystem
  `CocoaPods` in the saved advisories is made up too.

## Fixtures

| Fixture | What it is for |
|---|---|
| `app-mit` | `ExampleMiniLib` 1.0.0 (MIT) has 10 public methods; the app uses 2, one from Swift and one from Objective-C |
| `app-gpl` | the same pod under GPL-3.0-only |
| `app-transitive` | the app names `ExampleTopLib`, which needs `ExampleBaseLib` |
| `app-suspicious` | `ExampleFmtLib` makes a hidden network call in the function the app uses. It is deliberate and harmless: it goes to the loopback address, port 9, where nothing listens |
| `app-vulnerable` | `ExampleParseLib` 1.0.0 with a saved advisory; the fixed 1.0.1 is in `lib/` |
| `app-fixed` | a slice of `ExampleParseLib` already copied into the app, with manifest; saved advisories, one about code that was kept and one about code that was not. No pod is left, so the lock file is nearly empty |
| `app-subspec` | `Example-Kit` has the subspecs `Text` and `Color`, both installed; the app uses only `Text`. Its module has another name, `ExampleKit` |
| `app-swizzle` | `ExampleSwizzle` has a category on `NSBundle` and swaps a method in `+load`; the app also depends on the swap without naming the pod |
| `app-binary` | `ExampleBinKit` has only a compiled framework (`vendored_frameworks`). A text file stands for the compiled file, so this app cannot be built |

`ExampleParseLib` 1.0.0 crashes for an empty text; that bug is deliberate.

The `Podfile`s name an old macOS. A newer Xcode can refuse it when you make a real project from a fixture: raise it in
the copy. `build.sh` does not read it.

## Running them

`bash tests/test-fixtures.sh cocoapods`, from the root of the repository, works on a copy. It needs macOS with
Xcode or its command line tools; the version does not matter. CocoaPods is not needed.

## What CocoaPods writes

Recorded with CocoaPods 1.17.0, by running `pod install` on small projects with real and made-up pods. The
older forms were seen in lock files of public repositories, written by 0.29.0, 0.35.0, 0.37.2, 0.38.2, 0.39.0,
1.0.1, 1.1.1, 1.2.1, 1.5.3, 1.9.1 and 1.11.2; those versions were not run. What was only read in the source of
1.17.0 is marked so. These are examples, not a list of what is supported: go by the form of the file, not by
the version in its last line.

### Podfile.lock

The file is YAML in a narrow form: sections start in column 1, an empty line separates them, and lists and keys
are indented by two spaces per level. This is the order:

```
PODS:
  - Alamofire (5.12.2)
  - GoogleUtilities/Environment (8.1.5):
    - GoogleUtilities/Privacy
  - GoogleUtilities/Privacy (8.1.5)
  - LocalKit (0.1.0):
    - PromisesObjC (~> 2.0)
  - Moya (15.0.0):
    - Moya/Core (= 15.0.0)
  - Moya/Core (15.0.0):
    - Alamofire (~> 5.0)
  - PromisesObjC (2.4.1)
  - SnapKit (5.6.0)
  - SwiftyJSON (5.0.2)
  - Toast-Swift (5.1.1)
  - "UIImage+BlurredFrame (0.0.4)"

DEPENDENCIES:
  - GoogleUtilities/Environment
  - LocalKit (from `LocalKit`)
  - Moya (< 16, >= 14.0)
  - SnapKit (from `https://github.com/SnapKit/SnapKit.git`, branch `main`)
  - SwiftyJSON (from `https://example.com/SwiftyJSON.podspec`)
  - Toast-Swift (from `https://github.com/scalessec/Toast-Swift.git`, tag `5.1.1`)
  - "UIImage+BlurredFrame"

SPEC REPOS:
  https://github.com/example/Specs.git:
    - "UIImage+BlurredFrame"
  trunk:
    - Alamofire
    - GoogleUtilities
    - Moya
    - PromisesObjC

EXTERNAL SOURCES:
  LocalKit:
    :path: LocalKit
  SnapKit:
    :branch: main
    :git: https://github.com/SnapKit/SnapKit.git
  SwiftyJSON:
    :podspec: https://example.com/SwiftyJSON.podspec
  Toast-Swift:
    :git: https://github.com/scalessec/Toast-Swift.git
    :tag: 5.1.1

CHECKOUT OPTIONS:
  SnapKit:
    :commit: f222cbdf325885926566172f6f5f06af95473158
    :git: https://github.com/SnapKit/SnapKit.git
  Toast-Swift:
    :git: https://github.com/scalessec/Toast-Swift.git
    :tag: 5.1.1

SPEC CHECKSUMS:
  Alamofire: c5f37d8f438dc1d7fd3ff767f2f80fd01ca381d7
  "UIImage+BlurredFrame": ad2f7195c6947ea3117c7d202f75a51958d5061a

PODFILE CHECKSUM: 0625e324fcee6284a26c29d4694e0b4415c2a0b9

COCOAPODS: 1.17.0
```

(Shortened, and two addresses replaced.)

- **PODS** has every installed pod and subspec with its exact version. One with needs ends with a colon, and
  its needs follow, indented by four spaces. A need has no version, or requirements in brackets, several of
  them with commas: `(< 16, >= 14.0)`. A pod can need its own subspecs, and a subspec another one.
- A pod is not always listed itself: when the `Podfile` names only `Name/Sub`, there is a line for `Name/Sub`
  and none for `Name`. A pod with default subspecs needs them with `(= version)`.
- **DEPENDENCIES** has what the `Podfile` names, for all targets together, so also those of test targets. An
  entry can be a subspec. After the name comes nothing, requirements, or `(from ...)` with backticks. The text
  after `from` does not tell a folder, a podspec and a repository apart; EXTERNAL SOURCES does.
- **SPEC REPOS** says which pods, by the name without subspec, come from which spec repository. Pods with an
  entry in EXTERNAL SOURCES are not in it. The key is `trunk`, or an address. The public repository was seen
  under four keys: `trunk`, `https://cdn.cocoapods.org/`, `https://github.com/CocoaPods/Specs.git` and
  `https://github.com/cocoapods/specs.git`. A project can have several of them.
- **EXTERNAL SOURCES** has, by the name without subspec, the options of the `Podfile`: `:path:`, `:podspec:`,
  or `:git:` with `:branch:`, `:tag:`, `:commit:` or `:submodules:`. `:path:` can name a folder or a `.podspec`
  file.
- **CHECKOUT OPTIONS** has what was really checked out, for `:git:` pods only: the `:commit:` for a branch or
  for no option at all, and the `:tag:`, without a commit, for a tag.
- **SPEC CHECKSUMS** has a SHA-1 of the podspec by pod name, not of the sources.
- **PODFILE CHECKSUM** is the SHA-1 of the `Podfile`.

An empty section is left out. Without a pod only `PODFILE CHECKSUM` and `COCOAPODS` remain: a file without
`PODS` is valid. Of the files seen, those up to 0.39.0 have no `PODFILE CHECKSUM`, and those
up to 1.2.1 have no `SPEC REPOS`, so there the origin of a pod is not known. `COCOAPODS` can be a version such as `0.39.0.beta.4`.

**Quotes.** 1.17.0 puts a text with a character such as `+` in double quotes, the whole item with its version;
the colon comes after the closing quote: `- "NSObject+Rx (4.2.0)":`. It also quotes values that start with a
`.` or `/`, such as `:path: "../"`. A name that YAML would read as something else, such as `Off`, is in single
quotes when it stands alone, as a key or an item: `'Off':`, but `- Off (1.0.0)`. Older versions wrote
`Artsy+UIFonts` without quotes. Accept all three everywhere.

### Pods

```
Pods/<Name>/                              the sources, the license and the README
Pods/Manifest.lock                        the same bytes as Podfile.lock
Pods/Local Podspecs/<Name>.podspec.json   for pods in EXTERNAL SOURCES only
Pods/Target Support Files/<Name>/         .modulemap, umbrella header, .xcconfig and more
Pods/Target Support Files/Pods-<target>/  the same for the app, and its acknowledgements
Pods/Headers/                             links to headers; little or nothing with use_frameworks!
Pods/Pods.xcodeproj/                      has -fno-objc-arc for files of pods without ARC
```

- `Pods/<Name>/` has only the files that the installed subspecs name, plus license and README. It keeps the
  folders of the repository. All subspecs of a pod share the one folder. The name is the one of the pod, with
  its `+` and `-`.
- A pod with `:path:` has **no** folder in `Pods/`. Its sources stay where they are.
- The podspec of a pod from a spec repository is not in `Pods/`, only in the user's CocoaPods folder. Its
  license is also in `Pods-<target>-acknowledgements.plist`.
- The module is named in the first line of the `.modulemap`: `framework module ExampleKit {` with
  `use_frameworks!`, `module ExampleKit {` without. `+` and `-` in a name become `_` unless the podspec says
  otherwise. Without `use_frameworks!` a pod with only Objective-C had no `.modulemap`; a pod with only a
  compiled framework had none even with it.
- `Manifest.lock` differs from `Podfile.lock` when somebody changed or pulled the lock file and did not run
  `pod install`. A changed `Podfile` alone does not make them differ; `PODFILE CHECKSUM` shows that.
- Many projects do not commit `Pods/`, so it can be missing.

The `Podfile` is a Ruby program. CocoaPods also takes the names `CocoaPods.podfile.yaml`, `CocoaPods.podfile`
and `Podfile.rb` (read in the source).
