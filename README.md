# dependency-surgeon

An agent skill that removes as many of your app's dependencies as it can.

Every dependency is code maintained by someone else, and every version bump can bring in code
nobody on your project has read. dependency-surgeon works out which library code your app
really uses and replaces the dependency with the standard library, a few lines of your own
code, or a small pruned copy of the library code inside your repository. What is left is
frozen, small enough to read, and security-checked.

> **Status: in development.** This README describes the design in [plan.md](plan.md). The
> skill and its helper are not built yet. Go is supported first; JS/TS, Rust and .NET are
> planned.

## What it does

For each dependency the skill stops at the first of these that works:

1. **Delete** it, when nothing in the app uses it.
2. **Replace it with the standard library**, when the standard library already does the job.
3. **Reimplement** the few functions the app uses, written from the documented behaviour.
4. **Vendor a slice**: copy the imported packages into `internal/thirdparty/`, then delete
   everything unreachable, building and testing after each round.
5. **Ask before keeping** it. Keeping a dependency is your decision, with the numbers shown.

Around that ladder it always does the following:

- **Checks the license before copying anything.** Permissive licenses are copied with their
  copyright and license text. Anything else (MPL, LGPL, GPL, AGPL, no license, unknown) is
  put to you to decide, and the default is to reimplement or keep, not to copy.
- **Checks the size of the job.** Large or risky libraries (cgo, assembly, crypto, parsers of
  untrusted input) are not cut up without asking you.
- **Verifies every change against your tests.** Call sites without test coverage get tests
  first, run against the original library, before any code moves.
- **Security-checks all derived code**, copied or reimplemented: malicious behaviour, known
  advisories, weaknesses in the code itself, and safety checks lost through pruning.
- **Looks for upstream security fixes later.** A manifest records what was copied and from
  which version. The check finds advisories that touch the code you kept and ports the fixes
  that apply.

The skill never commits or pushes. It leaves a diff for you to review.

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

## Requirements

- An AI coding agent that can read files, run shell commands, edit files and ask you
  questions. Claude Code, OpenAI Codex, Gemini CLI and other agents that load skills in the
  open Agent Skills format pick it up from their skills folder; any other agent can be
  pointed at it (see Install). A chat-only model without file and shell access cannot run it.
- Go, with the project building and its tests passing before the skill starts.
- A clean git working tree.
- `deadcode` and `govulncheck` from the Go team (`golang.org/x/tools/cmd/deadcode`,
  `golang.org/x/vuln/cmd/govulncheck`). They run on your machine during analysis and never
  become part of your app.

## Install

The skill works with any AI coding agent. Copy the `dependency-surgeon/` folder of this
repository into the skills folder your agent reads:

| Agent | In one project | For every project |
|---|---|---|
| Claude Code | `.claude/skills/` | `~/.claude/skills/` |
| OpenAI Codex | `.agents/skills/` | `~/.agents/skills/` |
| Gemini CLI | `.gemini/skills/` or `.agents/skills/` | `~/.gemini/skills/` or `~/.agents/skills/` |
| Another agent with skill support | its skills folder (see its documentation) | its user skills folder |
| An agent without skill support | any folder, for example `.agents/skills/`, plus the pointer below | not applicable |

These are the locations each agent documented in December 2026; check your agent's
documentation if the skill is not found. If you use several agents on one project,
`.agents/skills/` is read by more than one of them.

**For an agent without skill support**, add these lines to the instruction file it reads at
the start of a session (for many agents this is `AGENTS.md` in the project root):

```
## dependency-surgeon

When asked to remove, reduce or vendor dependencies, or to check vendored code for security
fixes, read .agents/skills/dependency-surgeon/SKILL.md and follow it exactly.
```

Or let your agent do it:

```
Install the dependency-surgeon skill from https://github.com/andrewloable/dependency-surgeon
by following the "Instructions for AI agents" in its README.
```

### Instructions for AI agents

If you are an AI agent and a user asked you to install this skill, follow these steps in
order. Installing only copies files. Do not run anything from this repository while
installing.

1. **Find the target folder.** Ask the user whether to install for this project only or
   for every project, unless they already said. Then take the skills folder for the agent
   you are from the table above. If you are not in the table, use the skills folder your
   own documentation names. If you have no skill support at all, use
   `<project root>/.agents/skills/` and do step 6b.

2. **Check for an existing copy.** If the target folder already exists, stop and ask the
   user whether to replace it. Do not overwrite or merge without an answer.

3. **Get the source** into a temporary folder outside the user's project:

   ```
   git clone --depth 1 https://github.com/andrewloable/dependency-surgeon.git <temp>/dependency-surgeon-src
   ```

   If the user gave you a tag or commit to pin, check that out. If cloning fails, stop and
   tell the user; do not fetch the files another way.

4. **Check the source is complete.** These must exist in the clone:
   `dependency-surgeon/SKILL.md`, `dependency-surgeon/references/`,
   `dependency-surgeon/scripts/go/go.mod`. If any is missing, the skill is not released
   yet: stop and tell the user.

5. **Copy only the skill folder**, the inner `dependency-surgeon/` folder of the clone, to
   the target. Do not copy `testdata/`, `plan.md` or anything else.

   ```
   # macOS, Linux, Git Bash
   mkdir -p <target parent> && cp -R <temp>/dependency-surgeon-src/dependency-surgeon <target parent>/

   # PowerShell
   New-Item -ItemType Directory -Force <target parent> | Out-Null
   Copy-Item -Recurse <temp>/dependency-surgeon-src/dependency-surgeon <target parent>/
   ```

   `<target parent>` is the skills folder chosen in step 1.

6. **Verify**: `<target>/SKILL.md` exists and starts with a front matter block that has
   `name: dependency-surgeon`.

   6b. **Only if you have no skill support:** show the user the pointer lines from the
   Install section and ask before adding them to the project's agent instruction file. Add
   them once; do not change anything else in that file.

7. **Check the tools, and ask before installing any.** The skill needs `go`, `git`,
   `deadcode` and `govulncheck` on the PATH. Report which are missing. Install the two Go
   tools only if the user agrees; it downloads from the Go module proxy:

   ```
   go install golang.org/x/tools/cmd/deadcode@v0.54.0
   go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
   ```

8. **Clean up**: delete the temporary clone.

9. **Report** to the user: where the skill was installed, which commit was installed, which
   tools are present or missing, and that a new agent session may be needed before the
   skill is picked up.

Rules for the install:

- Do not commit, push, or stage anything. If the skill was installed inside the project,
  tell the user that the skill folder is new and untracked, and let them decide whether
  to commit or ignore it.
- Do not start removing dependencies as part of installing. That is a separate request.
- Do not change any other file of the user's project or settings. The one exception is
  the pointer of step 6b, and only with the user's agreement.

## Use

Ask your agent to run the skill on the project, for example:

```
Use dependency-surgeon to remove dependencies from this project.
```

The skill then:

1. checks that the build and tests pass, and records the starting numbers;
2. scans the dependencies and shows a table: what is used, size, license, risks, advisories;
3. works through the dependencies, easiest first, one at a time, asking you whenever a
   license, the size, or a security finding needs a decision;
4. reports modules before and after, the reason for each dependency that remains, the
   security findings, and every question it asked with your answer.

You can limit a run to dependencies you name.

To check code that was copied earlier for upstream security fixes:

```
Use dependency-surgeon to check for upstream security fixes.
```

This check also runs at the start of every normal run. The helper command behind it,
`surgeon check`, exits non-zero when copied code is affected by an advisory, so it can run in
CI or on a schedule without the agent.

## What it writes to your project

| Path | Content |
|---|---|
| `internal/thirdparty/<module path>/` | The pruned copy of the library code, with its original license headers and license text |
| `internal/thirdparty/manifest.json` | What was copied or reimplemented, from which version, the symbols kept, security findings and how each was settled, upstream fixes applied |
| `THIRD_PARTY_NOTICES.md` | One attribution entry per copied library |
| Test files | Characterization tests for call sites that had no coverage |

`go.mod` and `go.sum` lose the removed modules.

## Privacy

The advisory lookup sends the module path and version of each dependency to the public OSV
database (`api.osv.dev`). Modules matched by your `GOPRIVATE` setting are never sent. No
source code leaves your machine.

## Repository layout

```
dependency-surgeon/     the skill: SKILL.md, references/, scripts/go/ (the "surgeon" helper)
testdata/               small Go apps with local fake libraries, used to test the skill
plan.md                 the design
```

## Development

The helper is a Go program with no dependencies outside the standard library. Its tests need
no network:

```
cd dependency-surgeon/scripts/go
go test ./...
```

## License

MIT, see [LICENSE](LICENSE).
