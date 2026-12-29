package main

import (
	"bytes"
	"testing"
)

// lookUp returns the names that a scan of modules of unknown origin sends, and its warnings.
func lookUp(t *testing.T, eco *ecosystem, patterns string, modules ...string) ([]string, string) {
	t.Helper()
	seen := osvServer(t, "{}")
	res := &ScanResult{publicNames: patterns}
	for _, m := range modules {
		res.Dependencies = append(res.Dependencies, &Dependency{Module: m, Version: "1.0.0"})
	}
	var errOut bytes.Buffer
	if err := addAdvisories(eco, "", "", "", res, &errOut); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for i, r := range *seen {
		p := r["package"].(map[string]any)
		equal(t, "ecosystem", p["ecosystem"], any(eco.osvName))
		names = append(names, p["name"].(string))
		if res.Dependencies[i].Advisories == nil && len(*seen) == len(modules) {
			t.Error("no advisories for", modules[i])
		}
	}
	return names, errOut.String()
}

func TestPublicPatterns(t *testing.T) {
	gradle := *ecosystems[0]
	gradle.name, gradle.osvName = "gradle", "Maven"
	gradle.origin = func(_, _ string) (func(string) origin, error) {
		return func(module string) origin { return map[string]origin{"g.open:x": public, "g.corp:x": private}[module] }, nil
	}
	all := []string{"com.squareup.okio:okio", "org.jsoup:jsoup", "g.open:x", "g.corp:x"}
	for patterns, want := range map[string][]string{
		"":                            {"g.open:x"},
		" , ":                         {"g.open:x"},
		"com.squareup.*":              {"com.squareup.okio:okio", "g.open:x"},
		"com.squareup.*, org.jsoup:*": {"com.squareup.okio:okio", "org.jsoup:jsoup", "g.open:x"},
		"g.corp:x":                    {"g.open:x"},
		"*":                           {"com.squareup.okio:okio", "org.jsoup:jsoup", "g.open:x"},
	} {
		got, errOut := lookUp(t, &gradle, patterns, all...)
		equal(t, "sent with "+patterns, got, want)
		if n := 3 - len(want); n == 0 {
			equal(t, "warning", errOut, "")
		} else {
			equal(t, "warning", errOut, map[int]string{1: "surgeon: warning: advisories not looked up for 1 of 4", 2: "surgeon: warning: advisories not looked up for 2 of 4"}[n]+
				" modules, because it is not known whether they are public; name the public ones with --public\n")
		}
	}
	gradle.osvName = "" // no database
	got, errOut := lookUp(t, &gradle, "*", all...)
	equal(t, "without a database", got, []string{})
	equal(t, "without a database", errOut, "")
}

func TestPublicOptions(t *testing.T) {
	_, errOut := surgeon(t, 2, "scan", "--dir", t.TempDir(), "--offline", "--public", "x")
	contains(t, errOut, "--offline and --public exclude each other")
}

func TestSwiftOrigin(t *testing.T) {
	eco, err := findEcosystem("swiftpm", "")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "name at the advisory service", eco.osvName, "SwiftURL")
	minilib, other := "github.com/example/minilib", "github.com/corp/secret"
	got, errOut := lookUp(t, eco, "", minilib, other)
	equal(t, "without --public", got, []string{})
	contains(t, errOut, "2 of 2 modules")
	got, _ = lookUp(t, eco, "github.com/example", minilib, other)
	equal(t, "with --public", got, []string{minilib})

	// A package of a registry, one in a folder and one without a version have nothing to look up.
	seen := osvServer(t, "{}")
	res := &ScanResult{publicNames: "*,github.com/*", Dependencies: []*Dependency{
		{Module: "scope.name", Version: "1.0.0"}, {Module: "folder", Version: "1.0.0"},
		{Module: minilib, Version: "0123456789012345678901234567890123456789"}}}
	for _, patterns := range []string{"", "*,github.com/*"} {
		res.publicNames = patterns
		var out bytes.Buffer
		equal(t, "error", addAdvisories(eco, "", "", "", res, &out), nil)
		equal(t, "requests", len(*seen), 0)
		equal(t, "warning", out.String(), "")
	}
}

// Saved advisories are used when the origin is unknown: nothing is sent for them.
func TestUnknownOriginSaved(t *testing.T) {
	seen := osvServer(t)
	eco, err := findEcosystem("swiftpm", "")
	if err != nil {
		t.Fatal(err)
	}
	d := &Dependency{Module: "github.com/example/parselib", Version: "1.0.0"}
	var out bytes.Buffer
	equal(t, "error", addAdvisories(eco, "", "", fixture(t, "swiftpm/app-vulnerable/osv"), &ScanResult{Dependencies: []*Dependency{d}}, &out), nil)
	equal(t, "swiftpm", len(d.Advisories), 1)
	equal(t, "warning", out.String(), "")

	app := t.TempDir()
	copyDir(t, gradleFixture(t, "app-vulnerable"), app)
	write(t, read(t, app, "build.gradle.kts")+"\nrepositories { maven { url = uri(\"../repo\") } }\n", app, "build.gradle.kts")
	res, _ := scanWith(t, app, "--osv-dir", fixture(t, "gradle/app-vulnerable/osv"))
	equal(t, "gradle", len(one(t, res).Advisories), 1)
	equal(t, "requests", len(*seen), 0)
	_, errOut := surgeon(t, 0, "scan", "--dir", app)
	contains(t, errOut, "1 of 1 modules")
	equal(t, "requests", len(*seen), 0)
	surgeon(t, 0, "scan", "--dir", app, "--public", "com.example:*")
	equal(t, "requests with --public", len(*seen), 1)
}
