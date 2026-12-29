package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

const swiftProjectFile = "App.xcodeproj/project.pbxproj"

// swiftGuard runs the guard on an app with the folder that holds its checkouts.
func swiftGuard(t *testing.T, dir, packages string, kept ...string) []string {
	t.Helper()
	var list []Kept
	for _, k := range kept {
		list = append(list, Kept{Module: k})
	}
	unlisted, unused, err := guardSwift(dir, packages, list)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "kept and unused", unused, []string{})
	return unlisted
}

func swiftError(t *testing.T, dir, packages string, wants ...string) {
	t.Helper()
	_, _, err := guardSwift(dir, packages, nil)
	if err == nil {
		t.Fatalf("no error, want one with %q", wants)
	}
	for _, w := range wants {
		contains(t, err.Error(), w)
	}
}

func swiftFixture(t *testing.T, name string) (dir, packages string) {
	return fixture(t, "swiftpm/"+name+"/app"), fixture(t, "swiftpm/"+name) + "/packages-static"
}

// swiftLock returns a Package.resolved with version 1.0.0 of the addresses.
func swiftLock(addresses ...string) string {
	var pins []string
	for _, a := range addresses {
		pins = append(pins, fmt.Sprintf(`{"identity": %q, "kind": "remoteSourceControl", "location": %q, "state": {"revision": "0000000", "version": "1.0.0"}}`, swiftIdentity(a), a))
	}
	return `{"pins": [` + strings.Join(pins, ",") + `], "version": 3}`
}

// needs returns a manifest that names the addresses.
func needs(addresses ...string) string {
	out := "let package = Package(dependencies: [\n"
	for _, a := range addresses {
		out += "  .package(url: \"" + a + "\", from: \"1.0.0\"),\n"
	}
	return out + "])\n"
}

// swiftDir makes an app with the packages a, b and c, of which a needs b. files are names and
// contents in turn; they come last.
func swiftDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	files = append([]string{
		".build/checkouts/a/Package.swift", needs("https://h.example/x/b"),
		".build/checkouts/b/Package.swift", needs(),
		".build/checkouts/c/Package.swift", needs(),
	}, files...)
	for i := 0; i < len(files); i += 2 {
		write(t, files[i+1], dir, filepath.FromSlash(files[i]))
	}
	return dir
}

const addrA, addrB, addrC = "https://h.example/x/a", "https://h.example/x/b", "https://h.example/x/c"

func TestSwiftRoot(t *testing.T) {
	remote := "x = {isa = XCRemoteSwiftPackageReference; repositoryURL = \"" + addrA + "\"; };"
	for file, want := range map[string]string{
		"Package.swift": "",
		"App.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved": "",
		"App.xcworkspace/xcshareddata/swiftpm/Package.resolved":                   "",
		swiftProjectFile: remote,
	} {
		dir := t.TempDir()
		write(t, want, dir, filepath.FromSlash(file))
		e, err := findEcosystem("", dir)
		if err != nil {
			t.Fatal(file, err)
		}
		equal(t, file, e.name, "swiftpm")
	}
	// Its libraries can come from CocoaPods.
	dir := t.TempDir()
	write(t, "x = {isa = PBXProject; };", dir, filepath.FromSlash(swiftProjectFile))
	equal(t, "project without packages", isSwiftRoot(dir), false)
	equal(t, "guard on it", swiftGuard(t, dir, ""), []string{})
	swiftError(t, t.TempDir(), "", "no Package.swift")
}

func TestSwiftName(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/Vapor/vapor.git":          "github.com/Vapor/vapor",
		"git@github.com:Vapor/vapor.git":              "github.com/Vapor/vapor",
		"https://github.com/Vapor/vapor/":             "github.com/Vapor/vapor",
		"https://github.com/Vapor/vapor.git/":         "github.com/Vapor/vapor",
		"https://GitHub.com/Vapor/vapor":              "github.com/Vapor/vapor",
		"https://name:secret@github.com/Vapor/vapor":  "github.com/Vapor/vapor",
		"ssh://git@github.com/Vapor/vapor.git":        "github.com/Vapor/vapor",
		"https://github.com/a/b.swift":                "github.com/a/b.swift",
		"https://git.example/group/sub/lib?token=x#y": "git.example/group/sub/lib",
		"file:///home/someone/repos/lib.git":          "lib",
		"/home/someone/repos/lib":                     "lib",
		`C:\repos\lib`:                                "lib",
		"../lib":                                      "lib",
	} {
		equal(t, address, swiftName(address), want)
	}
}

// The same pins in both forms, and with numbers that no SwiftPM has written yet.
func TestSwiftResolvedVersions(t *testing.T) {
	older := `{"object": {"pins": [
		{"package": "Other", "repositoryURL": "https://h.example/x/a.git", "state": {"branch": null, "revision": "0000000", "version": "1.0.0"}},
		{"repositoryURL": "https://h.example/x/b", "state": {"branch": "main", "revision": "1111111", "version": null}}]}, "version": %s}`
	newer := `{"pins": [
		{"identity": "a", "kind": "remoteSourceControl", "location": "https://h.example/x/a.git", "state": {"revision": "0000000", "version": "1.0.0"}},
		{"identity": "b", "kind": "remoteSourceControl", "location": "https://h.example/x/b", "state": {"branch": "main", "revision": "1111111"}}],
		"new": {"x": 1}, "version": %s}`
	for _, tt := range [][2]string{{older, "1"}, {older, "99"}, {newer, "2"}, {newer, "3"}, {newer, "99"}, {newer, `"4.1"`}} {
		dir := swiftDir(t, "Package.swift", needs(addrA), "Package.resolved", fmt.Sprintf(tt[0], tt[1]))
		p, err := loadSwift(dir, "")
		if err != nil {
			t.Fatal(tt[1], err)
		}
		var got []string
		for _, q := range p.packages {
			got = append(got, q.name+" "+q.version+" "+filepath.Base(q.dir))
		}
		equal(t, "version "+tt[1], got, []string{"h.example/x/a 1.0.0 a", "h.example/x/b 1111111 b"})
		equal(t, "a kept", swiftGuard(t, dir, "", "h.example/x/a"), []string{})
	}
}

func TestSwiftUnknownForms(t *testing.T) {
	state := `"state": {"revision": "0000000", "version": "1.0.0"}`
	for lock, want := range map[string]string{
		`{"version": 9}`:                       "list of pins",
		`{"packages": [], "version": 4}`:       "list of pins",
		`{"pins": null, "version": 3}`:         "list of pins",
		`{"pins": {"a": 1}, "version": 3}`:     "Package.resolved",
		`{"pins": [], "object": {"pins": []}}`: "list of pins",
		`<<<<<<< HEAD`:                         "Package.resolved",
		`{"pins": [{"identity": "a", "kind": "archive", "location": "https://h/x/a", ` + state + `}]}`: `"archive"`,
		`{"pins": [{"identity": "a", "location": "https://h/x/a", ` + state + `}]}`:                    "kind",
		`{"pins": [{"kind": "remoteSourceControl", "location": "https://h/x/a", ` + state + `}]}`:      "identity",
		`{"pins": [{"identity": "a", "kind": "remoteSourceControl", "location": "https://h/x/a"}]}`:    "no version",
		`{"object": {"pins": [{"package": "a", ` + state + `}]}}`:                                      "pin 1",
	} {
		swiftError(t, swiftDir(t, "Package.swift", needs(addrA), "Package.resolved", lock), "", want)
	}
}

// Names from the file become names of folders.
func TestSwiftHostileNames(t *testing.T) {
	for _, address := range []string{"https://h.example/x/..", "https://h.example/../a", "https://h.example/x/...git", "https://h.example/",
		"https://h.example", "..", "/", `C:\x\..`, "file:///x/..", "git@h.example:..", "https://h.example/x//a", "https://h.example/x/a\tb"} {
		swiftError(t, swiftDir(t, "Package.swift", needs(), "Package.resolved", swiftLock(address)), "", "pin 1")
		swiftError(t, swiftDir(t, "Package.swift", needs(), "Package.resolved",
			fmt.Sprintf(`{"object": {"pins": [{"repositoryURL": %q, "state": {"version": "1.0.0"}}]}}`, address)), "", "pin 1")
	}
	for _, pin := range [][2]string{{"a", "1.0.0"}, {"...", "1.0.0"}, {"../x.y", "1.0.0"}, {"x./etc", "1.0.0"}, {"x.y", "../../a"}, {"x.y", "/etc"}, {"x.y", ".."}, {`x.\y`, "1.0.0"}} {
		swiftError(t, swiftDir(t, "Package.swift", needs(), "Package.resolved",
			fmt.Sprintf(`{"pins": [{"identity": %q, "kind": "registry", "location": "", "state": {"version": %q}}]}`, pin[0], pin[1])), "", "pin 1")
	}
}

func TestSwiftGuard(t *testing.T) {
	dir, packages := swiftFixture(t, "app-transitive")
	base, top := "github.com/example/baselib", "github.com/example/toplib"
	equal(t, "nothing kept", swiftGuard(t, dir, packages), []string{base, top})
	equal(t, "toplib kept", swiftGuard(t, dir, packages, top), []string{})
	equal(t, "in other letters", swiftGuard(t, dir, packages, "github.com/Example/TopLib"), []string{})
	equal(t, "baselib kept", swiftGuard(t, dir, packages, base), []string{top})
	_, unused, err := guardSwift(dir, packages, []Kept{{Module: "github.com/Example/ghost"}})
	equal(t, "error", err, nil)
	equal(t, "ghost kept", unused, []string{"github.com/Example/ghost"})
}

func TestSwiftGuardFixtures(t *testing.T) {
	for name, want := range map[string]string{"app-mit": "minilib", "app-gpl": "minilib", "app-suspicious": "fmtlib", "app-vulnerable": "parselib",
		"app-objc": "MiniObjc", "app-binary": "BinKit", "app-macro": "genkit", "app-fixed": ""} {
		dir, packages := swiftFixture(t, name)
		unlisted := []string{}
		if want != "" {
			unlisted = []string{"github.com/example/" + want}
		}
		equal(t, name, swiftGuard(t, dir, packages), unlisted)
	}
	check(t, 0, "--dir", fixture(t, "swiftpm/app-fixed/app"), "--offline")
	dir, packages := swiftFixture(t, "app-mit")
	manifest := manifestFile(t, `{"version": 1, "kept": [{"ecosystem": "swiftpm", "module": "github.com/example/minilib", "reason": "x"}], "entries": []}`)
	check(t, 0, "--dir", dir, "--packages-dir", packages, "--manifest", manifest, "--offline")
}

func TestSwiftCheckFixed(t *testing.T) {
	res, _ := check(t, 0, "--dir", fixture(t, "swiftpm/app-fixed/app"), "--osv-dir", fixture(t, "swiftpm/app-fixed/osv"))
	equal(t, "statuses", statuses(t, res), map[string]string{"GHSA-0000-0000-0001": "check_by_hand", "GHSA-0000-0000-0002": "check_by_hand"})
}

// Every case is a manifest of the package a. The app names only a; b is explained by a or not.
func TestSwiftManifestForms(t *testing.T) {
	for manifest, edge := range map[string]bool{
		`.package(url: "https://h.example/x/b", from: "1.0.0")`:                     true,
		`.package(name: "url: x", url: "git@h.example:x/B.git", .branch("main"))`:   true,
		"Package.Dependency . package (\n  url :\n  \"https://h.example/x/b\"\n)":   true,
		`.package(url: #"https://h.example/x/b"#, from: "1.0.0")`:                   true,
		`.package(url: /* why */ "https://h.example/x/b", exact: "1.0.0")`:          true,
		`/* one /* two */ .package(url: "https://h.example/x/b", from: "1.0.0") */`: false,
		`// .package(url: "https://h.example/x/b", from: "1.0.0")`:                  false,
		`let s = ".package(url: \"https://h.example/x/b\", from: 1)"`:               false,
		`let s = #".package(url: "https://h.example/x/b", from: 1)"#`:               false,
		`.product(name: "B", package: "b")`:                                         false,
		`.package(url: "https://h.example/x/other", from: "1.0.0")`:                 false,
		`.package(url: base + "/b", from: "1.0.0")`:                                 false,
		`.package(path: "../b")`:                                                    false,
	} {
		dir := swiftDir(t, "Package.swift", needs(addrA), "Package.resolved", swiftLock(addrA, addrB), ".build/checkouts/a/Package.swift", manifest)
		want := []string{}
		if !edge { // nothing explains b, so it counts for itself
			want = []string{"h.example/x/b"}
		}
		equal(t, manifest, swiftGuard(t, dir, "", "h.example/x/a"), want)
	}
}

func TestSwiftManifestPerVersion(t *testing.T) {
	for _, name := range []string{"Package@swift-5.9.swift", "Package@swift-99.swift"} {
		dir := swiftDir(t, "Package.swift", needs(addrA), "Package.resolved", swiftLock(addrA, addrB),
			".build/checkouts/a/Package.swift", needs(), ".build/checkouts/a/"+name, needs(addrB))
		equal(t, name, swiftGuard(t, dir, "", "h.example/x/a"), []string{})
	}
}

// What the app names itself is not covered by another package that needs it too.
func TestSwiftNamed(t *testing.T) {
	lock := []string{"Package.resolved", swiftLock(addrA, addrB)}
	for name, files := range map[string][]string{
		"manifest":       {"Package.swift", needs(addrA, "git@h.example:x/B.git")},
		"other manifest": {"Package.swift", needs(addrA), "Package@swift-99.swift", needs(addrB)},
		"constant":       {"Package.swift", `let b = "https://h.example/x/b"; let p = [.package(url: b)]`},
		"local package":  {"Package.swift", `.package(path: "Local")`, "Local/Package.swift", needs(addrB)},
		"local of local": {"Package.swift", `.package(name: "l", path: "Local")`, "Local/Package.swift", `.package(path: "../Two")`, "Two/Package.swift", needs(addrB)},
	} {
		equal(t, name, swiftGuard(t, swiftDir(t, append(files, lock...)...), "", "h.example/x/a"), []string{"h.example/x/b"})
	}
	dir := swiftDir(t, append(lock, "Package.swift", needs(addrA), "Example/Package.swift", needs(addrB))...)
	equal(t, "a package that nothing names", swiftGuard(t, dir, "", "h.example/x/a"), []string{})
}

func TestSwiftCircle(t *testing.T) {
	dir := swiftDir(t, "Package.swift", needs(), "Package.resolved", swiftLock(addrA, addrB), ".build/checkouts/b/Package.swift", needs(addrA))
	equal(t, "nothing kept", swiftGuard(t, dir, ""), []string{"h.example/x/a", "h.example/x/b"})
}

// A package that nothing explains is a root, but not what it needs.
func TestSwiftUnexplained(t *testing.T) {
	dir := swiftDir(t, "Package.swift", needs(), "Package.resolved", swiftLock(addrA, addrC), ".build/checkouts/a/Package.swift", needs(),
		".build/checkouts/c/Package.swift", needs(addrA))
	equal(t, "nothing kept", swiftGuard(t, dir, ""), []string{"h.example/x/a", "h.example/x/c"})
	equal(t, "c kept", swiftGuard(t, dir, "", "h.example/x/c"), []string{})
}

func TestSwiftNoLock(t *testing.T) {
	swiftError(t, swiftDir(t, "Package.swift", needs(addrA)), "", "no Package.resolved", "swift package resolve")
	swiftError(t, swiftDir(t, "Package.swift", `.package(url: address, from: "1.0.0")`), "", "no Package.resolved")
	swiftError(t, swiftDir(t, "Package.swift", `.package(path: "L")`, "L/Package.swift", needs(addrA)), "", "no Package.resolved")
	equal(t, "no packages", swiftGuard(t, swiftDir(t, "Package.swift", "// "+needs()), ""), []string{})
}

func TestSwiftCheckouts(t *testing.T) {
	files := []string{"Package.swift", needs(addrC), "Package.resolved", swiftLock("https://h.example/x/D.git")}
	swiftError(t, swiftDir(t, files...), "", "h.example/x/D 1.0.0", "swift package resolve")
	swiftError(t, swiftDir(t, append(files, ".build/checkouts/D/README", "")...), "", "no Package.swift", "swift package resolve")
	equal(t, "in other letters", swiftGuard(t, swiftDir(t, append(files, ".build/checkouts/d/Package.swift", needs())...), ""), []string{"h.example/x/D"})
	for head, bad := range map[string]bool{"0000000\n": false, "1111111\n": true, "ref: refs/heads/main\n": false} {
		dir := swiftDir(t, append(files, ".build/checkouts/D/Package.swift", needs(), ".build/checkouts/D/.git/HEAD", head)...)
		if bad {
			swiftError(t, dir, "", "another revision")
		} else {
			equal(t, head, swiftGuard(t, dir, ""), []string{"h.example/x/D"})
		}
	}
}

func TestSwiftPinKinds(t *testing.T) {
	lock := `{"pins": [
		{"identity": "corp.lib", "kind": "registry", "location": "", "state": {"version": "2.0.0"}},
		{"identity": "a", "kind": "localSourceControl", "location": "/home/someone/a", "state": {"revision": "0000000", "version": "1.0.0"}},
		{"identity": "b", "kind": "remoteSourceControl", "location": "https://mirror.example/m/b2", "originalLocation": "https://h.example/x/b", "state": {"revision": "0000000"}}]}`
	dir := swiftDir(t, "Package.swift", `.package(id: "Corp.Lib", from: "2.0.0")`, "Package.resolved", lock,
		".build/checkouts/b2/Package.swift", needs(), ".build/registry/downloads/corp/lib/2.0.0/Package.swift", needs("/home/someone/a"))
	equal(t, "nothing kept", swiftGuard(t, dir, ""), []string{"a", "corp.lib", "mirror.example/m/b2"})
	equal(t, "corp.lib kept", swiftGuard(t, dir, "", "corp.lib"), []string{})
	remove(t, dir, ".build", "registry", "downloads", "corp", "lib", "2.0.0", "Package.swift")
	remove(t, dir, ".build", "registry", "downloads", "corp", "lib", "2.0.0")
	swiftError(t, dir, "", "corp.lib 2.0.0")
}

func TestSwiftLocksDisagree(t *testing.T) {
	inProject := "App.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved"
	inWorkspace := "App.xcworkspace/xcshareddata/swiftpm/Package.resolved"
	dir := swiftDir(t, inProject, swiftLock(addrA, addrB), inWorkspace, strings.Replace(swiftLock(addrA, addrC), "1.0.0", "1.0.1", 1))
	swiftError(t, dir, dir+"/.build", filepath.FromSlash(inProject), filepath.FromSlash(inWorkspace), "h.example/x/a")
	// Files that agree are taken together, and those of the packages say nothing about the app.
	dir = swiftDir(t, inProject, swiftLock(addrA, addrB), inWorkspace, swiftLock("https://H.example/x/A.git", addrC),
		".build/checkouts/a/Package.resolved", swiftLock("https://h.example/x/ghost"))
	equal(t, "together", swiftGuard(t, dir, dir+"/.build"), []string{"h.example/x/a", "h.example/x/b", "h.example/x/c"})
}

func TestSwiftXcode(t *testing.T) {
	lock := "App.xcworkspace/xcshareddata/swiftpm/Package.resolved"
	remote := func(address string) string {
		return "X /* XCRemoteSwiftPackageReference \"r\" */ = {\n isa = XCRemoteSwiftPackageReference;\n repositoryURL = \"" + address + "\";\n};\n"
	}
	workspace := func(items string) []string {
		return []string{"App.xcworkspace/contents.xcworkspacedata", `<?xml version="1.0" encoding="UTF-8"?><Workspace version="1.0">` + items + `</Workspace>`}
	}
	for name, files := range map[string][]string{
		"project":           {swiftProjectFile, remote(addrB)},
		"project below":     {"ios/" + swiftProjectFile, remote(addrB)},
		"local package":     {swiftProjectFile, "isa = XCLocalSwiftPackageReference; relativePath = Local/One;", "Local/One/Package.swift", needs(addrB)},
		"package below":     {"Packages/One/Package.swift", needs(addrB)},
		"workspace":         append(workspace(`<Group location="container:sub"><FileRef location="group:P.xcodeproj"/></Group>`), "sub/P.xcodeproj/project.pbxproj", remote(addrB)),
		"workspace package": append(workspace(`<FileRef location="group:Pods/One"/>`), "Pods/One/Package.swift", needs(addrB)),
	} {
		dir := swiftDir(t, append(files, lock, swiftLock(addrA, addrB))...)
		equal(t, name, swiftGuard(t, dir, dir+"/.build", "h.example/x/a"), []string{"h.example/x/b"})
	}
	// Packages in these folders are not the app's own.
	dir := swiftDir(t, lock, swiftLock(addrA, addrB), "Pods/P/Package.swift", needs(addrB), "sp/checkouts/b/Package.swift", needs(addrB), "sp/workspace-state.json", "{}")
	equal(t, "folders with packages", swiftGuard(t, dir, dir+"/.build", "h.example/x/a"), []string{})
	swiftError(t, dir, "", "--packages-dir", "-clonedSourcePackagesDirPath")

	swiftError(t, swiftDir(t, swiftProjectFile, remote(addrA)), "", "no Package.resolved", "xcodebuild")
	swiftError(t, swiftDir(t, swiftProjectFile, remote(addrC), lock, swiftLock(addrA)), "", "names the package c")
	swiftError(t, swiftDir(t, swiftProjectFile, "isa = XCRemoteSwiftPackageReference; address = x;"), "", "cannot read the addresses")
	swiftError(t, swiftDir(t, swiftProjectFile, `isa = PBXFileReference; path = "Packages/One";`, "Packages/One/Package.swift", needs(addrA)), "", "no Package.resolved")
	// Code of others in a folder, which the project does not use as a package.
	equal(t, "not in use", swiftGuard(t, swiftDir(t, swiftProjectFile, "", "Vendor/One/Package.swift", needs(addrA)), ""), []string{})
}

// After the last package is gone nothing in an Xcode app says SwiftPM. It is found when it is named.
func TestSwiftCheckWithoutPackages(t *testing.T) {
	for _, folder := range []string{"App.xcodeproj", "App.xcworkspace"} {
		dir := t.TempDir()
		write(t, "// !$*UTF8*$!\n{ objects = { }; }", dir, folder, "project.pbxproj")
		write(t, `{"version": 1, "kept": [], "entries": []}`, dir, "ThirdParty", "manifest.json")
		manifest := filepath.Join(dir, "ThirdParty", "manifest.json")
		for _, c := range []struct {
			args []string
			want int
		}{
			{[]string{"--ecosystem", "swiftpm", "--dir", dir}, 0},
			{[]string{"--ecosystem", "swiftpm", "--manifest", manifest}, 0},
			{[]string{"--dir", dir}, 2},
			{[]string{"--ecosystem", "swiftpm", "--dir", filepath.Join(dir, "ThirdParty")}, 2},
			{[]string{"--ecosystem", "npm", "--dir", dir}, 2},
		} {
			var out, errs bytes.Buffer
			if got := run(append([]string{"check", "--offline"}, c.args...), &out, &errs); got != c.want {
				t.Errorf("%s %q: exit %d, want %d: %s", folder, c.args[:1], got, c.want, &errs)
			}
		}
	}
}

func TestSwiftLeftoverLock(t *testing.T) {
	for named, want := range map[bool]string{false: "delete the file", true: "Xcode keeps the packages outside the app"} {
		dir := t.TempDir()
		project := "// !$*UTF8*$!\n{ objects = { }; }"
		if named {
			project = `{ A = { isa = XCRemoteSwiftPackageReference; repositoryURL = "https://github.com/example/a"; }; }`
		}
		write(t, project, dir, "App.xcodeproj", "project.pbxproj")
		write(t, `{"pins": [{"identity": "a", "kind": "remoteSourceControl", "location": "https://github.com/example/a", "state": {"version": "1.0.0", "revision": "abc"}}], "version": 3}`,
			dir, "App.xcodeproj", "project.xcworkspace", filepath.FromSlash(swiftResolved))
		if _, err := loadSwift(dir, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("named %v: %v, want %q", named, err, want)
		}
	}
}
