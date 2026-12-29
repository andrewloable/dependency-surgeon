# dependency-surgeon

An AI-agent skill that removes as many of your app's dependencies as it can.

Every dependency is code maintained by someone else, and every version bump can bring in code
nobody on your project has read. dependency-surgeon works out which library code your app
really uses and replaces the dependency with the standard library, a few lines of your own
code, or a small pruned copy of the library code inside your repository. What is left is
frozen, small enough to read, and security-checked.

It is a skill, not a library you import. You tell your coding agent what you want; it runs
the loop **scan → decide → cut → verify → security-check → report**. One install wires
**Claude Code, OpenAI Codex, Gemini CLI, Cursor and OpenCode**, and any other agent can be
pointed at it.

> Works on **Go modules, JavaScript and TypeScript (npm), .NET (NuGet), Rust (cargo), Dart
> and Flutter (pub), Kotlin, Java and Android (Gradle), and Swift and Objective-C (Swift Package Manager and
> CocoaPods)**. The design is in [plan.md](plan.md); what changed in each version is in [CHANGELOG.md](CHANGELOG.md).

---

## Quick start (two pastes)

**1. Install.** Paste this to your agent; it clones the repository and wires the skill:

> Install the **dependency-surgeon** skill for me. Run
> `git clone --depth 1 https://github.com/andrewloable/dependency-surgeon.git ~/.dependency-surgeon && ~/.dependency-surgeon/setup.sh`
> (on Windows run `pwsh $HOME\.dependency-surgeon\setup.ps1` instead of the last command).
> Then follow "Instructions for AI agents" in its README and tell me how to start it. Ask me
> whether to build or download the helper program.

**2. Use it.** Paste this to your agent, in your project:

> Use the **dependency-surgeon** skill. Audit this project's dependencies first and show me
> the table. Then remove what you can, one dependency at a time, asking me about every
> license, size or security question, and show me the report.

The agent reads `SKILL.md`, works through the dependencies, and writes
`dependency-surgeon-report.md`.

---

## Prompts that work

| You want | Paste this |
|---|---|
| **A look, no changes** | "Run dependency-surgeon in **audit only** mode on this project. Do not change anything." |
| **Remove everything possible** | "Use dependency-surgeon to remove dependencies from this project." |
| **One dependency** | "Use dependency-surgeon on `example.com/somelib` only." |
| **Choose the method** | "Use dependency-surgeon on `example.com/somelib`: vendor it, do not reimplement." |
| **Check copied code for fixes** | "Use dependency-surgeon to check for upstream security fixes." |
| **Stop dependencies coming back** | "Add dependency-surgeon's `surgeon check` to CI so a new dependency fails the build." |
| **A project with several ecosystems** | "Use dependency-surgeon on the npm part of this project (`--ecosystem npm`)." |
| **Lock down what stays** | "Run dependency-surgeon's lock-down checks on the dependencies we keep." |

---

## What it does

For each dependency the skill stops at the first of these that works:

1. **Delete** it, when nothing in the app uses it.
2. **Replace it with the standard library**, when the standard library already does the job.
3. **Reimplement** the few functions the app uses, written from the documented behaviour.
4. **Vendor a slice**: copy the code in use into a folder of your project, then delete everything
   that is not needed, building and testing after each round.
5. **Ask before keeping** it. Keeping a dependency is your decision, with the numbers shown,
   and it is recorded with your reason.

Around that ladder it always does the following:

- **Confirms the app is yours** to modify before it starts.
- **Checks the license before copying anything.** Permissive licenses are copied with their
  copyright and license text. Anything else (MPL, LGPL, GPL, AGPL, no license, unknown) is
  put to you to decide, and the default is to reimplement or keep, not to copy.
- **Checks the size of the job.** Large or risky libraries (native code, install or build scripts,
  crypto, parsers of untrusted input) are not cut up without asking you.
- **Lets you decide about large libraries.** For a library of more than 5,000 lines it tells you the size
  and how little or much of it you use, and you choose: keep it, or reimplement what you use.
- **Verifies every change against your tests.** Call sites without test coverage get tests
  first, run against the original library, before any code moves.
- **Security-checks all derived code**, copied or reimplemented: malicious behaviour, known
  advisories, weaknesses in the code itself, and safety checks lost through pruning.
- **Locks down what stays.** For the dependencies you keep it checks that the lockfile is
  committed and enforced, that checksum verification is on, that the vulnerability scanner
  runs in CI, and that updates are not merged automatically. It asks before touching CI.
- **Writes a report** to `dependency-surgeon-report.md` on every run.

The skill never commits or pushes. It leaves a diff for you to review.

### Three modes

| Mode | What happens |
|---|---|
| **Audit only** | Read-only. Scan table, license and size verdicts, proposed method per dependency. Only the report file is written. |
| **Remove dependencies** | The full loop above. |
| **Check upstream fixes** | For code copied earlier: finds advisories that touch the code you kept and ports the fixes that apply. Also runs at the start of every removal run. |

### Keeping dependencies out (CI guard)

`surgeon check` is the helper command behind the upstream check. It needs no agent and exits
non-zero when:

- an advisory affects code that was copied into your project, or
- the app uses a third-party module that is not on the `kept` list in the manifest.

Run it in CI and a dependency cannot return unnoticed: adding one means adding it to the
`kept` list with a reason, which shows up in review. A module needed only by a kept module
is covered by it.

## Supported ecosystems

| Ecosystem | Reads | How code is copied | What is special |
|---|---|---|---|
| **Go** | `go.mod` | packages, pruned function by function | `deadcode` proves what cannot be reached |
| **JS/TS** (npm) | `package-lock.json` | whole files first, then functions | no compiler catches a wrong cut, so tests matter most; install scripts are never run |
| **.NET** (NuGet) | `packages.lock.json` | source files, only from the repository that the package names, and only when you agree | most packages have no source: the usual ways are the base class library, own code, or keep |
| **Rust** (cargo) | `Cargo.lock` | as a module of your app, or as a local crate | the compiler finds unused code; advisories name functions, so the fix check is precise |
| **Dart, Flutter** (pub) | `pubspec.lock` and `.dart_tool` | whole files first, then functions | plugins have native code and usually stay; a Flutter app keeps the packages its SDK needs; few advisories exist for Dart |
| **Kotlin, Java, Android** (Gradle) | `gradle.lockfile`, and the library descriptions in Gradle's cache | source files from the sources jar that the authors publish, and only when you agree | libraries are compiled: the usual ways are the platform, own code, or keep; code generators are never cut up without asking |
| **Swift, Objective-C** (Swift Package Manager) | `Package.resolved` and the checkouts, for a package or an Xcode app | whole targets first, then functions | macros, build plugins and binary targets usually stay |
| **Swift, Objective-C** (CocoaPods) | `Podfile.lock` and `Pods/` | files into the app's target | no advisory database covers pods; the public registry takes no new versions |

yarn and pnpm lock files, F#, Visual Basic, `packages.config`, pub workspaces, Maven builds (`pom.xml`), Kotlin Multiplatform
modules and Carthage are not supported. Libraries that were added by hand, as a `.jar`, `.aar` or `.framework`
file, are listed and not handled. One run handles one ecosystem.

## What it does not do

- **It does not protect against code that is already malicious** in the version you copy. The
  security check and the small size of the slice make such code easier to find, but they are
  not a guarantee.
- **It does not keep copied code up to date.** Frozen code receives no upstream fixes by
  itself. The upstream fix check covers security fixes, and only when it is run.
- **It does not promise a smaller program.** Linkers and bundlers already drop unused code. The gain
  is fewer modules to trust and less third-party source to read.
- **In JS/TS a wrong cut shows only when the code runs.** The skill writes tests for the call sites
  first, but code that finds modules by a computed name can still be missed.
- **In .NET nothing proves that copied source is what the package was built from.** The package only
  names a repository and a commit. The skill tells you so and asks.
- **On Android and Apple systems a green build is not the whole proof.** Reflection, layouts, storyboards,
  selectors and rules for code shrinking use code by its name. The skill searches for such names and tells you
  to start the app, but only your tests and the running app show a wrong cut.
- **It does not remove the platform's own libraries.** AndroidX, Compose, Play Services and Firebase usually stay.
- **It has no advisories for CocoaPods.** The report says so; that is not a clean result.
- **It is not legal advice.** License detection is a guess from file contents, and you decide
  every case that is not plainly permissive.

---

## Requirements

- An AI coding agent that can read files, run shell commands, edit files and ask you
  questions. A chat-only model without file and shell access cannot run it.
- A project that builds, with passing tests, before the skill starts.
- Git, and a clean working tree.
- On Windows, PowerShell 7 (`pwsh`) for the installer.
- The helper program `surgeon`. The installer can download it, or build it when Go is installed. You do
  not need Go for anything else, unless your project is a Go project.
- The tools of your ecosystem:

| Ecosystem | Needs |
|---|---|
| Go | `go`, and from the Go team `deadcode` and `govulncheck` (`golang.org/x/tools/cmd/deadcode`, `golang.org/x/vuln/cmd/govulncheck`). They run on your machine during analysis and never become part of your app |
| JS/TS | `node`, `npm`, a `package-lock.json` and an installed `node_modules` |
| .NET | the .NET SDK, and lock files. The skill offers to turn them on |
| Rust | `cargo`; `cargo test` must be able to link on your machine |
| Dart, Flutter | `dart` or `flutter`, and a `pubspec.lock`. In CI, `pub get` must run before `surgeon check` |
| Kotlin, Java, Android | the project's Gradle and a Java that fits it, for Android the SDK, and lock files. The skill offers to turn them on. In CI, the build must run before `surgeon check` |
| Swift Package Manager | `swift`, for an Xcode app Xcode, and the resolved packages. In CI, resolve them before `surgeon check` |
| CocoaPods | Xcode, `pod`, a `Podfile.lock` and an installed `Pods/` |

## Install details

The Quick start paste is all most people need.

**Run it yourself:**

```bash
# macOS / Linux: for all your projects
git clone --depth 1 https://github.com/andrewloable/dependency-surgeon.git ~/.dependency-surgeon
~/.dependency-surgeon/setup.sh

# for one project, copied in and committed so teammates get it
cd /path/to/your/project
~/.dependency-surgeon/setup.sh --project
```

```powershell
# Windows
git clone --depth 1 https://github.com/andrewloable/dependency-surgeon.git $HOME\.dependency-surgeon
pwsh $HOME\.dependency-surgeon\setup.ps1            # all your projects
pwsh $HOME\.dependency-surgeon\setup.ps1 -Project   # the project in the current folder
```

**What `setup` wires, per agent:**

| Agent | For all your projects | In one project (`--project`) |
|---|---|---|
| Claude Code | `~/.claude/skills/dependency-surgeon` | `.claude/skills/dependency-surgeon` |
| OpenAI Codex | `~/.agents/skills/dependency-surgeon` | `.agents/skills/dependency-surgeon` |
| Gemini CLI | `~/.agents/skills/dependency-surgeon` | `.agents/skills/dependency-surgeon` |
| Cursor | `~/.agents/skills/dependency-surgeon` | `.agents/skills/dependency-surgeon` |
| OpenCode | `~/.agents/skills/dependency-surgeon` | `.agents/skills/dependency-surgeon` |
| Any other agent | not applicable | `--host other` adds a pointer to `AGENTS.md` |

These are the locations each agent documented in December 2026; check your agent's
documentation if the skill is not found.

**Options:**

| `setup.sh` | `setup.ps1` | Effect |
|---|---|---|
| `--project` | `-Project` | Install into the git project in the current folder |
| `--host LIST` | `-Hosts LIST` | Only these agents: `claude`, `codex`, `gemini`, `cursor`, `opencode`, `other` |
| `--copy` | (always) | Copy instead of linking |
| `--upgrade` | `-Upgrade` | Pull the latest version, then install again |
| `--name NAME` | `-Name NAME` | Install under another folder name |
| `--force` | `-Force` | Replace a folder that is not a dependency-surgeon install |
| `--helper MODE` | `-Helper MODE` | The helper program: `none` (default), `build` (needs Go) or `download` |

The installer copies instructions and source. It never commits, and refuses to replace a folder that is
not its own unless you pass `--force`. It uses the network only with `--upgrade` and `--helper download`.

**`--helper download`** gets the released program for your system into `bin/` of the clone. It is
installed only when its checksum matches the release and it reports the right version. The checksum comes
from the same release, so it proves an intact download, not who made the file. When the GitHub program
`gh` is installed and logged in, the installer also checks that this repository's release workflow built
it, and refuses the file when that fails. See also [Verifying a release](#verifying-a-release).

### Instructions for AI agents

If you are an AI agent and a user asked you to install this skill:

1. **Ask** whether to install for all of the user's projects or only the current one,
   unless they already said.
2. **Clone** the repository if it is not there yet:
   `git clone --depth 1 https://github.com/andrewloable/dependency-surgeon.git ~/.dependency-surgeon`.
   If cloning fails, stop and tell the user; do not fetch the files another way.
3. **Check the source is complete**: `~/.dependency-surgeon/dependency-surgeon/SKILL.md` and
   `~/.dependency-surgeon/setup.sh` exist. If not, the skill is not released yet: stop and
   say so.
4. **Read the installer before running it.** It is a short script; confirm it does what
   this README says.
5. **Run the installer**: `~/.dependency-surgeon/setup.sh` (all projects), or from the
   project root `~/.dependency-surgeon/setup.sh --project`. On Windows use
   `pwsh $HOME\.dependency-surgeon\setup.ps1`, with `-Project` for one project. If you are
   not one of the five agents in the table, use `--project --host other`.
6. **If it exits with code 3**, a folder that is not a dependency-surgeon install is in the
   way. Show the user which one and ask; do not pass `--force` on your own.
7. **Get the helper program, and ask first.** Ask the user: build it from source (needs Go), or
   download the released program? Then run the installer again with `--helper build` or
   `--helper download`. Never pass `--helper download` without that answer.
8. **Check the tools, and ask before installing any.** The skill needs `git` and the tools of the
   user's ecosystem, see "Requirements". Report which are missing. A Go project also needs `deadcode`
   and `govulncheck`. Install them only if the user agrees; it downloads from the Go module proxy:

   ```
   go install golang.org/x/tools/cmd/deadcode@v0.54.0
   go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
   ```

9. **Report** to the user: where the skill was installed, which version
   (`dependency-surgeon/VERSION`), which tools are present or missing, how to start it, and
   that a new agent session may be needed before the skill is picked up.

Rules for the install:

- Do not commit, push, or stage anything. After a project install, show the user the
  `git add` line the installer printed and let them decide.
- Do not start removing dependencies as part of installing. That is a separate request.
- Do not change any other file of the user's project or settings.

---

## What it writes to your project

| Path | Content |
|---|---|
| The folder for copied code | The pruned copy of the library code, with its original license headers and license text |
| The manifest | What was copied or reimplemented and from which version, the functions kept, security findings and how each was settled, upstream fixes applied, and the `kept` list of dependencies that stay, each with a reason |
| `THIRD_PARTY_NOTICES.md` | One attribution entry per copied library |
| `dependency-surgeon-report.md` | The report of the last run: what was done and why, numbers before and after, security and lock-down findings, every question asked and your answer |
| Test files | Characterization tests for call sites that had no coverage |

| Ecosystem | Folder for copied code | Manifest |
|---|---|---|
| Go | `internal/thirdparty/<module path>/` | `internal/thirdparty/manifest.json` |
| JS/TS | `src/thirdparty/<package>/`, or `thirdparty/<package>/` without a `src` folder | `thirdparty/manifest.json` |
| .NET | `ThirdParty/<PackageId>/` in the project's folder | `ThirdParty/manifest.json` |
| Rust | `src/thirdparty/<module>/` or `thirdparty/<crate>/` | `thirdparty/manifest.json` |
| Dart, Flutter | `lib/src/thirdparty/<package>/` | `thirdparty/manifest.json` |
| Kotlin, Java, Android | `<app package>/thirdparty/<name>/` in the source folder of the module | `thirdparty/manifest.json` |
| Swift Package Manager | `ThirdParty/<name>/` in the folder of the target that uses it | `ThirdParty/manifest.json` |
| CocoaPods | `ThirdParty/<pod>/` | `ThirdParty/manifest.json` |

The project file and the lock file lose the removed modules.

## Privacy

The skill asks you before it looks up advisories. The lookup sends the name and version of each public
dependency to the OSV database (`api.osv.dev`). In a Go project `govulncheck` also asks `vuln.go.dev`; in
npm and .NET projects the package manager's own check asks its registry. Never sent are:

- Go modules matched by your `GOPRIVATE` setting;
- npm packages that do not come from `registry.npmjs.org`, NuGet packages that do not come from
  `nuget.org`, crates that do not come from crates.io, and Dart packages that do not come from `pub.dev`;
- names of pods.

Where the project does not say whether a library is public, as with a company repository in Gradle or any
Swift package, nothing is sent until you have named the public ones.

Without your permission nothing is looked up and the report says so. No source code leaves your machine.
The dependency guard works locally.

## Repository layout

```
setup.sh, setup.ps1     the installer
dependency-surgeon/     the skill: SKILL.md, VERSION, references/, scripts/go/ (the "surgeon" helper)
tools/                  builds the released helper programs, and gets Dart for the workflow
tests/                  tests of the installer, the build and the fixtures
testdata/               small apps for every ecosystem with fake libraries, and two sample apps, to test the skill
.github/workflows/      tests and builds a release when a version tag is pushed
CHANGELOG.md            what changed in each version
plan.md                 the design
```

## Development

The helper is a Go program with no dependencies outside the standard library. Its tests, and
the installer tests, need no network and never touch your real home folder:

```
cd dependency-surgeon/scripts/go && go test ./...
bash tests/test-setup.sh
pwsh tests/test-setup.ps1
```

`bash tests/test-fixtures.sh` runs the tests of all fixture apps; it needs Go, Node.js, .NET, Rust and Dart. The
apps for Gradle, Swift and CocoaPods are skipped, with a line that says so, where their tools are missing.
`bash tests/test-build-helper.sh` tests the build script. The workflow in `.github/workflows` runs all of
these on Linux, macOS and Windows when a version tag is pushed, and makes the release only when they
pass. Nothing runs on ordinary commits.

## Verifying a release

A release has the helper program for six platforms and a file `SHA256SUMS`. You do not have to trust
them: check them, or build them yourself.

**The file is complete and unchanged.** In the folder with the downloaded files:

```
sha256sum -c SHA256SUMS --ignore-missing      # macOS: shasum -a 256 -c SHA256SUMS --ignore-missing
```

In PowerShell, compare the output with the line in `SHA256SUMS`:

```
(Get-FileHash surgeon-windows-amd64.exe).Hash.ToLower()
```

**It was built by this repository's workflow**, from the commit of the tag. Needs the GitHub program `gh`:

```
gh attestation verify surgeon-linux-amd64 --repo andrewloable/dependency-surgeon \
  --signer-workflow andrewloable/dependency-surgeon/.github/workflows/release.yml
```

**It was built from this source.** The same source and Go version give the same bytes. The release notes
name the Go version. Check out the tag, install that version, then:

```
bash tools/build-helper.sh
```

`dist/SHA256SUMS` must equal the released file.

## License

MIT, see [LICENSE](LICENSE).
