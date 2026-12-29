package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// projectDir returns a new folder with empty files of the given names.
func projectDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		write(t, "", dir, f)
	}
	return dir
}

func wantEcosystemError(t *testing.T, name, dir string, wants ...string) {
	t.Helper()
	_, err := findEcosystem(name, dir)
	if err == nil {
		t.Fatal("no error")
	}
	for _, w := range wants {
		contains(t, err.Error(), w)
	}
}

func TestFindEcosystemByFile(t *testing.T) {
	for file, want := range map[string]string{
		"go.mod": "go", "package.json": "npm", "App.csproj": "nuget", "My.sln": "nuget", "My.slnx": "nuget", "Cargo.toml": "cargo",
		"settings.gradle.kts": "gradle", "build.gradle": "gradle",
	} {
		e, err := findEcosystem("", projectDir(t, file))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, file, e.name, want)
	}
}

func TestFindEcosystemNone(t *testing.T) {
	dir := t.TempDir()
	wantEcosystemError(t, "", dir, dir)
}

func TestFindEcosystemSeveral(t *testing.T) {
	wantEcosystemError(t, "", projectDir(t, "go.mod", "package.json"), "--ecosystem", "go, npm")
}

func TestFindEcosystemByName(t *testing.T) {
	e, err := findEcosystem("cargo", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "name", e.name, "cargo")
	wantEcosystemError(t, "pip", t.TempDir(), "unknown ecosystem")
}

func TestScanEcosystemGoExplicit(t *testing.T) {
	dir := fixture(t, "app-transitive/app")
	_, found := scanDir(t, dir)
	_, named := scanWith(t, dir, "--offline", "--ecosystem", "go")
	equal(t, "output with --ecosystem go", named, found)
	contains(t, named, `"ecosystem": "go"`)
}

func TestPackagesDirIsForNuget(t *testing.T) {
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", fixture(t, "app-mit/app"), "--packages-dir", "x")
	contains(t, errOut, "--packages-dir")
}

func TestPackagesDirRefused(t *testing.T) {
	for _, e := range ecosystems {
		err := e.checkPackagesDir("x")
		equal(t, e.name+" accepts it", err == nil, e.packagesDir)
		if err != nil {
			contains(t, err.Error(), "--packages-dir is for nuget")
			contains(t, err.Error(), "not for "+e.name)
		}
		equal(t, e.name+" without the option", e.checkPackagesDir(""), nil)
	}
	nuget, err := findEcosystem("nuget", "")
	equal(t, "error", err, nil)
	equal(t, "nuget", nuget.packagesDir, true)
}

func TestScanSeveralEcosystems(t *testing.T) {
	tmp := t.TempDir()
	copyDir(t, fixture(t, "app-mit"), tmp)
	app := filepath.Join(tmp, "app")
	write(t, "{}", app, "package.json")
	surgeon(t, 2, "scan", "--offline", "--dir", app)
	surgeon(t, 0, "scan", "--offline", "--dir", app, "--ecosystem", "go")
}

func TestReachabilityField(t *testing.T) {
	fakeDeadcode(t, "", exec.ErrNotFound)
	_, text := scanDir(t, fixture(t, "app-mit/app"))
	contains(t, text, `"reachability": "none"`)
	fakeDeadcode(t, "[]", nil)
	_, text = scanDir(t, fixture(t, "app-mit/app"))
	contains(t, text, `"reachability": "functions"`)
}

func TestCheckFindsAppFolder(t *testing.T) {
	res, _ := check(t, 1, "--manifest", fixture(t, "app-fixed/app/internal/thirdparty/manifest.json"),
		"--osv-dir", fixture(t, "app-fixed/osv"))
	equal(t, "affected", res.Affected, 1)
}

func TestVersionCommand(t *testing.T) {
	out, _ := surgeon(t, 0, "version")
	equal(t, "version", strings.TrimSpace(out), "dev")
}

func TestUsageNamesEcosystem(t *testing.T) {
	equal(t, "commands with --ecosystem NAME", strings.Count(usage, "[--ecosystem NAME]"), 4)
	contains(t, usage, "surgeon version")
}

func TestCheckWalkStopsAtRoot(t *testing.T) {
	manifest := filepath.Join(t.TempDir(), "a", "b", "manifest.json")
	write(t, `{"version": 1, "kept": [], "entries": []}`, manifest)
	_, errOut := surgeon(t, 2, "check", "--manifest", manifest, "--offline")
	contains(t, errOut, "--dir")
}
