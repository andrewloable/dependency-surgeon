package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func nugetFixtureDep(t *testing.T, name string) *Dependency {
	t.Helper()
	res, _ := scanNugetFixture(t, name)
	return one(t, res)
}

// nugetPackage writes a package X.One with files, names and contents in turn, and returns its
// record and the namespaces found.
func nugetPackage(t *testing.T, files ...string) (*Dependency, set) {
	t.Helper()
	d := &Dependency{Module: "X.One", Dir: t.TempDir()}
	for i := 0; i < len(files); i += 2 {
		write(t, files[i+1], d.Dir, files[i])
	}
	namespaces, err := describeNuget(d)
	if err != nil {
		t.Fatal(err)
	}
	return d, namespaces
}

func nuspecText(metadata string) string {
	return "\ufeff" + `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata>` + metadata + `</metadata></package>`
}

func TestNugetLicenseMIT(t *testing.T) {
	l := nugetFixtureDep(t, "app-mit").License
	equal(t, "license", []string{l.SPDX, l.Category}, []string{"MIT", "permissive"})
	equal(t, "header_spdx", l.HeaderSPDX, []string{})
}

func TestNugetLicenseGPL(t *testing.T) {
	l := nugetFixtureDep(t, "app-gpl").License
	equal(t, "license", []string{l.SPDX, l.Category}, []string{"GPL-3.0-only", "ask"})
}

func TestNugetLicenseUrlOnly(t *testing.T) {
	l := nugetFixtureDep(t, "app-nolicense").License
	equal(t, "license", []string{l.SPDX, l.Category}, []string{"unknown", "ask"})
}

func TestNugetLicenseForms(t *testing.T) {
	mit := "Permission is hereby granted, free of charge, to any person"
	for _, tt := range []struct{ metadata, spdx, category string }{
		{`<license type="file">docs\TERMS.txt</license>`, "MIT", "permissive"},
		{`<license type="file">../TERMS.txt</license>`, "unknown", "ask"},
		{`<licenseUrl>https://licenses.nuget.org/Apache-2.0</licenseUrl>`, "Apache-2.0", "permissive"},
		{`<licenseUrl>https://licenses.nuget.org/MIT%20OR%20GPL-2.0-only</licenseUrl>`, "MIT OR GPL-2.0-only", "permissive"},
		{`<licenseUrl>https://example.com/MIT</licenseUrl>`, "unknown", "ask"},
		{`<license type="expression">MIT OR Apache-2.0</license>`, "MIT OR Apache-2.0", "permissive"},
		{``, "none", "ask"},
	} {
		d, _ := nugetPackage(t, "x.one.nuspec", nuspecText(tt.metadata), "docs/TERMS.txt", mit)
		equal(t, tt.metadata, []string{d.License.SPDX, d.License.Category}, []string{tt.spdx, tt.category})
	}
	d, _ := nugetPackage(t, "x.one.nuspec", nuspecText(`<license type="file">docs/TERMS.txt</license>`), "docs/TERMS.txt", mit)
	equal(t, "files", d.License.Files, []string{"docs/TERMS.txt"})
}

func TestNugetLicenseMismatch(t *testing.T) {
	d, _ := nugetPackage(t, "x.one.nuspec", nuspecText(`<license type="expression">MIT</license>`),
		"LICENSE", "GNU GENERAL PUBLIC LICENSE\nVersion 3, 29 June 2007")
	equal(t, "license", []string{d.License.SPDX, d.License.Category}, []string{"multiple", "ask"})
}

func TestNugetFlagsSourceAvailable(t *testing.T) {
	equal(t, "flags", nugetFixtureDep(t, "app-mit").Flags, []string{"binary_only", "source_available"})
}

func TestNugetFlagsBinaryOnly(t *testing.T) {
	equal(t, "flags", nugetFixtureDep(t, "app-binary-only").Flags, []string{"binary_only"})
}

func TestNugetFlagsBuildTargets(t *testing.T) {
	equal(t, "flags", nugetFixtureDep(t, "app-targets").Flags, []string{"binary_only", "build_targets", "source_available"})
}

func TestNugetFlagsFolders(t *testing.T) {
	d, _ := nugetPackage(t, "runtimes/win-x64/native/x.dll", "", "analyzers/dotnet/x.dll", "", "tools/x.ps1", "", "docs/x.props", "")
	equal(t, "flags", d.Flags, []string{"analyzers", "native", "tools"})
}

func TestNugetSourceInPackage(t *testing.T) {
	d, _ := nugetPackage(t, "lib/net8.0/x.dll", "", "contentFiles/cs/any/x.cs", "class X\n{\n}\n")
	equal(t, "flags", d.Flags, []string{})
	equal(t, "lines", []int{d.LinesTotal, d.LinesImported}, []int{3, 3})
}

func TestNugetUsageAppMit(t *testing.T) {
	res, text := scanNugetFixture(t, "app-mit")
	d := one(t, res)
	equal(t, "symbols", d.Symbols, []string{"Example.MiniLib"})
	equal(t, "used", d.Used, true)
	contains(t, text, `"usage_confidence": "low"`)
}

func TestNugetUsageUnused(t *testing.T) {
	dir := copyApp(t, "nuget/app-mit/app")
	write(t, "public static class Title\n{\n    public static string Make(string s) => s;\n}\n", dir, "src", "Title.cs")
	res, _ := scanWith(t, dir, "--offline", "--packages-dir", fixture(t, "nuget/app-mit/packages-static"))
	d := one(t, res)
	equal(t, "used", d.Used, false)
	equal(t, "symbols", d.Symbols, []string{})
}

func TestNugetUsageForms(t *testing.T) {
	for _, tt := range []struct {
		file, line string
		want       bool
	}{
		{"A.cs", `using Example.MiniLib;`, true},
		{"A.cs", `global using Example.MiniLib;`, true},
		{"A.cs", `using static Example.MiniLib.Text;`, true},
		{"A.cs", `using T = Example.MiniLib.Text;`, true},
		{"A.cs", `using global::Example.MiniLib;`, true},
		{"A.cs", `var x = Example.MiniLib.Text.Slugify("a");`, true},
		{"A.cs", `var x = $"{Example.MiniLib.Text.Slugify("a")}";`, true},
		{"A.csproj", `<Using Include="Example.MiniLib" />`, true},
		{"A.csproj", `<!-- <Using Include="Example.MiniLib" /> -->`, false},
		{"A.cs", `// using Example.MiniLib;`, false},
		{"A.cs", `var x = "Example.MiniLib.Text";`, false},
		{"A.cs", `namespace Example.MiniLib.Copy;`, false},
		{"A.cs", `using Example.MiniLibrary;`, false},
		{"A.cs", `using Example;`, false},
		{"obj/A.cs", `using Example.MiniLib;`, false},
	} {
		dir := t.TempDir()
		write(t, tt.line+"\n", dir, tt.file)
		names, err := nugetMentions(dir)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, tt.line, names["Example.MiniLib"], tt.want)
	}
}

func TestNugetUsageNoDocFile(t *testing.T) {
	_, namespaces := nugetPackage(t, "lib/net8.0/x.dll", "")
	equal(t, "without a file", namespaces, set{"X.One": true})
	_, namespaces = nugetPackage(t, "lib/net8.0/x.xml", `<member name="T:Y.Two.A"/><member name="M:Z.B.C(T:D.E)"/><member name="T:NoNamespace"/>`)
	equal(t, "with a file", namespaces, set{"Y.Two": true})
}

func TestNugetUsageTransitive(t *testing.T) {
	res, _ := scanNugetFixture(t, "app-transitive")
	d := dependency(t, res, "Example.BaseLib", "")
	equal(t, "used", d.Used, true)
	equal(t, "symbols", d.Symbols, []string{})
}

func TestNugetAdvisory(t *testing.T) {
	res, _ := scanNugetFixture(t, "app-vulnerable", "--osv-dir", fixture(t, "nuget/app-vulnerable/osv"))
	a := one(t, res).Advisories
	equal(t, "number", len(a), 1)
	equal(t, "advisory", []string{a[0].ID, a[0].Fixed, a[0].Status}, []string{"GHSA-0000-0000-0001", "1.0.1", "affected"})
}

func TestNugetAdvisoryPrivateNotQueried(t *testing.T) {
	packages := t.TempDir()
	copyDir(t, fixture(t, "nuget/app-vulnerable/packages-static"), packages)
	write(t, `{"version": 2, "source": "https://nuget.corp.example/v3/index.json"}`, packages, "example.parselib", "1.0.0", ".nupkg.metadata")
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer srv.Close()
	old := osvBaseURL
	osvBaseURL = srv.URL
	defer func() { osvBaseURL = old }()
	_, text := scanWith(t, filepath.Join(fixture(t, "nuget/app-vulnerable"), "app"), "--packages-dir", packages)
	contains(t, text, `"advisories": null`)
	equal(t, "requests", requests, 0)
}

func TestNugetAdvisoryRequestNamesNuGet(t *testing.T) {
	seen := osvServer(t, `{}`)
	scanNugetFixture(t, "app-vulnerable", "--ecosystem", "nuget")
	equal(t, "requests", len(*seen), 1)
	equal(t, "package", (*seen)[0]["package"], any(map[string]any{"name": "Example.ParseLib", "ecosystem": "NuGet"}))
}

func TestGoOutputHasNoUsageConfidence(t *testing.T) {
	_, text := scanDir(t, fixture(t, "app-mit/app"))
	equal(t, "usage_confidence", strings.Contains(text, "usage_confidence"), false)
}

func TestNugetNamespacePrefix(t *testing.T) {
	dir := nugetProject(t, `"net8.0": {
		"Example.Mini": {"type": "Direct", "resolved": "1.0.0"},
		"Example.MiniLib": {"type": "Direct", "resolved": "1.0.0"}}`)
	write(t, "using Example.MiniLib;\n", dir, "A.cs")
	res, _ := scanDir(t, dir)
	equal(t, "used", []bool{dependency(t, res, "Example.Mini", "").Used, dependency(t, res, "Example.MiniLib", "").Used}, []bool{false, true})
}

func TestNugetCoreNamespace(t *testing.T) {
	dir := nugetProject(t, `"net8.0": {"Example.Slug.Core": {"type": "Direct", "resolved": "1.0.0"}}`)
	write(t, "using Example.Slug;\n", dir, "A.cs")
	packages := t.TempDir()
	write(t, "", packages, "example.slug.core", "1.0.0", "lib", "net8.0", "Example.Slug.Core.dll")
	res, _ := scanWith(t, dir, "--offline", "--packages-dir", packages)
	equal(t, "used", one(t, res).Used, true)
}
