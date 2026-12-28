package main

import (
	"path/filepath"
	"testing"
)

// npmProjectDir writes an npm app with the given items of "packages", as JSON, and files. files
// has names and contents in turn.
func npmProjectDir(t *testing.T, packages string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, `{"name": "app"}`, dir, "package.json")
	write(t, `{"lockfileVersion": 3, "packages": {`+packages+`}}`, dir, "package-lock.json")
	for i := 0; i < len(files); i += 2 {
		write(t, files[i+1], dir, files[i])
	}
	return dir
}

// copyApp returns a temp copy of the app of a fixture.
func copyApp(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	copyDir(t, fixture(t, name), dir)
	return dir
}

// unusedMinilib returns a copy of app-mit whose source no longer requires the package.
func unusedMinilib(t *testing.T) string {
	t.Helper()
	dir := copyApp(t, "npm/app-mit/app")
	write(t, "exports.title = (s) => s;\n", dir, "src", "title.js")
	return dir
}

func dependency(t *testing.T, res *ScanResult, module, version string) *Dependency {
	t.Helper()
	for _, d := range res.Dependencies {
		if d.Module == module && (version == "" || d.Version == version) {
			return d
		}
	}
	t.Fatalf("no record for %s %s", module, version)
	return nil
}

func TestNpmScanAppMit(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-mit/app"))
	d := one(t, res)
	equal(t, "ecosystem", res.Ecosystem, "npm")
	equal(t, "app_module", res.AppModule, "app")
	equal(t, "module", d.Module, "minilib")
	equal(t, "version", d.Version, "1.0.0")
	equal(t, "direct, used, test_only", []bool{d.Direct, d.Used, d.TestOnly}, []bool{true, true, false})
	equal(t, "packages", d.Packages, []string{"minilib"})
	equal(t, "symbols", d.Symbols, []string{"minilib.slugify", "minilib.truncate"})
	equal(t, "only_needed_by_this", d.OnlyNeededByThis, []string{})
}

func TestNpmScanTS(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-ts/app"))
	d := one(t, res)
	equal(t, "module", d.Module, "@example/strkit")
	equal(t, "packages", d.Packages, []string{"@example/strkit/slug"})
	equal(t, "symbols", d.Symbols, []string{"@example/strkit/slug.slugify"})
}

func TestNpmScanTransitive(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-transitive/app"))
	top, base := dependency(t, res, "toplib", ""), dependency(t, res, "baselib", "")
	equal(t, "toplib direct", top.Direct, true)
	equal(t, "toplib only_needed_by_this", top.OnlyNeededByThis, []string{"baselib"})
	equal(t, "baselib direct, used", []bool{base.Direct, base.Used}, []bool{false, true})
	equal(t, "baselib packages", base.Packages, []string{})
}

func TestNpmScanDevTool(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-dev/app"))
	d := one(t, res)
	equal(t, "test_only, used", []bool{d.TestOnly, d.Used}, []bool{true, true})
	equal(t, "symbols", d.Symbols, []string{})
}

func TestNpmScanUnused(t *testing.T) {
	res, _ := scanDir(t, unusedMinilib(t))
	equal(t, "used", one(t, res).Used, false)
}

func TestNpmScanUsedByConfig(t *testing.T) {
	dir := unusedMinilib(t)
	write(t, `{"plugins": ["minilib"]}`, dir, ".toolrc")
	res, _ := scanDir(t, dir)
	equal(t, "used", one(t, res).Used, true)
}

func TestNpmScanTypesPackage(t *testing.T) {
	dir := npmProjectDir(t, `"": {}, "node_modules/x": {}, "node_modules/@types/x": {}, "node_modules/@types/y": {}`,
		"a.ts", "import 'x'", "node_modules/x/index.js", "", "node_modules/@types/x/index.d.ts", "", "node_modules/@types/y/index.d.ts", "")
	res, _ := scanDir(t, dir)
	equal(t, "@types/x used", dependency(t, res, "@types/x", "").Used, true)
	equal(t, "@types/y used", dependency(t, res, "@types/y", "").Used, false)
}

func TestNpmScanNoDependencies(t *testing.T) {
	_, text := scanDir(t, fixture(t, "npm/app-fixed/app"))
	contains(t, text, `"dependencies": []`)
}

func TestNpmScanNoLockfile(t *testing.T) {
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", projectDir(t, "package.json"))
	contains(t, errOut, "package-lock.json")
}

func TestNpmScanLockfileV1(t *testing.T) {
	dir := projectDir(t, "package.json")
	write(t, `{"lockfileVersion": 1, "dependencies": {}}`, dir, "package-lock.json")
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", dir)
	contains(t, errOut, "version 1 is not supported")
}

func TestNpmNestedResolution(t *testing.T) {
	dir := npmProjectDir(t, `"": {"dependencies": {"a": "1", "b": "1"}},
		"node_modules/a": {"version": "1.0.0", "dependencies": {"b": "2"}},
		"node_modules/a/node_modules/b": {"version": "2.0.0"},
		"node_modules/b": {"version": "1.0.0"}`,
		"node_modules/a/index.js", "", "node_modules/b/index.js", "", "node_modules/a/node_modules/b/index.js", "")
	p, err := loadNpm(dir)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "what a needs", p.resolve("node_modules/a", "b").entry.Version, "2.0.0")
	res, _ := scanDir(t, dir)
	equal(t, "b 1.0.0 direct", dependency(t, res, "b", "1.0.0").Direct, true)
	equal(t, "b 2.0.0 direct", dependency(t, res, "b", "2.0.0").Direct, false)
}

const npmWorkspace = `"": {"workspaces": ["packages/*"]},
	"node_modules/local": {"resolved": "packages/local", "link": true},
	"packages/local": {"version": "1.0.0", "devDependencies": {"x": "1"}},
	"packages/local/node_modules/x": {"version": "2.0.0"}, "node_modules/x": {"version": "1.0.0"}`

func TestNpmWorkspaceIsNotThirdParty(t *testing.T) {
	dir := npmProjectDir(t, npmWorkspace, "packages/local/index.js", "require('x')",
		"node_modules/x/index.js", "", "packages/local/node_modules/x/index.js", "")
	res, _ := scanDir(t, dir)
	equal(t, "number of records", len(res.Dependencies), 2)
	equal(t, "x 2.0.0 used", dependency(t, res, "x", "2.0.0").Used, true)
	equal(t, "x 1.0.0 used", dependency(t, res, "x", "1.0.0").Used, false)
}

// guardOf runs the guard on dir with the given kept packages of one ecosystem.
func guardOf(t *testing.T, wantCode int, ecosystem, dir string, kept ...string) *CheckResult {
	t.Helper()
	items := ""
	for i, m := range kept {
		if i > 0 {
			items += ","
		}
		items += `{"ecosystem": "` + ecosystem + `", "module": "` + m + `", "reason": "test"}`
	}
	manifest := manifestFile(t, `{"version": 1, "kept": [`+items+`], "entries": []}`)
	res, _ := check(t, wantCode, "--ecosystem", ecosystem, "--offline", "--manifest", manifest, "--dir", dir)
	return res
}

func TestNpmGuard(t *testing.T) {
	dir := fixture(t, "npm/app-transitive/app")
	equal(t, "nothing kept", guardOf(t, 1, "npm", dir).Unlisted, []string{"baselib", "toplib"})
	equal(t, "toplib kept", guardOf(t, 0, "npm", dir, "toplib").Unlisted, []string{})
	equal(t, "baselib kept", guardOf(t, 1, "npm", dir, "baselib").Unlisted, []string{"toplib"})
}

// The guard works before anything is installed.
func TestNpmGuardNotInstalled(t *testing.T) {
	dir := npmProjectDir(t, `"": {"devDependencies": {"a": "1"}}, "node_modules/a": {"version": "1.0.0"}`)
	equal(t, "unlisted", guardOf(t, 1, "npm", dir).Unlisted, []string{"a"})
}

func TestNpmGuardKeptUnused(t *testing.T) {
	equal(t, "kept_unused", guardOf(t, 0, "npm", fixture(t, "npm/app-fixed/app"), "ghost").KeptUnused, []string{"ghost"})
}

func TestNpmOrigin(t *testing.T) {
	originOf, err := originNpm(npmProjectDir(t, `"": {},
		"node_modules/public": {"resolved": "https://registry.npmjs.org/public/-/public-1.0.0.tgz"},
		"node_modules/corp": {"resolved": "https://npm.corp.example/corp-1.0.0.tgz"},
		"node_modules/git": {"resolved": "git+ssh://git@example.com/x.git#abc"},
		"node_modules/linked": {"resolved": "../lib", "link": true}, "../lib": {"version": "1.0.0"},
		"node_modules/unknown": {},
		"node_modules/public/node_modules/both": {"resolved": "https://registry.npmjs.org/both/-/both-1.0.0.tgz"},
		"node_modules/both": {}`), "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]origin{
		"public": public, "corp": private, "git": private, "linked": private, "unknown": private, "both": private, "gone": unknownOrigin,
	} {
		equal(t, name, originOf(name), want)
	}
}

func TestNpmScanDeterministic(t *testing.T) {
	dir := fixture(t, "npm/app-transitive/app")
	_, a := scanDir(t, dir)
	_, b := scanDir(t, dir)
	equal(t, "second run", b, a)
}

func TestNpmLinkOutsideIsThirdParty(t *testing.T) {
	dir := npmProjectDir(t, `"": {"dependencies": {"lib": "file:../lib"}},
		"node_modules/lib": {"resolved": "../lib", "link": true}, "../lib": {"version": "1.2.0"}`)
	p, err := loadNpm(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := p.resolve("", "lib")
	equal(t, "name, version", []string{n.name, n.entry.Version}, []string{"lib", "1.2.0"})
	equal(t, "folder", filepath.ToSlash(n.key), "../lib")
}

func TestNpmOptionalDependencyAbsent(t *testing.T) {
	res, _ := scanDir(t, npmProjectDir(t, `"": {"dependencies": {"a": "1"}},
		"node_modules/a": {"version": "1.0.0", "optionalDependencies": {"gone": "1"}}`, "node_modules/a/index.js", ""))
	equal(t, "module", one(t, res).Module, "a")
}

func TestNpmAlias(t *testing.T) {
	dir := npmProjectDir(t, `"": {"dependencies": {"nice": "npm:real@1"}},
		"node_modules/nice": {"name": "real", "version": "1.0.0", "resolved": "https://npm.corp.example/real-1.0.0.tgz"}`,
		"app.js", "require('nice')", "node_modules/nice/index.js", "")
	res, _ := scanDir(t, dir)
	d := one(t, res)
	equal(t, "module, used", []any{d.Module, d.Used}, []any{"real", true})
	equal(t, "packages", d.Packages, []string{"nice"})
	equal(t, "alias kept", guardOf(t, 1, "npm", dir, "nice").Unlisted, []string{"real"})
	equal(t, "real name kept", guardOf(t, 0, "npm", dir, "real").Unlisted, []string{})
	originOf, err := originNpm(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "origin", originOf("real"), private)
}
