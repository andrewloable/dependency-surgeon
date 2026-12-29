package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// podLockOf writes a Podfile.lock. direct has the names in the Podfile, and an item is a pod
// with its needs, as in "A B C".
func podLockOf(direct string, items ...string) string {
	lock := "PODS:\n"
	for _, item := range items {
		names := strings.Fields(item)
		if len(names) == 1 {
			lock += "  - " + names[0] + " (1.0.0)\n"
			continue
		}
		lock += "  - " + names[0] + " (1.0.0):\n    - " + strings.Join(names[1:], "\n    - ") + "\n"
	}
	return lock + "\nDEPENDENCIES:\n  - " + strings.Join(strings.Fields(direct), "\n  - ") + "\n"
}

// podApp makes an app from a Podfile.lock and files, each with its path, a line end and its text.
func podApp(t *testing.T, lock string, files ...string) string {
	t.Helper()
	dir := podDir(t, lock)
	write(t, lock, dir, "Pods", "Manifest.lock")
	for _, f := range files {
		name, text, _ := strings.Cut(f, "\n")
		write(t, text, dir, filepath.FromSlash(name))
	}
	return dir
}

// podScan scans an app twice, and both have to give the same text.
func podScan(t *testing.T, dir string) (*ScanResult, string) {
	t.Helper()
	res, text := scanWith(t, dir, "--ecosystem", "cocoapods", "--offline")
	_, again := scanWith(t, dir, "--ecosystem", "cocoapods", "--offline")
	equal(t, "second scan", again, text)
	for _, null := range []string{`"packages": null`, `"symbols": null`, `"flags": null`, `"only_needed_by_this": null`, `"packages_in_build": null`, `"header_spdx": null`, `"files": null`} {
		if strings.Contains(text, null) {
			t.Errorf("the output has %s", null)
		}
	}
	return res, text
}

func podUsed(res *ScanResult) []string {
	used := []string{}
	for _, d := range res.Dependencies {
		if d.Used {
			used = append(used, d.Module)
		}
	}
	return used
}

func TestPodScanMit(t *testing.T) {
	res, text := podScan(t, fixture(t, "cocoapods/app-mit/app"))
	d := one(t, res)
	equal(t, "module", []string{d.Module, d.Version, filepath.Base(d.Dir)}, []string{"ExampleMiniLib", "1.0.0", "ExampleMiniLib"})
	equal(t, "direct, used, test_only", []bool{d.Direct, d.Used, d.TestOnly}, []bool{true, true, false})
	equal(t, "packages", d.Packages, []string{"ExampleMiniLib"})
	equal(t, "license", []string{d.License.SPDX, d.License.Category}, []string{"MIT", "permissive"})
	equal(t, "flags", d.Flags, []string{"objc", "trunk_read_only"})
	equal(t, "lines", []int{d.LinesTotal, d.LinesImported}, []int{108, 108})
	equal(t, "reachability", []string{res.Ecosystem, res.Reachability, res.UsageConfidence}, []string{"cocoapods", "none", ""})
	contains(t, text, `"lines_reachable": null`)
	contains(t, text, `"advisories": null`)
}

func TestPodScanFixtures(t *testing.T) {
	for name, want := range map[string][]string{
		"app-gpl": {"ExampleMiniLib", "GPL-3.0"}, "app-suspicious": {"ExampleFmtLib", "MIT"}, "app-vulnerable": {"ExampleParseLib", "MIT"},
		"app-subspec": {"Example-Kit", "MIT"}, "app-swizzle": {"ExampleSwizzle", "MIT"}, "app-binary": {"ExampleBinKit", "MIT"},
	} {
		res, _ := podScan(t, fixture(t, "cocoapods/"+name+"/app"))
		d := one(t, res)
		equal(t, name, []string{d.Module, d.License.SPDX}, want)
		equal(t, name+": used", d.Used && d.Direct && len(d.Packages) == 1, true)
		equal(t, name+": net", slices.Contains(d.Flags, "net"), name == "app-suspicious")
		equal(t, name+": binary", slices.Contains(d.Flags, "binary"), name == "app-binary")
	}
	res, _ := podScan(t, fixture(t, "cocoapods/app-fixed/app"))
	equal(t, "app-fixed", len(res.Dependencies), 0)

	res, _ = podScan(t, fixture(t, "cocoapods/app-transitive/app"))
	base, top := pubDependency(t, res, "ExampleBaseLib"), pubDependency(t, res, "ExampleTopLib")
	equal(t, "used", podUsed(res), []string{"ExampleBaseLib", "ExampleTopLib"})
	equal(t, "direct", []bool{base.Direct, top.Direct}, []bool{false, true})
	equal(t, "only needed", [][]string{base.OnlyNeededByThis, top.OnlyNeededByThis}, [][]string{{}, {"ExampleBaseLib"}})
}

const (
	podPlainH = "Pods/Kit/Sources/EXLib.h\n@interface EXLib : NSObject\n@end\n"
	podPlainM = "Pods/Kit/Sources/EXLib.m\n#import \"EXLib.h\"\n@implementation EXLib\n+ (void)initialize {}\n@end\n"
	podMap    = "Pods/Target Support Files/Kit/Kit.modulemap\nframework module Kit {\n  umbrella header \"Kit-umbrella.h\"\n\n  export *\n  module * { export * }\n}\n"
)

func TestPodModuleName(t *testing.T) {
	d := one(t, podResult(podScan(t, fixture(t, "cocoapods/app-subspec/app"))))
	equal(t, "Example-Kit", d.Used, true)
	equal(t, "packages", d.Packages, []string{"ExampleKit"})

	swift := "/Kit.swift\npublic func f() {}\n"
	for name, c := range map[string]struct {
		pod   string
		files []string
		used  bool
	}{
		"plus and minus":     {"A-b+C.d", []string{"Pods/A-b+C.d" + swift, "Pods/Target Support Files/A-b+C.d/x.modulemap\nmodule A_b_C_d {}", "App/a.swift\nimport A_b_C_d"}, true},
		"digit":              {"3DKit", []string{"Pods/3DKit" + swift, "Pods/Headers/Public/3DKit/x.h\n", "App/a.swift\nimport _3DKit"}, true},
		"name of its own":    {"Kit", []string{"Pods/Kit" + swift, "Pods/Target Support Files/Kit/Kit.modulemap\n// module No {\nframework module Other { module Sub {} }", "App/a.swift\nimport Other"}, true},
		"not in a remark":    {"Kit", []string{"Pods/Kit" + swift, "Pods/Target Support Files/Kit/Kit.modulemap\n// module No {\nframework module Other { module Sub {} }", "App/a.swift\nimport No"}, false},
		"part of a module":   {"Kit", []string{"Pods/Kit" + swift, "Pods/Target Support Files/Kit/Kit.modulemap\nframework module Other { module Sub {} }", "App/a.swift\nimport Sub"}, false},
		"of two platforms":   {"Kit", []string{"Pods/Kit" + swift, "Pods/Target Support Files/Kit-iOS12.0/Kit.modulemap\nmodule Other {}", "App/a.swift\nimport Other"}, true},
		"of an old version":  {"Kit", []string{"Pods/Kit" + swift, "Pods/Target Support Files/Pods-App-Kit/x.modulemap\nmodule Other {}", "App/a.swift\nimport Other"}, true},
		"folder of headers":  {"Kit", []string{podPlainH, podPlainM, "Pods/Headers/Public/Kit/kitty/EXLib.h\n", "App/a.m\n#import <kitty/EXLib.h>"}, true},
		"folder of the pod":  {"Kit", []string{podPlainH, podPlainM, podMap, "Pods/Kit/include/kitty/z.h\n", "App/a.m\n#import <kitty/z.h>"}, true},
		"nothing but a name": {"Kit", []string{podPlainH, podPlainM, "App/a.m\n#import <kitty/EXLib.h>"}, true},
		"of the system":      {"Kit", []string{podPlainH, podPlainM, podMap, "App/a.m\n#import <kitty/EXLib.h>"}, false},
		"compiled":           {"Kit", []string{podPlainH, podPlainM, "Pods/Kit/Bin.xcframework/a/Bin.framework/Headers/Bin.h\n", "App/a.swift\nimport Bin"}, true},
		"module map inside":  {"Kit", []string{podPlainH, podPlainM, "Pods/Kit/module.modulemap\nmodule Inner {}", "App/a.m\n@import Inner;"}, true},
		"other case":         {"Kit", []string{podPlainH, podPlainM, podMap, "App/a.m\n#import <kit/EXLib.h>"}, true},
		"name not known":     {"Kit", []string{"Pods/Kit" + swift, "App/a.swift\nimport Mystery"}, true},
	} {
		d := one(t, podResult(podScan(t, podApp(t, podLockOf(c.pod, c.pod), c.files...))))
		equal(t, name, d.Used, c.used)
		equal(t, name+": seen", len(d.Packages) == 1, c.used && name != "name not known")
	}
	res, _ := podScan(t, podApp(t, podLockOf("Kit Kit-More", "Kit", "Kit-More"), "Pods/Kit"+swift, "Pods/Kit-More"+swift, podMap,
		"Pods/Target Support Files/Kit-More/x.modulemap\nmodule More {}", "App/a.swift\nimport More"))
	equal(t, "the longer name", podUsed(res), []string{"Kit-More"})
}

func podResult(res *ScanResult, _ string) *ScanResult { return res }

func TestPodQuotedHeader(t *testing.T) {
	for name, c := range map[string]struct {
		files string
		used  bool
	}{
		"quoted":             {"App/a.m\n#import \"EXLib.h\"", true},
		"in a bridge":        {"App/App-Bridging-Header.h\n#import \"EXLib.h\"", true},
		"in a prefix header": {"App/App.pch\n#import \"EXLib.h\"", true},
		"in C++":             {"App/a.mm\n#include \"EXLib.h\"", true},
		"angled":             {"App/a.m\n#import <EXLib.h>", true},
		"with the pod":       {"App/a.m\n#import \"Kit/EXLib.h\"", true},
		"other letters":      {"App/a.m\n#import \"exlib.h\"", true},
		"path to the pod":    {"App/a.m\n#import \"../Pods/Kit/Sources/EXLib.h\"", true},
		"Swift header":       {"App/a.m\n#import \"Kit-Swift.h\"", true},
		"nothing":            {"App/a.m\n// #import \"EXLib.h\"", false},
		"another header":     {"App/a.m\n#import \"EXLibs.h\"", false},
		"own":                {"App/a.m\n#import \"EXLib.h\"|App/EXLib.h\n", false},
		"own with folder":    {"App/a.m\n#import \"Sources/EXLib.h\"|App/Sources/EXLib.h\n", false},
		"own, but the pod's": {"App/a.m\n#import <Kit/EXLib.h>|App/EXLib.h\n", true},
		"own of a build":     {"App/a.m\n#import \"EXLib.h\"|build/Build/EXLib.h\n", true},
		"own of node":        {"App/a.m\n#import \"EXLib.h\"|node_modules/x/EXLib.h\n", true},
		"build with source":  {"build/a.m\n#import \"EXLib.h\"", true},
	} {
		d := one(t, podResult(podScan(t, podApp(t, podLockOf("Kit", "Kit"), append(strings.Split(c.files, "|"), podPlainH, podPlainM, podMap)...))))
		equal(t, name, d.Used, c.used)
		if c.used {
			equal(t, name+": packages", len(d.Packages), 1)
		}
	}
}

// A pod can do something without being named.
func TestPodLoadMethod(t *testing.T) {
	res, _ := podScan(t, fixture(t, "cocoapods/app-swizzle/app"))
	d := one(t, res)
	equal(t, "app-swizzle", d.Flags, []string{"category", "dynamic_lookup", "load_method", "objc", "trunk_read_only"})
	for src, want := range map[string]string{
		"@implementation NSString (Kit)\n@end":                              "category used",
		"@implementation EXLib (Private)\n@end":                             "category",
		"@implementation EXLib()\n@end":                                     "category",
		"@implementation Foo\n+ (void)load {\n}\n@end":                      "load_method used",
		"@implementation Foo\n+(void) load\n{\n}\n@end":                     "load_method used",
		"@implementation Foo\n+ load { }\n@end":                             "load_method used",
		"@implementation Foo\n+ (void)initialize\n{}\n@end":                 "load_method",
		"@implementation Foo\n+ (void)loadAll {}\n+ (void)load:(id)x {}":    "",
		"@interface Foo\n+ (void)load;\n@end":                               "",
		"// + (void)load {\nconst char *s = \"\\\n+ (void)load {\";":        "",
		"static void __attribute__((constructor)) start(void) {}":           "load_method used",
		"__attribute__((used, constructor(101))) static void start(void) {": "load_method used",
		"[[gnu::constructor]] void start() {}":                              "load_method used",
		"__attribute__((section(\"__DATA,__mod_init_func\"))) void *f = g;": "load_method used",
		"__attribute__((unused)) static int constructor;":                   "",
	} {
		// initialize in EXLib.m would set the flag as well.
		res, _ := podScan(t, podApp(t, podLockOf("Kit", "Kit"), podPlainH, "Pods/Kit/EXLib.m\n@implementation EXLib\n@end", podMap, "Pods/Kit/x.m\n"+src))
		d, got := one(t, res), []string{}
		for _, flag := range d.Flags {
			if flag == "category" || flag == "load_method" {
				got = append(got, flag)
			}
		}
		if d.Used {
			got = append(got, "used")
			equal(t, src+": confidence", res.UsageConfidence, "low")
		}
		equal(t, src, strings.Join(got, " "), want)
	}
	res, _ = podScan(t, podApp(t, podLockOf("Top", "Top Kit", "Kit"), "Pods/Top/a.m\n@implementation Top\n@end", "Pods/Kit/a.m\n@implementation Kit\n+ (void)load {}\n@end"))
	equal(t, "in what it needs", podUsed(res), []string{"Kit", "Top"})
}

func TestPodNotRestored(t *testing.T) {
	stdout, stderr := surgeon(t, 2, "scan", "--ecosystem", "cocoapods", "--offline", "--dir", podDir(t, podLockOf("A", "A")))
	equal(t, "output", stdout, "")
	contains(t, stderr, "no Pods folder")
	contains(t, stderr, "pod install")

	res, _ := podScan(t, podDir(t, "COCOAPODS: 1.0\n"))
	equal(t, "no pods, no folder", len(res.Dependencies), 0)

	res, _ = podScan(t, podApp(t, podLockOf("A B", "A C", "B", "C"), "Pods/B/b.m\n"))
	equal(t, "one is missing", podUsed(res), []string{"A", "C"})
	equal(t, "confidence", res.UsageConfidence, "low")
	a := pubDependency(t, res, "A")
	equal(t, "flags", a.Flags, []string{"not_restored"})
	equal(t, "folder and license", []string{a.Dir, a.License.SPDX}, []string{"", "unknown"})
	equal(t, "flags of B", pubDependency(t, res, "B").Flags, []string{"objc"})

	res, _ = podScan(t, podApp(t, podLockOf("A B", "A C", "B", "C"), "Pods/A/a.m\n", "Pods/B/b.m\n"))
	equal(t, "what it needs is missing", podUsed(res), []string{"A", "C"})
	res, _ = podScan(t, podApp(t, podLockOf("A", "A C", "C"), "Pods/A/a.m\n", "App/a.m\n@import A;"))
	equal(t, "confidence, with an import", res.UsageConfidence, "low")
}

// What the app can use without a word like import in its source.
func TestPodNamedElsewhere(t *testing.T) {
	for name, c := range map[string]struct {
		files  string
		symbol string // empty when it is not used
	}{
		"nothing":            {"App/a.m\nid EXLib;", ""},
		"custom class":       {"App/Base.lproj/a.storyboard\n<view customClass=\"EXLib\" id=\"1\"/>", "EXLib"},
		"id in a layout":     {"App/a.xib\n<view id=\"EXLib\"/>", ""},
		"own custom class":   {"App/a.xib\n<view customClass=\"EXLib\"/>|App/a.swift\nclass EXLib {}", ""},
		"custom module":      {"App/a.xib\n<view customClass=\"X\" customModule=\"Kit\"/>", "Kit"},
		"plist, two names":   {"App/Info.plist\n<string>Kit.Scene</string>", "Kit"},
		"plist, three":       {"App/Info.plist\n<string>com.Kit.Scene</string><string>Kit</string>", ""},
		"class by name":      {"App/a.swift\nlet c = NSClassFromString(\"Kit.EXLib\")", "Kit EXLib"},
		"class by name in C": {"App/a.m\nClass c = NSClassFromString(@\"EXLib\");", "EXLib"},
		"looked up":          {"App/a.m\nClass c = objc_getClass(\"EXLib\");", "EXLib"},
		"in a plist":         {"App/Info.plist\n<key>NSPrincipalClass</key>\n<string>EXLib</string>", "EXLib"},
		"script":             {"App.xcodeproj/project.pbxproj\nshellScript = \"\\\"${PODS_ROOT}/Kit/run\\\"\\n\";", "Pods/Kit"},
		"other quotes":       {"tool.sh\n\"${PODS_ROOT}\"/Kit/run", "Pods/Kit"},
		"Makefile":           {"Makefile\nlint:\n\tPods/Kit/bin/lint", "Pods/Kit"},
		"list of inputs":     {"App.xcodeproj/project.pbxproj\ninputPaths = (\"${PODS_ROOT}/Kit/Kit.bundle\");", ""},
		"file in a project":  {"App.xcodeproj/project.pbxproj\npath = \"Pods/Kit/Art/art_big.png\";", "Pods/Kit"},
		"image":              {"App/a.swift\nlet i = UIImage(named: \"art_big\")", "art_big"},
		"image with ending":  {"App/a.m\nx = @\"Art/art_big@2x.png\";", "art_big"},
		"image in a layout":  {"App/a.xib\n<image name=\"art_big\"/>", "art_big"},
		"font in a plist":    {"App/Info.plist\n<string>Fancy-Bold.ttf</string>", "fancy-bold"},
		"own image":          {"App/a.swift\nlet i = \"art_big\"|App/A.xcassets/art_big.imageset/Contents.json\n{}", ""},
		"image in a remark":  {"App/a.swift\n// \"art_big\"", ""},
		"bundle":             {"App/a.m\nx = @\"KitStuff.bundle\";", "kitstuff"},
		"inside a bundle":    {"App/a.m\nx = @\"success\";", ""},
		"bundle of the pod":  {"App/a.m\nx = @\"org.cocoapods.Kit\";", "kit"},
		"short name":         {"App/a.m\nx = @\"ok\";", ""},
	} {
		d := one(t, podResult(podScan(t, podApp(t, podLockOf("Kit", "Kit"), append(strings.Split(c.files, "|"), podPlainH, podPlainM, podMap,
			"Pods/Kit/Art/art_big@2x.png\n", "Pods/Kit/Art/Fancy-Bold.ttf\n", "Pods/Kit/Art/ok.png\n", "Pods/Kit/KitStuff.bundle/success.png\n")...))))
		equal(t, name, strings.Join(append(d.Packages, d.Symbols...), " "), c.symbol)
		equal(t, name+": used", d.Used, c.symbol != "")
		equal(t, name+": resources", slices.Contains(d.Flags, "resources"), true)
	}
}

func TestPodDataFiles(t *testing.T) {
	for file, want := range map[string]bool{
		"words.txt": true, "Kit/table.json": true, "model.dat": true,
		"LICENSE.txt": false, "README.mdown": false, "Changes.txt": false, "Kit.modulemap": false, "a.hpp": false, "run": false, "gen.py": false, ".swiftlint.yml": false,
	} {
		res, _ := podScan(t, podApp(t, podLockOf("Kit", "Kit"), "Pods/Kit/a.m\nx\n", "Pods/Kit/"+file+"\nx\n"))
		equal(t, file, slices.Contains(one(t, res).Flags, "resources"), want)
	}
}

// There is no source to look into.
func TestPodWithoutSource(t *testing.T) {
	for name, files := range map[string][]string{
		"resources": {"Pods/Kit/a.ttf\n"},
		"a tool":    {"Pods/Kit/bin/tool\n"},
		"headers":   {"Pods/Kit/Kit.h\n"},
		"framework": {"Pods/Kit/a.m\n", "Pods/Kit/X.framework/X\n"},
		"archive":   {"Pods/Kit/a.m\n", "Pods/Kit/libX.a\n"},
	} {
		res, _ := podScan(t, podApp(t, podLockOf("Kit", "Kit"), append(files, podMap)...))
		equal(t, name, podUsed(res), []string{"Kit"})
		equal(t, name+": confidence", res.UsageConfidence, "low")
		equal(t, name+": binary", slices.Contains(one(t, res).Flags, "binary"), name == "framework" || name == "archive")
	}
	d := one(t, podResult(podScan(t, podApp(t, podLockOf("Kit", "Kit"), "Pods/Kit/a.m\nx\ny\n", "Pods/Kit/X.framework/Headers/X.h\n1\n2\n3\n"))))
	equal(t, "lines", d.LinesTotal, 2)
}

func TestPodNeeds(t *testing.T) {
	code := "/a.m\nint x;\n"
	res, text := podScan(t, podApp(t, podLockOf("A D", "A B Gone/Sub", "B C", "C", "D C E", "E"), "Pods/A"+code, "Pods/B"+code, "Pods/C"+code, "Pods/D"+code, "Pods/E"+code, "App/a.m\n@import A;"))
	equal(t, "used", podUsed(res), []string{"A", "B", "C"})
	only := map[string][]string{}
	for _, d := range res.Dependencies {
		only[d.Module] = d.OnlyNeededByThis
		equal(t, d.Module+": direct", d.Direct, d.Module == "A" || d.Module == "D")
		equal(t, d.Module+": lines", []any{d.LinesTotal, d.LinesImported == 1, d.TestOnly}, []any{1, d.Used, false})
	}
	equal(t, "only needed", only, map[string][]string{"A": {"B"}, "B": {}, "C": {}, "D": {"E"}, "E": {}})
	if strings.Contains(text, "Gone") {
		t.Error("a need that is not installed is in the output")
	}
	equal(t, "confidence", res.UsageConfidence, "")
}

func TestPodScanOwn(t *testing.T) {
	lock := func(path string) string {
		return podLockOf("Own", "Own Kit", "Kit") + "\nEXTERNAL SOURCES:\n  Own:\n    :path: " + path + "\n"
	}
	for path, c := range map[string]struct {
		files string
		used  bool
	}{
		"Own":                     {"Own/a.m\n@import Kit;", true},
		"Own/Own.podspec":         {"Own/a.m\n#import \"EXLib.h\"", true},
		"Own/Other.podspec.json":  {"Own/a.m\nint x;", false},
		`"Own"`:                   {"Own/a.m\nint x;", false},
		"node_modules/own":        {"node_modules/own/a.m\n@import Kit;", true},
		"node_modules/none":       {"node_modules/none/a.m\nint x;", false},
		"Gone":                    {"App/a.m\n", true},
		"~/no-such-folder-of-pod": {"App/a.m\n", true},
		"Empty":                   {"Empty/readme.txt\n", true},
	} {
		res, _ := podScan(t, podApp(t, lock(path), append(strings.Split(c.files, "|"), podPlainH, podPlainM, podMap)...))
		d := one(t, res)
		equal(t, path, []any{d.Module, d.Direct, d.Used}, []any{"Kit", true, c.used})
	}
	// An example app in the folder of the pod.
	root := t.TempDir()
	dir := filepath.Join(root, "Example")
	copyDir(t, podApp(t, lock(`"../"`), podPlainH, podPlainM, podMap), dir)
	write(t, "@import Kit;", root, "Classes", "a.m")
	equal(t, "folder above", podUsed(podResult(podScan(t, dir))), []string{"Kit"})
}

// Files that the Xcode project takes from elsewhere belong to the app.
func TestPodSourcesOutside(t *testing.T) {
	for name, file := range map[string]string{
		"folder":              "App.xcodeproj/project.pbxproj\npath = ../Shared; sourceTree = SOURCE_ROOT;",
		"file":                "App.xcodeproj/project.pbxproj\npath = \"../Shared/a.swift\";",
		"project":             "App.xcodeproj/project.pbxproj\npath = ../Shared/S.xcodeproj;",
		"workspace":           "App.xcworkspace/contents.xcworkspacedata\n<Workspace><Group location=\"container:..\"><FileRef location=\"group:Shared/S.xcodeproj\"/></Group></Workspace>",
		"not named":           "App.xcodeproj/project.pbxproj\npath = ../Other;",
		"prefix":              "App.xcodeproj/project.pbxproj\nGCC_PREFIX_HEADER = \"$(SRCROOT)/../Shared/all.pch\";",
		"pods of another app": "App.xcodeproj/project.pbxproj\npath = ../Else/Pods/Pods.xcodeproj;",
		"above":               "App.xcodeproj/project.pbxproj\npath = ../; path = ..;",
	} {
		root := t.TempDir()
		copyDir(t, podApp(t, podLockOf("Kit", "Kit"), podPlainH, podPlainM, podMap, file), filepath.Join(root, "app"))
		write(t, "import Kit", root, "Shared", "a.swift")
		write(t, "@import Kit;", root, "Shared", "all.pch")
		write(t, "", root, "Shared", "S.xcodeproj", "project.pbxproj")
		write(t, "", root, "Other", "a.swift")
		write(t, "", root, "Else", "Pods", "Manifest.lock")
		write(t, "", root, "Else", "Pods", "Pods.xcodeproj", "project.pbxproj")
		write(t, "import Kit", root, "Else", "Pods", "Far", "a.swift")
		res, _ := podScan(t, filepath.Join(root, "app"))
		equal(t, name, len(podUsed(res)), map[bool]int{true: 1}[name != "not named" && name != "above" && name != "pods of another app"])
	}
}

// Without the header that goes before every file nothing says what the app does not use.
func TestPodPrefixMissing(t *testing.T) {
	for text, used := range map[string]bool{
		`GCC_PREFIX_HEADER = "App/App.pch";`:                                                           true,
		`SWIFT_OBJC_BRIDGING_HEADER = "$(SRCROOT)/App/Bridge.h";`:                                      true,
		`GCC_PREFIX_HEADER = App/There.pch; SWIFT_OBJC_BRIDGING_HEADER = "$(X)/y.h";`:                  false,
		`GCC_PREFIX_HEADER = ""; GCC_PRECOMPILE_PREFIX_HEADER = YES; OTHER = "App/GCC_PREFIX_HEADER";`: false,
	} {
		res, _ := podScan(t, podApp(t, podLockOf("Kit", "Kit"), podPlainH, podPlainM, podMap, "App/There.pch\n", "App.xcodeproj/project.pbxproj\n"+text))
		equal(t, text, len(podUsed(res)) == 1, used)
		equal(t, text+": confidence", res.UsageConfidence == "low", used)
	}
}

// An app called "pods" has its source in the folder Pods.
func TestPodMixedFolder(t *testing.T) {
	files := []string{podPlainH, podPlainM, podMap, "Pods/App.swift\nimport Foundation", "Pods/Views/a.swift\nimport Kit", "Pods/Pods.xcodeproj/project.pbxproj\n"}
	equal(t, "mixed", podUsed(podResult(podScan(t, podApp(t, podLockOf("Kit", "Kit"), files...)))), []string{"Kit"})
	files[3] = "Pods/Pods-dummy.m\n"
	equal(t, "left by an old version", podUsed(podResult(podScan(t, podApp(t, podLockOf("Kit", "Kit"), files...)))), []string{})
	files[3], files[4] = "Pods/App.swift\n", "Pods/Kit/b.m\n#import <Kit/EXLib.h>"
	equal(t, "only the pod itself", podUsed(podResult(podScan(t, podApp(t, podLockOf("Kit", "Kit"), files...)))), []string{})
}

func TestPodByHand(t *testing.T) {
	res, _ := podScan(t, podApp(t, podLockOf("Kit", "Kit"), podPlainH, podPlainM, "Vendor/X.framework/Headers/X.h\n@import Kit;", "Vendor/libz.a\n", "App.xcodeproj/project.pbxproj\n", "Pods/Kit/Y.framework/Y\n"))
	equal(t, "not covered", res.NotCovered, []string{"Vendor/X.framework", "Vendor/libz.a"})
	equal(t, "app", res.AppModule, "App")
	equal(t, "packages", one(t, res).Packages, []string{})
}

const podProjectFile = `// !$*UTF8*$!
{
	archiveVersion = 1;
	objects = {
/* Begin */
		A1 /* one.m in Sources */ = {isa = PBXBuildFile; fileRef = F1 /* one.m */; settings = {COMPILER_FLAGS = "-w -fno-objc-arc"; }; };
		A2 = {isa = PBXBuildFile; fileRef = F2; settings = {COMPILER_FLAGS = "-DX=\"-w\""; }; };
		A3 = {isa = PBXBuildFile; fileRef = F3; settings = {COMPILER_FLAGS = ("-w", "-fno-objc-arc", ); }; };
		F1 /* one.m */ = {isa = PBXFileReference; name = one.m; path = Sources/one.m; sourceTree = "<group>"; };
		F2 = {isa = PBXFileReference; path = one.m; sourceTree = "<group>"; };
		F3 = {isa = PBXFileReference; path = Deep/x.m; sourceTree = SOURCE_ROOT; };
		G0 = {isa = PBXGroup; children = (G1, G2); sourceTree = "<group>"; };
		G1 = {isa = PBXGroup; children = (G3 /* Sub */); name = "Kit+One"; path = "Kit+One"; sourceTree = "<group>"; };
		G2 = {isa = PBXGroup; children = (F2, F3,); path = Two; sourceTree = "<group>"; };
		G3 = {isa = PBXGroup; children = (F1); name = Sub; sourceTree = "<group>"; };
	};
	rootObject = P1;
}
`

func TestPodArcOff(t *testing.T) {
	lock := podLockOf("Kit+One Two Deep", "Kit+One", "Two", "Deep")
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>objects</key><dict>
<key>A1</key><dict><key>fileRef</key><string>F1</string><key>settings</key><dict><key>COMPILER_FLAGS</key><string>-fno-objc-arc</string></dict></dict>
<key>F1</key><dict><key>path</key><string>one.m</string><key>sourceTree</key><string>&lt;group&gt;</string></dict>
<key>G1</key><dict><key>children</key><array><string>F1</string></array><key>empty</key><array/><key>path</key><string>Two</string></dict>
</dict></dict></plist>`
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"as written": {podProjectFile, []string{"Deep", "Kit+One"}},
		"XML":        {xml, []string{"Two"}},
		"circle":     {strings.Replace(podProjectFile, "children = (F1)", "children = (F1, G1)", 1), []string{"Deep", "Kit+One"}},
		"without":    {strings.ReplaceAll(podProjectFile, "-fno-objc-arc", "-fobjc-arc"), []string{}},
	} {
		if name == "circle" { // G1 is then in G3, and G3 in G1
			c.want = []string{"Deep", "Kit+One"}
		}
		res, _ := podScan(t, podApp(t, lock, "Pods/Pods.xcodeproj/project.pbxproj\n"+c.text))
		got := []string{}
		for _, d := range res.Dependencies {
			if slices.Contains(d.Flags, "arc_off") {
				got = append(got, d.Module)
			}
		}
		equal(t, name, got, c.want)
	}
	for _, text := range []string{"{objects = {A = {-fno-objc-arc", "[\"-fno-objc-arc\"]", "<plist><dict>-fno-objc-arc", strings.Repeat("(", 20<<20) + podNoARC, "<plist>" + strings.Repeat("<dict>", 5<<20) + podNoARC} {
		_, stderr := surgeon(t, 2, "scan", "--ecosystem", "cocoapods", "--offline", "--dir", podApp(t, lock, "Pods/Pods.xcodeproj/project.pbxproj\n"+text))
		contains(t, stderr, "project.pbxproj")
		contains(t, stderr, "pod install")
	}
}

// What a pod has is not to be trusted.
func TestPodUntrusted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("makes links")
	}
	out := t.TempDir()
	write(t, "MIT\nPermission is hereby granted, free of charge\n", out, "secret")
	write(t, "@implementation NSString (Far)\nNSURLSession *s;\n@end\n", out, "far", "a.m")
	link := func(from string, to ...string) {
		t.Helper()
		if err := os.Symlink(from, filepath.Join(to...)); err != nil {
			t.Fatal(err)
		}
	}
	dir := podApp(t, podLockOf("Kit Far", "Kit", "Far"), podPlainH, podPlainM, podMap)
	link(filepath.Join(out, "secret"), dir, "Pods", "Kit", "LICENSE")
	link(filepath.Join(out, "far"), dir, "Pods", "Kit", "far")
	link(filepath.Join(out, "far", "a.m"), dir, "Pods", "Kit", "b.m")
	link(filepath.Join(out, "far"), dir, "Pods", "Far")
	res, _ := podScan(t, dir)
	kit, far := pubDependency(t, res, "Kit"), pubDependency(t, res, "Far")
	equal(t, "license", []any{kit.License.Files, kit.License.SPDX, kit.License.Category}, []any{[]string{"LICENSE"}, "unknown", "ask"})
	equal(t, "flags", kit.Flags, []string{"load_method", "objc"})
	equal(t, "lines", kit.LinesTotal, 6)
	equal(t, "Far", []any{far.Dir, far.Flags}, []any{"", []string{"not_restored"}})

	remove(t, dir, "Pods", "Kit", "LICENSE")
	for _, name := range []string{"LICENSE", "big.m"} {
		file := filepath.Join(dir, "Pods", "Kit", name)
		write(t, "+ (void)load {\n", file)
		if err := os.Truncate(file, maxZipEntry+1); err != nil {
			t.Fatal(err)
		}
	}
	kit = pubDependency(t, podResult(podScan(t, dir)), "Kit")
	equal(t, "too large", []any{kit.License.SPDX, kit.LinesTotal, kit.Used}, []any{"unknown", 6, false})

	// A version is only shown.
	d := one(t, podResult(podScan(t, podApp(t, strings.ReplaceAll(podLockOf("Kit", "Kit"), "1.0.0", "HEAD based on ../../x"), podPlainM))))
	equal(t, "version", []string{d.Version, filepath.Base(d.Dir)}, []string{"HEAD based on ../../x", "Kit"})
}

// The links of the app itself count.
func TestPodLinkInApp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("makes links")
	}
	out := t.TempDir()
	write(t, "import Kit", out, "a.swift")
	dir := podApp(t, podLockOf("Kit", "Kit"), podPlainH, podPlainM, podMap)
	if err := os.Symlink(out, filepath.Join(dir, "Shared")); err != nil {
		t.Fatal(err)
	}
	equal(t, "used", podUsed(podResult(podScan(t, dir))), []string{"Kit"})
}

func TestPodScanFutureVersion(t *testing.T) {
	want, _ := podScan(t, podApp(t, podLockOf("Kit", "Kit")+"\nCOCOAPODS: 1.0.0\n", podPlainM, "App/a.m\n@import Kit;"))
	got, _ := podScan(t, podApp(t, podLockOf("Kit", "Kit")+"\nNEW SECTION:\n  - x\n\nCOCOAPODS: 99.0.0\n", podPlainM, "App/a.m\n@import Kit;"))
	a, b := one(t, want), one(t, got)
	b.Dir = a.Dir
	equal(t, "record", *b, *a)
}

func TestPodTrunkFlag(t *testing.T) {
	lock := podLockOf("A B C", "A", "B", "C") + "\nSPEC REPOS:\n  https://example.com/specs.git:\n    - B\n  https://cdn.cocoapods.org/:\n    - A\n"
	res, _ := podScan(t, podApp(t, lock, "Pods/A/a.m\n", "Pods/B/a.m\n", "Pods/C/a.m\n"))
	for _, d := range res.Dependencies {
		equal(t, d.Module, slices.Contains(d.Flags, "trunk_read_only"), d.Module == "A")
	}
}
