# Rust: commands for each step, and the traps

## Paths

- Copied code lives in one of two places. Step 4 says which one to choose.
  - **As a module** of the app: `src/thirdparty/<module>/`, with `mod.rs` as its first file.
  - **As a path crate**: `thirdparty/<crate>/`, a crate of its own, named in `Cargo.toml` by its folder.

  Below, `<copied>` is the folder of one crate.
- The manifest is `thirdparty/manifest.json` in the app's root, the folder with `Cargo.lock`.
- Pass `--ecosystem cargo` to every `surgeon` command.

`SKILL.md` says what to do in each step. This file says how to do it for an app that uses cargo. The
step numbers are the same.

What is different from Go:

- **There are two ways to copy.** In a module the compiler reports every unused item, but the paths
  inside the code change. In a path crate nothing in the code changes, but the compiler is silent about
  public items that nobody uses; `surgeon unused` lists those.
- **The compiler is the judge.** Run `cargo check` after every deletion.
- Build scripts and procedural macros run on the developer's machine during every build. They are hard
  stops for copying.
- Rust advisories often name functions, so the check in step 9 can say `affected` or `not_affected`.

Conventions:

- Run the commands in the app's root unless a step says otherwise.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make
  it once with `mktemp -d` and delete it at the end of the run.
- `<crate>` and `<version>` come from the scan record. `<module>` is the name the source uses: the crate
  name with `_` in place of `-`, unless `Cargo.toml` of the crate gives its library another name.
- The commands are written for a POSIX shell (macOS, Linux, Git Bash).
- When cargo does not know `cargo remove`, delete the line in `Cargo.toml` and run `cargo check --offline`.
- `--offline` keeps cargo off the network. `--locked` makes it fail instead of changing `Cargo.lock`.

## Setup

1. `cargo --version`. When it is missing, stop and tell the developer.
2. Get the helper program `surgeon`: see `references/helper.md`.
3. The crates must be on this machine: `cargo metadata --offline --locked --format-version 1 >
   /dev/null`. When it fails because one is missing, ask the developer, then run `cargo fetch --locked`
   (network). When it fails because `Cargo.lock` would change, stop and tell the developer.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by
  an earlier run, may be listed. `target` must be ignored by git; ask before you add it to `.gitignore`.
- **The baseline**, used again in every later step. Both must pass:

  ```
  cargo check --offline --locked --workspace --all-targets
  cargo test --offline --locked --workspace
  ```

  Add `cargo clippy` and `cargo fmt --check` only when the project already uses them.
- When `cargo check` passes and `cargo test` stops at `linking with ... failed`, such as `LNK1104` on
  Windows, the C++ build tools are not set up. Do not go on without tests: stop and tell the developer.
- Crate count, the project's own crates included:

  ```
  cargo tree --offline --locked --workspace -e normal,build,dev --target all --prefix none \
    --format '{p}' | sed 's/ (\*)$//' | sort -u | wc -l
  ```

- Program size: `cargo build --release --offline --locked`, then the size of each program in
  `target/release`.
- Targets and features: ask which platforms and which combinations of features are shipped. Without an
  answer: this platform and the default features. Run the baseline once for each combination of
  features, with `--features` or `--no-default-features`.
- The oldest supported Rust version: `rust-version` in `Cargo.toml`, when it is there.
- Permission for lookups. Ask: "May I send the names and versions of your public crates to
  `api.osv.dev`, to find known vulnerabilities?" Without a yes, add `--offline` to every
  `surgeon scan` and `surgeon check`.
- When the team already has a tool that checks for advisories, ask whether you may run it now, while
  every crate is still in `Cargo.lock`.
- When `thirdparty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --ecosystem cargo --dir . > <temp>/scan.json
```

It runs `cargo metadata --offline --locked` and reads the source of the crates. It builds nothing. The
lookup of advisories sends names and versions to the OSV database, never those of crates that do not
come from crates.io. Without the permission from step 1, add `--offline`.

One record per crate and version. The fields are those in `go.md`, "Scan". What differs:

| Field | Meaning here |
|---|---|
| `direct` | named in a `Cargo.toml` of the project |
| `used` | mentioned in the project's source, a build dependency, or needed by a used crate |
| `test_only` | only a `dev-dependencies` line leads to it |
| `packages`, `packages_in_build` | the name of the library in source, when the app mentions it |
| `symbols` | paths the app mentions, such as `minilib::slugify`; a `*` at the end is a glob import |
| `lines_reachable` | always `null` |

- All features and all platforms are switched on for the scan, so it can list crates that the shipped
  program does not have.
- `used: true` with empty `symbols`: a build dependency, or a crate that another crate needs.
- `used: false` for a direct crate: no source file mentions it. A crate can still be there to switch on
  a feature of another crate, or for its link effect. The trial check in step 5 is the proof.
- Methods called on values are not in `symbols`.
- `reachability` is `none` and `deadcode_available` is always `false`; ignore them.

## 3. License gate

The license is the field `license` in the crate's `Cargo.toml`. The text is in `<dir>/<name>` for each
name in `license.files`.

- `MIT OR Apache-2.0`: the user of the crate chooses one. Ask the developer once for the whole project,
  copy the text of the chosen license, and name the choice in the notices file.
- `AND` means that all of them apply.
- A crate without a license text in its folder: the text must still go with the copy. Take it from the
  crate's repository (network; ask first), with its copyright line.

Everything else is in `licenses.md`.

## 4. Complexity gate

- Size to compare with the threshold in `SKILL.md`: `lines_total` of the crate, plus that of each crate
  in `only_needed_by_this`. It counts the whole source folder, so it is higher than what would be copied.
- Flags that forbid copying without asking: `build_script`, `proc_macro`, `ffi`. Read `build.rs` and tell
  the developer what it does. A procedural macro can never be a module of the app. To get rid of one,
  write out the code it generates.
- Flags that call for care:

| Flag | Look for |
|---|---|
| `unsafe` | what each block relies on, also outside the block |
| `net`, `exec` | network access and other processes: does the crate need them for its purpose? |
| `fs`, `env` | which files and which variables, and why |

- Features: `cargo tree --offline -e features -i <crate>` shows which ones are on, and who asks for them.
  Code behind a feature that is off in every shipped combination need not be copied.

To move to a fixed version before copying (network; ask first):
`cargo update -p <crate> --precise <fixed version>`, then the baseline and a new scan. When `Cargo.toml`
asks for an exact version, change it there first.

**Module or path crate?** Choose the module when all of these hold; otherwise choose the path crate:

- the crate is small, and has no build script;
- its `edition` is the app's;
- it has no `#[cfg(feature = ...)]` that matters, and no `#[macro_export]`;
- only one crate of the project uses it, and no other dependency does.

A crate that another registry crate still needs can be copied, but it does not leave `Cargo.lock`.

For rung 2, the standard library now does what many small crates were written for. Compare with
`rust-version`:

| Need | Built in | Since |
|---|---|---|
| a static value made at first use | `std::sync::LazyLock` | 1.80 |
| a cell that is written once | `std::sync::OnceLock`, `std::cell::OnceCell` | 1.70 |
| threads that borrow local values | `std::thread::scope` | 1.63 |
| number of processors | `std::thread::available_parallelism` | 1.59 |
| is the output a terminal | `std::io::IsTerminal` | 1.70 |
| an array from a function | `std::array::from_fn` | 1.63 |
| split a text once | `str::split_once` | 1.52 |
| a few command-line options | a loop over `std::env::args` | all |

It has no random numbers, regular expressions, dates, JSON or cryptography.

## 5. Coverage of the call sites

1. **The trial check** finds the call sites, and proves that a crate is unused. Start from a state that
   is staged or committed (see "Checkpoint and undo"):

   ```
   cargo remove <crate> --offline
   cargo check --offline --workspace --all-targets 2>&1 | grep -E '^error|-->'
   ```

   Add `--dev` or `--build` for a crate from those sections, and `-p <package>` in a workspace. Each
   `-->` line has a file, a line and a column. The compiler may stop before it has seen everything:
   also search for the name, `git grep -nw '<module>' -- '*.rs'`. Then undo, also when a command failed:

   ```
   git restore --worktree -- .
   ```

   `git status --porcelain` must be as before, and the baseline must pass.
2. Measure with the coverage tool the project already has. Without one, read the tests; do not install
   one without asking.
3. Write a characterization test for each call site that is not covered. It pins what the code does
   now, wrong input included. Run it against the **original** crate: it must pass before anything moves.

## 6. Surgery, one dependency at a time

### Rung 1: delete

Only after a trial check without errors, for every shipped combination of features and platform.

```
cargo remove <crate> --offline
```

`grep -n '^name = "<crate>"' Cargo.lock` must print nothing, unless another crate needs it:
`cargo tree --offline --workspace -e normal,build,dev --target all -i <crate>` shows which. Run the
baseline.

### Path A, as a module (rung 4)

1. **Copy** what is in `<dir>/src` to `src/thirdparty/<module>/`, and rename `lib.rs` to `mod.rs`. Copy
   the license and notice files next to it. Make the files writable: `chmod -R u+w <copied>`.
2. **Declare it.** `src/thirdparty/mod.rs` gets the line `pub(crate) mod <module>;`, and the app's
   `src/lib.rs` or `src/main.rs` the line `mod thirdparty;`. When the app has both files and both use the
   crate, declare it in `lib.rs` only, and let `main.rs` go through the library.
3. **Fit it in.** Inside the copied code `crate::` becomes `crate::thirdparty::<module>::`; `$crate::` in
   macros needs the same change after the `$crate`. Remove the lines that start with `#![`. When one was
   `#![forbid(unsafe_code)]` or `#![no_std]`, note it in the report. Resolve every `#[cfg(feature = ...)]`
   by hand: it now asks for a feature of the app, so the code behind it is silently switched off. Keep
   the code of the features that were on, without the line, and delete the rest. `cargo check` must not
   report an "unexpected `cfg` condition".
4. **Change the app's uses** from `<module>::` to `crate::thirdparty::<module>::`. Then
   `cargo remove <crate> --offline` and `cargo check --offline`.
5. **Crates the copied code needs** came with the crate; now the app needs a line of its own for each,
   with the version from `Cargo.lock` and the same features. Then each gets the same treatment, deepest
   first: license gate, copy, prune.
6. **Prune in rounds.**
   1. `cargo check --offline` lists what is never used, private and public items alike. Delete those
      items, each with its comments and attributes. For a type, delete its `impl` blocks too.
   2. Run the baseline.
   3. Repeat until no such warning is left. An `#[allow(dead_code)]` or `#![allow(...)]` hides them:
      look for it in the app too.

   For a program that has to read the list: `cargo check --offline --message-format=json` prints one
   JSON object per line; take those whose `message.code.code` is `dead_code`.
7. `Cargo.toml` and `Cargo.lock` no longer name the crate. Run the baseline.

### Path A, as a path crate (rung 4)

1. **Copy** `Cargo.toml`, `src` and the license and notice files from `<dir>` to `thirdparty/<crate>/`,
   and make them writable. A `Cargo.toml` from the registry was rewritten by cargo and is long: keep the
   name, version, edition, license, features and dependencies. Remove dev-dependencies, and the entries
   for tests, examples and benches.
2. **Point to it.** In the app's `Cargo.toml` replace the version, and keep `features` and
   `default-features` as they are:

   ```toml
   minilib = { path = "thirdparty/minilib" }
   ```

   `cargo check --offline`. The block of the crate in `Cargo.lock` must no longer have a `source` line.
   A crate that is still there twice, once with `source`, is also needed by another dependency.
3. **Crates the copied crate needs**: the same steps, deepest first, with
   `<other> = { path = "../<other>" }` in the `Cargo.toml` of the copied crate. Or they stay, and each goes
   through the license gate.
4. **Prune in rounds.**
   1. `surgeon unused --ecosystem cargo --dir thirdparty/<crate>` lists items whose name is mentioned
      nowhere else in the project. It counts words, so it misses some, and it never lists common
      names such as `new`. An item named only inside a format text is listed although it is used.
   2. Delete them, and what `cargo check --offline` then warns about.
   3. Run the baseline.
   4. Repeat until nothing more is reported. Code that only a removed feature needs goes too, with the
      line in `[features]`.

### Never delete without asking

`impl` blocks of traits, also `Drop`; `#[no_mangle]`, `#[export_name]` and `extern` items; statics that run
code at load time (`#[ctor]`, `#[link_section]`); code behind `cfg` for a platform the developer ships.
No warning on this machine proves nothing for another platform.

### Path B: replace with the standard library, or reimplement (rungs 2 and 3)

1. Write the replacement from the crate's documentation and from the characterization tests. See
   section 7 of `licenses.md`.
2. Change the call sites.
3. Remove the crate as in rung 1.

### Checkpoint and undo

As in `go.md`, "Checkpoint and undo": `git add -A` after a pass; to undo a failed one,
`git restore --worktree -- .` and `git clean -fd`, with the same warnings.

## 7. Security check of the derived code

The checklist is in `security-check.md`. The Rust side of it:

- Search patterns for area 1:

  ```
  grep -rnE "\bnet::|\bprocess::|\benv::|env!|\bfs::|remove_(file|dir)|\bunsafe\b|\bextern\b|no_mangle|link_section|\bctor\b|include(_bytes|_str)?!|transmute|from_raw|base64|(\\\\x[0-9a-fA-F]{2}){8,}|(0x[0-9a-fA-F]{1,2}, *){16,}|[A-Za-z0-9+/=]{120,}" <copied>
  ```

- Tools: `cargo check --offline` with its warnings; `cargo clippy --offline` when it is installed.
- Rust weaknesses to read for: every `unsafe` block, and whether the code it relies on is still there;
  `unwrap`, `expect` and indexing with outside input, which stop the program; arithmetic that overflows,
  because a release build wraps around without a word; `as` between number types; `read_to_end` and
  `Vec::with_capacity` with a size from outside; `Command` built from outside input; `Path::join` with
  outside input, which drops the first part when the second is absolute; hand-made cryptography.

## 8. Record and report

### The manifest

`thirdparty/manifest.json`. Create the folder when it does not exist. A new file starts as:

```json
{
  "version": 1,
  "skill_version": "<content of the file VERSION>",
  "kept": [],
  "entries": []
}
```

Add one item to `entries` per dependency. For a vendored one take `packages` from

```
surgeon symbols --ecosystem cargo --dir <copied> --import-path <module>
```

```json
{
  "ecosystem": "cargo",
  "module": "parselib",
  "version": "1.0.0",
  "origin": "public",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-28",
  "path": "src/thirdparty/parselib",
  "packages": [{"path": "parselib", "symbols": ["parselib::parse_size"]}],
  "security_findings": [],
  "applied_fixes": []
}
```

`module` is the crate name as in `Cargo.lock`; the paths in `packages` start with the name used in
source. `origin` is `public` when the `source` line of the crate in `Cargo.lock`, as it was before the
crate was removed, is `registry+https://github.com/rust-lang/crates.io-index`; otherwise it is `private`.
A private name is never sent anywhere. Without the field an online
`surgeon check` cannot look the entry up, and ends with exit code 2.

Functions that a macro generates are not in the list. When the crate has some that you kept, add them
by hand, in the same form.

For a dependency that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or
folder of the replacement, and `packages` is `[]`. When the file exists, add items to its lists,
leave the other items as they are, and update `skill_version`.

A dependency that stays gets an item in `kept`. It covers the crates that only it needs:

```json
{"ecosystem": "cargo", "module": "ring", "reason": "cryptography, fixed often", "date": "2026-12-28"}
```

Then run `surgeon check --ecosystem cargo`. It must accept the manifest, and `unlisted` must hold only
dependencies that are not decided yet.

### Numbers for the report

- Crates: the command of step 1 again. Path crates still count there, as code of the project.
- Third-party lines before: the sum of `lines_total` of the crates with `used: true` in the first scan.
  After: the same sum from a new scan, plus the copied code:
  `find <folders with copied code> -name '*.rs' -type f -exec cat {} + | wc -l`.
- Program sizes: the commands of step 1 again.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| The lock file is committed | `git ls-files --error-unmatch Cargo.lock` | it fails |
| It matches `Cargo.toml` | `cargo metadata --offline --locked --format-version 1 > /dev/null` | it fails |
| CI builds strictly from it | `git grep -nE 'cargo (build\|test\|check\|run\|install\|clippy)' -- ':!*.md'` | a line in a CI file has no `--locked` |
| Only expected sources | `grep '^source = ' Cargo.lock \| sort \| uniq -c` | a registry that is not expected, or an address that starts with `git+`, without a reason from the developer |
| No crate is replaced silently | `git grep -nE '^\[(patch\|replace)' -- '*Cargo.toml' '.cargo/*'` | a line is printed and the developer gives no reason |
| The registry is not redirected | `git grep -nE 'replace-with\|^\[(source\|registries\|registry)' -- '.cargo/*'` | a line is printed that the developer does not expect |
| CI runs the checks | read the CI files | one of the three lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge'` | an update bot merges by itself |

In the commands, `\|` stands for a plain `|`. Settings outside the project, in `config.toml` in cargo's home
folder, can also redirect the registry; ask the developer.

The three lines for CI, as plain shell lines (the first uses the network):

```
cargo fetch --locked
cargo test --locked --offline --workspace
<path>/surgeon check --ecosystem cargo
```

Ask the developer before you edit a CI file.

### The report

Write it to `dependency-surgeon-report.md` in the app's root, after the template in `SKILL.md`.

## 9. Upstream fix check

```
surgeon check --ecosystem cargo
```

The exit codes, the options and the statuses are those in `go.md`, "Upstream fix check". What differs:

- An advisory from the Rust advisory database names functions. `not_affected` means that none of them is
  in the manifest's `packages`. It is only as good as that list: make a new one with `surgeon symbols`
  when the copied code has changed.
- An advisory that names no functions is `check_by_hand`. Read it and find the code it is about.
- The guard reads only `Cargo.lock`. Path crates have no `source` line there, and are not `unlisted`.

**Get the sources** of the copied version and of the fixed one (network; ask first). Make a small
project for each in `<temp>`, with an empty `src/lib.rs` and this `Cargo.toml`:

```toml
[package]
name = "fetch"
version = "0.0.0"
edition = "2021"

[dependencies]
parselib = "=1.0.1"
```

In its folder run `cargo fetch`, then `cargo metadata --offline --format-version 1`. The `manifest_path` of
the crate is in the folder with its source. Nothing is built.

**Compare** the two: `diff -ru <old folder>/src <new folder>/src`. Look only at items that were kept.

**Port** the fix as in `go.md`: the upstream test first, then the change, the security check, the
baseline, and an item in `applied_fixes`:

```json
{"advisory": "RUSTSEC-9999-0001", "from_version": "1.0.1", "date": "2026-12-28"}
```

## Audit only

Run in audit mode: Setup, step 1, the scan of step 2, and `surgeon check --ecosystem cargo` when a manifest
exists. The trial check is **not** run: it changes `Cargo.toml`. Say in the report that unused crates were
not confirmed. The builds write to `target`; set `CARGO_TARGET_DIR=<temp>/target` to keep them out of the
project. Write no tests. The only file written is the report.

## Pitfalls

**Build scripts** (`build.rs`) run before the crate is compiled. They can set `cfg` values that switch code
on and off, generate source, and link libraries. A copy without the script can compile and behave
differently.

**Procedural macros** are programs that run inside the compiler. When one goes, everything it generated
goes: `impl` blocks that no source file shows.

**Features and `cfg`.** Code behind a feature or for another platform is not compiled, so the compiler does
not complain when it is broken. Features of one crate are added up over the whole build: a crate can work
only because another one switched on a feature. After a removal, build every shipped combination.

**Editions.** A module takes the app's edition, a path crate keeps its own. Between editions the same text
can mean something else: when temporary values are dropped, what a closure captures, which names are
keywords.

**`#[macro_export]` and `$crate`.** An exported macro belongs to the root of the crate it is in. In a
module, `$crate` means the app.

**Generic and trait code.** An `impl` of a trait can be needed without being named anywhere, through a bound,
an operator, `?` or `format!`. The compiler tells you when one is missing, but not when another one takes
its place.

**`no_std` crates** use `core` and `alloc`. In an app with the standard library they work as they are.

**Crates that pass on other crates** (`pub use other::*`). The app may use a crate it does not name.
The trial check shows it.

**Workspaces** have one `Cargo.lock`, in the top folder, and may keep versions in
`[workspace.dependencies]`. `cargo remove` cleans up there only what no member needs. A path crate inside
the folder of a workspace becomes a member of it.

**Native libraries.** A `links` line in `Cargo.toml` means that the crate stands for a library outside
Rust. Only one crate in a build may have it. Do not copy it.

**`unsafe` and deleted code.** An `unsafe` block can rely on a check in another function. When you delete or
change code in a crate with `unsafe`, read every block in it again.

**`cargo vendor`.** An app that has a `vendor` folder and a `[source]` section builds from that folder. It is
not a copy made by this skill. After a removal the developer runs `cargo vendor` again.
