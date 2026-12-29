package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// The form of a lockfile counts. One that is neither of the known ones is an error.
func TestNpmLockUnknownForm(t *testing.T) {
	for _, lock := range []string{
		`{}`, `{"lockfileVersion": 1, "modules": {"a": {}}}`, `{"lockfileVersion": 3, "packages": {}, "modules": {}}`,
		`{"lockfileVersion": 3, "packages": {"node_modules/a": {}}}`, `{"lockfileVersion": 2, "packages": {"node_modules/a": {}}, "dependencies": {"a": {}}}`,
	} {
		dir := npmProjectDir(t, "", "package-lock.json", lock)
		_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", dir)
		contains(t, errOut, "unknown form")
	}
}

func TestNpmLockFutureVersion(t *testing.T) {
	dir := copyApp(t, "npm/app-transitive/app")
	_, want := scanDir(t, dir)
	for _, version := range []string{"99", `"4.1"`} {
		data := read(t, dir, "package-lock.json")
		write(t, regexp.MustCompile(`"lockfileVersion": [^,]+`).ReplaceAllString(data, `"lockfileVersion": `+version), dir, "package-lock.json")
		_, got := scanDir(t, dir)
		equal(t, "scan with version "+version, got, want)
	}
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// sameNpmScan compares the scan of the project in dir with the one that it has with another
// lockfile.
func sameNpmScan(t *testing.T, dir, tree string) {
	t.Helper()
	_, want := scanDir(t, dir)
	unlisted := guardOf(t, 1, "npm", dir).Unlisted
	write(t, tree, dir, "package-lock.json")
	_, got := scanDir(t, dir)
	equal(t, "scan", got, want)
	equal(t, "unlisted", guardOf(t, 1, "npm", dir).Unlisted, unlisted)
}

func TestNpmLockWithoutPackages(t *testing.T) {
	sameNpmScan(t, copyApp(t, "npm/app-transitive/app"), `{"name": "app", "version": "1.0.0", "lockfileVersion": 1, "requires": true, "dependencies": {
		"baselib": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/baselib/-/baselib-1.0.0.tgz"},
		"toplib": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/toplib/-/toplib-1.0.0.tgz", "requires": {"baselib": "^1.0.0"}}}}`)

	// The same packages, one installed inside the other.
	dir := copyApp(t, "npm/app-transitive/app")
	inner := filepath.Join(dir, "node_modules", "toplib", "node_modules")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "node_modules", "baselib"), filepath.Join(inner, "baselib")); err != nil {
		t.Fatal(err)
	}
	lock := read(t, dir, "package-lock.json")
	write(t, strings.Replace(lock, `"node_modules/baselib"`, `"node_modules/toplib/node_modules/baselib"`, 1), dir, "package-lock.json")
	sameNpmScan(t, dir, `{"lockfileVersion": 1, "requires": true, "dependencies": {
		"toplib": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/toplib/-/toplib-1.0.0.tgz", "requires": {"baselib": "^1.0.0"}, "dependencies": {
			"baselib": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/baselib/-/baselib-1.0.0.tgz"}}}}}`)
}

// npmForms are the files of a project with everything that the tree form writes in its own way:
// nested packages, an alias, an archive, a git address, a folder outside, a workspace, a
// development and an optional package, peer dependencies and commands.
var npmForms = []string{
	"package.json", `{"name": "app", "scripts": {"lint": "nicecmd ."}, "workspaces": ["packages/*"],
		"dependencies": {"a": "1", "b": "1", "nice": "npm:real@1", "arch": "file:../arch.tgz", "git": "example/git", "lib": "file:../lib"},
		"devDependencies": {"dev": "1"}, "optionalDependencies": {"opt": "1", "never": "1"}}`,
	"app.js", "require('a'); require('git')",
	"node_modules/a/package.json", `{"name": "a", "version": "1.0.0", "dependencies": {"b": "2", "inner": "1"}, "optionalDependencies": {"gone": "1"}, "peerDependencies": {"peer": "1", "absent": "1"}}`,
	"node_modules/a/index.js", "", "node_modules/a/node_modules/b/index.js", "", "node_modules/a/node_modules/b/node_modules/inner/index.js", "",
	"node_modules/a/node_modules/b/package.json", `{"name": "b", "version": "2.0.0", "dependencies": {"inner": "2"}}`,
	"node_modules/a/node_modules/b/node_modules/inner/package.json", `{"name": "inner", "version": "2.0.0"}`,
	"node_modules/inner/index.js", "", "node_modules/inner/package.json", `{"name": "inner", "version": "1.0.0"}`,
	"node_modules/b/index.js", "", "node_modules/b/package.json", `{"name": "b", "version": "1.0.0"}`,
	"node_modules/peer/index.js", "", "node_modules/peer/package.json", `{"name": "peer", "version": "1.0.0"}`,
	"node_modules/nice/index.js", "", "node_modules/nice/package.json", `{"name": "real", "version": "1.0.0", "bin": {"nicecmd": "index.js"}}`,
	"node_modules/arch/index.js", "", "node_modules/arch/package.json", `{"name": "@o/arch", "version": "4.0.0"}`,
	"node_modules/git/index.js", "", "node_modules/git/package.json", `{"name": "git", "version": "5.0.0", "bin": "index.js"}`,
	"node_modules/dev/index.js", "", "node_modules/dev/package.json", `{"name": "dev", "version": "1.0.0"}`,
	"node_modules/dev/binding.gyp", "",
	"packages/local/package.json", `{"name": "@w/local", "version": "1.0.0", "dependencies": {"b": "3"}, "devDependencies": {"inner": "1"}}`,
	"packages/local/index.js", "require('b')", "packages/local/node_modules/b/index.js", "",
	"packages/local/node_modules/b/package.json", `{"name": "b", "version": "3.0.0"}`,
}

const (
	npmFormPackages = `"": {"dependencies": {"a": "1", "b": "1", "nice": "npm:real@1", "arch": "file:../arch.tgz", "git": "example/git", "lib": "file:../lib"},
			"devDependencies": {"dev": "1"}, "optionalDependencies": {"opt": "1", "never": "1"}},
		"node_modules/a": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/a/-/a-1.0.0.tgz",
			"dependencies": {"b": "2", "inner": "1"}, "optionalDependencies": {"gone": "1"}, "peerDependencies": {"peer": "1", "absent": "1"}},
		"node_modules/a/node_modules/b": {"version": "2.0.0", "dependencies": {"inner": "2"}},
		"node_modules/a/node_modules/b/node_modules/inner": {"version": "2.0.0"},
		"node_modules/inner": {"version": "1.0.0"}, "node_modules/b": {"version": "1.0.0"}, "node_modules/peer": {"version": "1.0.0", "peer": true},
		"node_modules/nice": {"name": "real", "version": "1.0.0", "bin": {"nicecmd": "index.js"}},
		"node_modules/arch": {"name": "@o/arch", "version": "4.0.0", "resolved": "file:../arch.tgz"},
		"node_modules/git": {"version": "5.0.0", "resolved": "git+ssh://git@example.com/git.git#abc", "bin": {"git": "index.js"}},
		"node_modules/dev": {"version": "1.0.0", "dev": true, "hasInstallScript": true},
		"node_modules/opt": {"version": "1.0.0", "optional": true},
		"node_modules/lib": {"resolved": "../lib", "link": true},
		"../lib": {"name": "@o/lib", "version": "3.0.0", "dependencies": {"inner": "1", "elsewhere": "1"}, "devDependencies": {"dev": "1"}},
		"node_modules/@w/local": {"resolved": "packages/local", "link": true},
		"packages/local": {"name": "@w/local", "version": "1.0.0", "dependencies": {"b": "3"}, "devDependencies": {"inner": "1"}},
		"packages/local/node_modules/b": {"version": "3.0.0"}`
	npmFormTree = `{"lockfileVersion": 1, "requires": true, "dependencies": {
		"a": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/a/-/a-1.0.0.tgz", "requires": {"b": "2", "inner": "1", "gone": "1"}, "dependencies": {
			"b": {"version": "2.0.0", "bundled": true, "requires": {"inner": "2"}, "dependencies": {"inner": {"version": "2.0.0", "bundled": true}}}}},
		"inner": {"version": "1.0.0", "resolved": false}, "b": {"version": "1.0.0"}, "peer": {"version": "1.0.0", "peer": true},
		"nice": {"version": "npm:real@1.0.0"}, "arch": {"version": "file:../arch.tgz"},
		"git": {"version": "git+ssh://git@example.com/git.git#abc", "from": "example/git"},
		"dev": {"version": "1.0.0", "dev": true}, "opt": {"version": "1.0.0", "optional": true},
		"lib": {"version": "file:../lib", "requires": {"inner": "1", "elsewhere": "1", "dev": "1"}},
		"@w/local": {"version": "file:packages/local", "requires": {"b": "3", "inner": "1"}, "dependencies": {"b": {"version": "3.0.0"}}}}}`
)

// npmFormsDir returns the project with the newer form of the lockfile.
func npmFormsDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	copyDir(t, npmProjectDir(t, npmFormPackages, npmForms...), dir)
	write(t, `{"name": "@o/lib", "version": "3.0.0", "dependencies": {"inner": "1", "elsewhere": "1"}, "devDependencies": {"dev": "1"}}`, root, "lib", "package.json")
	write(t, "", root, "lib", "index.js")
	return dir
}

func TestNpmLockTreeForms(t *testing.T) {
	dir := npmFormsDir(t)
	res, _ := scanDir(t, dir)
	equal(t, "number of records", len(res.Dependencies), 13)
	for name, version := range map[string]string{"a": "1.0.0", "inner": "2.0.0", "peer": "", "real": "", "@o/arch": "4.0.0", "git": "5.0.0", "@o/lib": "3.0.0"} {
		dependency(t, res, name, version)
	}
	sameNpmScan(t, dir, npmFormTree)
	originOf, err := originNpm(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]origin{"a": public, "git": private, "@o/arch": private, "@o/lib": private} {
		equal(t, "origin of "+name, originOf(name), want)
	}
}

// The first files of the tree form have no "requires" at all.
func TestNpmLockTreeWithoutRequires(t *testing.T) {
	dir := npmFormsDir(t)
	write(t, `{"name": "opt"}`, dir, "node_modules", "opt", "package.json")
	tree := regexp.MustCompile(`"requires": (?:true|\{[^{}]*\}),? ?`).ReplaceAllString(npmFormTree, "")
	tree = strings.ReplaceAll(tree, `, }`, `}`)
	equal(t, "requires left", strings.Contains(tree, "requires"), false)
	sameNpmScan(t, dir, tree)
	remove(t, dir, "node_modules", "inner", "package.json")
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", dir)
	contains(t, errOut, "does not say what inner needs")
}

// What the tree form does not say is an error when the packages are not there to say it.
func TestNpmLockTreeIncomplete(t *testing.T) {
	project := func(app, tree string, files ...string) string {
		return npmProjectDir(t, "", append([]string{"package.json", app, "package-lock.json",
			`{"lockfileVersion": 1, "requires": true, "dependencies": {` + tree + `}}`}, files...)...)
	}
	fails := func(dir, want string) {
		t.Helper()
		_, _, err := guardNpm(dir, "", nil)
		if err == nil {
			t.Fatalf("no error, want %q", want)
		}
		contains(t, err.Error(), want)
	}
	needsA := `{"dependencies": {"a": "1"}}`
	dir := project(needsA, `"a": {"version": "1.0.0", "requires": {"b": "1"}}, "b": {"version": "1.0.0"}`)
	equal(t, "the guard needs no node_modules", guardOf(t, 1, "npm", dir).Unlisted, []string{"a", "b"})
	equal(t, "a kept", guardOf(t, 0, "npm", dir, "a").Unlisted, []string{})
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", dir)
	contains(t, errOut, "a is not installed")

	dir = project(needsA, `"a": {"version": "npm:@o/real@1.0.0"}`)
	equal(t, "alias, not installed", guardOf(t, 1, "npm", dir).Unlisted, []string{"@o/real"})

	dir = project(needsA, `"a": {"version": "1.0.0"}, "p": {"version": "1.0.0", "peer": true}`)
	fails(dir, "does not say what needs p")
	write(t, `{"name": "a", "peerDependencies": {"p": "1"}}`, dir, "node_modules", "a", "package.json")
	equal(t, "installed", guardOf(t, 1, "npm", dir).Unlisted, []string{"a", "p"})

	fails(project(needsA, `"b": {"version": "1.0.0"}`), "does not have a, which package.json")
	fails(project(needsA, `"a": {"version": "1.0.0", "requires": {"b": "1"}}`,
		"node_modules/a/package.json", `{"dependencies": {"b": "1"}}`), "does not have b, which node_modules/a")
	fails(project(needsA, `"a": null`), "nothing is known about a")
	fails(project(needsA, `"a": {"version": "file:a"}`), "a/package.json")
}

// An app without dependencies has a lockfile without either list.
func TestNpmLockWithoutDependencies(t *testing.T) {
	for _, lock := range []string{
		`{"name": "app", "version": "1.0.0", "lockfileVersion": 1}`, `{"lockfileVersion": 1, "dependencies": {}}`, `{"lockfileVersion": 3, "requires": true, "packages": {}}`,
	} {
		dir := npmProjectDir(t, "", "package-lock.json", lock)
		equal(t, "number of records", len(first(scanDir(t, dir)).Dependencies), 0)
		write(t, `{"devDependencies": {"a": "1"}}`, dir, "package.json")
		_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", dir)
		contains(t, errOut, "does not have a, which package.json")
	}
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
