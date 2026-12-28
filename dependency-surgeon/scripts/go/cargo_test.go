package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func needCargo(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("cargo is not installed")
	}
}

func fakeMetadata(t *testing.T, f func(dir string) ([]byte, error)) {
	t.Helper()
	old := runCargoMetadata
	runCargoMetadata = f
	t.Cleanup(func() { runCargoMetadata = old })
}

// cargoProject writes a project with the given blocks of Cargo.lock.
func cargoProject(t *testing.T, blocks ...string) string {
	t.Helper()
	return tree(t, "Cargo.toml", "", "Cargo.lock", "version = 4\n\n[[package]]\n"+strings.Join(blocks, "\n[[package]]\n"))
}

func scanCargoFixture(t *testing.T, name string) (*ScanResult, string) {
	t.Helper()
	needCargo(t)
	return scanDir(t, fixture(t, "cargo/"+name+"/app"))
}

const fromRegistry = "source = \"" + cratesIO + "\"\n"

func TestParseCargoLock(t *testing.T) {
	git := "git+https://example.com/g.git"
	for _, end := range []string{"\n", "\r\n"} {
		dir := cargoProject(t, "name = \"app\"\nversion = \"0.1.0\"\ndependencies = [\n \"one\",\n \"two 2.0.0\",\n \"three 1.0.0 ("+git+")\",\n]\n",
			"name = \"one\"\nversion = \"1.0.0\"\n"+fromRegistry+"dependencies = [\"two 1.0.0\"]\n",
			"name = \"two\"\nversion = \"1.0.0\"\n"+fromRegistry, "name = \"two\"\nversion = \"2.0.0\"\n"+fromRegistry,
			"name = \"three\"\nversion = \"1.0.0\"\n"+fromRegistry, "name = \"three\"\nversion = \"1.0.0\"\nsource = \""+git+"#0123\"\n")
		file := filepath.Join(dir, "Cargo.lock")
		write(t, strings.ReplaceAll(readFile(t, file), "\n", end), file)
		crates, err := loadCargoLock(dir)
		if err != nil {
			t.Fatal(err)
		}
		edges := []string{}
		for _, c := range crates {
			for _, n := range c.needs {
				edges = append(edges, c.name+" "+c.version+" > "+n.name+" "+n.version+" "+strings.TrimPrefix(n.source, "registry+https://github.com/rust-lang/"))
			}
		}
		equal(t, "edges", edges, []string{"app 0.1.0 > one 1.0.0 crates.io-index", "app 0.1.0 > two 2.0.0 crates.io-index",
			"app 0.1.0 > three 1.0.0 git+https://example.com/g.git#0123", "one 1.0.0 > two 1.0.0 crates.io-index"})
		equal(t, "source of the app", crates[0].source, "")
	}
}

func TestCargoLockMissing(t *testing.T) {
	_, errOut := surgeon(t, 2, "check", "--offline", "--dir", projectDir(t, "Cargo.toml"), "--manifest",
		manifestFile(t, `{"version": 1, "kept": [], "entries": []}`))
	contains(t, errOut, "Cargo.lock")
}

func TestCargoGuard(t *testing.T) {
	fakeMetadata(t, func(string) ([]byte, error) {
		t.Error("the guard ran cargo")
		return nil, errors.New("no")
	})
	dir := fixture(t, "cargo/app-transitive/app")
	equal(t, "nothing kept", guardOf(t, 1, "cargo", dir).Unlisted, []string{"baselib", "toplib"})
	equal(t, "toplib kept", guardOf(t, 0, "cargo", dir, "toplib").Unlisted, []string{})
	equal(t, "baselib kept", guardOf(t, 1, "cargo", dir, "baselib").Unlisted, []string{"toplib"})
	equal(t, "ghost kept", guardOf(t, 1, "cargo", dir, "ghost").KeptUnused, []string{"ghost"})
}

func TestCargoGuardPathCrateIsOurs(t *testing.T) {
	dir := cargoProject(t, "name = \"app\"\nversion = \"0.1.0\"\ndependencies = [\n \"mine\",\n]\n", "name = \"mine\"\nversion = \"0.1.0\"\n")
	equal(t, "unlisted", guardOf(t, 0, "cargo", dir).Unlisted, []string{})
}

func TestCargoOrigin(t *testing.T) {
	dir := cargoProject(t, "name = \"public\"\nversion = \"1.0.0\"\n"+fromRegistry,
		"name = \"git\"\nversion = \"1.0.0\"\nsource = \"git+https://example.com/x#1\"\n",
		"name = \"corp\"\nversion = \"1.0.0\"\nsource = \"registry+https://crates.corp.example/index\"\n",
		"name = \"both\"\nversion = \"1.0.0\"\n"+fromRegistry, "name = \"both\"\nversion = \"2.0.0\"\n", "name = \"mine\"\nversion = \"1.0.0\"\n")
	originOf, err := originCargo(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]origin{
		"public": public, "git": private, "corp": private, "both": public, "mine": unknownOrigin, "gone": unknownOrigin,
	} {
		equal(t, name, originOf(name), want)
	}
}

func TestCargoScanAppMit(t *testing.T) {
	res, _ := scanCargoFixture(t, "app-mit")
	d := one(t, res)
	equal(t, "ecosystem, app", []string{res.Ecosystem, res.AppModule, res.Reachability}, []string{"cargo", "app", "none"})
	equal(t, "module", []string{d.Module, d.Version}, []string{"minilib", "1.0.0"})
	equal(t, "direct, used, test_only", []bool{d.Direct, d.Used, d.TestOnly}, []bool{true, true, false})
	equal(t, "packages", d.Packages, []string{"minilib"})
	equal(t, "symbols", d.Symbols, []string{"minilib::slugify", "minilib::truncate"})
	equal(t, "dir", strings.HasSuffix(filepath.ToSlash(d.Dir), "vendor/minilib"), true)
}

func TestCargoScanTransitive(t *testing.T) {
	res, _ := scanCargoFixture(t, "app-transitive")
	top, base := dependency(t, res, "toplib", ""), dependency(t, res, "baselib", "")
	equal(t, "toplib", []any{top.Direct, top.OnlyNeededByThis}, []any{true, []string{"baselib"}})
	equal(t, "baselib", []any{base.Direct, base.Used, base.Symbols}, []any{false, true, []string{}})
}

func TestCargoScanProcMacro(t *testing.T) {
	res, _ := scanCargoFixture(t, "app-proc-macro")
	equal(t, "symbols", one(t, res).Symbols, []string{"derivekit::Hello"})
}

func TestCargoScanNoDependencies(t *testing.T) {
	_, text := scanCargoFixture(t, "app-fixed")
	contains(t, text, `"dependencies": []`)
}

func TestCargoScanDeterministic(t *testing.T) {
	_, a := scanCargoFixture(t, "app-transitive")
	_, b := scanCargoFixture(t, "app-transitive")
	equal(t, "second run", b, a)
}

func TestCargoMetadataMissing(t *testing.T) {
	fakeMetadata(t, func(string) ([]byte, error) { return nil, errors.New("metadata went wrong") })
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", projectDir(t, "Cargo.toml"))
	contains(t, errOut, "metadata went wrong")
}

// A workspace: a renamed dependency, one for tests only, one of a build script, one that
// nothing uses, and a path crate that the root package needs.
func TestCargoScanKinds(t *testing.T) {
	needCargo(t)
	dir := t.TempDir()
	copyDir(t, fixture(t, "cargo/app-transitive/app"), dir)
	for _, name := range []string{"dev", "script", "idle"} {
		write(t, "[package]\nname = \""+name+"lib\"\nversion = \"1.0.0\"\nedition = \"2021\"\n", dir, "vendor", name+"lib", "Cargo.toml")
		write(t, "pub fn f() {}\n", dir, "vendor", name+"lib", "src", "lib.rs")
		write(t, `{"files":{},"package":null}`, dir, "vendor", name+"lib", ".cargo-checksum.json")
	}
	write(t, `[package]
name = "app"
version = "0.1.0"
edition = "2021"
[dependencies]
top = { package = "toplib", version = "1.0.0" }
idlelib = "1.0.0"
part = { path = "part" }
[dev-dependencies]
devlib = "1.0.0"
[build-dependencies]
scriptlib = "1.0.0"
`, dir, "Cargo.toml")
	write(t, "pub fn hi() -> String { top::greet(\"a\") }\n#[cfg(test)]\nmod tests { fn t() { devlib::f(); } }\n", dir, "src", "lib.rs")
	write(t, "fn main() {}\n", dir, "src", "main.rs")
	write(t, "fn main() {}\n", dir, "build.rs")
	write(t, "[package]\nname = \"part\"\nversion = \"0.1.0\"\nedition = \"2021\"\n[dependencies]\nbaselib = \"1.0.0\"\n", dir, "part", "Cargo.toml")
	write(t, "pub use baselib::clean;\n", dir, "part", "src", "lib.rs")
	cmd := exec.Command("cargo", "generate-lockfile", "--offline")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	res, _ := scanDir(t, dir)
	equal(t, "crates", modules(res), []string{"baselib 1.0.0", "devlib 1.0.0", "idlelib 1.0.0", "scriptlib 1.0.0", "toplib 1.0.0"})
	for name, want := range map[string][]bool{ // direct, used, test_only
		"toplib": {true, true, false}, "baselib": {true, true, false}, "devlib": {true, true, true},
		"scriptlib": {true, true, false}, "idlelib": {true, false, false},
	} {
		d := dependency(t, res, name, "")
		equal(t, name, []bool{d.Direct, d.Used, d.TestOnly}, want)
	}
	equal(t, "renamed", dependency(t, res, "toplib", "").Symbols, []string{"toplib::greet"})
	equal(t, "path crate", dependency(t, res, "baselib", "").Symbols, []string{"baselib::clean"})
	equal(t, "part keeps baselib", dependency(t, res, "toplib", "").OnlyNeededByThis, []string{})
}

func TestParseCargoLockMetadataSection(t *testing.T) {
	one := "name = \"one\"\nversion = \"1.0.0\"\n" + fromRegistry + "checksum = \"00\"\n"
	dir := cargoProject(t, "name = \"app\"\nversion = \"0.1.0\"\ndependencies = [\n \"one\",\n]\n", one+
		"\n[[patch.unused]]\nname = \"other\"\nversion = \"9.0.0\"\n\n[metadata]\n\"checksum one 1.0.0 (x)\" = \"00\"\nname = \"wrong\"\n")
	crates, err := loadCargoLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "number", len(crates), 2)
	equal(t, "last", []string{crates[1].name, crates[1].version}, []string{"one", "1.0.0"})
	equal(t, "kept name of the app does not close it", guardOf(t, 1, "cargo", dir, "app").Unlisted, []string{"one"})
}

func TestCargoCheckPathCrate(t *testing.T) {
	seen := osvServer(t, "{}")
	dir := cargoProject(t, "name = \"app\"\nversion = \"0.1.0\"\ndependencies = [\n \"copied\",\n]\n", "name = \"copied\"\nversion = \"1.0.0\"\n")
	for recorded, code := range map[string]int{"public": 0, "private": 0, "": 2} {
		*seen = nil
		surgeon(t, code, "check", "--ecosystem", "cargo", "--dir", dir, "--manifest", manifestFile(t, `{"version": 1, "entries": [{"ecosystem": "cargo",
			"module": "copied", "version": "1.0.0", "origin": "`+recorded+`", "mode": "vendored", "path": "thirdparty/copied", "packages": [{"path": "copied", "symbols": []}]}]}`))
		equal(t, "requests for "+recorded, len(*seen), map[bool]int{true: 1}[recorded == "public"])
	}
}
