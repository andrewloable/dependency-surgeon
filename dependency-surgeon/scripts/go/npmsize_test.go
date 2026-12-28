package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// linesOf adds up the lines of files of a fixture.
func linesOf(t *testing.T, dir string, files ...string) int {
	t.Helper()
	n := 0
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(fixture(t, dir), filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		n += countLines(data)
	}
	return n
}

// scanPackage scans an app that imports the package name, which has the given files (names and
// contents in turn), and returns its record.
func scanPackage(t *testing.T, name string, files ...string) *Dependency {
	t.Helper()
	for i := 0; i < len(files); i += 2 {
		files[i] = "node_modules/" + name + "/" + files[i]
	}
	files = append(files, "src/app.js", "require('"+name+"')")
	res, _ := scanDir(t, npmProjectDir(t, `"": {"dependencies": {"`+name+`": "1"}}, "node_modules/`+name+`": {"version": "1.0.0"}`, files...))
	return one(t, res)
}

func scanFlags(t *testing.T, app string) []string {
	t.Helper()
	res, _ := scanDir(t, fixture(t, app))
	return one(t, res).Flags
}

func TestNpmLinesAppMit(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-mit/app"))
	d := one(t, res)
	want := linesOf(t, "npm/app-mit/app/node_modules/minilib", "index.js", "lib/text.js", "lib/pad.js")
	equal(t, "lines_total", d.LinesTotal, want)
	equal(t, "lines_reachable", *d.LinesReachable, want)
	equal(t, "reachability", res.Reachability, "files")
}

func TestNpmReachableSubpath(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-ts/app"))
	d := one(t, res)
	equal(t, "lines_reachable", *d.LinesReachable, linesOf(t, "npm/app-ts/app/node_modules/@example/strkit/dist", "slug.js", "chars.js"))
	equal(t, "less than everything", *d.LinesReachable < d.LinesTotal, true)
}

func TestNpmExportsShapes(t *testing.T) {
	for _, tt := range []struct{ packageJSON, want string }{
		{`{"exports": "./a.mjs"}`, "a.mjs"},
		{`{"exports": {".": "./a.mjs", "./b": "./b.cjs"}}`, "a.mjs"},
		{`{"exports": {"import": {"default": "./a.mjs"}, "require": "./b.cjs"}}`, "a.mjs"},
		{`{"exports": {".": {"import": {"default": "./a.mjs"}, "require": "./b.cjs"}}}`, "a.mjs"},
		{`{"exports": {".": {"types": "./index.d.ts"}}}`, "a.mjs b.cjs index.js"},
		{`{"exports": {"./b": "./b.cjs"}}`, "a.mjs b.cjs index.js"},
		{`{"main": "b"}`, "b.cjs"},
		{`{"main": "../outside"}`, "a.mjs b.cjs index.js"},
		{`{}`, "index.js"},
	} {
		dir := t.TempDir()
		write(t, tt.packageJSON, dir, "package.json")
		for _, f := range []string{"a.mjs", "b.cjs", "index.js"} {
			write(t, "1\n", dir, f)
		}
		p, err := loadNpmPackage(dir)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, tt.packageJSON, strings.Join(sortedKeys(p.reachable([]string{"x"}, false)), " "), tt.want)
	}
}

// When one import cannot be followed, everything counts as reachable.
func TestNpmReachableUnresolvedImport(t *testing.T) {
	d := scanPackage(t, "x", "index.js", "require('./gone')\n", "other.js", "1\n")
	equal(t, "lines_reachable", *d.LinesReachable, 2)
}

// A package that another package needs as well is reachable as a whole.
func TestNpmReachableNeededByOther(t *testing.T) {
	res, _ := scanDir(t, npmProjectDir(t, `"": {}, "node_modules/x": {}, "node_modules/y": {"dependencies": {"x": "1"}}`,
		"app.js", "require('x/a'); require('y')", "node_modules/y/index.js", "require('x')\n",
		"node_modules/x/a.js", "1\n", "node_modules/x/index.js", "1\n"))
	equal(t, "lines_reachable", *dependency(t, res, "x", "").LinesReachable, 2)
}

func TestNpmFlagsClean(t *testing.T) {
	equal(t, "flags", scanFlags(t, "npm/app-mit/app"), []string{})
}

func TestNpmFlagsScripts(t *testing.T) {
	equal(t, "flags", scanFlags(t, "npm/app-scripts/app"), []string{"install_scripts", "native"})
}

func TestNpmFlagsDynamic(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-dynamic/app"))
	d := one(t, res)
	equal(t, "flags", d.Flags, []string{"dynamic_require"})
	equal(t, "lines_reachable", *d.LinesReachable, d.LinesTotal)
}

func TestNpmFlagsSuspicious(t *testing.T) {
	equal(t, "flags", scanFlags(t, "npm/app-suspicious/app"), []string{"env", "net"})
}

func TestNpmFlagsDevTool(t *testing.T) {
	equal(t, "flags", scanFlags(t, "npm/app-dev/app"), []string{"bin"})
}

func TestNpmFileFlags(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		want      []string
	}{
		{"a.js", "eval('1')", []string{"eval"}},
		{"a.js", "new Function('return 1')", []string{"eval"}},
		{"a.js", "import vm from 'node:vm'", []string{"eval"}},
		{"a.js", "require('child_process')", []string{"exec"}},
		{"a.js", "import { readFile } from 'fs/promises'", []string{"fs"}},
		{"a.js", "WebAssembly.compile(x)", []string{"wasm"}},
		{"a.js", "fetch(url)", []string{"net"}},
		{"a.js", "// fetch(url)\nprefetch(url); function f(a) {}", []string{}},
		{"a.min.js", "1", []string{"minified"}},
		{"a.js", strings.Repeat("a;", 200), []string{"minified"}},
		{"a.js", "import(`./${x}`)", []string{"dynamic_require"}},
	} {
		equal(t, tt.src[:min(len(tt.src), 40)], jsFileFlags(tt.name, []byte(tt.src)), tt.want)
	}
}

func TestNpmTypesOnly(t *testing.T) {
	equal(t, "@types/x", scanPackage(t, "@types/x", "index.d.ts", "").Flags, []string{"types_only"})
	equal(t, "x", scanPackage(t, "x", "index.d.ts", "").Flags, []string{"types_only"})
}

func TestNpmLicenseAppMit(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-mit/app"))
	equal(t, "license", one(t, res).License, License{[]string{"LICENSE"}, []string{}, "MIT", "permissive", []string{"MIT"}})
}

func TestNpmLicenseGPL(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "npm/app-gpl/app"))
	l := one(t, res).License
	equal(t, "license", []string{l.SPDX, l.Category}, []string{"GPL-3.0-only", "ask"})
}

func TestNpmLicenseMismatch(t *testing.T) {
	l := scanPackage(t, "x", "package.json", `{"license": "MIT"}`, "LICENSE", "GNU GENERAL PUBLIC LICENSE\nVersion 3, 29 June 2007\n").License
	equal(t, "license", []string{l.SPDX, l.Category}, []string{"multiple", "ask"})
}

func TestNpmLicenseNone(t *testing.T) {
	l := scanPackage(t, "x", "package.json", `{}`).License
	equal(t, "license", []string{l.SPDX, l.Category}, []string{"none", "ask"})
}

func TestNpmLicenseOldFields(t *testing.T) {
	for field, want := range map[string]string{
		`"license": {"type": "MIT"}`:                    "MIT",
		`"licenses": [{"type": "MIT"}, {"type": "X"}]`:  "MIT OR X",
		`"license": "UNLICENSED"`:                       "UNLICENSED",
		`"main": 5, "license": "ISC", "gypfile": "yes"`: "ISC",
	} {
		equal(t, field, scanPackage(t, "x", "package.json", "{"+field+"}").License.SPDX, want)
	}
}

func npmAdvisory(t *testing.T, app string) Advisory {
	t.Helper()
	res, _ := scanWith(t, app, "--osv-dir", fixture(t, "npm/app-vulnerable/osv"))
	d := one(t, res)
	if len(d.Advisories) != 1 {
		t.Fatalf("got %d advisories, want 1", len(d.Advisories))
	}
	return d.Advisories[0]
}

func TestNpmAdvisoryUsed(t *testing.T) {
	a := npmAdvisory(t, fixture(t, "npm/app-vulnerable/app"))
	equal(t, "advisory", []string{a.ID, a.Fixed, a.Status}, []string{"GHSA-0000-0000-0001", "1.0.1", "affected"})
}

func TestNpmAdvisoryUnused(t *testing.T) {
	dir := copyApp(t, "npm/app-vulnerable/app")
	write(t, "exports.limit = Number;\n", dir, "src", "limit.js")
	equal(t, "status", npmAdvisory(t, dir).Status, "check_by_hand")
}

func TestNpmAdvisoryPrivateNotQueried(t *testing.T) {
	dir := copyApp(t, "npm/app-mit/app")
	lock, err := os.ReadFile(filepath.Join(dir, "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, strings.Replace(string(lock), "https://registry.npmjs.org/minilib/-/", "https://npm.corp.example/", 1), dir, "package-lock.json")
	seen := osvServer(t, "{}")
	_, text := scanWith(t, dir)
	contains(t, text, `"advisories": null`)
	equal(t, "requests", len(*seen), 0)
}

func TestNpmAdvisoryRequestNamesNpm(t *testing.T) {
	seen := osvServer(t, "{}")
	scanWith(t, fixture(t, "npm/app-mit/app"))
	equal(t, "requests", *seen, []map[string]any{{
		"package": map[string]any{"name": "minilib", "ecosystem": "npm"}, "version": "1.0.0",
	}})
}

func TestGoAdvisoryWithoutSymbolsUnchanged(t *testing.T) {
	wantStatus(t, "app-mit/app", minilibAdvisory(t, ""), "check_by_hand")
}

func TestNpmScanNotInstalled(t *testing.T) {
	res, _ := scanDir(t, npmProjectDir(t, `"": {"optionalDependencies": {"x": "1"}}, "node_modules/x": {"version": "1.0.0"}`))
	d := one(t, res)
	equal(t, "license, lines", []any{d.License.SPDX, d.LinesTotal}, []any{"unknown", 0})
}

func TestNpmFlagsEveryCondition(t *testing.T) {
	d := scanPackage(t, "x", "package.json", `{"exports": {"import": "./a.mjs", "require": "./b.cjs", "types": "./gone.d.ts"}}`,
		"a.mjs", "1\n", "b.cjs", "eval(x)\n2\n")
	equal(t, "flags", d.Flags, []string{"eval"})
	equal(t, "lines", *d.LinesReachable, 1)
	d = scanPackage(t, "x", "package.json", `{"main": "a.js", "module": "b.js"}`, "a.js", "1\n", "b.js", "eval(x)\n")
	equal(t, "module field", d.Flags, []string{"eval"})
}

func TestNpmReachableOwnNames(t *testing.T) {
	for _, spec := range []string{"#inner", "x/inner"} {
		d := scanPackage(t, "x", "package.json", `{"name": "x"}`, "index.js", "require('"+spec+"')\n", "inner.js", "eval(x)\n")
		equal(t, spec, d.Flags, []string{"eval"})
	}
}

func TestNpmFlagsUnclearSlash(t *testing.T) {
	for _, src := range []string{"if (a) /[/*]/.test(b); eval(c) /* */\n", "else /[/*]/.test(b); eval(c) /* */\n"} {
		equal(t, src, jsFileFlags("a.js", []byte(src)), []string{"eval"})
	}
	for _, before := range []string{"i++", "i--", "of", "await", "yield", "x!", "x[0]!"} {
		src := before + ` / 2; s = "/ //"; eval(c)`
		equal(t, src, jsFileFlags("a.ts", []byte(src+"\n")), []string{"eval"})
	}
	equal(t, "comment", jsFileFlags("a.js", []byte("a / b // eval(c)\n")), []string{})
}

func TestNpmFlagsBrowserReplacements(t *testing.T) {
	for _, field := range []string{`"browser": {"./index.js": "./web.js"}`, `"browser": "web.js"`, `"module": "web.js"`} {
		d := scanPackage(t, "two", "package.json", `{"name": "two", `+field+`}`, "index.js", "exports.a = 1", "web.js", "eval(name)")
		equal(t, field, d.Flags, []string{"eval"})
	}
}
