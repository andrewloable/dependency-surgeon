# Pondlog: a sample Android app

A small made-up app on which the skill is run as on a real one. It loads observations of ponds from a
server and shows them in a list. The server does not exist: on a device the app shows "Could not load the
observations". Unlike the fixtures in `testdata/gradle`, it uses real public libraries, so a build needs the
network. The versions are ordinary data: the skill does not depend on them.

- `app`: the screen, the dates and the notes. Kotlin, one Java class. The release build is shrunk by R8.
- `core`: the data, JSON, HTTP and a photo cache on the disk. Kotlin, one Java class.
- Versions are in `gradle/libs.versions.toml`. Dependency locking is on, and the lock files are committed.

## The libraries, and what the skill should say

"Used, nothing named" is a scan record with `used: true` and empty `packages`. The worst fault is a library
that is in use and is called unused.

| Library | In | Why it is there | Expected in the scan | Expected proposal |
|---|---|---|---|---|
| `org.apache.commons:commons-collections4` | app | for nothing: no code names it | not used | delete |
| `joda-time:joda-time` | app | dates in `DayLabels.java` | used | replace with `java.time` (`minSdk` is 26). The rule for `org.joda.convert` goes too |
| `com.jakewharton.timber:timber` | app | log lines in 2 files | used | replace with `android.util.Log`, or reimplement |
| `com.jakewharton:disklrucache` | core | `PhotoCache.java`; 3 small classes, Apache-2.0 | used | vendor the slice |
| `org.jsoup:jsoup` 1.14.2 | app | cleans HTML from the server in `NoteText.kt` | used, advisories GHSA-gp7f-rwcx-9369 (CVE-2022-36033, fixed in 1.15.3) and GHSA-65r4-943x-97jj (fixed in 1.23.2) | move to the version that fixes all of them, then ask: it parses outside input |
| `com.squareup.moshi:moshi` | core | JSON | used | ask; default keep |
| `com.squareup.moshi:moshi-kotlin-codegen` | core (`ksp`) | writes the adapter of `Observation` | used, nothing named | goes or stays with `moshi` |
| `com.squareup.okhttp3:okhttp` | core | HTTP; its classes are in `okhttp-android` | used | ask; default keep |
| `com.squareup.okhttp3:okhttp-bom` | core | gives `okhttp` and `mockwebserver3` their version | used, nothing named | stays with `okhttp` |
| `com.squareup.leakcanary:leakcanary-android` | app (debug only) | starts by itself through its manifest | used, nothing named | ask; not in the release |
| `com.google.android.material:material` | app | only the theme in `themes.xml` | used, through a resource | keep, as a platform library |
| `androidx.constraintlayout:constraintlayout` | app | only in `activity_main.xml` | used, through the layout | keep, as a platform library |
| `androidx.appcompat:appcompat`, `androidx.core:core-ktx`, `androidx.recyclerview:recyclerview` | app | the screen | used | keep, as platform libraries |
| `androidx.activity:activity-ktx`, `androidx.lifecycle:lifecycle-runtime-ktx`, `androidx.lifecycle:lifecycle-viewmodel-ktx` | app | `viewModels`, `lifecycleScope`, `viewModelScope`. In these versions they have no classes: they only bring the library of the same name without `-ktx`. Without them the build fails, because older versions come in | used; "not used" would mislead, because what they bring is used | keep, as platform libraries |
| `org.jetbrains.kotlinx:kotlinx-coroutines-android` | app | background work; most classes are in `kotlinx-coroutines-core-jvm`, `Dispatchers.Main` is found by a service file | used | keep, as a platform library |
| `org.jetbrains.kotlin:kotlin-stdlib` | both | added by the Kotlin plugin, no build file names it | used | keep, as a platform library |
| `junit:junit` | both, tests | unit tests | used, tests only | keep |
| `com.squareup.okhttp3:mockwebserver3` | core, tests | test server in `PondApiTest.kt` | used, tests only | keep, or `com.sun.net.httpserver` of the JDK |
| `androidx.test:core`, `androidx.test.ext:junit` | app, device tests | `MainActivityTest.kt` | used, tests only | keep |
| `androidx.test:runner` | app, device tests | named as text in `testInstrumentationRunner` | used, tests only | keep |

Newer advisories can appear for any of them. The scan also has records for libraries that only the code
generator needs, such as Guava; they are not in the app.

Left as it is on purpose, as in many apps: `DayLabels.label` has no test, there is no checksum file for the
libraries (`gradle/verification-metadata.xml`), and no Gradle wrapper.

## Building

There is no wrapper, because its `.jar` is a binary. Needed: JDK 17, an installed Gradle that fits the Android
plugin in the version catalog (8.13 does), and an Android SDK with platform 36 and build tools 35.0.0.
Set `ANDROID_HOME` to the SDK; do not commit a `local.properties`. Copy this folder out of the repository
first, and make the copy a git repository of its own: the skill stages files.

```
gradle assemble test lint
```

The release `.apk` is not signed. The test in `app/src/androidTest` needs a device or an emulator:
`gradle connectedDebugAndroidTest`. After a change of a library write the lock files again:

```
gradle :app:dependencies :core:dependencies --write-locks
```
