# Pub fixtures

Small Dart apps that depend on made-up packages. The packages are not on pub.dev, so each fixture has a
folder `pub-cache/` in the form of pub's own cache. With `PUB_CACHE` pointing there, pub takes them for
packages from pub.dev and needs no network. Flutter is not needed either.

## Conventions

- The app is in `<fixture>/app/`. It names a package by version, never by a folder.
- Each package has `pubspec.yaml`, `lib/`, `README.md` and `LICENSE`.
- `pub-cache/hosted-hashes/` has one checksum per package. They are made up: pub compares them with the
  lock file, not with the files of the package.
- Only the libraries of the Dart SDK are used, so not `package:test` either. `--self-test` runs the checks.
- **Run pub only on a copy outside the repository.** It writes `.dart_tool/`, with paths of the computer.
- The packages, their authors and their `LICENSE` files are made up for the tests.
- Fake advisory IDs have the form `GHSA-0000-0000-000N`.

## Fixtures

| Fixture | What it is for |
|---|---|
| `app-mit` | package `minilib` 1.0.0 (MIT) with 10 public functions; the app uses 2, from a library that has a `part` file |
| `app-gpl` | the same package under GPL-3.0-only |
| `app-transitive` | the app uses `toplib`, which needs `baselib` |
| `app-plugin` | package `camkit` says that it is a Flutter plugin and has an `android` folder |
| `app-builder` | dev dependency `genkit` is a code generator; the app has one generated file |
| `app-suspicious` | package `fmtlib` makes a hidden network call in the function the app uses. It is deliberate and harmless: it goes to the loopback address, port 9, where nothing listens. The package itself does not mention it, because a real one would not |
| `app-vulnerable` | `parselib` 1.0.0 with a saved advisory; the fixed 1.0.1 is in `pub-cache` too |
| `app-fixed` | a slice of `parselib` already copied into the app, with manifest; saved advisories, one about code that was kept and one about code that was not |

`parselib` 1.0.0 throws a `RangeError` for an empty text; that bug is deliberate. `app-fixed` has both
versions in `lib-v1.0.0` and `lib-v1.0.1`.

## Running them

`bash tests/test-fixtures.sh pub`, from the root of the repository, works on a copy.
