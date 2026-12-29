# Changelog

All notable changes to this skill. Versions follow [Semantic Versioning](https://semver.org/);
the current version is in `dependency-surgeon/VERSION`.

## [Unreleased]

## [0.4.0] - 2026-12-29

### Added

- Android, Kotlin and Java support, for Gradle projects with dependency locking. The skill offers to turn
  locking on. Maven builds and Kotlin Multiplatform modules are not supported.
- iOS and macOS support in Swift and Objective-C, for packages from the Swift Package Manager and for pods from
  CocoaPods. There is no advisory database for pods, and the report says so. Carthage is not supported.
- `surgeon scan --public PATTERNS` names the libraries that may be looked up when the project does not say
  whether they are public. When libraries are skipped for that reason, the scan now says so.
- `surgeon check` warns when the manifest names copied code that is not there.
- JS/TS: lock files of npm 5 and 6. Dart: projects whose SDK writes no `package_graph.json`.

### Changed

- Copied code is read for malicious behaviour before the first build runs it, not only after the pruning.

### Fixed

- .NET: a project whose only root project file is an `.slnx` solution, the default since .NET 10, is recognised as
  a .NET project. The .NET reference says how to handle any SDK and target framework, also future ones.
- The .NET test fixtures build with any .NET SDK from version 8 on. Before, they needed the files of .NET 8.

## [0.3.0] - 2026-12-29

### Added

- Dart and Flutter support, for projects with a `pubspec.lock`. Flutter plugins and code generators are
  never cut up without asking. Pub workspaces are not supported. In CI, `pub get` must run before
  `surgeon check`.

### Changed

- Large libraries (more than 5,000 lines, with the modules that leave with them): the skill tells the
  developer the size and lets them choose between keeping the library and reimplementing what the app uses.
  Before, it could reimplement a small part of a very large library without saying how large it is.

## [0.2.1] - 2026-12-28

### Fixed

- .NET: for a NuGet package restored from a local folder, the skill now asks whether the package is public.
  Before, it was recorded as private, and its advisories were never looked up.

## [0.2.0] - 2026-12-28

### Added

- JavaScript and TypeScript support, for projects with a `package-lock.json`.
- .NET support, for C# projects with NuGet lock files.
- Rust support, for projects that use cargo.
- `--ecosystem` option of `surgeon`, for projects with several ecosystems.
- `origin` in manifest entries of npm, NuGet and cargo: whether a package is public. Private names are
  never looked up.
- Ready-made helper programs for Linux, macOS and Windows, with checksums and build provenance. Anyone can
  build them again and get the same bytes.
- `--helper build` and `--helper download` in the installer. Go is no longer needed to use the skill on
  other ecosystems.
- Release workflow: a version tag runs all tests on three systems, then publishes.

### Changed

- The folder for copied code and the place of the manifest depend on the ecosystem.
- `surgeon check` skips manifest entries of another ecosystem and says so.
- `surgeon check` ends with exit code 2 when an entry could not be looked up because its origin is missing.

### Fixed

- `setup.sh` in Git Bash could delete the project copy it had just made when one skills folder was a link
  to the other.

## [0.1.0] - 2026-12-28

### Added

- Removal ladder: delete, standard library, reimplement, vendor a pruned slice, ask before keeping.
- License gate: only plainly permissive code is copied without asking.
- Tests first: call sites without coverage get tests against the original library.
- Security check of all derived code, copied or rewritten.
- Upstream fix check: finds advisories that touch copied code and ports the fixes that apply.
- Dependency guard: `surgeon check` fails when an unlisted third-party module appears.
- Lock-down checks for the dependencies that stay.
- Permission first: no advisory lookup before the developer agrees; `--offline` runs without one.
- Audit-only mode, and a report file written on every run.
- Installer for Claude Code, OpenAI Codex, Gemini CLI, Cursor, OpenCode and other agents.
- Go modules as the first supported ecosystem.
