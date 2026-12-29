# Pondlog: a sample iOS app

A small made-up app on which the skill is run as on a real one, the counterpart of `../android`. It loads
observations of ponds from a server and shows them in a list. The server does not exist: the app shows "Could not
load the observations". Unlike the fixtures in `testdata/swiftpm` and `testdata/cocoapods`, it uses real public
libraries, so a build needs the network. The versions are ordinary data: the skill does not depend on them.

- `Pondlog`: the app. Swift, one Objective-C class (`FailureNotice`), a bridging header and a storyboard.
- `PondlogTests`: unit tests.
- Seven libraries come from the Swift Package Manager and are named in the Xcode project. Four come from CocoaPods.
  The skill needs two runs, one with `--ecosystem swiftpm` and one with `--ecosystem cocoapods`.
- Both lock files are committed: `Podfile.lock`, and `Package.resolved` in the workspace.

## The libraries, and what the skill should say

The worst fault is a library that is in use and is called unused.

### Swift packages

| Library | Why it is there | Expected in the scan | Expected proposal |
|---|---|---|---|
| `apple/swift-algorithms` | for nothing: no code names it | not used; `swift-numerics` leaves with it | delete |
| `ashleymills/Reachability.swift` | `NetworkStatus.swift` loads again when the network is back | used | replace with `NWPathMonitor` of the platform |
| `ceeK/Solar` | `Daylight.swift`: day or night at a pond. One file, 245 lines, MIT | used | vendor the slice |
| `cbpowell/MarqueeLabel` | the moving headline. Only `Main.storyboard` names it; the outlet in the code is a `UILabel` | used, through the storyboard | ask: keep, vendor, or a plain `UILabel`. The build and the unit tests pass without it, so only the running app shows a mistake |
| `scinfu/SwiftSoup` 2.11.3 | cleans HTML from the server in `NoteText.swift`. This version brings `LRUCache` and `swift-atomics` | used; both leave with it | ask; default keep: it parses outside input |
| `weichsel/ZIPFoundation` 0.9.17 | `PhotoArchive.swift` unpacks a file from the server | used, advisory GHSA-c2cc-3569-6jh2 (CVE-2023-39138, fixed in 0.9.18) | move to a version that fixes it, then ask. The project names an exact version, so that rule has to change |
| `AliSoftware/OHHTTPStubs` | answers for the server in `PondApiTests.swift` | used, tests only | keep, or a `URLProtocol` of the test's own |
| `apple/swift-numerics` | needed by `swift-algorithms` | not direct, not used | goes with `swift-algorithms` |
| `nicklockwood/LRUCache`, `apple/swift-atomics` | needed by `SwiftSoup` | not direct, used, nothing named | stay with `SwiftSoup` |

### Pods

The scan never has advisories for pods, and `test_only` is always `false`.

| Library | Why it is there | Expected in the scan | Expected proposal |
|---|---|---|---|
| `SnapKit` | for nothing: the layout is in the storyboard | not used | delete |
| `CocoaLumberjack/Swift` | log lines in `AppLog.swift`. A subspec that brings the subspec `Core`; the module is `CocoaLumberjack` | used, one record for both subspecs | replace with `os.Logger` of the platform |
| `MBProgressHUD` | the sign for loading. Objective-C, used from Swift; only the bridging header names it | used | replace with `UIActivityIndicatorView` |
| `Toast` | a category on `UIView`, used in `FailureNotice.m` | used | vendor the slice, or reimplement: one call with a text |

Newer advisories can appear for any of them.

Left as it is on purpose, as in many apps: `NetworkStatus`, `FailureNotice` and the screen have no tests, and the
`Podfile` has a `post_install` hook, because the pods name iOS versions that newer Xcodes refuse.

## Building

Needed: a Mac with Xcode, an iOS simulator and CocoaPods. There is no signing team, and a simulator needs none.
Copy this folder out of the repository first, and make the copy a git repository of its own: the skill stages files.
Use the workspace, not the project.

```
pod install --deployment
xcodebuild -workspace Pondlog.xcworkspace -scheme Pondlog \
  -destination 'platform=iOS Simulator,name=<name>' CODE_SIGNING_ALLOWED=NO build test
```

`xcrun simctl list devices available` lists the simulators. Nine tests run.
