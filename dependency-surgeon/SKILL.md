---
name: dependency-surgeon
description: Removes third-party dependencies from an app for supply-chain safety. It deletes unused ones, replaces others with the standard library or a few lines of own code, or vendors a pruned, license-checked and security-checked copy of only the code in use, and verifies every change against the test suite. It also audits dependencies without changing anything, and checks previously copied code for upstream security fixes. Use it when the developer asks to remove, reduce, vendor, inline or audit dependencies, to shrink the dependency tree, to reduce supply-chain risk, to stop removed dependencies from coming back, or to check vendored code for security fixes. Works on Go modules, JavaScript and TypeScript (npm), .NET (NuGet), Rust (cargo), Dart and Flutter (pub), Kotlin, Java and Android (Gradle), and iOS and macOS apps (Swift Package Manager, CocoaPods).
---

# dependency-surgeon

Remove as many third-party dependencies from the app as you can. What stays is either approved
by the developer with a reason, or a small, frozen, reviewed copy inside the project. The measure of
success is the number of third-party modules left. The target is zero.

## Settings

- vendor without asking up to: 1500 reachable lines (where the language reference says the reachable
  count is not available, use the total lines of the code that would be copied)
- large library: more than 5000 total lines, counted with the modules that leave with it
- copied code lives in: the folder the language reference names
- manifest: the path the language reference names
- notices: `THIRD_PARTY_NOTICES.md`
- report: `dependency-surgeon-report.md`

The version of this skill is in the file `VERSION` next to this file. Write it into the manifest
(`skill_version`) and into the report.

## Rules that hold in every step

- Never commit or push. Leave a diff that the developer can review. The index is used for
  checkpoints; tell the developer so before the first one.
- Work on one dependency at a time, easiest first. After each one the build and the tests pass.
- Ask the developer, and wait for the answer, for:
  - any license that is not plainly permissive, or that does not fit the app's license;
  - a large library, whatever the rung, unless nothing uses it;
  - any dependency the ladder would keep;
  - a rung the developer named that the license gate forbids;
  - any security finding that stops a pass;
  - deleting load-time code.
- The security check runs on all derived code, always.
- Keeping a dependency needs the developer's explicit answer and a stated reason. Write it to the
  `kept` list of the manifest.
- Every run ends by writing the report file, in every mode, also when the run stopped early.
- Ask before you edit any CI or build-pipeline file.
- Before the first advisory lookup, ask whether the names and versions of public modules may go to
  the vulnerability databases the language reference names. Without a yes, look nothing up and
  report the advisories as not checked. Send nothing else to a network service.

## Modes

| Mode | Steps | What changes |
|---|---|---|
| Remove dependencies | 1 to 8; step 9 first when a manifest exists | the app, the manifest, the notices, the report |
| Audit only | 1 to 5, read-only | only the report file |
| Check upstream fixes | 9 alone | copied code with a fix, the manifest, the report |

Pick the mode from the request:

- "remove", "reduce", "vendor", "inline" or "replace" a dependency: remove dependencies.
- "audit", "look at", "what could go", "do not change anything": audit only.
- "check for fixes", "is the vendored code still safe": check upstream fixes.
- "audit first, then remove": audit only, show the result, then go on with removing.
- A request for the lock-down checks alone: that part of step 8, and the report.

When the request does not make the mode clear, ask. The developer can limit a run to named
dependencies, and can name the rung for each.

**Audit only, in detail.** Do steps 1 to 5 without changing any file of the app: write no tests,
no manifest, no notices, and stage nothing. Show the scan table, the license and size verdicts,
the proposed rung for every dependency ("developer decides" for a large library), and the call sites
without tests. List the questions of later steps in the report instead of asking them.

### What the agent needs

You must be able to read files, run shell commands, edit files, and ask the developer a question and
wait for the answer. When one of these is missing, say so and stop. Ask in plain text, one question at a
time, with numbered options. Paths to the skill's own files are relative to the folder this file is in.
Do the work yourself, step by step; nothing here depends on sub-agents.

## Language support

Find the ecosystem by the project file in the app's root folder:

| Project file | Ecosystem | Reference file |
|---|---|---|
| `go.mod` | Go | `references/go.md` |
| `package.json` | JS/TS | `references/js.md` |
| `*.csproj`, `*.sln` or `*.slnx` | .NET | `references/dotnet.md` |
| `Cargo.toml` | Rust | `references/rust.md` |
| `pubspec.yaml` | Dart, Flutter | `references/dart.md` |
| `settings.gradle`, `build.gradle`, or the same with `.kts` | Kotlin, Java, Android | `references/gradle.md` |
| `Package.swift`, or an `*.xcodeproj` or `*.xcworkspace` with a `Package.resolved` in it | Swift, Objective-C (Swift Package Manager) | `references/swiftpm.md` |
| `Podfile` | Swift, Objective-C (CocoaPods) | `references/cocoapods.md` |

Read that file now, do its setup, and take every command, the folder for copied code and the
manifest path from it. It is "the language reference" below. When it does not exist in this copy of
the skill, say that the ecosystem is not supported yet and stop.

- Project files of several ecosystems in the root: ask which one to work on. One run handles one
  ecosystem. Pass the choice to the helper with its `--ecosystem` option. A run starts from a clean tree, so
  the developer reviews and commits the first run before the second: say so at the end of the first.
- No project file in the root (a repository with several apps): ask which folder is the app.

## The workflow

### 1. Preflight

1. First confirm with the developer that they own this app or are authorized to modify it. Stop if not.
2. The working tree must be clean, except for the report file of an earlier run. If not, stop, say so.
3. Record the baseline: the build, the static checker and all tests pass. If it is red, stop.
4. Record the number of third-party modules and the size of each program the app builds.
5. Read the app's own license from its license file. If there is none, ask the developer.
6. Ask which platforms the app ships for. Default: the current one.
7. Ask for permission to look up advisories. With a yes, run the vulnerability scanner now, while
   it can still see every module, and save the result.
8. If the manifest already exists, do step 9 before anything else. Derived code from earlier runs
   is checked again on every run. In audit mode only report what it finds.

### 2. Scan

When all of step 1 is recorded, run the helper's scan. It gives one record per third-party module:
whether and where the app uses it, size, license, risk flags, advisories, and the modules that leave with it.

Show the developer a table before you change anything:

| Dependency | Used | Size (reachable / total lines) | License | Risks | Advisories | Proposed rung |
|---|---|---|---|---|---|---|

Propose the rung with steps 3 and 4. List direct dependencies; name the modules that leave with
each one. Put dependencies that only tests need after the ones that ship. Say where the scan has
no answer (no reachability, no advisory lookup). Mark each large library in the table, and tell the
developer below it how large it is and how much of it the app uses.

### 3. License gate

Read `references/licenses.md` before any code is copied, and before you reimplement because of a
license. Read the library's license text yourself; the scan only guesses.

- Plainly permissive and fitting the app's license: copying is allowed.
- Everything else, or a conflict between the license file and the file headers: stop and ask with
  the wording in that file. Never decide such a case alone.

The gate applies to each transitive module too.

### 4. Complexity gate

Take the first rung that works:

1. **Delete** when nothing in the app uses it.
2. **Replace with the standard library** when the standard library already does the job.
3. **Reimplement** when the app uses a handful of functions and a few lines of own code cover
   them. Rungs 2 and 3 come before copying, because they leave no third-party code at all. For
   anything security-sensitive, ask before you choose this rung. It needs documentation that says what
   the functions do; without it take rung 4.
4. **Vendor the slice** when the reachable code is small and no hard risk flag is set.
5. **Ask before keeping.** Keeping is the exception and always the developer's decision.

**Large library** (see Settings). Unless rung 1 applies, tell the developer before any other rung, and
let them choose. When the size is not known, for example with compiled packages, say "size unknown"
and ask too. Ask about several in one message, one answer each:

```
<module> <version> is a large library: <n> lines in <m> modules. The app uses <what>, <r> reachable lines.
Reimplementing means about <e> lines of own code that you maintain, and <m> modules fewer.
Keeping it means upstream fixes still arrive, and so does code nobody here has read.
I recommend <1 or 2>, because <reason>. What should I do?
1. Keep using the library, and record the reason
2. Reimplement what the app uses (or use the standard library, when it does the job), and remove it
3. Skip for now
```

Offer copying the slice as one more option only when none of the points below is true. There is no
default: without an answer the library stays, reported as undecided. A rung that the developer named for
it is the answer. Do not ask the question below for the same library.

**Ask, and do not copy**, when one of these is true:

- The reachable code, with the transitive modules that must come along, is above the limit for
  vendoring in Settings. It stands for how much code the developer is willing to read.
- The code has a hard risk flag. The language reference names them.
- The code is security-sensitive and fixed often: cryptography, secure transport, authentication,
  parsers of outside input. Losing upstream fixes can cost more than the risk that is removed.
  A parser of a few lines that you can read in full does not count; the other three always do.

Show both risks and the numbers:

```
<module> <version>: <n> reachable lines in <m> modules. <why it is hard to remove>.
Removing it means nobody ships fixes to you automatically. Keeping it means every update can
bring in code nobody here has read. What should I do?
1. Keep it, and record the reason (default)
2. Vendor the slice
3. Reimplement what the app uses
4. Skip for now
```

A dependency that stays goes on the `kept` list with the reason, and is locked down in step 8.
A version with an advisory that touches reachable code is never copied as it is. Move to the fixed
version first, with several advisories to the highest of them: update the dependency, run the baseline,
and scan again. When there is no fixed version, or the move breaks the app, ask. A test that pins the very
behaviour the advisory is about has to change with it: show the developer that change. The developer can
name the rung ("vendor this one, do not reimplement").
The move to the fixed version is also for a dependency that stays: make it before the `kept` item is written.
The license gate and the security check still apply; when the license gate forbids it, say so and ask.

### 5. Coverage of the call sites

Check with a coverage run that the lines that call the dependency are covered. Where they are not,
write characterization tests that pin the current behaviour, and run them against the **original**
library. They must pass before any code is moved. In audit mode write none; list the call
sites without coverage.

### 6. Surgery, one dependency at a time

**Path A: vendor the slice**

1. Copy the packages in use from the local module cache, at the pinned version, into the folder
   for copied code. Never use a fresh download. Copy the license and notice files too, and keep all
   header lines. Read the copied files for area 1 of the security check before the first build or test
   runs them; a finding stops the pass as in step 7.
2. Rewrite the imports in the app and inside the copied code. Run the baseline.
3. Prune in rounds: delete what the tools of the language reference report as unreachable or
   unused, build, test, and repeat until nothing more is reported. Delete a function only when it
   is dead for every platform the app ships for. Leave files for other platforms untouched.
4. Never delete load-time functions, registration calls, or anything reached by reflection without
   asking. The default answer is to keep them.
5. Treat the transitive modules that the remaining code needs in the same way, deepest first: each
   passes the license gate, is copied, and is pruned. Prune the parent first; that often removes
   the need for them. When one cannot be copied, tell the developer, who decides whether the parent
   stays a dependency.
6. Remove the module from the project's dependency files. It must be gone from the lockfile too.
   Run the baseline.

**Path B: standard library, or reimplement.** Also the path when the license forbids copying.

1. Write the replacement from the documented behaviour and from the characterization tests. Do not
   paste or paraphrase library source.
2. Prefer the standard library. Otherwise write the minimum of own code.
3. Remove the module as in Path A. Run the baseline.

**Finish the pass.** Do step 7 on the new code. Then write the manifest entry and the notice (step
8). Then make a checkpoint: stage everything. The next dependency starts from there.

**When a pass fails.** If the build or the tests stay red and a fix is not obvious, undo the pass:
restore the working tree from the index and remove the files this pass created (safe only because the
tree was clean at preflight). Report it as "kept, with the reason", and ask to confirm that for `kept`.

### 7. Security check of the derived code

Always, for copied and for rewritten code, and again for every fix ported in step 9. Read
`references/security-check.md` and do all five areas.
Any `critical` or `high` finding, and any sign of malicious behaviour, stops the pass: show it and
ask. The developer can have it fixed, keep the dependency instead, undo the pass, or accept it with
a written reason for the manifest. A pass is done only when the check has run and the developer has seen
the findings.

### 8. Record and report

After each dependency:

- **Manifest entry**: `ecosystem`, `module`, `version`, `mode` (`vendored` or `reimplemented`),
  `license`, `date`, `path`, `packages` with the kept `symbols`, `security_findings`, and
  `applied_fixes`. For a replaced dependency it names the module and version that was replaced. One that was
  only deleted gets no entry.
- **`kept` item** for a dependency that stays: `ecosystem`, `module`, `reason`, `date`. A module
  that a kept one needs is covered by it.
- **Notices**: one entry in the notices file per copied module, as in `references/licenses.md`.

At the end of the run:
1. **Lock down what stays.** Check, and propose a fix for each that fails:
   - the lockfile is committed, and the build installs strictly from it;
   - checksums are verified against the public checksum database;
   - the vulnerability scanner and the helper's `check` run in CI;
   - a person reviews dependency updates; they are never merged automatically.

   The language reference has the commands. Ask before you edit a CI file.
2. Run the baseline and the numbers of step 1 again, and the helper's `check`.
3. Fill in the report template below, write it to the report file, replacing the previous one, and
   show a summary in the conversation. When the previous one is about another ecosystem of the same app, keep
   its content and add this run.
4. In the mode "remove dependencies", stage everything once more. Leave the changes for the
   developer to review and commit.

### 9. Upstream fix check

For code that was copied earlier: has upstream fixed a security problem since, and does the fix
touch code that was kept?

1. **Find advisories.** Run the helper's `check`. Each advisory is *affected*, *not affected* (the
   vulnerable code was pruned away), *check by hand* (it names no functions, or the entry is a
   reimplementation), or *fixed locally*.
2. **Find silent fixes** (without an advisory), when the developer asks for it. Download the latest
   upstream version to a folder outside the app and list the changes that touch kept functions, with
   the commit or release notes where available. It is a list to read, not a verdict.
3. **Decide whether the fix can be applied.** Compare the copied version with the fixed one, limited
   to the kept code. The fix is applicable when it changes only code that exists in the slice and
   needs nothing that was pruned and no new module. Otherwise say what else it needs and ask: bring
   the extra code in, copy the package again from the fixed version, or leave it.
4. **Apply.** Port the change by hand. It is new outside code: do step 7 on it and show the
   developer the diff. When upstream added a test for the fix, port the test first; it must fail
   before the fix and pass after it.
5. **Verify and record.** Run the baseline. Add the advisory and the upstream version to
   `applied_fixes`. Run `check` again.

**Dependency guard.** The same command lists as *unlisted* every third-party module in the build that the
`kept` list does not cover. Show the developer each one and ask: remove it again (steps 2 to 8), or
keep it and add it to `kept` with a reason. Report *kept but unused* items and offer to delete them.

When a check could not run, say so. It is not a clean result. This mode needs the points 1 to 3 of the
preflight before it changes code. It ends with the report.

## Final report template

Write this to the report file. Leave out nothing; write "none" or "not checked, because ..." where
there is nothing to say. In audit mode the verdicts are proposals.

```
# Dependency report

Date: <date>. Mode: <mode>. Skill version: <content of VERSION>.

## Result
Third-party modules: <before> -> <after>
Third-party lines: <before> -> <after>
Binary size: <program>: <before> -> <after>

## Dependencies
| Module | Version | Verdict | Rung | Reason |

## Dependencies that remain
<module>: <reason>, decided by the developer on <date>
<undecided ones, marked as such>

## Security findings
<lines of derived code read; tools that could not run>
| Severity | File:line | Summary | Resolution |
<advisories: id, status, what was done>

## Lock-down of the dependencies that stay
<check>: <pass, or the finding and the proposed fix>

## Tests added
<file>: <what it pins>

## Questions and answers
<question> -> <answer>

## For review
<what is staged; what is not>

## Limits
Protected against: later malicious or compromised releases, a hijacked maintainer account, new
transitive dependencies in an update.
Not protected against: code that was already malicious in the copied version.
Copied code receives no upstream fixes by itself; run the upstream fix check regularly.
This report is not legal advice.
```

## What this skill does not do

- Protect against code that is already malicious in the copied version. The security check is no guarantee.
- Keep copied code up to date. The upstream fix check covers security fixes, only when it is run.
- Promise a smaller binary (size is reported as measured), or give legal advice (licenses are guesses).
