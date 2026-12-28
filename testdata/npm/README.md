# npm fixtures

Small JS/TS apps that depend on made-up packages. The packages do not exist in the npm registry,
so each fixture commits its `node_modules` folder and a lockfile whose entries look like registry
entries. Nothing is ever installed.

## Conventions

- The app is in `<fixture>/app/`: `package.json`, `package-lock.json` (lockfile version 3),
  `node_modules/`, source in `src/`, tests in `test/`.
- Every package in `node_modules` has a `package.json`, its source, a `README.md`, and a `LICENSE`
  where the fixture gives it a license. The `README.md` documents each exported function precisely
  enough to rewrite it from the text.
- Lockfile entries are written by hand. `resolved` is an address on `registry.npmjs.org`, and
  `integrity` is `sha512-`, 86 times the letter A, then `==`.
- Only modules built into Node are used.
- **Never run `npm install`, `npm ci` or `npm update` in a fixture.** The packages do not exist in
  the registry. If it happened, delete what it created (`node_modules/.package-lock.json`,
  `node_modules/.bin`) and restore the lockfile.
- The packages, their authors and their `LICENSE` files are made up for the tests.
- Fake advisory IDs have the form `GHSA-0000-0000-000N`.
- `.gitignore` in this folder makes the committed `node_modules` folders visible to git.

## Fixtures

| Fixture | What it is for |
|---|---|
| `app-mit` | CommonJS library `minilib` 1.0.0 (MIT) with 10 exported functions in two files; the app uses 2 |
| `app-ts` | TypeScript app, ES modules; library `@example/strkit` 2.1.0 with an `exports` map; the app imports one sub-path |
| `app-gpl` | `app-mit` with the library under GPL-3.0-only |
| `app-transitive` | the app uses `toplib`, which needs `baselib` |
| `app-dev` | the only dependency is a development tool, `lintkit`, with a `bin` entry, used from a script |
| `app-scripts` | library `nativelib` runs a script when it is installed and has a native part |
| `app-dynamic` | library `pluginlib` loads its files by a computed name |
| `app-suspicious` | library `fmtlib` makes a hidden network call in the function the app uses. The call is deliberate and harmless: it targets the loopback address, port 9, where nothing listens, and exists so the security check has something to find |
| `app-vulnerable` | `parselib` 1.0.0 with a saved advisory; the fixed 1.0.1 is in `lib-fixed` |
| `app-fixed` | a slice of `parselib` already copied into the app, with manifest; saved advisories |

The fixed version (1.0.1) of `parselib` is in `lib-fixed` in `app-vulnerable` and in `lib-v1.0.1` in
`app-fixed`. `parselib` 1.0.0 returns `NaN` for an empty text; that bug is deliberate.

## Running one fixture

```
cd testdata/npm/app-mit/app && npm test --no-update-notifier
```

`app-ts` needs Node 22.6 or newer, because Node itself runs its TypeScript files.
