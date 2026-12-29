package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zipOf returns an archive with the given names and contents in turn.
func zipOf(t *testing.T, files ...string) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for i := 0; i < len(files); i += 2 {
		f, err := w.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(files[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// class returns the start of a compiled class that names the given constants. 99 is a version of
// Java that does not exist yet.
func class(constants ...string) string {
	out := "\xca\xfe\xba\xbe\x00\x00\x00\x63\x00\x09"
	for _, c := range constants {
		out += "\x01" + string(binary.BigEndian.AppendUint16(nil, uint16(len(c)))) + c
	}
	return out + "\x07"
}

// gradleApp makes an app that names g:a:1, which has the given archive (".jar" or ".aar").
func gradleApp(t *testing.T, ext, archive string, files ...string) string {
	t.Helper()
	dir := gradleDir(t, map[string]string{"g:a:1": ""}, append([]string{"gradle.lockfile", "g:a:1" + onBoth,
		"build.gradle.kts", `dependencies { implementation("g:a:1") }`}, files...)...)
	put(t, dir, "g:a:1", ext, archive)
	return dir
}

func put(t *testing.T, dir, lib, ext, data string) {
	t.Helper()
	write(t, data, gradleCached(filepath.Join(filepath.Dir(dir), "home"), lib, ext))
}

func gradleScan(t *testing.T, dir string) (*ScanResult, map[string]*Dependency) {
	t.Helper()
	out, _ := surgeon(t, 0, "scan", "--offline", "--ecosystem", "gradle", "--dir", dir)
	res := new(ScanResult)
	if err := json.Unmarshal([]byte(out), res); err != nil {
		t.Fatal(err)
	}
	deps := map[string]*Dependency{}
	for _, d := range res.Dependencies {
		deps[d.Module] = d
	}
	return res, deps
}

func TestGradleScanMit(t *testing.T) {
	app := fixture(t, "gradle/app-mit/app")
	home := t.TempDir()
	t.Setenv("GRADLE_USER_HOME", home)
	pom, err := os.ReadFile(fixture(t, "gradle/app-mit/gradle-home/caches/modules-2/files-2.1/com.example/minilib/1.0.0/"+strings.Repeat("0", 40)+"/minilib-1.0.0.pom"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, string(pom), gradleCached(home, "com.example:minilib:1.0.0", ".pom"))
	src, err := os.ReadFile(fixture(t, "gradle/app-mit/lib/minilib/1.0.0/com/example/minilib/Text.java"))
	if err != nil {
		t.Fatal(err)
	}
	license, err := os.ReadFile(fixture(t, "gradle/app-mit/lib/minilib/1.0.0/LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, zipOf(t, "META-INF/LICENSE", string(license), "com/example/minilib/Text.class", class("x")), gradleCached(home, "com.example:minilib:1.0.0", ".jar"))
	write(t, zipOf(t, "com/example/minilib/Text.java", string(src)), gradleCached(home, "com.example:minilib:1.0.0", "-sources.jar"))
	res, deps := gradleScan(t, app)
	d := deps["com.example:minilib"]
	equal(t, "app", res.AppModule, "app")
	equal(t, "confidence", []string{res.UsageConfidence, res.Reachability}, []string{"low", "none"})
	equal(t, "version", d.Version, "1.0.0")
	equal(t, "direct, used, test only", []bool{d.Direct, d.Used, d.TestOnly}, []bool{true, true, false})
	equal(t, "license", d.License, License{Files: []string{"META-INF/LICENSE"}, NoticeFiles: []string{}, SPDX: "MIT", Category: "permissive", HeaderSPDX: []string{"MIT"}})
	equal(t, "flags", d.Flags, []string{})
	equal(t, "packages", d.Packages, []string{"com.example.minilib"})
	equal(t, "symbols", d.Symbols, []string{"com.example.minilib.Text"})
	equal(t, "lines", []int{d.LinesTotal, d.LinesImported}, []int{countLines(src), countLines(src)})
	equal(t, "reachable", d.LinesReachable, (*int)(nil))
	equal(t, "dir", filepath.Base(d.Dir), "1.0.0")
}

func TestGradleScanFixtures(t *testing.T) {
	for _, name := range []string{"app-mit", "app-gpl", "app-processor", "app-suspicious", "app-vulnerable", "app-transitive", "app-fixed"} {
		dir := gradleFixture(t, name)
		first, _ := surgeon(t, 0, "scan", "--offline", "--dir", dir)
		second, _ := surgeon(t, 0, "scan", "--offline", "--dir", dir)
		equal(t, name+" twice", second, first)
		for _, field := range []string{"packages", "packages_in_build", "symbols", "only_needed_by_this", "flags", "files", "notice_files", "header_spdx", "dependencies"} {
			if strings.Contains(first, `"`+field+`": null`) {
				t.Errorf("%s: %s is null", name, field)
			}
		}
	}
	_, deps := gradleScan(t, gradleFixture(t, "app-transitive"))
	equal(t, "only for toplib", deps["com.example:toplib"].OnlyNeededByThis, []string{"com.example:baselib", "com.example:toplib-jvm"})
	equal(t, "direct", []bool{deps["com.example:toplib"].Direct, deps["com.example:baselib"].Direct}, []bool{true, false})
	_, deps = gradleScan(t, gradleFixture(t, "app-gpl"))
	equal(t, "GPL", deps["com.example:minilib"].License.Category, "ask")
}

func TestGradleUsage(t *testing.T) {
	jar := zipOf(t, "p/q/", "", "p/q/C.class", class(), "META-INF/versions/99/p/later/D.class", class(), "module-info.class", class())
	for _, c := range []struct {
		file, src string
		used      bool
	}{
		{"src/main/java/A.java", "import p.q.C;", true},
		{"src/main/java/A.java", "import p.q.*;", true},
		{"src/main/java/A.java", "import p.later.D;", true},
		{"src/main/java/A.java", "class A { p.q.C c; }", true},
		{"src/main/java/A.java", "package p.q; class A { C c; }", true},
		{"src/main/kotlin/A.kt", "import p.q.function", true},
		{"src/main/kotlin/A.kt", `val x = Class.forName("p.q.C")`, true},
		{"src/test/groovy/A.groovy", "import p.q.C", true},
		{"src/main/resources/log.xml", `<x class="p.q.C"/>`, true},
		{"proguard-rules.pro", "-keep class p.q.C", true},
		{"src/main/java/A.java", "// import p.q.C;", false},
		{"src/main/java/A.java", "import p.x.C; import p.C; import x.p.q.C;", false},
		{"build/generated/A.java", "import p.q.C;", false},
		{"other/settings.gradle", "", false},
	} {
		dir := gradleApp(t, ".jar", jar, c.file, c.src)
		_, deps := gradleScan(t, dir)
		equal(t, c.file+" "+c.src, deps["g:a"].Used, c.used)
	}
	// The instrumentation runner is named in the build file only.
	dir := gradleApp(t, ".jar", jar)
	write(t, `android { defaultConfig { testInstrumentationRunner = "p.q.C" } }; dependencies { implementation("g:a:1") }`, dir, "build.gradle.kts")
	_, deps := gradleScan(t, dir)
	equal(t, "runner", deps["g:a"].Used, true)
}

func TestGradleUsageByXML(t *testing.T) {
	aar := zipOf(t, "classes.jar", zipOf(t, "p/q/V.class", class()), "AndroidManifest.xml", "<manifest/>")
	_, deps := gradleScan(t, gradleApp(t, ".aar", aar, "src/main/res/layout/main.xml", `<p.q.V android:id="@+id/v"/>`))
	equal(t, "used", deps["g:a"].Used, true)
	equal(t, "symbols", deps["g:a"].Symbols, []string{"p.q.V"})
	_, deps = gradleScan(t, gradleApp(t, ".aar", aar))
	equal(t, "without the layout", deps["g:a"].Used, false)
}

// A theme of a library is often the only trace of it.
func TestGradleUsageByResource(t *testing.T) {
	aar := zipOf(t, "classes.jar", zipOf(t, "p/q/V.class", class()), "res/values/values.xml", `<style name="Theme.Lib"/><string name="app_name"/>`, "res/drawable-hdpi-v4/lib_icon.9.png", "")
	for src, used := range map[string]bool{
		`<style name="Mine" parent="Theme.Lib"/>`:                                  true,
		`<item name="icon">@drawable/lib_icon</item>`:                              true,
		`<string name="app_name">x</string><item name="t">@string/app_name</item>`: false,
		`<style name="Mine"/>`:                                                     false,
	} {
		_, deps := gradleScan(t, gradleApp(t, ".aar", aar, "src/main/res/values/x.xml", src))
		equal(t, src, deps["g:a"].Used, used)
	}
}

// What the app uses without a word in its source.
func TestGradleUsedUnseen(t *testing.T) {
	code := []string{"p/q/C.class", class()}
	for name, c := range map[string]struct {
		configs, ext string
		files        []string
		used         bool
	}{
		"nothing special":  {"compileClasspath,runtimeClasspath", ".jar", code, false},
		"at run time only": {"runtimeClasspath", ".jar", code, true},
		"processor":        {"compileClasspath,kspKotlinProcessorClasspath", ".jar", code, true},
		"service":          {"compileClasspath", ".jar", append([]string{"META-INF/services/p.I", "p.q.C"}, code...), true},
		"only resources":   {"compileClasspath", ".aar", []string{"res/raw/x.bin", ""}, true},
		"provider":         {"compileClasspath", ".aar", []string{"classes.jar", zipOf(t, code...), "AndroidManifest.xml", `<provider android:name="p.q.C"/>`}, true},
	} {
		dir := gradleApp(t, c.ext, zipOf(t, c.files...))
		write(t, "g:a:1="+c.configs+"\n", dir, "gradle.lockfile")
		_, deps := gradleScan(t, dir)
		equal(t, name, deps["g:a"].Used, c.used)
	}
	dir := gradleApp(t, ".jar", zipOf(t, code...))
	home := filepath.Join(filepath.Dir(dir), "home")
	if err := os.Remove(gradleCached(home, "g:a:1", ".jar")); err != nil {
		t.Fatal(err)
	}
	_, deps := gradleScan(t, dir)
	equal(t, "not in the cache", deps["g:a"].Used, true)
	equal(t, "flags", deps["g:a"].Flags, []string{"not_restored"})
}

// g:x has its files in g:x-jvm. Both need Kotlin's own library, which every app uses, and g:x
// needs g:z, which this app uses by itself.
func TestGradlePointerUsage(t *testing.T) {
	for src, used := range map[string]bool{"import p.q.C": true, "import other.C": false} {
		dir := gradleDir(t, map[string]string{"g:x-jvm:1": "org.jetbrains.kotlin:kotlin-stdlib", "org.jetbrains.kotlin:kotlin-stdlib:9": "", "g:z:1": ""},
			"gradle.lockfile", "g:x:1"+onBoth+"g:x-jvm:1"+onBoth+"g:z:1"+onBoth+"org.jetbrains.kotlin:kotlin-stdlib:9"+onBoth,
			"build.gradle.kts", `dependencies { implementation("g:x:1") }`, "src/main/kotlin/A.kt", src+"\nimport z.z.Z")
		put(t, dir, "g:x:1", ".module", `{"variants": [{"available-at": {"group": "g", "module": "x-jvm"}, "dependencies": [{"group": "org.jetbrains.kotlin", "module": "kotlin-stdlib"}, {"group": "g", "module": "z"}]}]}`)
		put(t, dir, "g:z:1", ".jar", zipOf(t, "z/z/Z.class", class()))
		put(t, dir, "g:x-jvm:1", ".jar", zipOf(t, "p/q/C.class", class()))
		put(t, dir, "org.jetbrains.kotlin:kotlin-stdlib:9", ".jar", zipOf(t, "kotlin/Unit.class", class()))
		_, deps := gradleScan(t, dir)
		equal(t, src, []bool{deps["g:x"].Used, deps["g:x-jvm"].Used, deps["org.jetbrains.kotlin:kotlin-stdlib"].Used}, []bool{used, used, true})
		equal(t, "flags", deps["g:x"].Flags, []string{})
	}
}

// g:x is empty and brings g:core and Kotlin's own library.
func TestGradleEmptyLibrary(t *testing.T) {
	for manifest, used := range map[string]bool{`<provider android:name="p.I"/>`: true, `<manifest/>`: false} {
		dir := gradleDir(t, map[string]string{"g:x:1": "g:core org.jetbrains.kotlin:kotlin-stdlib", "g:core:1": "", "org.jetbrains.kotlin:kotlin-stdlib:9": ""},
			"gradle.lockfile", "g:x:1"+onBoth+"g:core:1"+onBoth+"org.jetbrains.kotlin:kotlin-stdlib:9"+onBoth,
			"build.gradle.kts", `dependencies { implementation("g:x:1") }`, "src/main/kotlin/A.kt", "class A")
		put(t, dir, "g:x:1", ".aar", zipOf(t, "AndroidManifest.xml", "<manifest/>"))
		put(t, dir, "g:core:1", ".aar", zipOf(t, "AndroidManifest.xml", manifest, "classes.jar", zipOf(t, "p/I.class", class())))
		put(t, dir, "org.jetbrains.kotlin:kotlin-stdlib:9", ".jar", zipOf(t, "kotlin/Unit.class", class()))
		_, deps := gradleScan(t, dir)
		equal(t, manifest, []bool{deps["g:x"].Used, deps["g:core"].Used}, []bool{used, used})
	}
}

func TestGradlePlatform(t *testing.T) {
	dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle.lockfile", "g:a:1"+onBoth, "build.gradle.kts", `dependencies { implementation(platform("g:a:1")) }`)
	for _, f := range [][2]string{{".pom", `<project><packaging>pom</packaging></project>`}, {".module", `{"variants": [{"attributes": {"org.gradle.category": "platform"}}]}`}} {
		put(t, dir, "g:a:1", f[0], f[1])
		_, deps := gradleScan(t, dir)
		equal(t, f[0], deps["g:a"].Flags, []string{"platform"})
		equal(t, f[0]+" used", deps["g:a"].Used, true)
	}
}

func TestGradleTestOnly(t *testing.T) {
	for configs, want := range map[string]bool{
		"debugUnitTestRuntimeClasspath":                                 true,
		"debugAndroidTestCompileClasspath,testCompileClasspath":         true,
		"debugUnitTestRuntimeClasspath,kotlinCompilerPluginClasspath":   true,
		"debugUnitTestRuntimeClasspath,releaseRuntimeClasspath":         false,
		"latestDebugRuntimeClasspath,debugUnitTestCompileClasspath":     false,
		"integrationTestRuntimeClasspath,_internal-unified-test-x-core": true,
	} {
		dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle.lockfile", "g:a:1="+configs+"\n")
		_, deps := gradleScan(t, dir)
		equal(t, configs, deps["g:a"].TestOnly, want)
	}
}

func TestGradleParentLicense(t *testing.T) {
	dir := gradleApp(t, ".jar", zipOf(t, "p/C.class", class()))
	put(t, dir, "g:a:1", ".pom", `<project><parent><groupId>g</groupId><artifactId>up</artifactId><version>7</version></parent></project>`)
	put(t, dir, "g:up:7", ".pom", `<project><licenses><license><name>The Apache Software License, Version 2.0</name></license></licenses><scm><url>x</url></scm></project>`)
	_, deps := gradleScan(t, dir)
	equal(t, "license", deps["g:a"].License.SPDX, "Apache-2.0")
	equal(t, "category", deps["g:a"].License.Category, "permissive")
	equal(t, "flags", deps["g:a"].Flags, []string{"binary_only", "source_available"})
}

func TestGradleLicenseNames(t *testing.T) {
	for _, c := range []struct{ name, url, want string }{
		{"Apache-2.0", "", "Apache-2.0"},
		{"", "https://www.apache.org/licenses/LICENSE-2.0.txt", "Apache-2.0"},
		{"Apache License, Version 2.0", "http://www.apache.org/licenses/LICENSE-2.0", "Apache-2.0"},
		{"ASL 2.0", "", "Apache-2.0"},
		{"Apache License 1.1", "", "unknown"},
		{"Apache License 2.0 with Commons Clause", "", "unknown"},
		{"MIT", "", "MIT"},
		{"The MIT License", "https://opensource.org/licenses/MIT", "MIT"},
		{"MIT", "https://www.apache.org/licenses/LICENSE-2.0", "multiple"},
		{"MIT with extra terms", "", "unknown"},
		{"BSD 2-Clause", "", "BSD-2-Clause"},
		{"New BSD License", "", "BSD-3-Clause"},
		{"BSD-3-Clause", "", "BSD-3-Clause"},
		{"BSD", "", "unknown"},
		{"Eclipse Public License 1.0", "http://www.eclipse.org/legal/epl-v10.html", "EPL-1.0"},
		{"Eclipse Public License v2.0", "https://www.eclipse.org/legal/epl-v20.html", "EPL-2.0"},
		{"GNU Lesser General Public License, Version 2.1", "", "LGPL-2.1"},
		{"LGPL-3.0-only", "", "LGPL-3.0"},
		{"GNU General Public License, version 2 with the GNU Classpath Exception", "", "GPL-2.0"},
		{"GPL-3.0-only", "", "GPL-3.0"},
		{"GNU Affero General Public License v3", "", "AGPL-3.0"},
		{"Android Software Development Kit License", "https://developer.android.com/studio/terms.html", "unknown"},
	} {
		pom := new(mavenPom)
		if err := unmarshalXML([]byte("<project><licenses><license><name>"+c.name+"</name><url>"+c.url+"</url></license></licenses></project>"), pom); err != nil {
			t.Fatal(err)
		}
		equal(t, c.name+" "+c.url, pom.licenseField(), c.want)
	}
	pom := new(mavenPom)
	if err := unmarshalXML([]byte("<project><licenses><license><name>MIT</name></license><license><name>GPL 2</name></license></licenses></project>"), pom); err != nil {
		t.Fatal(err)
	}
	equal(t, "two", pom.licenseField(), "multiple")
}

func TestGradleFlags(t *testing.T) {
	c := func(constants ...string) []string { return []string{"p/C.class", class(constants...)} }
	for _, f := range []struct {
		ext   string
		files []string
		want  string
	}{
		{".jar", c("java/lang/Object", "profile", "java/net/URI", "java/lang/ProcessorX"), ""},
		{".jar", c("java/net/HttpURLConnection"), "net"},
		{".jar", c("Ljava/net/Socket;"), "net"},
		{".jar", c("java/net/http/HttpClient"), "net"},
		{".jar", c("java/lang/reflect/Method"), "reflect"},
		{".jar", c("forName"), "reflect"},
		{".jar", c("java/lang/Process"), "exec"},
		{".jar", c("java/io/File"), "fs"},
		{".jar", c("loadLibrary"), "jni"},
		{".jar", c("dalvik/system/DexClassLoader"), "dex_loading"},
		{".jar", append(c(), "lib/arm64-v8a/x.so", ""), "native"},
		{".aar", []string{"jni/arm64-v8a/x.so", ""}, "native"},
		{".jar", append(c(), "META-INF/services/javax.annotation.processing.Processor", "x"), "annotation_processor"},
		{".jar", append(c(), "META-INF/services/com.google.devtools.ksp.processing.SymbolProcessorProvider", "x"), "annotation_processor"},
		{".jar", append(c(), "META-INF/services/p.I", "x"), "service_loader"},
		{".jar", append(c(), "META-INF/proguard/x.pro", "x"), "proguard_rules"},
		{".aar", []string{"proguard.txt", "-keep"}, "proguard_rules"},
		{".aar", []string{"proguard.txt", ""}, ""},
		{".aar", []string{"AndroidManifest.xml", `<manifest><uses-sdk/><!-- <service/> --></manifest>`}, ""},
		{".aar", []string{"AndroidManifest.xml", `<uses-permission android:name="x"/>`}, "manifest"},
		{".aar", []string{"AndroidManifest.xml", `<provider android:name="androidx.startup.InitializationProvider"/>`}, "initializer manifest"},
		{".aar", []string{"res/", "", "R.txt", ""}, ""},
		{".aar", []string{"res/raw/x", ""}, "resources"},
		{".aar", []string{"assets/x", ""}, "resources"},
		{".aar", []string{"libs/in.jar", zipOf(t, c("java/io/File")...)}, "fs"},
	} {
		_, deps := gradleScan(t, gradleApp(t, f.ext, zipOf(t, f.files...)))
		var got []string
		for _, flag := range deps["g:a"].Flags {
			if flag != "binary_only" {
				got = append(got, flag)
			}
		}
		equal(t, strings.Join(f.files, " "), strings.Join(got, " "), f.want)
	}
}

func TestGradleZipLimits(t *testing.T) {
	scanFails := func(what, archive, want string) {
		t.Helper()
		_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", gradleApp(t, ".jar", archive))
		contains(t, errOut, want)
		contains(t, errOut, "a-1.jar")
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if _, err := w.CreateRaw(&zip.FileHeader{Name: "p/C.class", UncompressedSize64: maxZipEntry + 1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	scanFails("claims too much", buf.String(), "larger than 64 MiB")
	scanFails("no archive", "text", "zip")
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", gradleApp(t, ".aar", zipOf(t, "classes.jar", "text")))
	contains(t, errOut, "classes.jar")
}

func TestGradleByHand(t *testing.T) {
	res, _ := gradleScan(t, gradleApp(t, ".jar", zipOf(t), "libs/x.jar", "", "gradle/wrapper/gradle-wrapper.jar", "", "build/y.jar", ""))
	equal(t, "added by hand", res.NotCovered, []string{"libs/x.jar"})
}

func TestGradleMultiplatform(t *testing.T) {
	for build, refused := range map[string]bool{
		`plugins { kotlin("multiplatform") version "9" }`:                  true,
		`plugins { id 'org.jetbrains.kotlin.multiplatform' }`:              true,
		`plugins { alias(libs.plugins.kotlinMultiplatform) }`:              true,
		`plugins { alias(libs.plugins.kotlin.multiplatform) apply false }`: false,
		`plugins { kotlin("jvm") }`:                                        false,
		`// plugins { kotlin("multiplatform") }`:                           false,
	} {
		dir := gradleDir(t, map[string]string{"g:a:1": ""}, "gradle.lockfile", "g:a:1"+onBoth, "build.gradle.kts", build)
		if refused {
			gradleError(t, dir, "Multiplatform")
		} else {
			equal(t, build, guardOf(t, 1, "gradle", dir).Unlisted, []string{"g:a"})
		}
	}
}

func TestGradleBuildOnly(t *testing.T) {
	for configs, want := range map[string]bool{
		"kspDebugKotlinProcessorClasspath": true, "kapt,annotationProcessor": true, "annotationProcessor,runtimeClasspath": false,
		"compileClasspath": false, "kapt,testRuntimeClasspath": false, "coreLibraryDesugaring": false,
	} {
		l := &gradleLib{configs: set{}}
		l.configs.add(strings.Split(configs, ",")...)
		equal(t, configs, l.buildOnly(), want)
	}
}
