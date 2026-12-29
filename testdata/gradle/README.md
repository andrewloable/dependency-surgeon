# Gradle fixtures

Small Java and Kotlin apps that depend on made-up libraries. A real library is a compiled file, which is
not committed, so each fixture has two sides:

- a **committed** side, which the helper's tests read without Gradle, Java or a network: the build files,
  the lock file and the source of the app, and `gradle-home/`, a stand-in for Gradle's home folder with the
  `.pom` and `.module` files. It has no `.jar`: a test that needs one makes it from `lib/`;
- a **buildable** side for end-to-end runs: the source of each library in `lib/<name>/<version>/`, and
  `prepare.sh`, which packs it into a local folder repository and points the copy of the app to it.

## Conventions

- All libraries are in the group `com.example`. No fixture refers to a real one.
- An app tests itself with the argument `--self-test`, because test frameworks are libraries.
- `src/main/kotlin` is there for the helper only. The Kotlin plugin would have to be downloaded, so the
  buildable side compiles only the Java files.
- `app-transitive` uses Groovy build files and the older layout of lock files. The others use Kotlin build
  files and the newer layout.
- The folders in `gradle-home/` that Gradle names after checksums are 40 zeros.
- The libraries, their authors and their `LICENSE` files are made up for the tests.
- Fake advisory IDs have the form `GHSA-0000-0000-000N`. In file names `_` stands for `:`.

## Fixtures

| Fixture | What it is for |
|---|---|
| `app-mit` | `minilib` 1.0.0 (MIT) has 10 public methods; the app uses 2, one from Java and one from Kotlin |
| `app-gpl` | the same library under GPL-3.0-only |
| `app-transitive` | the app names `toplib`, whose `.module` file points to `toplib-jvm`, which needs `baselib` |
| `app-processor` | `genkit` is an annotation processor that writes a class the app uses |
| `app-suspicious` | `fmtlib` makes a hidden network call in the method the app uses. It is deliberate and harmless: it goes to the loopback address, port 9, where nothing listens |
| `app-vulnerable` | `parselib` 1.0.0 with a saved advisory; the fixed 1.0.1 is beside it |
| `app-fixed` | a slice of `parselib` already copied into the app, with manifest; saved advisories, one about code that was kept and one about code that was not |

`parselib` 1.0.0 throws a `StringIndexOutOfBoundsException` for an empty text; that bug is deliberate.

## Running them

`bash tests/test-fixtures.sh gradle`, from the root of the repository, works on a copy. It needs `gradle` and
a Java that this Gradle can run on; the version of neither matters.

## What Gradle writes

Recorded with Gradle 6.9.4, 8.13 and 9.9.4, and with the Android plugin 8.13.2. These are examples, not a
list of what is supported: go by the form of the files, not by a version.

**Lock files** exist only when the project turns locking on, and `--write-locks` writes them.

- Newer layout: one `gradle.lockfile` per project, with lines
  `group:name:version=configuration,configuration`, and at the end `empty=configuration,...` for the
  configurations without libraries.
- Older layout (seen with 6.9.4): one file `gradle/dependency-locks/<configuration>.lockfile` per
  configuration, with lines `group:name:version`. A newer Gradle ignores this folder but leaves it there, so
  when a project has both, the single file counts.
- Lines that start with `#` are comments; their number differs between versions.
- The plugins of the build are not in these files. They have a file of their own,
  `buildscript-gradle.lockfile`, when a project locks them.
- With the Android plugin and `lockAllConfigurations()` the file also lists the plugin's own tools, under
  configurations such as `_internal-unified-test-platform-core`. They are not part of the app. The ones of
  the app are `releaseRuntimeClasspath`, `debugUnitTestCompileClasspath` and the like.

A lock file does not say which library needs which, nor which ones the project names itself.

**The cache** has the same form in all three:

```
<Gradle home>/caches/modules-2/files-2.1/<group>/<name>/<version>/<sha1 of the file>/<file>
```

The group keeps its dots. The files are the `.pom`, the `.module` when the library has one, and the `.jar` or
`.aar` once a build needed it. `-sources.jar` is there only when an IDE or a task asked for it. Libraries
from a folder repository (`file:` or a path) are used in place and are **not** in the cache.

**A `.module` file** is JSON with `variants[]`. A variant has `dependencies[]` (`group`, `module`,
`version.requires`), or `available-at` with the `group` and `module` of another library that holds the files:
`com.squareup.okhttp3:okhttp` points to `okhttp-jvm` or `okhttp-android`. Both are in the lock file. Only the
variants for the platform of the app lead to a library in the lock file.
