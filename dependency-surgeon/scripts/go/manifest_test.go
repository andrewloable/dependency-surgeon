package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validEntry = `{"ecosystem": "go", "module": "example.com/x", "version": "v1.0.0", "mode": "vendored",
	"path": "internal/thirdparty/example.com/x", "packages": [{"path": "example.com/x", "symbols": []}]}`

// manifestFile saves a manifest and returns its path.
func manifestFile(t *testing.T, text string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "manifest.json")
	write(t, text, file)
	return file
}

func TestLoadManifestFixture(t *testing.T) {
	m, err := loadManifest(fixture(t, "app-fixed/app/internal/thirdparty/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "entries", m.Entries, []Entry{{
		Ecosystem: "go", Module: "example.com/parselib", Version: "v1.0.0", Mode: "vendored",
		License: "MIT", Date: "2026-12-28", Path: "internal/thirdparty/example.com/parselib",
		Packages:         []Package{{"example.com/parselib", []string{"ParseSize"}}},
		SecurityFindings: []Finding{}, AppliedFixes: []AppliedFix{},
	}})
}

func TestLoadManifestInvalid(t *testing.T) {
	entries := func(e ...string) string {
		return `{"version": 1, "entries": [` + strings.Join(e, ",") + `]}`
	}
	tests := []struct{ text, want string }{
		{`{"version": 2, "entries": []}`, "version"},
		{entries(strings.Replace(validEntry, `"example.com/x", "version"`, `"", "version"`, 1)), "module"},
		{entries(validEntry, strings.Replace(validEntry, "vendored", "copied", 1)), "entry 1: mode"},
		{entries(strings.Replace(validEntry, `[{"path": "example.com/x", "symbols": []}]`, "[]", 1)), "packages"},
		{entries(strings.Replace(validEntry, `{"path": "example.com/x"`, `{"path": ""`, 1)), "path"},
		{entries(validEntry, validEntry), "duplicate"},
		{`{"version": 1,`, "JSON"},
	}
	for _, tt := range tests {
		_, err := loadManifest(manifestFile(t, tt.text))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("error = %v, want one that contains %q; manifest %s", err, tt.want, tt.text)
		}
	}
}

func TestLoadManifestReimplemented(t *testing.T) {
	_, err := loadManifest(manifestFile(t, `{"version": 1, "entries": [{"ecosystem": "go", "module": "example.com/x",
		"version": "v1.0.0", "mode": "reimplemented", "path": "slug.go", "packages": []}]}`))
	equal(t, "error", err, nil)
}

func TestLoadManifestKept(t *testing.T) {
	const item = `{"ecosystem": "go", "module": "example.com/big", "reason": "too large", "date": "2026-12-28"}`
	m, err := loadManifest(manifestFile(t, `{"version": 1, "skill_version": "0.1.0", "kept": [`+item+`], "entries": []}`))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "kept", m.Kept, []Kept{{"go", "example.com/big", "too large", "2026-12-28"}})

	_, err = loadManifest(manifestFile(t, `{"version": 1, "kept": [`+strings.Replace(item, "too large", "", 1)+`]}`))
	if err == nil || !strings.Contains(err.Error(), "reason") {
		t.Errorf("error = %v, want one that contains reason", err)
	}

	m, err = loadManifest(manifestFile(t, `{"version": 1, "entries": []}`))
	if err != nil || len(m.Kept) != 0 {
		t.Errorf("without kept: %v, %v", m, err)
	}
}

func TestLoadManifestMissingFile(t *testing.T) {
	_, err := loadManifest(filepath.Join(t.TempDir(), "manifest.json"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error = %v, want os.ErrNotExist", err)
	}
}
