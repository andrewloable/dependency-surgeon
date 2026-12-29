package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const (
	gradleEmpty = "rootProject.name = \"app\"\n"
	onBoth      = "=compileClasspath,runtimeClasspath\n"
)

// gradleDir makes an app and a Gradle home beside it, which the test then uses. libs has the
// needs of every library in the cache: "g:a:1" -> "g:b g:c". files are names and contents in turn.
func gradleDir(t *testing.T, libs map[string]string, files ...string) string {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Setenv("GRADLE_USER_HOME", home)
	write(t, "", home, "caches", "modules-2", "modules-2.lock")
	for lib, needs := range libs {
		c := strings.Split(lib, ":")
		pom := "<project><groupId>" + c[0] + "</groupId><artifactId>" + c[1] + "</artifactId><dependencies>"
		for _, need := range strings.Fields(needs) {
			g, a, _ := strings.Cut(need, ":")
			pom += "<dependency><groupId>" + g + "</groupId><artifactId>" + a + "</artifactId></dependency>"
		}
		write(t, pom+"</dependencies></project>", gradleCached(home, lib, ".pom"))
	}
	app := filepath.Join(root, "app")
	write(t, gradleEmpty, app, "settings.gradle.kts")
	for i := 0; i < len(files); i += 2 {
		write(t, files[i+1], app, filepath.FromSlash(files[i]))
	}
	return app
}

func gradleCached(home, lib, ext string) string {
	c := strings.Split(lib, ":")
	return filepath.Join(home, "caches", "modules-2", "files-2.1", c[0], c[1], c[2], "0", c[1]+"-"+c[2]+ext)
}

func gradleError(t *testing.T, dir string, wants ...string) {
	t.Helper()
	manifest := manifestFile(t, `{"version": 1, "kept": [], "entries": []}`)
	_, errOut := surgeon(t, 2, "check", "--ecosystem", "gradle", "--offline", "--manifest", manifest, "--dir", dir)
	for _, want := range wants {
		contains(t, errOut, want)
	}
}

// gradleFixture returns the app of a fixture, with its stand-in for Gradle's home in use.
func gradleFixture(t *testing.T, name string) string {
	t.Helper()
	t.Setenv("GRADLE_USER_HOME", fixture(t, "gradle/"+name+"/gradle-home"))
	return fixture(t, "gradle/"+name+"/app")
}

// The fixture has the older layout of lock files and a library that points to another one.
func TestGradleGuard(t *testing.T) {
	dir := gradleFixture(t, "app-transitive")
	all := []string{"com.example:baselib", "com.example:toplib", "com.example:toplib-jvm"}
	equal(t, "nothing kept", guardOf(t, 1, "gradle", dir).Unlisted, all)
	equal(t, "toplib kept", guardOf(t, 0, "gradle", dir, all[1]).Unlisted, []string{})
	equal(t, "baselib kept", guardOf(t, 1, "gradle", dir, all[0]).Unlisted, all[1:])
	equal(t, "ghost kept", guardOf(t, 1, "gradle", dir, "g:ghost").KeptUnused, []string{"g:ghost"})
}

func TestGradleGuardFixtures(t *testing.T) {
	equal(t, "app-mit", guardOf(t, 1, "gradle", gradleFixture(t, "app-mit")).Unlisted, []string{"com.example:minilib"})
	equal(t, "app-processor", guardOf(t, 1, "gradle", gradleFixture(t, "app-processor")).Unlisted, []string{"com.example:genkit"})
	equal(t, "app-fixed", guardOf(t, 0, "gradle", gradleFixture(t, "app-fixed")).Unlisted, []string{})
}

func TestGradleCheckFixed(t *testing.T) {
	res, _ := check(t, 0, "--dir", gradleFixture(t, "app-fixed"), "--osv-dir", fixture(t, "gradle/app-fixed/osv"))
	equal(t, "statuses", statuses(t, res), map[string]string{"GHSA-0000-0000-0001": "check_by_hand", "GHSA-0000-0000-0002": "check_by_hand"})
}

func TestGradleLockForms(t *testing.T) {
	dir := gradleDir(t, map[string]string{"g:a:1": "", "g:b:2.0-rc+1": ""},
		"gradle.lockfile", "# one\r\n# two\r\n\r\ng:a:1=runtimeClasspath\r\nempty=\r\n",
		"lib/gradle.lockfile", "# another number of comments\ng:a:1=releaseRuntimeClasspath, debugUnitTestCompileClasspath\ng:b:2.0-rc+1=kaptDebug\nempty=x,y")
	equal(t, "unlisted", guardOf(t, 1, "gradle", dir).Unlisted, []string{"g:a", "g:b"})
}

// A newer Gradle ignores the folder of the older layout, and leaves it there.
func TestGradleBothLockLayouts(t *testing.T) {
	dir := gradleDir(t, map[string]string{"g:new:1": ""}, "gradle.lockfile", "g:new:1"+onBoth,
		"gradle/dependency-locks/runtimeClasspath.lockfile", "g:old:1\n")
	equal(t, "unlisted", guardOf(t, 1, "gradle", dir).Unlisted, []string{"g:new"})
}

func TestGradleOldLayoutPlugins(t *testing.T) {
	dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle/dependency-locks/runtimeClasspath.lockfile", "g:a:1\n",
		"gradle/dependency-locks/buildscript-classpath.lockfile", "g:plugin:1\n")
	equal(t, "unlisted", guardOf(t, 1, "gradle", dir).Unlisted, []string{"g:a"})
}

func TestGradleLockBadLine(t *testing.T) {
	for _, line := range []string{"a:b=x", "a:b:1", "a:b:1=", "../a:b:1=x", "a:b:..=x", "word"} {
		gradleError(t, gradleDir(t, nil, "gradle.lockfile", "# x\n"+line+"\n"), "line 2")
	}
	gradleError(t, gradleDir(t, nil, "gradle/dependency-locks/runtimeClasspath.lockfile", "a:b:1=x\n"), "line 1")
}

func TestGradleNoLock(t *testing.T) {
	gradleError(t, gradleDir(t, nil), "--write-locks", "lockAllConfigurations")
}

// A module without a lock file would hide its libraries.
func TestGradleModuleWithoutLock(t *testing.T) {
	for build, bad := range map[string]bool{
		`dependencies { implementation("g:a:1") }`:                                     true,
		`dependencies { implementation(libs.a.b) }`:                                    true,
		`dependencies { implementation(platform(libs.a.b)) }`:                          true,
		`dependencies { implementation(group = "g", name = "a", version = "1") }`:      true,
		`dependencies { testImplementation(kotlin("test")) }`:                          true,
		`dependencies { implementation(project(":x")) }`:                               false,
		`// dependencies { implementation("g:a:1") }`:                                  false,
		`buildscript { dependencies { classpath("g:plugin:1") } }`:                     false,
		`subprojects { dependencies { implementation("g:a:1") } }`:                     false,
		`dependencies { implementation(project(":x")) { exclude("g.h", "a") } }`:       false,
		`dependencies { implementation(project(":x")) { exclude(module = "a") } }`:     false,
		`dependencies { constraints { implementation("g:a:1") { because("x") } } }`:    false,
		`android { defaultConfig { buildConfigField("String", "X", "\"g:a:1\"") } }`:   false,
		`dependencies { "/* no comment */"; implementation("g:a:1") }`:                 true,
		`dependencies { implementation(libs.unknown.thing) }`:                          false,
		"dependencies {\n  /* { */ implementation(\"g:a:1\") // }\n}":                  true,
		`val s = "}"; dependencies { implementation("g:a:1") }; tasks.x { val y = 1 }`: true,
	} {
		dir := gradleDir(t, nil, "gradle.lockfile", "empty=runtimeClasspath\n", "sub/build.gradle.kts", build,
			"gradle/libs.versions.toml", "[libraries]\na-b = { module = \"g:a\", version = \"1\" }\n")
		if bad {
			gradleError(t, dir, "build.gradle.kts", "--write-locks")
		} else {
			equal(t, build, guardOf(t, 0, "gradle", dir).Unlisted, []string{})
		}
	}
	dir := gradleDir(t, nil, "gradle.lockfile", "empty=runtimeClasspath\n", "sub/build.gradle", "dependencies {\n  implementation 'g:a:1'\n}\n")
	gradleError(t, dir, "build.gradle")
	dir = gradleDir(t, nil, "gradle.lockfile", "empty=runtimeClasspath\n", "sub/build.gradle", "dependencies {\n  implementation group: 'g', name: 'a'\n}\n")
	gradleError(t, dir, "build.gradle")
}

// A build of its own below the root does not belong to the app; its files are not even read.
func TestGradleNestedBuild(t *testing.T) {
	dir := gradleDir(t, map[string]string{"g:a:1": "g:b", "g:b:1": ""}, "gradle.lockfile", "g:a:1"+onBoth+"g:b:1"+onBoth,
		"companion/settings.gradle", "", "companion/build.gradle", "dependencies { implementation 'g:b:1' }",
		"companion/gradle.lockfile", "g:other:1"+onBoth)
	equal(t, "nothing kept", guardOf(t, 1, "gradle", dir).Unlisted, []string{"g:a", "g:b"})
	equal(t, "a kept", guardOf(t, 0, "gradle", dir, "g:a").Unlisted, []string{})
}

// A library that a build file names is not covered by another one that needs it too.
func TestGradleNamed(t *testing.T) {
	locks := "g:a:1" + onBoth + "g:b:1" + onBoth
	for build, direct := range map[string]bool{
		`dependencies { implementation("g:a:1"); implementation("g:b:1") }`:                      true,
		`dependencies { implementation(libs.b) }`:                                                true,
		`dependencies { implementation(libs.b.get()) }`:                                          true,
		`dependencies { implementation(libs.bundles.all) }`:                                      true,
		`dependencies { implementation(libs.a) }`:                                                false,
		`dependencies { implementation("g:a:1") { exclude(group = "g", module = "b") } }`:        false,
		`dependencies { constraints { implementation("g:b:2") } }`:                               false,
		`configurations.all { resolutionStrategy { force("g:b:1") } }`:                           false,
		`// implementation("g:b:1")`:                                                             false,
		`publishing { x { artifact("g:b:1") } }`:                                                 false,
		`configurations.all { resolutionStrategy { force("x:y:1") } }; dependencies { "g:b:1" }`: true,
	} {
		dir := gradleDir(t, map[string]string{"g:a:1": "g:b", "g:b:1": ""}, "gradle.lockfile", locks, "build.gradle.kts", build,
			"gradle/libs.versions.toml", "[versions]\nb = \"1\" # g:x\n[libraries]\na = \"g:a:1\"\nb = { group = \"g\", name = \"b\", version.ref = \"b\" }\n[bundles]\nall = [\n  \"a\",\n  \"b\",\n]\n")
		want := []string{}
		if direct {
			want = []string{"g:b"}
		}
		equal(t, build, guardOf(t, map[bool]int{true: 1}[direct], "gradle", dir, "g:a").Unlisted, want)
	}
	dir := gradleDir(t, map[string]string{"g:a:1": "g:b", "g:b:1": ""}, "gradle.lockfile", locks, "buildSrc/src/main/kotlin/Libs.kt", `object Libs { const val b = "g:b:1" }`)
	equal(t, "named in buildSrc", guardOf(t, 1, "gradle", dir, "g:a").Unlisted, []string{"g:b"})
}

// The names are those of lock files that were written with the Kotlin, KSP, Android and JaCoCo
// plugins. The last ones are made up: a later plugin.
func TestGradleToolConfigurations(t *testing.T) {
	for config, app := range map[string]bool{
		"runtimeClasspath": true, "testCompileClasspath": true, "debugAndroidTestRuntimeClasspath": true, "annotationProcessor": true,
		"debugAnnotationProcessorClasspath": true, "kapt": true, "kaptClasspath_kaptKotlin": true, "kspKotlinProcessorClasspath": true,
		"coreLibraryDesugaring": true, "kotlinCompilerClasspath": false, "kotlinBuildToolsApiClasspath": false,
		"kotlinCompilerPluginClasspathMain": false, "kotlinKaptWorkerDependencies": false, "kspPluginClasspath": false, "jacocoAnt": false,
		"_internal-unified-test-platform-core": false, "_agp99RuntimeClasspath": false, "kotlin9CompilerServerClasspath": false,
	} {
		dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle.lockfile", "g:a:1="+config+"\n")
		want := []string{}
		if app {
			want = []string{"g:a"}
		}
		equal(t, config, guardOf(t, map[bool]int{true: 1}[app], "gradle", dir).Unlisted, want)
	}
	// What the project names itself counts in any configuration, with what it needs.
	dir := gradleDir(t, map[string]string{"g:a:1": "g:b", "g:b:1": "", "g:c:1": ""}, "gradle.lockfile", "g:a:1=agent\ng:b:1=agent\ng:c:1=agent\n",
		"build.gradle", "dependencies { agent 'g:a:1' }")
	equal(t, "own configuration", guardOf(t, 1, "gradle", dir).Unlisted, []string{"g:a", "g:b"})
}

// The Android plugin locks its own tools too, often other versions of what the app has.
func TestGradleToolVersions(t *testing.T) {
	locks := "g:a:1=releaseRuntimeClasspath\ng:a:2=_internal-tool\ng:b:1=releaseRuntimeClasspath,_internal-tool\ng:b:2=_internal-other\n" +
		"g:c:1=releaseRuntimeClasspath\ng:c:2=debugRuntimeClasspath\ng:c:3=_internal-tool\n" +
		"g:a:3=implementationDependenciesMetadata\n"
	dir := gradleDir(t, map[string]string{"g:a:1": "g:b", "g:a:2": "g:b", "g:b:1": "g:c", "g:b:2": "g:c", "g:c:1": "", "g:c:2": "", "g:c:3": "", "g:a:3": ""},
		"gradle.lockfile", locks, "build.gradle", "dependencies { implementation 'g:a:1' }")
	p, err := loadGradle(dir, filepath.Join(filepath.Dir(dir), "home"))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, l := range p.libs {
		line := l.module + ":" + l.version + " ->"
		for _, q := range l.needs {
			line += " " + q.module + ":" + q.version
		}
		got = append(got, line)
	}
	equal(t, "libraries", got, []string{"g:a:1 -> g:b:1", "g:b:1 -> g:c:1", "g:c:1 ->", "g:c:2 ->"})
}

func TestGradleAvailableAt(t *testing.T) {
	dir := gradleDir(t, map[string]string{"g:y:1": ""}, "gradle.lockfile", "g:x:1"+onBoth+"g:x-jvm:1"+onBoth+"g:y:1"+onBoth)
	home := filepath.Join(filepath.Dir(dir), "home")
	write(t, `{"formatVersion": "9.9", "variants": [{"available-at": {"group": "g", "module": "x-jvm"}}, {"available-at": {"group": "g", "module": "x-js"}}]}`,
		gradleCached(home, "g:x:1", ".module"))
	write(t, `{"variants": [{"dependencies": [{"group": "g", "module": "y"}]}]}`, gradleCached(home, "g:x-jvm:1", ".module"))
	equal(t, "x kept", guardOf(t, 0, "gradle", dir, "g:x").Unlisted, []string{})
	equal(t, "x-jvm kept", guardOf(t, 1, "gradle", dir, "g:x-jvm").Unlisted, []string{"g:x"})
	write(t, `{"variants": [`, gradleCached(home, "g:x-jvm:1", ".module"))
	gradleError(t, dir, "x-jvm-1.module")
}

func TestGradlePomForms(t *testing.T) {
	need := func(rest string) string { return "<dependency>" + rest + "</dependency>" }
	pom := `<?xml version="1.0" encoding="ISO-8859-1"?><project xmlns="http://maven.apache.org/POM/4.0.0"><parent><groupId>g</groupId>
		<artifactId>up</artifactId><version>7</version></parent><artifactId>x</artifactId><description>` + "Andr\xe9 &copy;" + `</description>
		<dependencyManagement><dependencies>` + need("<groupId>g</groupId><artifactId>managed</artifactId>") + `</dependencies></dependencyManagement><dependencies>` +
		need("<groupId>${project.groupId}</groupId><artifactId>own</artifactId>") +
		need("<groupId>g</groupId><artifactId>tested</artifactId><scope>test</scope>") +
		need("<groupId>g</groupId><artifactId>given</artifactId><scope>provided</scope>") +
		need("<groupId>g</groupId><artifactId>maybe</artifactId><optional>true</optional>") + `</dependencies></project>`
	names := []string{"g:given", "g:managed", "g:maybe", "g:own", "g:tested", "g:upneed"}
	libs, locks := map[string]string{"g:up:7": "g:upneed"}, "g:x:1"+onBoth
	for _, n := range names {
		libs[n+":1"] = ""
		locks += n + ":1" + onBoth
	}
	dir := gradleDir(t, libs, "gradle.lockfile", locks)
	write(t, pom, gradleCached(filepath.Join(filepath.Dir(dir), "home"), "g:x:1", ".pom"))
	equal(t, "x kept", guardOf(t, 1, "gradle", dir, "g:x").Unlisted, []string{"g:given", "g:managed", "g:maybe", "g:tested"})
}

// The numbers in the names of the cache folders can change with any Gradle.
func TestGradleFutureCache(t *testing.T) {
	dir := gradleDir(t, nil, "gradle.lockfile", "g:a:1"+onBoth+"g:b:1"+onBoth)
	for lib, needs := range map[string]string{"a": `{"group": "g", "module": "b"}`, "b": ""} {
		write(t, `{"variants": [{"dependencies": [`+needs+`]}]}`, filepath.Dir(dir), "home", "caches", "modules-99", "files-99.9", "g", lib, "1", "0", lib+"-1.module")
	}
	equal(t, "a kept", guardOf(t, 0, "gradle", dir, "g:a").Unlisted, []string{})
}

func TestGradleNotInCache(t *testing.T) {
	files := []string{"gradle.lockfile", "g:a:1" + onBoth + "g:b:1" + onBoth}
	gradleError(t, gradleDir(t, map[string]string{"g:a:1": "g:b"}, files...), "g:b:1", "--packages-dir")
	// A library from a folder is never in the cache. What it needs is then listed too.
	for _, repo := range []string{`mavenLocal()`, `maven { url = uri("../repo") }`, `maven("file:///x")`, `flatDir { dirs("x") }`} {
		dir := gradleDir(t, map[string]string{"g:b:1": ""}, append(files, "build.gradle.kts", "repositories { mavenCentral(); "+repo+" }")...)
		equal(t, repo, guardOf(t, 1, "gradle", dir, "g:a").Unlisted, []string{"g:b"})
	}
}

// Libraries that need each other, and that nothing else explains, are not lost.
func TestGradleCircle(t *testing.T) {
	dir := gradleDir(t, map[string]string{"g:a:1": "g:b", "g:b:1": "g:a"}, "gradle.lockfile", "g:a:1"+onBoth+"g:b:1"+onBoth)
	equal(t, "nothing kept", guardOf(t, 1, "gradle", dir).Unlisted, []string{"g:a", "g:b"})
}

func TestGradlePackagesDir(t *testing.T) {
	home := fixture(t, "gradle/app-mit/gradle-home")
	t.Setenv("GRADLE_USER_HOME", t.TempDir())
	manifest := manifestFile(t, `{"version": 1, "kept": [{"ecosystem": "gradle", "module": "com.example:minilib", "reason": "test"}], "entries": []}`)
	check(t, 0, "--dir", fixture(t, "gradle/app-mit/app"), "--offline", "--manifest", manifest, "--packages-dir", home)
	surgeon(t, 2, "check", "--dir", fixture(t, "gradle/app-mit/app"), "--offline", "--manifest", manifest)
}

// Only when every repository is one that everybody can read may a name be sent.
func TestGradleOrigin(t *testing.T) {
	for repos, want := range map[string]origin{
		`repositories { google(); mavenCentral(); gradlePluginPortal() }`:                                public,
		"repositories {\n  mavenCentral()\n  maven { url 'https://jitpack.io' }\n}":                      public,
		`repositories { maven("https://jitpack.io/") { content { includeGroup("com.github.x") } } }`:     public,
		`repositories { google { content { includeGroupByRegex("androidx.*") } } }`:                      public,
		`repositories { exclusiveContent { forRepository { google() }; filter { includeGroup("a") } } }`: public,
		`pluginManagement { repositories { maven("https://p.example") } }; repositories { google() }`:    public,
		`publishing { repositories { maven("https://p.example") } }; repositories { google() }`:          public,
		`repositories { mavenCentral(); maven { url = uri("https://nexus.example/x") } }`:                unknownOrigin,
		`repositories { exclusiveContent { forRepository { maven("https://p.example") } }; google() }`:   unknownOrigin,
		`repositories { mavenCentral(); mavenLocal() }`:                                                  unknownOrigin,
		`repositories { mavenCentral(); maven { url = uri(property("repo") as String) } }`:               unknownOrigin,
		`repositories { mavenCentral() }; repositories.maven("https://p.example")`:                       unknownOrigin,
		`repositories { mavenCentral(); ivy { url = uri("https://jitpack.io") } }`:                       unknownOrigin,
		`repositories { mavenCentral(); if (x) { corp() } }`:                                             unknownOrigin,
		`// repositories { mavenCentral() }`:                                                             unknownOrigin,
		`apply(plugin = "x")`:                                                                            unknownOrigin,
	} {
		dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle.lockfile", "g:a:1"+onBoth, "build.gradle.kts", repos)
		originOf, err := originGradle(dir, "")
		if err != nil {
			t.Fatal(err)
		}
		equal(t, repos, originOf("g:a"), want)
		equal(t, "a library that is gone", originOf("g:gone"), unknownOrigin)

		seen := osvServer(t, "{}")
		manifest := manifestFile(t, `{"version": 1, "kept": [{"ecosystem": "gradle", "module": "g:a", "reason": "x"}],
			"entries": [{"ecosystem": "gradle", "module": "g:a", "version": "1", "mode": "reimplemented", "path": "x"}]}`)
		surgeon(t, map[bool]int{false: 2}[want == public], "check", "--dir", dir, "--manifest", manifest)
		equal(t, "requests for "+repos, len(*seen), map[bool]int{true: 1}[want == public])
		if want == public {
			equal(t, "package", (*seen)[0]["package"], any(map[string]any{"name": "g:a", "ecosystem": "Maven"}))
		}
	}
	// The repositories of buildSrc are for the plugins, a script in it can be about the app.
	for file, want := range map[string]origin{"buildSrc/build.gradle.kts": unknownOrigin, "buildSrc/src/main/kotlin/app.gradle.kts": public} {
		dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle.lockfile", "g:a:1"+onBoth, file, `repositories { mavenCentral() }`)
		originOf, err := originGradle(dir, "")
		equal(t, "error", err, nil)
		equal(t, file, originOf("g:a"), want)
	}
	dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle.lockfile", "g:a:1"+onBoth, "settings.gradle.kts", `includeBuild("build-logic")`,
		"build.gradle.kts", `repositories { mavenCentral() }`, "build-logic/settings.gradle.kts", "",
		"build-logic/src/main/kotlin/P.kt", `fun x(p: Project) { p.repositories { maven("https://p.example") } }`)
	originOf, err := originGradle(dir, "")
	equal(t, "error", err, nil)
	equal(t, "repository in a plugin of the build", originOf("g:a"), unknownOrigin)
}
