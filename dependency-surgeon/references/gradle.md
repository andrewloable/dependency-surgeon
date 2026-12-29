# Gradle (Kotlin, Java, Android): commands for each step, and the traps

## Paths

- Copied code lives in `src/main/java/<app package>/thirdparty/<name>/` of the module that uses it, or
  below `src/main/kotlin` for Kotlin files when the module has that folder. The `package` line of each file
  is changed to match. Below, `<copied>` is the folder of one library.
- The manifest is `thirdparty/manifest.json` in the root folder: the one with `settings.gradle` or
  `settings.gradle.kts`.
- Pass `--ecosystem gradle` to every `surgeon` command, and `--module-root .` to `surgeon unused`.
- Add `--packages-dir <folder>` to `surgeon scan` and `surgeon check` when Gradle's home folder is neither
  in `GRADLE_USER_HOME` nor `.gradle` in the home folder of the user.

`SKILL.md` says what to do in each step. This file says how to do it for an app that builds with Gradle.
The step numbers are the same.

What is different from Go:

- **Libraries are compiled.** The ladder becomes: delete, use the platform, reimplement, and only then
  copy. Many libraries publish a jar with their sources beside the compiled one; copying starts there.
- **The scan's usage is a hint.** It leans towards "used". The trial build in step 5 is the proof, and
  for what is found by name while the app runs only tests and the running app are.
- **The helper needs lock files.** Gradle writes none until the project turns locking on.
- **Gradle runs code.** Every `./gradlew` command runs the build scripts and plugins of the project. The
  helper runs nothing: it reads the lock files, the build files, the source and Gradle's cache.
- **Some families nearly always stay**: AndroidX, Compose, Material, Play Services, Firebase, the
  Kotlin standard library, coroutines, and test frameworks. Do not ask about each. Propose one reason per
  family, such as "platform library, updated with the SDK", and let the developer confirm it once.

Conventions:

- Run the commands in the root folder. `./gradlew` is the project's own Gradle; only a project without it
  uses an installed `gradle`. On Windows it is `gradlew.bat`.
- `<module>` is the path of a module as Gradle writes it, such as `:app`. For the root itself leave it out:
  `./gradlew dependencies`. `./gradlew -q projects` lists them.
- `<group>:<name>` and `<version>` come from the scan record; `module` in it is `<group>:<name>`.
- `<skill>` is the folder `SKILL.md` is in. `<temp>` is a temp folder outside the project; make it once
  with `mktemp -d` and delete it at the end of the run.
- The commands are written for a POSIX shell (macOS, Linux, Git Bash).

**Any version of Gradle, Kotlin, Java and the Android plugin works**, also later ones than this file
names. Take the versions from the project, and never change one to make a step pass.

Not supported. Say so and stop:

- a build with Maven (`pom.xml` and no Gradle files);
- a Kotlin Multiplatform module. The helper ends with exit code 2 and names the file.

Libraries that were added by hand as `.jar` or `.aar` files have no name and no version. The scan lists
them in `not_covered`. Name them in the report; do not count them as removed or kept.

## Setup

1. `./gradlew --version`. When it fails for want of a fitting Java, tell the developer which one is asked
   for, and stop. Before the first run say that Gradle runs the project's build scripts and plugins, and
   may download what is missing.
2. Get the helper program `surgeon`: see `references/helper.md`.
3. Lock files: `git ls-files '*.lockfile' ':!*settings-gradle.lockfile'`. Gradle has two layouts, and the helper reads both: one
   `gradle.lockfile` per module, or, in older versions, a folder `gradle/dependency-locks` with one file per
   configuration. When it prints nothing, ask the developer for permission to turn locking on. Then add
   this to the build file in the root (the text is the same in Groovy and in Kotlin):

   ```
   allprojects {
       dependencyLocking {
           lockAllConfigurations()
       }
   }
   ```

   and write the files, for **every** module that has libraries, all in one command:

   ```
   ./gradlew <module>:dependencies <other module>:dependencies --write-locks
   ```

   The files belong in the repository. This is a change of the project: from now on a new version needs
   `--write-locks`. Say so in the report. In audit mode do not do it: say that the scan needs lock files,
   and stop.
4. The helper finds in Gradle's cache what a library needs. Run the baseline of step 1 first. When it says
   that a library is not in the cache, a module was not built: run `<module>:dependencies` for it.

## 1. Preflight

- Clean tree: `git status --porcelain` prints nothing. Only `dependency-surgeon-report.md`, left by
  an earlier run, may be listed. `build` and `.gradle` must be ignored by git.
- The lock files match the build files. The command ends with exit code 0 **also when a library cannot be
  resolved**, so look for the word:

  ```
  ./gradlew -q <module>:dependencies > <temp>/tree.txt
  awk '/^[A-Za-z_]/ {c=$1} /FAILED/ && c ~ /[cC]lasspath$/ {print c ": " $0}' <temp>/tree.txt
  ```

  The second must print nothing for each module. Otherwise stop and tell the developer. `FAILED` in other
  configurations, such as those that end in `DependenciesMetadata`, is normal: plugins keep them for the editor.
- **The baseline**, used again in every later step: `./gradlew build` for a program or library on the JVM;
  `./gradlew assemble test lint` for Android. `assemble` builds every variant; when that is too much, ask
  which variants are shipped and name their tasks, such as `:app:assembleRelease`. A task that has
  no tests passes: look for test results under `build/test-results`. When there are none, ask how the app is
  tested, and add that command (a self-test, a run with a known result) to the baseline.
- **Android apps that are shrunk** (`isMinifyEnabled` or `minifyEnabled` is true): the release build
  belongs to the baseline, and the app it makes has to be started. Some wrong cuts show only there.
- Tests in `src/androidTest` need a device or an emulator. Ask whether there is one; without it write "not
  run" in the report.
- Package count: the number of records in the scan of step 2 with neither `test_only` nor `build_only`, and the
  number of all.
- Size: the `.apk` or `.aab` under `build/outputs`, or the archive under `build/libs` or
  `build/distributions`.
- Lowest platform: `minSdk` for Android, the Java version for the JVM (`jvmToolchain`,
  `sourceCompatibility`, `release`). It decides what rung 2 can use.
- Permission for lookups. Ask: "May I send the names and versions of your public libraries, such as
  `com.squareup.okio:okio` 3.0.0, to `api.osv.dev`, to find known vulnerabilities?" Without a yes, add
  `--offline` to every `surgeon scan` and `surgeon check`.
- When `thirdparty/manifest.json` exists: do step 9 first.

## 2. Scan

```
surgeon scan --ecosystem gradle --dir . > <temp>/scan.json
```

A lock file does not say which repository a library came from. The scan sends names to the OSV database only
when every repository in the build files is one that anybody can read: Maven Central, Google's, the Gradle
plugin portal and JitPack. With any other, such as a company mirror, `advisories` is `null`: not looked up,
which is not a clean result. Show the developer the groups and ask which of them are public. Scan again with
those, for example `--public 'com.squareup.*,org.jsoup:*'`, before you choose a rung. Report the others as not
checked.

One record per library and version. The fields are those in `go.md`, "Scan". What differs:

| Field | Meaning here |
|---|---|
| `module` | `<group>:<name>` |
| `direct` | a build file names it, or nothing else explains it |
| `used` | the source, a layout, a manifest or a rules file names one of its classes or resources; or a used library needs it; or it can be used without being named, see below |
| `test_only` | it is locked only for tests |
| `build_only` | only there when true: a code generator or what it needs. It runs in the compiler and is not in the app |
| `packages`, `packages_in_build`, `symbols` | the packages and classes of the library that the app names |
| `lines_total`, `lines_imported` | lines in its sources jar; 0 when that is not in the cache |
| `lines_reachable` | always `null` |
| `advisories` | `status` is `affected` when the library is used at all: these advisories name no functions |

- `usage_confidence` is `low`, `reachability` is `none`. `deadcode_available` is always `false`; ignore it.
- **`used: true` with empty `packages`** on a direct library: nothing in the source names it. It counts as
  used because it is a code generator, is there only at run time, is a list of versions, has a manifest
  entry, a provider or a service file, the app uses one of its themes, texts or pictures, or it could not be
  looked into. These are worth a look by hand: some
  are not needed.
- `used: false` on a direct library is a good candidate for rung 1. The trial build decides.
- An entry of a plugin's own tools is left out. The plugins themselves are not in the scan at all; list
  them in the report: `git grep -nE -e 'id *[(]?["'"'"']' -e 'alias *[(]' -e 'kotlin *[(]' -- '*.gradle' '*.gradle.kts'`.
  Read the `plugins` blocks too: a bare name such as `application` or `java` is a plugin of Gradle itself.
- Why a library is there: `./gradlew -q <module>:dependencyInsight --dependency <name> --configuration
  <configuration>`, such as `releaseRuntimeClasspath` or `runtimeClasspath`.

## 3. License gate

The license is the one in the library's `.pom` file or in that of a parent. The files are in the folders
below `dir` of the scan record.

- `license.files` are paths inside the `.jar` or `.aar`: `unzip -p <file> <path>` prints one.
- Most archives have no license text. Take it from the source repository that the `.pom` names under `scm`,
  and the copyright line from there or from the file headers.
- `unknown`: the `.pom` names a license that is not one of the usual ones. Read it.
- `multiple`: it names several, or the file in the archive disagrees. A `.pom` does not say whether you may
  choose. Ask.

Everything else is in `licenses.md`.

## 4. Complexity gate

- `lines_total` is 0 until the sources are there. Before that, judge by the number of classes and methods
  the app uses; "Path A" in step 6 says how to get the sources.
- `binary_only` without published sources: copying is impossible. Rungs 1 to 3, or keep. Never decompile.
- Flags that forbid copying without asking: `native`, `annotation_processor`, `dex_loading`, `initializer`.
- Flags that call for care:

| Flag | Look for |
|---|---|
| `manifest` | permissions and components that the library adds to the app |
| `resources` | themes, styles, texts and pictures; the app can use them without naming a class |
| `proguard_rules` | rules for R8 that leave with the library |
| `service_loader` | classes that Java finds by a file under `META-INF/services` |
| `reflect`, `net`, `exec`, `fs`, `jni` | the compiled classes name the Java classes for it |
| `source_available` | the `.pom` names a source repository, and the sources jar is not in the cache. Nothing to worry about |
| `platform` | a list of versions (BOM), no code. It goes when no library takes its version from it |
| `not_restored` | not in the cache: build the app, then scan again |

To move to a fixed version before copying (network; ask first): change the version where the project
keeps it, write the lock files of **all** modules anew as in Setup, then the baseline and a new scan.

For rung 2, the platform now does what many small libraries were written for. Check it against the lowest
platform from step 1. The Android column is the API level without desugaring:

| Need | Built in | Java | Android |
|---|---|---|---|
| dates and times | `java.time` | 8 | 26 |
| Base64 | `java.util.Base64`; on Android also `android.util.Base64` | 8 | 26; all |
| bytes to hexadecimal text | `java.util.HexFormat` | 17 | write a loop |
| HTTP requests | `java.net.http.HttpClient`; `HttpURLConnection` | 11; all | not there; all |
| JSON | `org.json` on Android; Java has none | none | all |
| read and write a file in one call | `java.nio.file.Files`; in Kotlin `File.readText` | 7; all | 26; all |
| text and list helpers | the Kotlin standard library, when the app has it | all | all |
| durations | `kotlin.time.Duration`, `java.time.Duration` | all; 8 | all; 26 |
| random text for secrets, hashes | `java.security.SecureRandom`, `MessageDigest` | all | all |
| logging | `java.util.logging`; `android.util.Log` | all | all |

`org.json` keeps no order of keys and turns some numbers into others. Pin the exact output first.
On Android, `lint` reports a call that needs a higher API level (`NewApi`): it must stay in the baseline.

## 5. Coverage of the call sites

1. **The trial build** finds the call sites, and proves for the compiler that a library is unused. Start
   from a state that is staged or committed (see "Checkpoint and undo"). Delete the line of the library in
   the build file, then:

   ```
   ./gradlew <module>:dependencies <other module>:dependencies --write-locks > /dev/null
   ./gradlew assemble testClasses --continue 2>&1 | grep -E 'error:|^e: ' | sed 's/^ *//' | sort -u
   ```

   For Android write `assemble compileDebugUnitTestSources compileDebugAndroidTestSources`. Java writes
   `<file>:<line>: error: ...`, Kotlin `e: ...` with the file and the line. The first run often names only
   the `import` lines; put `//` before those and run again, now it names the calls. No error at all: the
   compiler does not need the library. Look at the exit code too: a build that failed for another reason
   prints no such line. Then undo, also when a command failed on the way:

   ```
   git restore --worktree -- .
   ```

   `git status --porcelain` must be as before, and the baseline must pass.

   Name **every** module that has libraries: the others can have the library in their lock files too.
   Without `--write-locks` every build stops with "Did not resolve ... which is part of the dependency
   lock state": the lock files still name the library.
2. **What the compiler does not see.** Search for the packages and classes of the library as text:

   ```
   git grep -nF '<package>' -- ':!*.lockfile'
   ```

   Layouts, manifests, navigation graphs, `*.pro` files, `META-INF/services`, and texts in the source are
   uses. So are resources: `Theme.<Name>` in a style, `@style/`, `@drawable/`. A source file that is found here
   and that the compiler did not name is not compiled by this build. Change it too, and say in the report that
   the change was not verified.
3. Measure the coverage only with what the project already has, such as the plugin `jacoco`
   (`./gradlew test jacocoTestReport`) or Kover. Otherwise read the tests.
4. Write a characterization test for each call site that is not covered, with the project's own test
   framework, in `src/test`. Without one, do not add one yourself: extend the self-test that the app has. When
   it has none, ask whether a test framework may be added, for tests only. A bare `main` in `src/test` is run by
   nothing, and newer versions of Gradle fail on it because the test task finds no test. The test pins what the
   code does now, wrong input included. Run it against the **original** library: it must pass before anything
   moves.

## 6. Surgery, one dependency at a time

### Rung 1: delete

Only after a trial build without errors and the text search. Delete the line in the build file and, with a
version catalog, the entries in `gradle/*.versions.toml` that nothing else uses. Then:

```
./gradlew <module>:dependencies <other module>:dependencies --write-locks > /dev/null
git grep -nF '<group>:<name>'
```

The first again for every module. The second must print nothing outside the manifest, the notices, the report
and texts such as a README. When the lock file still has
the library, another one needs it: then its line could go, and the library stays. When both layouts of lock
files are there, delete the one that this Gradle does not write; the helper reads `gradle.lockfile` when it
exists. Run the baseline. For Android, start the app.

### Path A: vendor the slice (rung 4)

Only when the developer agreed. Say to the developer: the sources come from the jar that the authors
published beside the compiled one, and nothing proves that the compiled one was built from them.

1. **Get the sources** through the repositories of the project (network; ask first). This changes no file of
   the project. Write `<temp>/sources.gradle`:

   ```groovy
   allprojects { p ->
     p.tasks.register("surgeonSources") {
       def files = p.configurations.detachedConfiguration(p.dependencies.create(p.findProperty("lib") + ":sources@jar"))
       files.transitive = false
       doLast { println files.singleFile }
     }
   }
   ```

   ```
   ./gradlew -q --no-configuration-cache -I <temp>/sources.gradle <module>:surgeonSources -Plib=<group>:<name>:<version>
   ```

   It prints the file. Leave out `--no-configuration-cache` when an older Gradle does not know it. When
   the library is spread over platforms, take the record that has the packages: `okhttp-jvm`, not `okhttp`.
   When there is none, go back to step 4. Scan again: the record now has `lines_total`.
2. `unzip -q <file> -d <temp>/<name>`. **Copy** the files of the classes that the app uses to `<copied>`, with
   the license and notice files. The trial build named the classes. Keep header comments.
3. **Fit them in.** Change the `package` line of each file, and the `import` lines inside the copied code and
   in the app. Make the classes `internal` in Kotlin; in Java leave out `public` where the app does not need
   it. Remove the library as in rung 1 and build. When the compiler names a missing class, copy the file it is
   in; do not guess.
4. **Names in text change with the package.** Search the app and the copied code for the old package:
   layouts, `*.pro` files, `META-INF/services` and `Class.forName`. The library's own rules for R8 are in its
   archive (`proguard.txt`, `META-INF/proguard/`): copy those that are about the kept classes to the app's
   rules file, with the new package.
5. **Libraries the copied code needs** came with it; now the app needs a line of its own, with the exact
   version from the lock file. Then give each the same treatment, deepest first: license gate, copy, prune.
6. **Prune in rounds.**
   1. `surgeon unused --ecosystem gradle --dir <copied> --module-root .` lists types, functions, methods,
      variables and fields whose name is mentioned nowhere else in the project. It counts words, so it misses
      some: a method `reverse` stays as long as anything has that name.
   2. Delete them, each with the comments above it, and what the compiler warns about.
   3. Run the baseline. Repeat until nothing more is reported.
   4. When the app is shrunk, `build/outputs/mapping/<variant>/usage.txt` lists what R8 left out. It is a
      hint for what else could go, never a proof: it knows only this variant.
7. The library must be gone from the build files and the lock files. Run the baseline.

### Never delete without asking

Anything with an annotation, `override` or `@Override`; `static { }` and `init { }` blocks; `CREATOR`;
`readObject`, `writeReplace` and `serialVersionUID`; constructors that a layout or a manifest needs; methods
that native code calls; classes that a file under `META-INF/services` or a `-keep` rule names. The helper
lists none of the first kind. In Java a method that overrides one needs no `@Override`: the code compiles without it
and then behaves in another way. Before you delete a Java method, look at what its class extends or implements.

### Path B: use the platform, or reimplement (rungs 2 and 3)

1. Write the replacement from the library's documentation and from the characterization tests. See
   section 7 of `licenses.md`. Do not decompile the library.
2. Change the call sites and the `import` lines.
3. Remove the library as in rung 1.

### Checkpoint and undo

As in `go.md`, "Checkpoint and undo": `git add -A` after a pass; to undo a failed one,
`git restore --worktree -- .` and `git clean -fd`, with the same warnings. Before the first checkpoint look at
`git status --short`: `build`, `.gradle` and `local.properties` must be ignored.

## 7. Security check of the derived code

The checklist is in `security-check.md`. The Kotlin and Java side of it:

- Search patterns for area 1:

  ```
  grep -rnE "java\.net\.|javax\.net|HttpURLConnection|Socket|WebView|Runtime\.getRuntime|ProcessBuilder|Class\.forName|java\.lang\.reflect|::class\.java|DexClassLoader|PathClassLoader|URLClassLoader|System\.load|ObjectInputStream|getExternalStorage|FileOutputStream|contentResolver|getSystemService|Settings\.Secure|Base64|[A-Za-z0-9+/=]{120,}" <copied>
  ```

- Tools: the compiler and, on Android, `./gradlew lint`. Use a tool such as detekt only when the project
  already has it.
- Weaknesses to read for: `ObjectInputStream` on outside data; a `TrustManager` or `HostnameVerifier` that
  accepts everything; `File(base, name)` or a zip entry with an outside name, without a check that the result
  is below the base; SQL and command lines built from text; `Random` for secrets; exceptions that are caught
  and ignored; XML readers that resolve outside entities; `WebView` with JavaScript and an interface;
  exported components and implicit intents; secrets written to the log.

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

Add one item to `entries` per dependency. `packages` has one item per copied file, with an empty
`symbols` list, because the advisories name no functions. The finding of severity `info` records
where the source came from:

```json
{
  "ecosystem": "gradle",
  "module": "com.example:parselib",
  "version": "1.0.0",
  "origin": "public",
  "mode": "vendored",
  "license": "MIT",
  "date": "2026-12-28",
  "path": "app/src/main/java/com/example/app/thirdparty/parselib",
  "packages": [{"path": "com/example/parselib/Parse.java", "symbols": []}],
  "security_findings": [
    {"severity": "info", "file": "app/src/main/java/com/example/app/thirdparty/parselib/Parse.java", "line": 1,
     "summary": "source from parselib-1.0.0-sources.jar", "resolution": "accepted by the developer"}
  ],
  "applied_fixes": []
}
```

`origin` is `public` when the scan looked the library up. When it could not tell, ask the developer whether
the library is one that anybody can download, and record `public` or `private` as they answer. A private name
is never sent anywhere. Without the field an online `surgeon check` cannot look the entry up, and ends with
exit code 2.

For a dependency that was replaced (Path B), `mode` is `reimplemented`, `path` is the file or
folder of the replacement, and `packages` is `[]`. When the file exists, add items to its lists,
leave the other items as they are, and update `skill_version`.

A dependency that stays gets an item in `kept`. It covers the libraries that only it needs:

```json
{"ecosystem": "gradle", "module": "junit:junit", "reason": "test framework, not part of the app", "date": "2026-12-28"}
```

Name the library that the build file names, not the one with the files: `com.squareup.okhttp3:okhttp` covers
`okhttp-jvm`. The same holds for `module` in `entries`, also when the files came from the sources jar of
`okhttp-jvm`: advisories are filed under the name that people use. Then run `surgeon check --ecosystem gradle`.
It must accept the manifest, and `unlisted` must hold only dependencies that are not decided yet.

### Numbers for the report

- Packages: the numbers of step 1 from a new scan.
- Third-party lines: before, "not known, the libraries are compiled". After, the copied code, and "not
  known" for the libraries that stay:
  `find <copied-code folder> \( -name '*.kt' -o -name '*.java' \) -type f -exec cat {} + | wc -l`.
- The plugins of the build and the libraries in `not_covered`.

### Dependencies that stay

Run each check. One that fails is a finding in the report, with a proposed fix.

| Check | Command | Finding when |
|---|---|---|
| Lock files are committed | `git ls-files '*.lockfile' ':!*settings-gradle.lockfile'` | a module with libraries has none |
| Every configuration is locked | `git grep -n 'lockAllConfigurations'` | it prints nothing |
| Checksums are verified | `git ls-files gradle/verification-metadata.xml` | it prints nothing |
| The Gradle download is verified | `git grep -n 'distributionSha256Sum' -- '*gradle-wrapper.properties'` | it prints nothing |
| Versions are exact | `git grep -nE -e '[:"'"'"'][0-9.]*[+]["'"'"']' -e 'latest[.][a-z]' -e '-SNAPSHOT' -- '*.gradle' '*.gradle.kts' '*.versions.toml'` | a line is printed |
| Only the expected repositories | `git grep -nE -e mavenLocal -e jcenter -e 'maven *[({]' -e flatDir -- '*.gradle' '*.gradle.kts'` | one is not expected, or an address starts with `http:` |
| Each group has one repository | `git grep -nE -e exclusiveContent -e includeGroup` | there is a private repository and it prints nothing |
| CI does not write lock files | `git grep -nE -e write-locks -e update-locks -e write-verification-metadata -- ':!*.md' ':!*.lockfile'` | a CI file does |
| CI runs the checks | read the CI files | one of the lines below is missing |
| Updates are not merged automatically | `git grep -niE 'auto-?merge'` | an update bot merges by itself |

The fixes, each only with the developer's yes. The first trusts what is in the cache now, so review its
result; the second needs the checksum from Gradle's own page of release checksums:

```
./gradlew --write-verification-metadata sha256 <module>:dependencies
./gradlew wrapper --gradle-distribution-sha256-sum <checksum>
```

The lines for CI, as plain shell lines. A build stops by itself when the lock files do not match:

```
./gradlew build
<path>/surgeon check --ecosystem gradle
```

`surgeon check` finds in Gradle's cache what each library needs, so it runs after the build. Ask the
developer before you edit a CI file.

### The report

Write it to `dependency-surgeon-report.md` in the root folder, after the template in `SKILL.md`.

## 9. Upstream fix check

```
surgeon check --ecosystem gradle
```

The exit codes and the options are those in `go.md`, "Upstream fix check".

Every advisory on copied or rewritten code is `check_by_hand`, because these advisories name no functions.
The exit code does not change for them: always look at the number in `check_by_hand`. Read each advisory, find
the code it is about, and decide from the kept files:

- the vulnerable code was not copied, or was pruned away: say so in the report;
- it was kept: port the fix.

**Get the sources** of the copied version and of the fixed one as in step 6 (network; ask first). The library
is no longer in the project, and the init script needs only its name and version. Unpack both and compare
every kept file: `diff -u <temp>/old/<file> <temp>/new/<file>`.

**Port** the fix as in `go.md`: the upstream test first, then the change, the security check, the
baseline, and an item in `applied_fixes`:

```json
{"advisory": "GHSA-0000-0000-0001", "from_version": "1.0.1", "date": "2026-12-28"}
```

## Audit only

Run in audit mode: Setup without step 3, step 1, the scan of step 2, and `surgeon check --ecosystem gradle`
when a manifest exists. The trial build is **not** run: it changes a build file. Say in the report that usage
is a hint and was not confirmed. The build writes to `build` and `.gradle`, which git ignores; look at
`git status --short` afterwards. Write no tests. The only file written is the report.

## Pitfalls

**Libraries in use without a name in the source.** A leak detector starts through a provider in its
manifest, a theme is named only in a style, a logging backend is there only at run time. The build is green
without them. Start the app and look at it before you call the removal done.

**Reflection and dependency injection.** Dagger, Hilt, Koin, Spring, Gson, Moshi, Jackson and Room find classes,
fields and constructors by name or by annotation. A renamed class or a deleted field compiles, and then a
value is `null`. Copied code that they touch needs a test that goes through them.

**Code generators.** A library under `kapt`, `ksp` or `annotationProcessor` runs inside the compiler and writes
code that no `import` explains. It belongs to a library with annotations; the two go or stay together.

**R8.** The rules that came with a library leave with it. A shrunk release build can then drop or rename
what the library kept. Build and start the release variant.

**Manifests are merged.** A library can add permissions and components to the app. After a removal compare the
merged manifest under `build/intermediates/merged_manifests` with the one before. A permission that the app
itself needs has to be written into its own manifest.

**`R` and resources.** The resources of a removed `.aar` are gone, and so is its `R` class. Names that the app
defines itself win over those of the library, so a copy of a picture or text goes into the app's `res`.

**`api` against `implementation`.** An `api` library is passed on: another module can use it without naming it.
Do the trial build for all modules, not only for the one with the line.

**Variants.** `debugImplementation`, `releaseImplementation` and product flavours have their own libraries and
source folders. Build every variant that is shipped.

**Version catalogs, BOMs and constraints.** The version can be in `gradle/libs.versions.toml`, in a `platform(...)`
line, in a `constraints` block or in a plugin of the build in `buildSrc` or `build-logic`. A library can hold
back the version of another. After a removal compare the versions in the lock files with those before.

**Desugaring.** With `coreLibraryDesugaring` the app can use `java.time` and others below their API level. The
library for it then stays, or `minSdk` has to rise: that is the developer's decision.

**Extension functions** are used without the name of their class. When an import looks unused after a cut, read
what the package exports.

**The configuration cache and the daemon** can hide a change for a moment. When a result makes no sense, run
the command again with `--no-daemon --rerun-tasks` before you draw a conclusion.
