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

> **Go modules only for now.** JS/TS, Rust and .NET are planned. The design is in
> [plan.md](plan.md); what changed in each version is in [CHANGELOG.md](CHANGELOG.md).

---

## Quick start (two pastes)

**1. Install.** Paste this to your agent; it clones the repository and wires the skill:

> Install the **dependency-surgeon** skill for me. Run
> `git clone --depth 1 https://github.com/andrewloable/dependency-surgeon.git ~/.dependency-surgeon && ~/.dependency-surgeon/setup.sh`
> (on Windows run `pwsh $HOME\.dependency-surgeon\setup.ps1` instead of the last command).
> Then follow "Instructions for AI agents" in its README and tell me how to start it.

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
| **Lock down what stays** | "Run dependency-surgeon's lock-down checks on the dependencies we keep." |

---

## What it does

For each dependency the skill stops at the first of these that works:

1. **Delete** it, when nothing in the app uses it.
2. **Replace it with the standard library**, when the standard library already does the job.
3. **Reimplement** the few functions the app uses, written from the documented behaviour.
4. **Vendor a slice**: copy the imported packages into `internal/thirdparty/`, then delete
   everything unreachable, building and testing after each round.
5. **Ask before keeping** it. Keeping a dependency is your decision, with the numbers shown,
   and it is recorded with your reason.

Around that ladder it always does the following:

- **Confirms the app is yours** to modify before it starts.
- **Checks the license before copying anything.** Permissive licenses are copied with their
  copyright and license text. Anything else (MPL, LGPL, GPL, AGPL, no license, unknown) is
  put to you to decide, and the default is to reimplement or keep, not to copy.
- **Checks the size of the job.** Large or risky libraries (cgo, assembly, crypto, parsers of
  untrusted input) are not cut up without asking you.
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
- the app uses a third-party module that is not on the `kept` list in
  `internal/thirdparty/manifest.json`.

Run it in CI and a dependency cannot return unnoticed: adding one means adding it to the
`kept` list with a reason, which shows up in review. A module needed only by a kept module
is covered by it.

## What it does not do

- **It does not protect against code that is already malicious** in the version you copy. The
  security check and the small size of the slice make such code easier to find, but they are
  not a guarantee.
- **It does not keep copied code up to date.** Frozen code receives no upstream fixes by
  itself. The upstream fix check covers security fixes, and only when it is run.
- **It does not promise a smaller binary.** The Go linker already drops unused code. The gain
  is fewer modules to trust and less third-party source to read.
- **It is not legal advice.** License detection is a guess from file contents, and you decide
  every case that is not plainly permissive.

---

## Requirements

- An AI coding agent that can read files, run shell commands, edit files and ask you
  questions. A chat-only model without file and shell access cannot run it.
- Go, with the project building and its tests passing before the skill starts.
- Git, and a clean working tree.
- On Windows, PowerShell 7 (`pwsh`) for the installer.
- `deadcode` and `govulncheck` from the Go team (`golang.org/x/tools/cmd/deadcode`,
  `golang.org/x/vuln/cmd/govulncheck`). They run on your machine during analysis and never
  become part of your app.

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

The installer copies instructions and source only. It builds nothing, installs no tools,
never commits, and refuses to replace a folder that is not its own unless you pass `--force`.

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
7. **Check the tools, and ask before installing any.** The skill needs `go`, `git`,
   `deadcode` and `govulncheck` on the PATH. Report which are missing. Install the two Go
   tools only if the user agrees; it downloads from the Go module proxy:

   ```
   go install golang.org/x/tools/cmd/deadcode@v0.54.0
   go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
   ```

8. **Report** to the user: where the skill was installed, which version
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
| `internal/thirdparty/<module path>/` | The pruned copy of the library code, with its original license headers and license text |
| `internal/thirdparty/manifest.json` | What was copied or reimplemented and from which version, the symbols kept, security findings and how each was settled, upstream fixes applied, and the `kept` list of dependencies that stay, each with a reason |
| `THIRD_PARTY_NOTICES.md` | One attribution entry per copied library |
| `dependency-surgeon-report.md` | The report of the last run: what was done and why, numbers before and after, security and lock-down findings, every question asked and your answer |
| Test files | Characterization tests for call sites that had no coverage |

`go.mod` and `go.sum` lose the removed modules.

## Privacy

The skill asks you before it looks up advisories. The lookup sends the module path and
version of each dependency to the public OSV database (`api.osv.dev`), and `govulncheck`
asks `vuln.go.dev`. Modules matched by your `GOPRIVATE` setting are never sent. Without your
permission nothing is looked up and the report says so. No source code leaves your machine.
The dependency guard works locally.

## Repository layout

```
setup.sh, setup.ps1     the installer
dependency-surgeon/     the skill: SKILL.md, VERSION, references/, scripts/go/ (the "surgeon" helper)
tests/                  installer tests
testdata/               small Go apps with local fake libraries, used to test the skill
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

## License

MIT, see [LICENSE](LICENSE).
