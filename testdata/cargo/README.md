# Cargo fixtures

Small Rust apps that depend on made-up crates. The crates are not in the registry, so each fixture keeps
them in `app/vendor/`, and `.cargo/config.toml` tells cargo to use that folder in place of the registry. To
cargo and to the helper they look like registry crates, and nothing needs a network. **The `vendor` folder
stands for the registry. It is not a copy made by the skill**: such copies go to `src/thirdparty/` or
`thirdparty/`.

## Conventions

- The app is in `<fixture>/app/`. It names a crate by version, never by a folder.
- Every crate has `Cargo.toml` with a `license`, `src/lib.rs`, `README.md`, `LICENSE` and
  `.cargo-checksum.json`, which cargo wants in such a folder.
- Standard library only. Every cargo command carries `--offline`.
- The crates, their authors and their `LICENSE` files are made up for the tests.
- Fake advisory ids have the form `RUSTSEC-9999-000N` and `GHSA-0000-0000-000N`.

## Fixtures

| Fixture | What it is for |
|---|---|
| `app-mit` | crate `minilib` 1.0.0 (MIT) with 10 public functions; the app uses 2 |
| `app-gpl` | the same crate under GPL-3.0-only |
| `app-transitive` | the app uses `toplib`, which needs `baselib` |
| `app-build-script` | crate `sysprobe` has a build script, which only sets a flag, and an `unsafe` block |
| `app-proc-macro` | crate `derivekit` is a procedural macro |
| `app-suspicious` | crate `fmtlib` makes a hidden network call in the function the app uses. It is deliberate and harmless: it goes to the loopback address, port 9, where nothing listens. The crate itself does not mention it, because a real one would not |
| `app-vulnerable` | `parselib` 1.0.0 with a saved advisory that names the function; the fixed 1.0.1 is in `lib-fixed` |
| `app-fixed` | a slice of `parselib` already copied into the app as a module, with manifest; saved advisories |

The fixed version (1.0.1) of `parselib` is in `lib-fixed` in `app-vulnerable` and in `lib-v1.0.1` in
`app-fixed`. Version 1.0.0 panics on an empty text; that bug is deliberate.

## Running one fixture

```
cd testdata/cargo/app-mit/app && cargo test --offline
```

On Windows, `LNK1104: cannot open file 'msvcrt.lib'` means that the C++ build tools are not set up: install
the workload "Desktop development with C++" of Visual Studio, or start from its developer command prompt.
