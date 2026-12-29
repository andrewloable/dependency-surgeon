# NuGet fixtures

Small C# apps that depend on made-up packages. A real package is a compiled file that cannot be
committed as source, so each fixture has two sides:

- a **committed** side, which the helper's tests read without any .NET tool: the project file and
  source of the app, a lock file written by hand, and `packages-static/`, a small stand-in for the
  global packages folder with the files the helper looks at;
- a **buildable** side for end-to-end runs: the source of each made-up package in `lib/`, and a prepare
  script that packs it into a local feed and restores the app from there.

## Conventions

```
<fixture>/
  app/App.csproj, Program.cs, src/*.cs, packages.lock.json, nuget.config
  lib/<PackageId>/<PackageId>.csproj, *.cs, LICENSE, README.md
  packages-static/<id in lower case>/<version>/...
```

- `lib/` stands for the source repository that the package names. An agent that is allowed to fetch
  the source of a package takes it from there.
- `contentHash` is 86 times the letter A, then `==`. The `.dll` files are one line of text.
- No fixture refers to a real package. Test frameworks for .NET are packages, so an app tests itself
  with an argument: `dotnet run --project app -- --self-test`.
- The packages, their authors and their `LICENSE` files are made up for the tests.
- Fake advisory IDs have the form `GHSA-0000-0000-000N`.

## Fixtures

| Fixture | What it is for |
|---|---|
| `app-mit` | package `Example.MiniLib` 1.0.0 (MIT) names its repository and commit; the app uses 2 of its 10 methods |
| `app-gpl` | the same package under GPL-3.0-only |
| `app-nolicense` | the same package with only a license web address, no license |
| `app-binary-only` | package `Example.Closed` names no repository: there is no source to copy |
| `app-transitive` | the app uses `Example.TopLib`, which needs `Example.BaseLib` |
| `app-targets` | package `Example.BuildKit` adds a file to the build (`build/*.targets`); it only prints a message |
| `app-vulnerable` | `Example.ParseLib` 1.0.0 with a saved advisory; the fixed 1.0.1 is in `lib-fixed` |
| `app-fixed` | a slice of `Example.ParseLib` already copied into the app, with manifest; saved advisories |

The fixed version (1.0.1) of `Example.ParseLib` is in `lib-fixed` in `app-vulnerable` and in
`lib-v1.0.1` in `app-fixed`. Version 1.0.0 fails on an empty text; that bug is deliberate.

## Running one fixture

Needs the .NET SDK, version 8 or any later one. The prepare scripts change the target framework of the copy
from `net8.0` to the one of the SDK in use, so no other version has to be installed. **Only on a copy outside the repository**: a restore writes machine
paths into the packages folder and rewrites the lock file. The prepare scripts refuse to run inside
the repository.

```
cp -r testdata/nuget/app-mit <temp>/app-mit
bash testdata/nuget/prepare.sh <temp>/app-mit
cd <temp>/app-mit && dotnet run --project app -- --self-test
```

On Windows without bash: `pwsh -File testdata/nuget/prepare.ps1 <temp>/app-mit`.

The restored folder `app/packages` records the local feed as the source of each package, so the helper
takes the packages for private. Give it the stand-in instead:
`surgeon scan --ecosystem nuget --dir app --packages-dir packages-static`.
