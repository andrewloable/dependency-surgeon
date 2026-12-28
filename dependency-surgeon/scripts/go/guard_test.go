package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// guard runs "surgeon check" on the app in dir with no manifest entries and no advisories.
func guard(t *testing.T, wantCode int, dir string, kept ...string) (*CheckResult, string) {
	t.Helper()
	items := []string{}
	for _, m := range kept {
		items = append(items, `{"ecosystem": "go", "module": "`+m+`", "reason": "test", "date": "2026-12-28"}`)
	}
	manifest := manifestFile(t, `{"version": 1, "kept": [`+strings.Join(items, ",")+`], "entries": []}`)
	return check(t, wantCode, "--manifest", manifest, "--dir", dir, "--osv-dir", t.TempDir())
}

func TestGuardEmptyKept(t *testing.T) {
	res, _ := guard(t, 1, fixture(t, "app-transitive/app"))
	equal(t, "unlisted", res.Unlisted, []string{"example.com/baselib", "example.com/toplib"})
}

func TestGuardKeptCoversTransitive(t *testing.T) {
	res, _ := guard(t, 0, fixture(t, "app-transitive/app"), "example.com/toplib")
	equal(t, "unlisted", res.Unlisted, []string{})
	equal(t, "kept_unused", res.KeptUnused, []string{})
}

func TestGuardKeptLeafOnly(t *testing.T) {
	res, _ := guard(t, 1, fixture(t, "app-transitive/app"), "example.com/baselib")
	equal(t, "unlisted", res.Unlisted, []string{"example.com/toplib"})
}

func TestGuardNoDependencies(t *testing.T) {
	res, _ := guard(t, 0, fixture(t, "app-fixed/app"))
	equal(t, "unlisted", res.Unlisted, []string{})
	equal(t, "kept_unused", res.KeptUnused, []string{})
}

func TestGuardKeptUnused(t *testing.T) {
	res, _ := guard(t, 0, fixture(t, "app-fixed/app"), "example.com/gone")
	equal(t, "unlisted", res.Unlisted, []string{})
	equal(t, "kept_unused", res.KeptUnused, []string{"example.com/gone"})
}

func TestGuardTestOnlyDependency(t *testing.T) {
	tmp := t.TempDir()
	copyDir(t, fixture(t, "app-mit"), tmp)
	write(t, "package main\n\nfunc Title(s string) string { return s }\n", tmp, "app", "title.go")
	write(t, "package main\n\nimport \"example.com/minilib\"\n\nvar _ = minilib.Slugify\n", tmp, "app", "title_test.go")
	res, _ := guard(t, 1, filepath.Join(tmp, "app"))
	equal(t, "unlisted", res.Unlisted, []string{"example.com/minilib"})
}

func TestGuardDefaultDir(t *testing.T) {
	res, _ := check(t, 1, "--manifest", fixture(t, "app-fixed/app/internal/thirdparty/manifest.json"),
		"--osv-dir", fixture(t, "app-fixed/osv"))
	equal(t, "affected", res.Affected, 1)
	equal(t, "unlisted", res.Unlisted, []string{})
}

func TestGuardNoGoMod(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "no-app-here")
	write(t, "", dir, "readme.txt")
	manifest := manifestFile(t, `{"version": 1, "kept": [], "entries": []}`)
	_, errOut := surgeon(t, 2, "check", "--manifest", manifest, "--dir", dir, "--osv-dir", t.TempDir())
	contains(t, errOut, "no-app-here")
}

func TestGuardAffectedAndUnlisted(t *testing.T) {
	res, text := guard(t, 1, fixture(t, "app-transitive/app"))
	contains(t, text, `"affected": 0`)
	equal(t, "number of unlisted modules", len(res.Unlisted), 2)
}

func TestGuardEmptyListsAreArrays(t *testing.T) {
	_, text := guard(t, 0, fixture(t, "app-fixed/app"))
	contains(t, text, `"unlisted": []`)
	contains(t, text, `"kept_unused": []`)
}

// An app that cannot be loaded must not look like one without unlisted modules.
func TestGuardBrokenApp(t *testing.T) {
	root := module(t, map[string]string{"main.go": "package main\n\nimport \"example.com/missing\"\n\nfunc main() { missing.X() }\n"})
	manifest := manifestFile(t, `{"version": 1, "kept": [], "entries": []}`)
	surgeon(t, 2, "check", "--manifest", manifest, "--dir", root, "--osv-dir", t.TempDir())
}
