package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const minilibURL = "github.com/example/minilib"

func scanSwiftFixture(t *testing.T, name string, flags ...string) (*ScanResult, string) {
	t.Helper()
	dir, packages := swiftFixture(t, name)
	return scanWith(t, dir, append([]string{"--ecosystem", "swiftpm", "--packages-dir", packages}, flags...)...)
}

// swiftScanDir scans an app from swiftDir that names a and c. Of the packages a needs b. files
// are names and contents in turn. The records are by the last part of the address.
func swiftScanDir(t *testing.T, files ...string) (*ScanResult, map[string]*Dependency) {
	t.Helper()
	files = append([]string{"Package.swift", needs(addrA, addrC), "Package.resolved", swiftLock(addrA, addrB, addrC)}, files...)
	return swiftScanAt(t, swiftDir(t, files...), "")
}

func swiftScanAt(t *testing.T, dir, packages string) (*ScanResult, map[string]*Dependency) {
	t.Helper()
	res, err := scanSwift(dir, packages)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*Dependency{}
	for _, d := range res.Dependencies {
		byName[d.Module[strings.LastIndex(d.Module, "/")+1:]] = d
	}
	return res, byName
}

// swiftLib returns a manifest with a library of one target, and more targets behind it.
func swiftLib(name, more string) string {
	return `let package = Package(name: "x", products: [.library(name: "` + name + `", targets: ["` + name + `"])],
	targets: [.target(name: "` + name + `"),` + more + "])\n"
}

func TestSwiftScanMit(t *testing.T) {
	res, text := scanSwiftFixture(t, "app-mit", "--offline")
	equal(t, "ecosystem", res.Ecosystem, "swiftpm")
	equal(t, "app", res.AppModule, "App")
	equal(t, "reachability", res.Reachability, "files")
	d := one(t, res)
	equal(t, "module", d.Module, minilibURL)
	equal(t, "version", d.Version, "1.0.0")
	equal(t, "direct, used, test only", []bool{d.Direct, d.Used, d.TestOnly}, []bool{true, true, false})
	equal(t, "packages", d.Packages, []string{"Minilib"})
	equal(t, "packages in build", d.PackagesInBuild, []string{"Minilib"})
	equal(t, "symbols", d.Symbols, []string{"Minilib.*", "Minilib.truncate"})
	equal(t, "license", d.License.SPDX+" "+d.License.Category, "MIT permissive")
	equal(t, "license files", d.License.Files, []string{"LICENSE"})
	equal(t, "headers", d.License.HeaderSPDX, []string{"MIT"})
	equal(t, "lines", []int{d.LinesTotal, d.LinesImported, *d.LinesReachable}, []int{61, 61, 61})
	contains(t, text, `"flags": []`)
	contains(t, text, `"only_needed_by_this": []`)
	contains(t, text, `"advisories": null`)

	res, _ = scanSwiftFixture(t, "app-gpl", "--offline")
	equal(t, "GPL", one(t, res).License.Category, "ask")
}

// The same app and package, but in an Xcode project.
func TestSwiftScanXcode(t *testing.T) {
	want, _ := scanSwiftFixture(t, "app-mit", "--offline")
	from, packages := swiftFixture(t, "app-mit")
	dir := t.TempDir()
	copyDir(t, filepath.Join(from, "Sources", "App"), filepath.Join(dir, "App"))
	lock := read(t, from, "Package.resolved")
	write(t, lock, dir, "App.xcodeproj", "project.xcworkspace", "xcshareddata", "swiftpm", "Package.resolved")
	write(t, `x = {isa = XCRemoteSwiftPackageReference; repositoryURL = "https://github.com/example/minilib.git"; };`, dir, "App.xcodeproj", "project.pbxproj")
	got, _ := scanWith(t, dir, "--offline", "--packages-dir", packages)
	equal(t, "record", *one(t, got).LinesReachable, *one(t, want).LinesReachable)
	one(t, got).LinesReachable = one(t, want).LinesReachable
	equal(t, "record", *one(t, got), *one(t, want))
	equal(t, "app", got.AppModule, "App")
}

func TestSwiftImportForms(t *testing.T) {
	for src, want := range map[string]string{
		"import A":                                 "A",
		"import struct A.B":                        "A",
		"import newkind A.B":                       "A",
		"import A.B.C":                             "A",
		"@testable import A":                       "A",
		"@_exported import A\r\nimport B\r\n":      "A B",
		"public import A":                          "A",
		"@preconcurrency internal import A":        "A",
		"@_spi(Some) import A":                     "A",
		"@_spi(Some)\nimport A":                    "A",
		"import B; import A":                       "A B",
		"#if canImport(X)\nimport A\n#endif":       "A",
		"import/* c */A // import B":               "A",
		"import `A`":                               "A",
		"import Überall":                           "Überall",
		"\ufeffimport A":                           "A",
		"// import A":                              "",
		"/* /* */ import A */":                     "",
		`let s = "import A"`:                       "",
		"let s = \"\"\"\nimport A\n\"\"\"":         "",
		"x.import A":                               "",
		"important A":                              "",
		"let `import` = A":                         "",
		"import A\nstruct B {}":                    "A",
		"import func A.b\nimport B\nlet a = 1 // ": "A B",
	} {
		equal(t, src, strings.Join(swiftImports([]byte(src)), " "), want)
	}
}

func TestSwiftSymbols(t *testing.T) {
	_, d := swiftScanDir(t, ".build/checkouts/a/Package.swift", swiftLib("A", ""),
		"Sources/App/a.swift", "import struct A.One\nlet x = A.Two(), y = other.Three // A.Four\nlet z = \"A.Five\"", "Sources/App/b.swift", "let x = A.Six")
	equal(t, "symbols", d["a"].Symbols, []string{"A.One", "A.Two"})
}

func TestSwiftObjcImport(t *testing.T) {
	res, _ := scanSwiftFixture(t, "app-objc", "--offline")
	d := one(t, res)
	equal(t, "used", d.Used, true)
	equal(t, "packages", d.Packages, []string{"MiniObjc"})
	equal(t, "symbols", d.Symbols, []string{"MiniObjc.*"})
	equal(t, "flags", d.Flags, []string{"objc"})

	// The header has another folder and another name than the target.
	lib := []string{".build/checkouts/a/Package.swift", `let package = Package(products: [.library(name: "Kit", targets: ["KitObjC"])],
		targets: [.target(name: "KitObjC", path: "src", publicHeadersPath: "public"), .target(name: "Hidden")])`,
		".build/checkouts/a/src/x.m", "@implementation KTView\n@end", ".build/checkouts/a/src/public/KitUI/View.h", "", ".build/checkouts/a/src/public/Plain.h", "",
		".build/checkouts/a/src/Inner.h", ""}
	for src, want := range map[string]bool{
		"#import <KitUI/View.h>":        true,
		"#import \"KitUI/View.h\"":      true,
		"#include \"Plain.h\"":          true,
		"#import <Plain.h>":             true,
		"@import KitObjC;":              true,
		"#import \"Inner.h\"":           false,
		"// #import <KitUI/View.h>":     false,
		"/* /* */\n#import \"Plain.h\"": true,
		"@import Hidden;":               false,
	} {
		_, d := swiftScanDir(t, append(lib, "Sources/App/main.m", src)...)
		equal(t, src, d["a"].Used, want)
	}
}

func TestSwiftFlags(t *testing.T) {
	res, _ := scanSwiftFixture(t, "app-binary", "--offline")
	equal(t, "app-binary", one(t, res).Flags, []string{"binary"})
	equal(t, "app-binary used", one(t, res).Used, true)
	res, _ = scanSwiftFixture(t, "app-macro", "--offline")
	equal(t, "app-macro", one(t, res).Flags, []string{"build_plugin", "macro"})
	equal(t, "app-macro targets", one(t, res).PackagesInBuild, []string{"Genkit", "GenkitMacros", "GenkitPlugin"})
	res, _ = scanSwiftFixture(t, "app-suspicious", "--offline")
	equal(t, "app-suspicious", one(t, res).Flags, []string{"net"})

	_, d := swiftScanDir(t, "Sources/App/a.swift", "import A", ".build/checkouts/a/Package.swift",
		`let package = Package(products: [.library(name: "A", targets: ["A"])], targets: [
			.target(name: "A", resources: [.process("x")], swiftSettings: [.unsafeFlags(["-O"])]), .macro(name: "M")])`,
		".build/checkouts/a/Sources/A/a.swift", "", ".build/checkouts/a/Sources/M/a.swift", "dlopen()")
	equal(t, "flags of the targets in use", d["a"].Flags, []string{"resources", "unsafe_flags"})
	_, d = swiftScanDir(t, "Sources/App/a.swift", "import A", ".build/checkouts/a/Package.swift",
		swiftLib("A", "")+"for t in package.targets { t.swiftSettings = [.unsafeFlags([])] }", ".build/checkouts/a/Sources/A/a.swift", "")
	equal(t, "flags for all targets", d["a"].Flags, []string{"unsafe_flags"})
}

func TestAppleFlags(t *testing.T) {
	for _, tt := range [][3]string{
		{"a.swift", "let a = 1", ""},
		{"a.swift", `NSClassFromString("X")`, "dynamic_lookup"},
		{"a.swift", `NSSelectorFromString("X")`, "dynamic_lookup"},
		{"a.swift", "dlopen(nil, 0)", "dynamic_lookup"},
		{"a.swift", "@objc public dynamic var x = 1", "dynamic_lookup"},
		{"a.swift", "method_exchangeImplementations(a, b)", "dynamic_lookup"},
		{"a.swift", `// NSClassFromString dlopen`, ""},
		{"a.swift", `let s = "dlopen URLSession"`, ""},
		{"a.swift", "URLSession.shared", "net"},
		{"a.swift", "import Network", "net"},
		{"a.swift", "let p = Process()", "exec"},
		{"a.swift", "Darwin.system(x)", "exec"},
		{"a.swift", "Font.system(size: 3)", ""},
		{"a.swift", "FileManager.default", "fs"},
		{"a.swift", "try data.write(to: url)", "fs"},
		{"a.swift", "try Data(contentsOf: url)", "fs net"},
		{"a.swift", "list.append(contentsOf: other)", ""},
		{"a.m", "", "objc"},
		{"a.m", "/* /* */ dlopen(0, 0);", "dynamic_lookup objc"},
		{"a.m", "[NSURLSession sharedSession]; [NSFileManager defaultManager]; [NSTask new];", "exec fs net objc"},
		{"a.mm", "", "objc"},
		{"a.c", "", "c_code"},
		{"a.cpp", "", "c_code"},
		{"a.h", "int f(void);", "c_code"},
		{"a.h", "//\n//  Lib.h\n//\n", ""},
		{"a.h", "@interface A\n@end", "objc"},
		{"a.S", "", "asm"},
		{"a.s", "", "asm"},
		{"a.storyboard", "", "resources"},
		{"a.xcassets/x.json", "", "resources"},
		{"X.xcframework/Info.plist", "", "binary"},
		{"libx.a", "", "binary"},
		{"README.md", "dlopen", ""},
	} {
		dir := t.TempDir()
		write(t, tt[1], dir, filepath.FromSlash(tt[0]))
		equal(t, tt[0]+" "+tt[1], strings.Join(appleFlags([]string{filepath.Join(dir, filepath.FromSlash(tt[0]))}).sorted(), " "), tt[2])
	}
	dir := t.TempDir()
	write(t, "int f(void);", dir, "a.h")
	write(t, "", dir, "a.m")
	equal(t, "plain header of Objective-C", appleFlags([]string{filepath.Join(dir, "a.h"), filepath.Join(dir, "a.m")}).sorted(), []string{"objc"})
	equal(t, "folder and missing file", appleFlags([]string{filepath.Join(dir, "X.xcframework"), filepath.Join(dir, "gone.swift")}).sorted(), []string{"binary"})
}

// swiftTwo is a package with two targets that do not need each other, a third that the first
// needs, and tests.
const swiftTwo = `let package = Package(products: [.library(name: "One", targets: ["One"]), .library(name: "Two", targets: ["Two"])], targets: [
	.target(name: "One", dependencies: ["Core", .product(name: "B", package: "b", condition: .when(platforms: [.iOS]))]),
	.target(name: "Two"), .target(name: "Core"), .testTarget(name: "OneTests", dependencies: ["One"])])`

func swiftTwoFiles() []string {
	return []string{
		".build/checkouts/a/Package.swift", swiftTwo + needs(addrB), ".build/checkouts/a/Sources/One/a.swift", "1\n", ".build/checkouts/a/Sources/Two/a.swift", "1\n2\ndlopen\n",
		".build/checkouts/a/Sources/Core/a.swift", "1\n2\n3\n4\n", ".build/checkouts/a/Tests/OneTests/a.swift", "1\n",
		".build/checkouts/b/Package.swift", swiftLib("B", ""), ".build/checkouts/b/Sources/B/b.swift", "1\n2\n",
	}
}

func TestSwiftOneTarget(t *testing.T) {
	_, d := swiftScanDir(t, append(swiftTwoFiles(), "Sources/App/a.swift", "import One")...)
	equal(t, "lines", []int{d["a"].LinesTotal, d["a"].LinesImported, *d["a"].LinesReachable}, []int{8, 5, 5})
	equal(t, "targets", d["a"].PackagesInBuild, []string{"Core", "One"})
	equal(t, "flags", d["a"].Flags, []string{})
	equal(t, "b", []any{d["b"].Used, *d["b"].LinesReachable, d["b"].Direct}, []any{true, 2, false})
	equal(t, "only needed by a", d["a"].OnlyNeededByThis, []string{"h.example/x/b"})
	equal(t, "c", []any{d["c"].Used, *d["c"].LinesReachable, d["c"].TestOnly}, []any{true, 0, false}) // nothing is known of it

	// The app names b too. The target of a that needs b is not in use.
	app := []string{"Package.swift", needs(addrA, addrB, addrC), "Sources/App/a.swift", "import Two"}
	_, d = swiftScanDir(t, append(swiftTwoFiles(), app...)...)
	equal(t, "b for another target", d["b"].Used, false)
	_, d = swiftScanDir(t, append(append(swiftTwoFiles(), app...), ".build/checkouts/a/Package.swift", strings.ReplaceAll(swiftTwo, `name: "B"`, "name: b")+needs(addrB))...)
	equal(t, "b for a reason that cannot be read", d["b"].Used, true)
	_, d = swiftScanDir(t, append(append(swiftTwoFiles(), app...), ".build/checkouts/a/Package.swift", strings.ReplaceAll(swiftTwo, `name: "B"`, `name: "Z"`)+needs(addrB))...)
	equal(t, "b for a reason that is not there", d["b"].Used, true)
}

func TestSwiftComputedManifest(t *testing.T) {
	files := []string{".build/checkouts/a/Sources/One/a.swift", "1\n", ".build/checkouts/a/Sources/Two/a.swift", "1\n2\n", ".build/checkouts/a/Tests/OneTests/a.swift", "1\n",
		".build/checkouts/a/Package.swift", ""}
	for _, tt := range []struct {
		manifest, app string
		used          bool
		lines         int
	}{
		{`let t = names.map { Target.target(name: $0) }`, "import One", true, 3},
		{`let t = names.map { Target.target(name: $0) }`, "", true, 3},
		{swiftLib("Two", `.target(name: "Two", dependencies: shared), .target(name: "One")`), "import Two", true, 3},
		{swiftLib("Two", `.target(name: "Two", dependencies: ["Two"] + shared), .target(name: "One")`), "import Two", true, 3},
		{swiftLib("Two", `.target(name: "Two", dependencies: [shared]), .target(name: "One")`), "import Two", true, 3},
		{swiftLib("Two", `.target(name: "Two", dependencies: [.target(name: one)]), .target(name: "One")`), "import Two", true, 3},
		{swiftLib("Two", `.target(name: "Two", dependencies: [.target(name: one)]), .target(name: "One")`), "", false, 0},
		{swiftLib("Two", `.target(name: "Two", plugins: shared), .target(name: "One")`), "import Two", true, 3},
		{`let p = Package(products: [.library(name: "One", targets: names)], targets: [.target(name: "One"), .target(name: "Two")])`, "import One", true, 3},
		{swiftLib("Two", `.target(name: "Two", dependencies: shared), .target(name: "One")`), "", false, 0},
		{swiftLib("One", `.target(name: "Two", path: somewhere)`), "import One", true, 3},
	} {
		files[len(files)-1] = tt.manifest
		_, d := swiftScanDir(t, append(files, "Sources/App/a.swift", tt.app)...)
		equal(t, tt.manifest+tt.app, []any{d["a"].Used, *d["a"].LinesReachable, d["a"].LinesTotal, d["a"].Flags}, []any{tt.used, tt.lines, 3, []string{"computed_manifest"}})
	}
	// What another target needs does not matter.
	files[len(files)-1] = swiftLib("One", `.target(name: "Two", dependencies: shared)`)
	_, d := swiftScanDir(t, append(files, "Sources/App/a.swift", "import One")...)
	equal(t, "flags", d["a"].Flags, []string{})
	equal(t, "lines", []int{*d["a"].LinesReachable, d["a"].LinesTotal}, []int{1, 3})
	// A list of needs in a variable is not a target, and a target can be in several manifests.
	files[len(files)-1] = `let needs: [Target.Dependency] = [.target(name: "One"), .product(name: "B", package: "b")]` + swiftLib("One", "")
	_, d = swiftScanDir(t, append(files, "Sources/App/a.swift", "import One", ".build/checkouts/a/Package@swift-99.swift", swiftLib("Two", ""))...)
	equal(t, "flags", d["a"].Flags, []string{})
	equal(t, "lines", []int{*d["a"].LinesReachable, d["a"].LinesTotal}, []int{1, 3})
}

func TestSwiftTargetFolders(t *testing.T) {
	for _, tt := range []struct {
		target string
		lines  int
		files  []string
	}{
		{`.target(name: "A")`, 1, []string{"Source/A/a.swift"}},
		{`.target(name: "A")`, 1, []string{"src/A/a.swift"}},
		{`.target(name: "A")`, 1, []string{"Sources/a.swift"}},
		{`.target(name: "A", path: ".", exclude: ["Demo", "x.swift"])`, 1, []string{"a.swift", "Demo/a.swift", "x.swift", ".hidden/a.swift"}},
		{`.target(name: "A", path: "Lib", sources: ["one", "b.swift"])`, 2, []string{"Lib/one/a.swift", "Lib/b.swift", "Lib/c.swift"}},
		{`.target(name: "A", path: "../c")`, 1, []string{"a.swift", "../c/b.swift", "../c/c.swift"}}, // outside: the whole package
	} {
		files := []string{"Sources/App/a.swift", "import A", ".build/checkouts/a/Package.swift", `let package = Package(products: [.library(name: "A", targets: ["A"])], targets: [` + tt.target + "])"}
		for _, f := range tt.files {
			files = append(files, ".build/checkouts/a/"+f, "1\n")
		}
		_, d := swiftScanDir(t, files...)
		equal(t, tt.target, d["a"].LinesTotal, tt.lines)
		equal(t, tt.target, d["a"].Used, true)
	}
}

func TestSwiftBinary(t *testing.T) {
	remote := `let package = Package(products: [.library(name: "Kit", targets: ["KitBinary"])], targets: [.binaryTarget(name: "KitBinary", url: "https://h.example/k.zip", checksum: "0")])`
	app := []string{"Sources/App/a.swift", "import RealKit", ".build/checkouts/a/Package.swift", remote}
	_, d := swiftScanDir(t, app...)
	equal(t, "not downloaded", d["a"].Flags, []string{"binary", "not_restored"})
	equal(t, "not downloaded", d["a"].Used, true)
	for _, folder := range []string{"a/KitBinary", "a"} {
		_, d = swiftScanDir(t, append(app, ".build/artifacts/"+folder+"/K.xcframework/ios/RealKit.framework/Info.plist", "")...)
		equal(t, folder, d["a"].Flags, []string{"binary"})
		equal(t, folder, d["a"].Packages, []string{"RealKit"})
	}
	app[1] = "import RealKit\nimport Inner"
	_, d = swiftScanDir(t, append(app, ".build/artifacts/a/KitBinary/K.xcframework/ios/Headers/module.modulemap", "// module No {}\nmodule RealKit {\n module Inner {}\n}")...)
	equal(t, "module map", d["a"].Packages, []string{"RealKit"})
}

// What an app can use without an import. A false "unused" is the worst mistake.
func TestSwiftUnseen(t *testing.T) {
	plain := swiftLib("A", "")
	src := ".build/checkouts/a/Sources/A/a.swift"
	for _, tt := range []struct {
		name  string
		used  bool
		files []string
	}{
		{"nothing", false, []string{src, "class Foo {}"}},
		{"command plugin", true, []string{src, "", ".build/checkouts/a/Package.swift", swiftLib("A", "") + `let p: [Product] = [.plugin(name: "P", targets: ["P"])]
			let t: [Target] = [.plugin(name: "P", capability: .command(intent: .sourceCodeFormatting()))]`}},
		{"build plugin that is not named", false, []string{src, "", ".build/checkouts/a/Package.swift", swiftLib("A", "") + `let p: [Product] = [.plugin(name: "P", targets: ["P"])]
			let t: [Target] = [.plugin(name: "P", capability: .buildTool())]`, ".build/checkouts/a/Plugins/P/p.swift", ""}},
		{"build plugin", true, []string{"Package.swift", needs(addrA, addrC) + `let t: [Target] = [.target(name: "App", plugins: [.plugin(name: "P", package: "a")])]`,
			src, "", ".build/checkouts/a/Package.swift", swiftLib("A", "") + `let p: [Product] = [.plugin(name: "P", targets: ["Q"])]
			let t: [Target] = [.plugin(name: "Q", capability: .buildTool())]`, ".build/checkouts/a/Plugins/Q/p.swift", ""}},
		{"build plugin in Xcode", true, []string{swiftProjectFile, `x = {isa = XCSwiftPackageProductDependency; productName = "plugin:P"; };`,
			src, "", ".build/checkouts/a/Package.swift", swiftLib("A", "") + `let p: [Product] = [.plugin(name: "P", targets: ["P"])]
			let t: [Target] = [.plugin(name: "P", capability: .buildTool())]`, ".build/checkouts/a/Plugins/P/p.swift", ""}},
		{"program", true, []string{src, "", ".build/checkouts/a/Package.swift", swiftLib("A", "") + `let p: Product = .executable(name: "tool", targets: ["A"])`}},
		{"load", true, []string{".build/checkouts/a/Sources/A/a.m", "+ (void)load { }"}},
		{"load in a comment", false, []string{".build/checkouts/a/Sources/A/a.m", "// + (void)load { }"}},
		{"constructor", true, []string{".build/checkouts/a/Sources/A/a.c", "__attribute__((constructor)) static void f(void) {}"}},
		{"library without source", true, []string{src, "", ".build/checkouts/a/Package.swift", `let package = Package(products: [.library(name: "A", targets: ["A"])],
			targets: [.target(name: "A", dependencies: ["B"]), .binaryTarget(name: "B", path: "B.xcframework")])`, ".build/checkouts/a/B.xcframework/Info.plist", ""}},
		{"storyboard with the module", true, []string{src, "", "App/Main.storyboard", `<view customClass="Foo" customModule="A"/>`}},
		{"storyboard without the module", true, []string{".build/checkouts/a/Sources/A/a.h", "@interface Foo : UIView", "App/Main.storyboard", `<view customClass="Foo"/>`}},
		{"property list", true, []string{src, "", "App/Info.plist", "<string>A.Scene</string>"}},
		{"name in a text", true, []string{src, "class Foo {}", "Sources/App/a.swift", `NSClassFromString("Foo")`}},
		{"name in a text with the module", true, []string{src, "", "Sources/App/a.m", `NSClassFromString(@"A.Foo")`}},
		{"a text alone", false, []string{src, "class Foo {}", "Sources/App/a.swift", `print("Foo", "A.Foo")`}},
		{"bridging header", true, []string{".build/checkouts/a/Sources/A/include/A/a.h", "", "App/App-Bridging-Header.h", "#import <A/a.h>"}},
		{"alias", true, []string{src, "", "Package.swift", needs(addrA, addrC) + `let d = Target.Dependency.product(name: "A", package: "a", moduleAliases: ["A": "OtherA"])`, "Sources/App/a.swift", "import OtherA"}},
	} {
		_, d := swiftScanDir(t, append([]string{".build/checkouts/a/Package.swift", plain}, tt.files...)...)
		equal(t, tt.name, d["a"].Used, tt.used)
	}
	// A package that nobody names and nobody needs is there for a reason that was not found.
	_, d := swiftScanDir(t, "Package.swift", needs(addrC), ".build/checkouts/a/Package.swift", plain, src, "")
	equal(t, "without a reason", []bool{d["a"].Used, d["a"].Direct}, []bool{true, false})
}

func TestSwiftTestOnly(t *testing.T) {
	lib := []string{".build/checkouts/a/Package.swift", swiftLib("A", "") + needs(addrB), ".build/checkouts/a/Sources/A/a.swift", ""}
	for _, tt := range []struct {
		files []string
		want  bool
	}{
		{[]string{"Tests/AppTests/a.swift", "@testable import A"}, true},
		{[]string{"AppUITests/a.swift", "import A"}, true},
		{[]string{"Spec/a.swift", "import A", "Package.swift", needs(addrA) + `let t = [.testTarget(name: "S", path: "Spec")]`}, true},
		{[]string{"Tests/AppTests/a.swift", "import A", "Sources/App/a.swift", "import A"}, false},
		{[]string{"Sources/App/a.swift", "import A"}, false},
		{[]string{"Contests/x/a.swift", "import A"}, false},
	} {
		_, d := swiftScanDir(t, append(lib, tt.files...)...)
		equal(t, tt.files[0], []bool{d["a"].Used, d["a"].TestOnly, d["b"].TestOnly}, []bool{true, tt.want, tt.want})
	}
}

func TestSwiftSkippedFolders(t *testing.T) {
	lib := []string{".build/checkouts/a/Package.swift", swiftLib("A", ""), ".build/checkouts/a/Sources/A/a.swift", ""}
	for folder, want := range map[string]bool{
		"Pods/X": false, "Carthage/Checkouts": false, "DerivedData": false, ".hidden": false, "node_modules": false, "App.xcodeproj": true, "Other": true,
	} {
		_, d := swiftScanDir(t, append(lib, folder+"/a.swift", "import A")...)
		equal(t, folder, d["a"].Used, want)
	}
	res, _ := swiftScanDir(t, append(lib, "Cartfile", "", "Libs/X.xcframework/Info.plist", "", "Libs/libz.a", "")...)
	equal(t, "added by hand", res.NotCovered, []string{"Cartfile", "Libs/X.xcframework", "Libs/libz.a"})
}

// Source of the app that is outside its folder.
func TestSwiftOutside(t *testing.T) {
	lock := swiftLock(addrA)
	for name, project := range map[string]string{
		"file":        `F = {isa = PBXFileReference; path = Shared/a.swift; sourceTree = "<group>"; }; G /* a (b) */ = {isa = PBXGroup; children = (F /* a.swift */, ); path = ../..; sourceTree = "<group>"; };`,
		"folder":      `F = {isa = PBXFileSystemSynchronizedRootGroup; explicitFileTypes = {}; path = ../../Shared; sourceTree = "<group>"; };`,
		"source root": `F = {isa = PBXFileReference; path = ../../Shared; sourceTree = SOURCE_ROOT; };`,
	} {
		dir := t.TempDir()
		write(t, "import A", dir, "Shared", "a.swift")
		app := filepath.Join(dir, "apps", "one")
		write(t, "objects = {"+project+"};", app, "App.xcodeproj", "project.pbxproj")
		write(t, lock, app, "App.xcodeproj", "project.xcworkspace", "xcshareddata", "swiftpm", "Package.resolved")
		write(t, needs(addrA), app, "Local", "Package.swift")
		write(t, swiftLib("A", ""), dir, "sp", "checkouts", "a", "Package.swift")
		write(t, "", dir, "sp", "checkouts", "a", "Sources", "A", "a.swift")
		_, d := swiftScanAt(t, app, filepath.Join(dir, "sp"))
		equal(t, name, []bool{d["a"].Used, d["a"].Direct}, []bool{true, true})
		if name != "file" {
			continue
		}
		write(t, "", dir, "Shared", "a.swift")
		_, d = swiftScanAt(t, app, filepath.Join(dir, "sp"))
		equal(t, "without the import", d["a"].Used, false)
	}
	// A package of the app in a folder beside it.
	dir := t.TempDir()
	write(t, `let p = Package(dependencies: [.package(path: "../kit")])`, dir, "app", "Package.swift")
	write(t, lock, dir, "app", "Package.resolved")
	write(t, needs(addrA), dir, "kit", "Package.swift")
	write(t, "import A", dir, "kit", "Sources", "Kit", "a.swift")
	write(t, swiftLib("A", ""), dir, "app", ".build", "checkouts", "a", "Package.swift")
	write(t, "", dir, "app", ".build", "checkouts", "a", "Sources", "A", "a.swift")
	_, d := swiftScanAt(t, filepath.Join(dir, "app"), "")
	equal(t, "local package", d["a"].Packages, []string{"A"})
}

// A checkout is not trusted: nothing outside it is read, and links in it do not go in circles.
func TestSwiftLinks(t *testing.T) {
	dir := swiftDir(t, "Package.swift", needs(addrA), "Package.resolved", swiftLock(addrA), "Sources/App/a.swift", "import A",
		".build/checkouts/a/Package.swift", swiftLib("A", ""), ".build/checkouts/a/Sources/A/a.swift", "1\n", ".build/checkouts/a/Shared/b.swift", "1\n2\n",
		"secret/s.swift", "1\n2\n3\n// SPDX-License-Identifier: X-1", "secret/LICENSE", "SPDX-License-Identifier: X-1")
	a := filepath.Join(dir, ".build", "checkouts", "a")
	link := func(to, at string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(a, filepath.FromSlash(at))); err != nil {
			t.Skip("no links on this computer: ", err)
		}
	}
	link(filepath.Join(dir, "secret"), "Sources/A/out")
	link(filepath.Join(dir, "secret", "s.swift"), "Sources/A/s.swift")
	link(filepath.Join("..", "..", "Shared"), "Sources/A/in")
	link(".", "Sources/A/round")
	link("nowhere", "Sources/A/broken")
	link(filepath.Join(dir, "secret", "LICENSE"), "LICENSE")
	// The same with a relative path to the app.
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	full, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	dirs := []string{dir}
	if rel, err := filepath.Rel(here, full); err == nil {
		dirs = append(dirs, rel)
	}
	for _, dir := range dirs {
		_, d := swiftScanAt(t, dir, "")
		equal(t, "lines", []int{d["a"].LinesTotal, *d["a"].LinesReachable}, []int{3, 3})
		equal(t, "license", d["a"].License.SPDX+" "+d["a"].License.Category, "unknown ask")
		equal(t, "headers", d["a"].License.HeaderSPDX, []string{})
	}
	remove(t, a, "Package.swift")
	link(filepath.Join(dir, "Package.swift"), "Package.swift")
	if _, err := scanSwift(dir, ""); err == nil {
		t.Error("a manifest outside the checkout was read")
	}
}

func TestSwiftScanVulnerable(t *testing.T) {
	seen := osvServer(t, "{}")
	res, _ := scanSwiftFixture(t, "app-vulnerable", "--osv-dir", fixture(t, "swiftpm/app-vulnerable/osv"))
	d := one(t, res)
	equal(t, "advisories", len(d.Advisories), 1)
	equal(t, "advisory", []string{d.Advisories[0].ID, d.Advisories[0].Fixed, d.Advisories[0].Status}, []string{"GHSA-0000-0000-0001", "1.0.1", "affected"})
	equal(t, "requests with saved files", len(*seen), 0)
	res, _ = scanSwiftFixture(t, "app-vulnerable")
	equal(t, "without --public", one(t, res).Advisories == nil, true)
	res, _ = scanSwiftFixture(t, "app-vulnerable", "--public", "github.com/other/*")
	equal(t, "with another pattern", one(t, res).Advisories == nil, true)
	equal(t, "requests", len(*seen), 0)
	res, _ = scanSwiftFixture(t, "app-vulnerable", "--public", "github.com/example/*")
	equal(t, "requests with --public", len(*seen), 1)
	equal(t, "package", (*seen)[0]["package"], any(map[string]any{"name": "github.com/example/parselib", "ecosystem": "SwiftURL"}))
	equal(t, "version", (*seen)[0]["version"], any("1.0.0"))
	equal(t, "nothing found", one(t, res).Advisories, []Advisory{})
}

func TestSwiftScanRevision(t *testing.T) {
	seen := osvServer(t, "{}")
	revision := "0123456789012345678901234567890123456789"
	dir := swiftDir(t, "Package.swift", needs(addrA), "Package.resolved",
		`{"pins": [{"identity": "a", "kind": "remoteSourceControl", "location": "`+addrA+`", "state": {"branch": "main", "revision": "`+revision+`"}}], "version": 99}`)
	res, text := scanWith(t, dir, "--public", "*")
	equal(t, "version", one(t, res).Version, revision)
	equal(t, "requests", len(*seen), 0)
	contains(t, text, `"advisories": null`)
}

func TestSwiftScanSame(t *testing.T) {
	res, first := scanSwiftFixture(t, "app-transitive", "--offline")
	equal(t, "modules", modules(res), []string{"github.com/example/baselib 1.0.0", "github.com/example/toplib 1.0.0"})
	equal(t, "direct", []bool{res.Dependencies[0].Direct, res.Dependencies[1].Direct}, []bool{false, true})
	equal(t, "used", []bool{res.Dependencies[0].Used, res.Dependencies[1].Used}, []bool{true, true})
	equal(t, "only needed by toplib", res.Dependencies[1].OnlyNeededByThis, []string{"github.com/example/baselib"})
	for i := 0; i < 20; i++ {
		_, again := scanSwiftFixture(t, "app-transitive", "--offline")
		equal(t, "second scan", again, first)
	}
	res, text := scanSwiftFixture(t, "app-fixed", "--offline")
	equal(t, "app-fixed", len(res.Dependencies), 0)
	contains(t, text, `"dependencies": []`)
}
