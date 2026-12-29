package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// scanNugetFixture scans the app of a fixture with its stand-in for the packages folder.
func scanNugetFixture(t *testing.T, name string, flags ...string) (*ScanResult, string) {
	t.Helper()
	if len(flags) == 0 {
		flags = []string{"--offline"}
	}
	root := fixture(t, "nuget/"+name)
	return scanWith(t, filepath.Join(root, "app"), append(flags, "--packages-dir", filepath.Join(root, "packages-static"))...)
}

// nugetProject writes a project whose lock file has the given framework sections, as JSON.
func nugetProject(t *testing.T, sections string) string {
	t.Helper()
	dir := projectDir(t, "App.csproj")
	write(t, `{"version": 1, "dependencies": {`+sections+`}}`, dir, "packages.lock.json")
	return dir
}

func modules(res *ScanResult) []string {
	out := []string{}
	for _, d := range res.Dependencies {
		out = append(out, d.Module+" "+d.Version)
	}
	return out
}

func TestNugetScanAppMit(t *testing.T) {
	res, _ := scanNugetFixture(t, "app-mit")
	d := one(t, res)
	equal(t, "ecosystem", res.Ecosystem, "nuget")
	equal(t, "app_module", res.AppModule, "App")
	equal(t, "reachability", res.Reachability, "none")
	equal(t, "module", d.Module, "Example.MiniLib")
	equal(t, "version", d.Version, "1.0.0")
	equal(t, "direct", d.Direct, true)
	equal(t, "only_needed_by_this", d.OnlyNeededByThis, []string{})
	if !strings.HasSuffix(filepath.ToSlash(d.Dir), "packages-static/example.minilib/1.0.0") {
		t.Errorf("dir %s", d.Dir)
	}
}

func TestNugetScanTransitive(t *testing.T) {
	res, _ := scanNugetFixture(t, "app-transitive")
	top, base := dependency(t, res, "Example.TopLib", ""), dependency(t, res, "Example.BaseLib", "")
	equal(t, "direct", []bool{top.Direct, base.Direct}, []bool{true, false})
	equal(t, "only_needed_by_this", top.OnlyNeededByThis, []string{"Example.BaseLib"})
}

func TestNugetScanNoDependencies(t *testing.T) {
	_, text := scanDir(t, fixture(t, "nuget/app-fixed/app"))
	contains(t, text, `"dependencies": []`)
}

func TestNugetScanNoLockFile(t *testing.T) {
	_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", projectDir(t, "App.csproj"))
	contains(t, errOut, "RestorePackagesWithLockFile")
}

func TestNugetScanSolutionFolder(t *testing.T) {
	dir := projectDir(t, "My.sln", "a/A.csproj", "b/B.csproj")
	for project, id := range map[string]string{"a": "X.One", "b": "X.Two", "a/obj": "X.Ignored"} {
		write(t, `{"dependencies": {"net8.0": {"`+id+`": {"type": "Direct", "resolved": "1.0.0"},
			"X.Both": {"type": "Transitive", "resolved": "1.0.0"}}}}`, dir, project, "packages.lock.json")
	}
	res, _ := scanDir(t, dir)
	equal(t, "app_module", res.AppModule, "My")
	equal(t, "packages", modules(res), []string{"X.Both 1.0.0", "X.One 1.0.0", "X.Two 1.0.0"})
}

func TestNugetScanSeveralFrameworks(t *testing.T) {
	res, _ := scanDir(t, nugetProject(t, `
		"net8.0": {"X.One": {"type": "Transitive", "resolved": "1.0.0"}},
		"net9.0": {"x.one": {"type": "Direct", "resolved": "1.0.0"}}`))
	d := one(t, res)
	equal(t, "module, direct", []any{d.Module, d.Direct}, []any{"X.One", true})
}

func TestNugetScanPlatformSection(t *testing.T) {
	res, _ := scanDir(t, nugetProject(t, `
		"net8.0": {"X.Base": {"type": "Transitive", "resolved": "1.0.0"}},
		"net8.0/win-x64": {"X.Top": {"type": "Direct", "resolved": "1.0.0", "dependencies": {"X.Base": "1.0.0"}}}`))
	equal(t, "only_needed_by_this", dependency(t, res, "X.Top", "").OnlyNeededByThis, []string{"X.Base"})
}

// The names of frameworks are not a list in the helper: old and future ones work the same.
func TestNugetScanAnyFramework(t *testing.T) {
	for _, framework := range []string{".NETFramework,Version=v4.7.2", ".NETStandard,Version=v2.0", ".NETCoreApp,Version=v3.1",
		"net10.0", "net11.0", "net10.0-android36.0", "net99.0", "net99.0-windows10.0.99999"} {
		dir := nugetProject(t, `"`+framework+`": {
			"X.Top": {"type": "Direct", "resolved": "1.0.0", "dependencies": {"X.Base": "1.0.0"}},
			"X.Base": {"type": "Transitive", "resolved": "1.0.0"}},
			"`+framework+`/osx-arm64": {"X.Top": {"type": "Direct", "resolved": "1.0.0", "dependencies": {"X.Base": "1.0.0"}}}`)
		res, _ := scanDir(t, dir)
		equal(t, framework, modules(res), []string{"X.Base 1.0.0", "X.Top 1.0.0"})
		equal(t, framework+" only_needed_by_this", dependency(t, res, "X.Top", "").OnlyNeededByThis, []string{"X.Base"})
		equal(t, framework+" unlisted", guardOf(t, 1, "nuget", dir).Unlisted, []string{"X.Base", "X.Top"})
	}
}

func TestNugetScanProjectEntries(t *testing.T) {
	dir := nugetProject(t, `"net8.0": {
		"mylib": {"type": "Project", "dependencies": {"X.One": "[1.0.0, )"}},
		"X.One": {"type": "Transitive", "resolved": "1.0.0"}}`)
	res, _ := scanDir(t, dir)
	equal(t, "packages", modules(res), []string{"X.One 1.0.0"})
	equal(t, "unlisted", guardOf(t, 1, "nuget", dir).Unlisted, []string{"X.One"})
	// A kept package with the name of the project does not close the project.
	equal(t, "unlisted", guardOf(t, 1, "nuget", dir, "mylib").Unlisted, []string{"X.One"})
}

func TestNugetScanNotRestored(t *testing.T) {
	res, _ := scanWith(t, fixture(t, "nuget/app-mit/app"), "--offline", "--packages-dir", t.TempDir())
	d := one(t, res)
	equal(t, "dir", d.Dir, "")
	equal(t, "flags", d.Flags, []string{"not_restored"})
}

func TestNugetPackagesDirFromEnv(t *testing.T) {
	t.Setenv("NUGET_PACKAGES", fixture(t, "nuget/app-mit/packages-static"))
	res, _ := scanDir(t, fixture(t, "nuget/app-mit/app"))
	contains(t, filepath.ToSlash(one(t, res).Dir), "app-mit/packages-static/")
}

func TestNugetGuard(t *testing.T) {
	dir := fixture(t, "nuget/app-transitive/app")
	equal(t, "nothing kept", guardOf(t, 1, "nuget", dir).Unlisted, []string{"Example.BaseLib", "Example.TopLib"})
	for _, kept := range []string{"example.toplib", "Example.TopLib"} {
		equal(t, kept, guardOf(t, 0, "nuget", dir, kept), &CheckResult{Unlisted: []string{}, KeptUnused: []string{}, Entries: []CheckEntry{}})
	}
	equal(t, "ghost kept", guardOf(t, 1, "nuget", dir, "Ghost").KeptUnused, []string{"Ghost"})
}

func TestNugetGuardNeedsNoPackagesFolder(t *testing.T) {
	manifest := manifestFile(t, `{"version": 1, "kept": [], "entries": []}`)
	res, _ := check(t, 1, "--offline", "--manifest", manifest, "--dir", fixture(t, "nuget/app-transitive/app"),
		"--packages-dir", filepath.Join(t.TempDir(), "none"))
	equal(t, "unlisted", res.Unlisted, []string{"Example.BaseLib", "Example.TopLib"})
}

func TestNugetOrigin(t *testing.T) {
	packages, section := t.TempDir(), ""
	for id, source := range map[string]string{
		"X.Public": nugetGallery, "X.Corp": "https://nuget.corp.example/v3/index.json", "X.Folder": "../feed",
	} {
		write(t, `{"version": 2, "source": "`+source+`"}`, packages, strings.ToLower(id), "1.0.0", ".nupkg.metadata")
	}
	for _, id := range []string{"X.Public", "X.Corp", "X.Folder", "X.Missing"} {
		section += `"` + id + `": {"type": "Direct", "resolved": "1.0.0"},`
	}
	originOf, err := originNuget(nugetProject(t, `"net8.0": {`+strings.TrimSuffix(section, ",")+`}`), packages)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]origin{
		"x.public": public, "X.Corp": private, "X.Folder": unknownOrigin, "X.Missing": private, "X.Gone": unknownOrigin,
	} {
		equal(t, id, originOf(id), want)
	}
}

func TestNugetManifestDefault(t *testing.T) {
	res, _ := check(t, 0, "--ecosystem", "nuget", "--offline", "--dir", fixture(t, "nuget/app-fixed/app"))
	equal(t, "entry", res.Entries[0].Module, "Example.ParseLib")
}

func TestNugetScanDeterministic(t *testing.T) {
	_, a := scanNugetFixture(t, "app-transitive")
	_, b := scanNugetFixture(t, "app-transitive")
	equal(t, "second run", b, a)
}

func TestNugetLockFileWithBOM(t *testing.T) {
	dir := projectDir(t, "App.csproj")
	write(t, "\ufeff"+`{"dependencies": {"net8.0": {"X.One": {"type": "Direct", "resolved": "1.0.0-Beta.1"}}}}`, dir, "packages.lock.json")
	packages := t.TempDir()
	write(t, "\ufeff"+`{"source": "`+nugetGallery+`"}`, packages, "x.one", "1.0.0-beta.1", ".nupkg.metadata")
	res, _ := scanWith(t, dir, "--offline", "--packages-dir", packages)
	d := one(t, res)
	equal(t, "version", d.Version, "1.0.0-Beta.1")
	equal(t, "flags", d.Flags, []string{})
	equal(t, "gallery", fromGallery(d.Dir), true)
}

func TestNugetSeveralVersions(t *testing.T) {
	dir := projectDir(t, "My.sln")
	for project, version := range map[string]string{"a": "1.0.0", "b": "2.0.0"} {
		write(t, `{"version": 2, "dependencies": {"net8.0": {"X.One": {"type": "Direct", "resolved": "`+version+`", "dependencies": {"X.Two": "1.0.0"}},
			"X.Two": {"type": "CentralTransitive", "requested": "[1.0.0, )", "resolved": "1.0.0"}}}}`, dir, project, "packages.lock.json")
	}
	res, _ := scanDir(t, dir)
	equal(t, "packages", modules(res), []string{"X.One 1.0.0", "X.One 2.0.0", "X.Two 1.0.0"})
	equal(t, "direct", dependency(t, res, "X.Two", "").Direct, false)
	equal(t, "one version keeps X.Two", dependency(t, res, "X.One", "1.0.0").OnlyNeededByThis, []string{})
}

func TestNugetProjectWithoutLock(t *testing.T) {
	const reference = `<Project><ItemGroup><PackageReference Include="Hidden" Version="1.0.0" /></ItemGroup></Project>`
	for file, code := range map[string]int{"src/B.csproj": 2, "packages/B/B.csproj": 2, "packages/B/bin/B.csproj": 0} {
		dir := nugetProject(t, "")
		write(t, reference, dir, file)
		_, errOut := surgeon(t, code, "check", "--offline", "--dir", dir, "--manifest", manifestFile(t, `{"version": 1}`))
		equal(t, file+" is named", strings.Contains(errOut, "B.csproj"), code == 2)
		write(t, `{"version": 1, "dependencies": {}}`, dir, filepath.Dir(file), "packages.B.lock.json")
		surgeon(t, 0, "check", "--offline", "--dir", dir, "--manifest", manifestFile(t, `{"version": 1}`))
	}
	dir := nugetProject(t, "")
	write(t, `<Project><!-- <PackageReference Include="Old" /> --></Project>`, dir, "a", "A.csproj")
	write(t, `<package />`, dir, "packages", "x", "1.0.0", "x.nuspec")
	write(t, reference, dir, "packages", "x", "1.0.0", "content", "C.csproj")
	surgeon(t, 0, "check", "--offline", "--dir", dir, "--manifest", manifestFile(t, `{"version": 1}`))
}

func TestNugetLockPathTraversal(t *testing.T) {
	for _, entry := range []string{
		`"../../x": {"type": "Direct", "resolved": "1.0.0"}`, `"x": {"type": "Direct", "resolved": "../../1.0.0"}`,
		`"..": {"type": "Direct", "resolved": "1.0.0"}`, `"C:": {"type": "Direct", "resolved": "1.0.0"}`, `"x": {"type": "Direct"}`,
	} {
		_, errOut := surgeon(t, 2, "scan", "--offline", "--dir", nugetProject(t, `"net8.0": {`+entry+`}`))
		contains(t, errOut, "not a package id")
	}
}
