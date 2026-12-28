package main

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join("..", "..", "..", "testdata", filepath.FromSlash(name))
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil {
			write(t, string(data), dst, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, content string, path ...string) {
	t.Helper()
	file := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, path ...string) {
	t.Helper()
	if err := os.Remove(filepath.Join(path...)); err != nil {
		t.Fatal(err)
	}
}

// surgeon runs a command, checks its exit code and returns both outputs.
func surgeon(t *testing.T, wantCode int, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run(args, &out, &errOut); code != wantCode {
		t.Fatalf("surgeon %v returned %d, want %d\nstdout: %s\nstderr: %s", args, code, wantCode, &out, &errOut)
	}
	return out.String(), errOut.String()
}

// scanDir runs "surgeon scan --offline" and returns the decoded result and the JSON text.
func scanDir(t *testing.T, dir string) (*ScanResult, string) {
	t.Helper()
	return scanWith(t, dir, "--offline")
}

// scanWith runs "surgeon scan" with the given flags. Without --offline or --osv-dir the test
// must have pointed osvBaseURL at a local server.
func scanWith(t *testing.T, dir string, flags ...string) (*ScanResult, string) {
	t.Helper()
	text, _ := surgeon(t, 0, append([]string{"scan", "--dir", dir}, flags...)...)
	res := new(ScanResult)
	if err := json.Unmarshal([]byte(text), res); err != nil {
		t.Fatal(err)
	}
	return res, text
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func contains(t *testing.T, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("%q is missing in this output\n%s", want, text)
	}
}

func one(t *testing.T, res *ScanResult) *Dependency {
	t.Helper()
	if len(res.Dependencies) != 1 {
		t.Fatalf("got %d dependencies, want 1", len(res.Dependencies))
	}
	return res.Dependencies[0]
}

func TestScanAppMIT(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "app-mit/app"))
	equal(t, "ecosystem", res.Ecosystem, "go")
	equal(t, "app_module", res.AppModule, "example.com/app")
	d := one(t, res)
	equal(t, "module", d.Module, "example.com/minilib")
	equal(t, "version", d.Version, "v1.0.0")
	equal(t, "direct", d.Direct, true)
	equal(t, "used", d.Used, true)
	equal(t, "test_only", d.TestOnly, false)
	equal(t, "packages", d.Packages, []string{"example.com/minilib"})
	equal(t, "packages_in_build", d.PackagesInBuild, []string{"example.com/minilib"})
	equal(t, "symbols", d.Symbols, []string{"example.com/minilib.Slugify", "example.com/minilib.Truncate"})
	equal(t, "only_needed_by_this", d.OnlyNeededByThis, []string{})
}

func TestScanTransitive(t *testing.T) {
	res, _ := scanDir(t, fixture(t, "app-transitive/app"))
	if len(res.Dependencies) != 2 {
		t.Fatalf("got %d dependencies, want 2", len(res.Dependencies))
	}
	base, top := res.Dependencies[0], res.Dependencies[1]
	equal(t, "top module", top.Module, "example.com/toplib")
	equal(t, "top direct", top.Direct, true)
	equal(t, "top only_needed_by_this", top.OnlyNeededByThis, []string{"example.com/baselib"})
	equal(t, "top symbols", top.Symbols, []string{"example.com/toplib.Greet"})
	equal(t, "base module", base.Module, "example.com/baselib")
	equal(t, "base direct", base.Direct, false)
	equal(t, "base used", base.Used, true)
	equal(t, "base packages", base.Packages, []string{})
	equal(t, "base packages_in_build", base.PackagesInBuild, []string{"example.com/baselib"})
	equal(t, "base symbols", base.Symbols, []string{})
}

func TestScanNoDependencies(t *testing.T) {
	_, text := scanDir(t, fixture(t, "app-fixed/app"))
	contains(t, text, `"dependencies": []`)
}

func TestScanUnusedModule(t *testing.T) {
	tmp := t.TempDir()
	copyDir(t, fixture(t, "app-mit"), tmp)
	remove(t, tmp, "app", "title.go")
	remove(t, tmp, "app", "title_test.go")
	write(t, "package main\n\nfunc main() {}\n", tmp, "app", "main.go")
	res, _ := scanDir(t, filepath.Join(tmp, "app"))
	d := one(t, res)
	equal(t, "used", d.Used, false)
	equal(t, "test_only", d.TestOnly, false)
	equal(t, "packages", d.Packages, []string{})
	equal(t, "symbols", d.Symbols, []string{})
}

func TestScanTestOnly(t *testing.T) {
	tmp := t.TempDir()
	copyDir(t, fixture(t, "app-mit"), tmp)
	write(t, "package main\n\nfunc Title(s string) string { return s }\n", tmp, "app", "title.go")
	write(t, `package main

import (
	"testing"

	"example.com/minilib"
)

func TestTitle(t *testing.T) { _ = minilib.Slugify("x") }
`, tmp, "app", "title_test.go")
	res, _ := scanDir(t, filepath.Join(tmp, "app"))
	d := one(t, res)
	equal(t, "used", d.Used, true)
	equal(t, "test_only", d.TestOnly, true)
	equal(t, "packages", d.Packages, []string{"example.com/minilib"})
	equal(t, "symbols", d.Symbols, []string{"example.com/minilib.Slugify"})
}

// symbolsOf returns what fileSymbols finds in src from example.com/minilib.
func symbolsOf(t *testing.T, src string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	symbols := map[string]set{}
	fileSymbols(f, map[string]string{"example.com/minilib": "minilib"}, symbols)
	return symbols["example.com/minilib"].sorted()
}

func TestSymbolsIgnoreShadowing(t *testing.T) {
	got := symbolsOf(t, `package main

import "example.com/minilib"

func a() string { return minilib.Slugify("x") }

func b() int {
	minilib := struct{ Truncate int }{1}
	return minilib.Truncate
}
`)
	equal(t, "symbols", got, []string{"Slugify"})
}

func TestSymbolsImportForms(t *testing.T) {
	const pkg = "package main\n\n"
	equal(t, "named", symbolsOf(t, pkg+"import ml \"example.com/minilib\"\n\nvar x = ml.Slugify(\"\")\n"), []string{"Slugify"})
	equal(t, "dot", symbolsOf(t, pkg+"import . \"example.com/minilib\"\n\nvar x = Slugify(\"\")\n"), []string{"*"})
	equal(t, "blank", symbolsOf(t, pkg+"import _ \"example.com/minilib\"\n"), []string{})
}

func TestScanDeterministic(t *testing.T) {
	_, a := scanDir(t, fixture(t, "app-transitive/app"))
	_, b := scanDir(t, fixture(t, "app-transitive/app"))
	equal(t, "second run", b, a)
}

func TestRunUsage(t *testing.T) {
	_, text := surgeon(t, 2)
	for _, cmd := range []string{"scan", "unused", "symbols", "check"} {
		contains(t, text, cmd)
	}
	surgeon(t, 2, "nope")
	surgeon(t, 0, "help")
	surgeon(t, 0, "-h")
}

// A module that two libraries need belongs to neither of them.
func TestOnlyNeededByThisShared(t *testing.T) {
	tmp := t.TempDir()
	copyDir(t, fixture(t, "app-transitive"), tmp)
	write(t, "module example.com/secondlib\n\ngo 1.22\n\nrequire example.com/baselib v1.0.0\n", tmp, "secondlib", "go.mod")
	write(t, `package secondlib

import "example.com/baselib"

func Bye(name string) string { return "Bye, " + baselib.Clean(name) }
`, tmp, "secondlib", "secondlib.go")
	mod, err := os.ReadFile(filepath.Join(tmp, "app", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, string(mod)+"\nrequire example.com/secondlib v1.0.0\n\nreplace example.com/secondlib => ../secondlib\n", tmp, "app", "go.mod")
	write(t, "package main\n\nimport \"example.com/secondlib\"\n\nvar bye = secondlib.Bye(\"x\")\n", tmp, "app", "bye.go")
	res, _ := scanDir(t, filepath.Join(tmp, "app"))
	if len(res.Dependencies) != 3 {
		t.Fatalf("got %d dependencies, want 3", len(res.Dependencies))
	}
	for _, d := range res.Dependencies {
		equal(t, d.Module, d.OnlyNeededByThis, []string{})
	}
}
