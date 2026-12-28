package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func readFile(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func cargoFixtureDep(t *testing.T, name string) *Dependency {
	t.Helper()
	res, _ := scanCargoFixture(t, name)
	return one(t, res)
}

func TestCargoLines(t *testing.T) {
	d := cargoFixtureDep(t, "app-mit")
	want := countLines([]byte(readFile(t, fixture(t, "cargo/app-mit/app/vendor/minilib/src/lib.rs"))))
	equal(t, "lines", []int{d.LinesTotal, d.LinesImported}, []int{want, want})
	equal(t, "reachable is null", d.LinesReachable == nil, true)
}

func TestCargoFlags(t *testing.T) {
	for name, want := range map[string][]string{
		"app-mit": {}, "app-build-script": {"build_script", "unsafe"}, "app-proc-macro": {"proc_macro"}, "app-suspicious": {"env", "net"},
	} {
		equal(t, name, cargoFixtureDep(t, name).Flags, want)
	}
}

func TestCargoFileFlags(t *testing.T) {
	for src, want := range map[string][]string{
		`extern "C" { fn f(); }`:              {"ffi"},
		`pub extern "C" fn f() {}`:            {"ffi"},
		`#[link(name = "x")]`:                 {"ffi"},
		`extern crate core;`:                  {},
		`std::process::Command::new("x");`:    {"exec"},
		`use std::{fs, env, net::TcpStream};`: {"env", "fs", "net"},
		`unsafe { f() }`:                      {"unsafe"},
		"#![forbid(unsafe_code)]\n// unsafe\nlet s = \"unsafe std::fs\";": {},
	} {
		equal(t, src, rustFileFlags([]byte(src)), want)
	}
}

func TestCargoSourceOutsideSrc(t *testing.T) {
	dir := tree(t, "lib.rs", "a\nb\n", "more/x.rs", "c\n", "tests/t.rs", "d\n")
	c := &crate{ManifestPath: dir + "/Cargo.toml"}
	c.Targets = append(c.Targets, struct {
		Kind    []string `json:"kind"`
		Name    string   `json:"name"`
		SrcPath string   `json:"src_path"`
	}{[]string{"lib"}, "x", dir + "/lib.rs"})
	d := &Dependency{}
	if err := c.measure(d); err != nil {
		t.Fatal(err)
	}
	equal(t, "lines", d.LinesTotal, 3)
}

func TestCargoLicense(t *testing.T) {
	l := cargoFixtureDep(t, "app-mit").License
	equal(t, "MIT", []any{l.SPDX, l.Category, l.HeaderSPDX}, []any{"MIT", "permissive", []string{"MIT"}})
	l = cargoFixtureDep(t, "app-gpl").License
	equal(t, "GPL", []string{l.SPDX, l.Category}, []string{"GPL-3.0-only", "ask"})
}

func TestCargoLicenseForms(t *testing.T) {
	mit := "Permission is hereby granted, free of charge"
	for _, tt := range []struct{ field, file, name, spdx, category string }{
		{"MIT OR Apache-2.0", "", "TERMS", "MIT OR Apache-2.0", "permissive"},
		{"MIT/Apache-2.0", "", "TERMS", "MIT OR Apache-2.0", "permissive"},
		{"MIT / Apache-2.0", "", "TERMS", "MIT OR Apache-2.0", "permissive"},
		{"", "TERMS", "TERMS", "MIT", "permissive"},
		{"", "../TERMS", "TERMS", "unknown", "ask"},
		{"", "", "TERMS", "none", "ask"},
		{"Apache-2.0", "", "LICENSE", "multiple", "ask"},
	} {
		c := &crate{License: tt.field, LicenseFile: tt.file, ManifestPath: tree(t, tt.name, mit) + "/Cargo.toml"}
		l, err := c.license()
		if err != nil {
			t.Fatal(err)
		}
		equal(t, tt.field+tt.file, []string{l.SPDX, l.Category}, []string{tt.spdx, tt.category})
	}
}

func TestCargoAdvisoryScan(t *testing.T) {
	needCargo(t)
	res, _ := scanWith(t, fixture(t, "cargo/app-vulnerable/app"), "--osv-dir", fixture(t, "cargo/app-vulnerable/osv"))
	a := one(t, res).Advisories
	equal(t, "number", len(a), 1)
	equal(t, "advisory", []string{a[0].ID, a[0].Fixed, a[0].Status}, []string{"RUSTSEC-9999-0001", "1.0.1", "affected"})
}

func TestCargoAdvisoryPrivateNotQueried(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer srv.Close()
	old := osvBaseURL
	osvBaseURL = srv.URL
	defer func() { osvBaseURL = old }()
	fakeMetadata(t, func(dir string) ([]byte, error) {
		return []byte(`{"packages": [{"name": "secret", "version": "1.0.0", "id": "s", "source": "git+https://example.com/s#1", "manifest_path": "Cargo.toml"}]}`), nil
	})
	_, text := scanWith(t, cargoProject(t, "name = \"secret\"\nversion = \"1.0.0\"\nsource = \"git+https://example.com/s#1\"\n"))
	contains(t, text, `"advisories": null`)
	equal(t, "requests", requests, 0)
}
