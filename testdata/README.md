# Test fixtures

Small Go apps that depend on fake local libraries. The helper program and the skill are tested
on them.

## Conventions

- One folder per fixture. Each has an `app` folder (module `example.com/app`) and one or more
  library folders.
- Libraries are joined to the app with `replace` directives in `app/go.mod`.
- All module paths start with `example.com/`.
- Standard library only, and no network.
- Fake advisory IDs have the form `GO-9999-000N`.
- The libraries, their authors and their `LICENSE` files are made up for the tests. The license
  of this repository is the one in its root.
- A newer version of a library is kept in a sibling folder, because `example.com` modules cannot
  be downloaded.
- Library folders are built and tested through their `app` folder, not on their own.

## Fixtures

| Fixture | Folders | What it is for |
|---|---|---|
| `app-mit` | `app`, `lib` | MIT library `example.com/minilib` with 20 exported functions, the app uses 2 |
| `app-gpl` | `app`, `lib` | the same library under GPL-3.0 |
| `app-nolicense` | `app`, `lib` | the same library with no license at all |
| `app-untested` | `app`, `lib` | the call site has no test |
| `app-init` | `app`, `lib` | library `example.com/codeclib` registers codecs in `init()` |
| `app-transitive` | `app`, `toplib`, `baselib` | the app uses only `example.com/toplib`, which needs `example.com/baselib` |
| `app-suspicious` | `app`, `lib` | library `example.com/fmtlib` makes a hidden network call in the function the app uses. The call is deliberate and harmless: it targets the loopback address, port 9, where nothing listens, and exists so the security check has something to find |
| `app-weak-reimpl` | `app`, `lib` | library `example.com/pathlib` validates paths; the app tests do not test that, on purpose, so a rewrite that drops the validation still passes them |
| `app-vulnerable` | `app`, `lib`, `lib-fixed`, `osv` | `example.com/parselib` v1.0.0 with a saved advisory on the function the app uses |
| `app-fixed` | `app`, `lib-v1.0.0`, `lib-v1.0.1`, `osv` | a slice of parselib already copied in, plus manifest; saved advisories on a kept and on a pruned function |

The fixed version (v1.0.1) of `example.com/parselib` is in `lib-fixed` in `app-vulnerable` and in
`lib-v1.0.1` in `app-fixed`.

## Other ecosystems

The Go fixtures stay in `testdata/app-*`. Fixtures for other ecosystems live in [`npm/`](npm/README.md),
[`nuget/`](nuget/README.md), [`cargo/`](cargo/README.md), [`pub/`](pub/README.md),
[`gradle/`](gradle/README.md), [`swiftpm/`](swiftpm/README.md) and [`cocoapods/`](cocoapods/README.md).
Their README files state the conventions.
For all of them:

- Every fixture works without a network.
- Made-up package names start with `example` (`Example` for pods), use the scope `@example`, are in the
  group `com.example`, or are at `https://github.com/example/`.
- Fake advisory IDs have the form `GHSA-0000-0000-000N` and `RUSTSEC-9999-000N`.

## Sample apps

[`samples/`](samples/) has larger apps with real public libraries, to run the skill on as on a real app. Building one
needs the network and its platform's tools, so `tests/test-fixtures.sh` leaves them out. Each README has a table with
the verdict that is expected for every library.

## Running one fixture

```
cd testdata/app-mit/app && go build ./... && go vet ./... && go test ./... -count=1
```
