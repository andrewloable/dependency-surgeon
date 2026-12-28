package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Flutter registers a plugin and packs a font without an import in the app's source.
func TestPubUsedWithoutImport(t *testing.T) {
	plugin := "flutter:\n  plugin:\n    platforms:\n      windows:\n        pluginClass: X\n"
	dir := pubDir(t, hostedEntry("camwin", `"direct main"`)+hostedEntry("icons", `"direct main"`)+hostedEntry("hooked", `"direct main"`)+
		hostedEntry("pics", `"direct main"`)+hostedEntry("idle", `"direct main"`)+hostedEntry("cam", `"direct main"`),
		map[string]string{"app": "camwin icons hooked pics idle cam"},
		"pubspec.yaml", "name: app\nflutter:\n  assets:\n    - packages/pics/a.png\n",
		"lib/a.dart", "import 'package:cam/cam.dart';\n",
		"../cache/camwin-1.0.0/pubspec.yaml", "name: camwin\n"+plugin,
		"../cache/icons-1.0.0/pubspec.yaml", "name: icons\nflutter:\n  fonts:\n    - family: I\n",
		"../cache/hooked-1.0.0/hook/build.dart", "void main() {}\n",
		"../cache/cam-1.0.0/pubspec.yaml", "name: cam\n"+plugin,
		"../cache/cam-1.0.0/lib/more.dart", "// not reached\n")
	res, _ := scanDir(t, dir)
	for name, want := range map[string]bool{"camwin": true, "icons": true, "hooked": true, "pics": true, "idle": false, "cam": true} {
		equal(t, name+" used", pubDependency(t, res, name).Used, want)
	}
	equal(t, "lines of an imported plugin", pubDependency(t, res, "cam").LinesImported, 1)
}

func TestPubBuildFolderInPackage(t *testing.T) {
	d := pubPackage(t, "import 'package:a/build/b.dart';\n", "lib/build/b.dart", "// 1\n// 2\n// 3\n// 4\n", "lib/other.dart", "// 1\n")
	equal(t, "reachable", d.LinesImported, 4)
}

func TestPubOddSource(t *testing.T) {
	for name, src := range map[string]string{
		"line ends":  "library a;\r\nimport\r\n  'package:dep/dep.dart'\r\n  show f;\r\n",
		"byte mark":  "\ufeffimport 'package:dep/dep.dart';\n",
		"escape":     "import 'package:%64ep/dep.dart';\n",
		"three":      "import '''package:dep/dep.dart''';\n",
		"annotation": "@TestOn('vm') import 'package:dep/dep.dart';\n",
		"condition":  "import 'a.dart'\n  if (dart.library.io) 'package:dep/dep.dart';\n",
	} {
		dir := pubDir(t, hostedEntry("dep", `"direct main"`), map[string]string{"app": "dep"}, "lib/b.dart", src)
		equal(t, name, one(t, first(scanDir(t, dir))).Used, true)
	}
}

func TestPubManyPackages(t *testing.T) {
	var entries, app strings.Builder
	needs := map[string]string{}
	for i := range 500 {
		name := fmt.Sprintf("p%d", i)
		entries.WriteString(hostedEntry(name, `"direct main"`))
		app.WriteString(name + " ")
		if i > 0 {
			needs[name] = fmt.Sprintf("p%d", i/2)
		}
	}
	needs["app"] = app.String()
	dir := pubDir(t, entries.String(), needs)
	start := time.Now()
	res, _ := scanDir(t, dir)
	equal(t, "records", len(res.Dependencies), 500)
	t.Log(time.Since(start))
}
