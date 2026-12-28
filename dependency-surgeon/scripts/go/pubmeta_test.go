package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestPubReachable(t *testing.T) {
	d := one(t, first(scanDir(t, pubFixture(t, "app-mit", map[string]string{"app": "minilib"}))))
	lines := map[string]int{}
	root := filepath.Join(fixture(t, "pub/app-mit"), "pub-cache", "hosted", "pub.dev", "minilib-1.0.0", "lib")
	if err := walkDart(root, func(rel string, src []byte) { lines[rel] = countLines(src) }); err != nil {
		t.Fatal(err)
	}
	reached := lines["text.dart"] + lines["src/words.dart"]
	equal(t, "reachable", *d.LinesReachable, reached)
	equal(t, "total", d.LinesTotal, reached+lines["pad.dart"]+lines["minilib.dart"])
}

func pubPackage(t *testing.T, imports string, files ...string) *Dependency {
	t.Helper()
	for i := 0; i < len(files); i += 2 {
		files[i] = "../cache/a-1.0.0/" + files[i]
	}
	files = append(files, "lib/main.dart", imports)
	return one(t, first(scanDir(t, pubDir(t, hostedEntry("a", `"direct main"`), map[string]string{"app": "a"}, files...))))
}

func TestPubReachableOwnName(t *testing.T) {
	d := pubPackage(t, "import 'package:a/x.dart';", "lib/x.dart", "import 'package:a/src/y.dart' deferred as y;\n",
		"lib/src/y.dart", "import '../z%20z.dart';\n", "lib/z z.dart", "part of 'other.dart';\n")
	equal(t, "reachable, total", []int{*d.LinesReachable, d.LinesTotal}, []int{3, 4})
}

func TestPubOutsideAddress(t *testing.T) {
	d := pubPackage(t, "import 'package:a/x.dart';", "lib/x.dart", "import '../../../secret.dart';\n", "../secret.dart", "import 'dart:ffi';\n1\n2\n")
	equal(t, "reachable, total", []int{*d.LinesReachable, d.LinesTotal}, []int{2, 2})
	equal(t, "flags", d.Flags, []string{})
	d = pubPackage(t, "import 'package:a/../../secret.dart';", "../secret.dart", "import 'dart:ffi';\n")
	equal(t, "flags", d.Flags, []string{})
}

func TestPubFlags(t *testing.T) {
	d := one(t, first(scanDir(t, pubFixture(t, "app-plugin", map[string]string{"app": "camkit"}))))
	equal(t, "app-plugin", d.Flags, []string{"native", "plugin"})
	d = one(t, first(scanDir(t, pubFixture(t, "app-builder", map[string]string{"app dev": "genkit"}))))
	equal(t, "app-builder", d.Flags, []string{"builder"})
	equal(t, "app-builder reachable", *d.LinesReachable, d.LinesTotal) // in use without an import
	d = one(t, first(scanDir(t, pubFixture(t, "app-suspicious", map[string]string{"app": "fmtlib"}))))
	equal(t, "app-suspicious", d.Flags, []string{"env", "net"})

	const a = "lib/a.dart"
	for want, files := range map[string][]string{
		"build_hook":         {"hook/build.dart", ""},
		"native":             {"darwin/a/Sources/A.swift", ""},
		"ffi":                {a, "import 'dart:ffi';"},
		"mirrors":            {a, "import \"dart:mirrors\";"},
		"exec":               {a, "import 'dart:io';\nfinal x = '${Process.runSync('a', [])}';"},
		"fs":                 {a, "import 'dart:io'; part 'b.dart';", "lib/b.dart", "part of 'a.dart'; final f = File('x');"},
		"env":                {a, "import 'dart:io' as io; final e = io.Platform.environment;"},
		"net":                {a, "import 'dart:io'; Future x() => SecureSocket.connect('h', 1);"},
		"conditional_import": {a, "import 'b.dart'\n  if (dart.library.io) 'c.dart';"},
		"generated":          {a, "part 'a.g.dart';", "lib/a.g.dart", "part of 'a.dart';"},
		"assets":             {"pubspec.yaml", "name: a\r\nflutter:\r\n  # an icon font\r\n\r\n  fonts:\r\n    - family: I\r\n"},
	} {
		equal(t, want, pubPackage(t, "import 'package:a/a.dart';", files...).Flags, []string{want})
	}
	equal(t, "comment and text", pubPackage(t, "import 'package:a/a.dart';", a,
		"import 'dart:io';\n// Process.run\nfinal s = 'File( HttpClient \\${Process.run}', r = r'${Process.run}', x = \"\"\" ' Process.run \"\"\";").Flags, []string{})
	equal(t, "no dart:io", pubPackage(t, "import 'package:a/a.dart';", a, "class File {}").Flags, []string{})
	equal(t, "plugin elsewhere", pubPackage(t, "", "pubspec.yaml", "name: a\nother:\n  plugin: x\nflutter:\ntail:\n  fonts: x\n").Flags, []string{})
}

func TestPubNotRestored(t *testing.T) {
	dir := pubDir(t, hostedEntry("a", `"direct main"`), map[string]string{"app": "a"}, "lib/x.dart", "import 'package:a/a.dart';")
	writePubTool(t, dir, filepath.Join(dir, "none"), map[string]string{"app": "a"})
	d := one(t, first(scanDir(t, dir)))
	equal(t, "flags", d.Flags, []string{"not_restored"})
	equal(t, "license", d.License.SPDX, "unknown")
}

func TestPubLicense(t *testing.T) {
	needs := map[string]string{"app": "minilib"}
	d := one(t, first(scanDir(t, pubFixture(t, "app-mit", needs))))
	equal(t, "app-mit", []string{d.License.SPDX, d.License.Category}, []string{"MIT", "permissive"})
	d = one(t, first(scanDir(t, pubFixture(t, "app-gpl", needs))))
	equal(t, "app-gpl", d.License.Category, "ask")
}

func TestPubAdvisories(t *testing.T) {
	dir := pubFixture(t, "app-vulnerable", map[string]string{"app": "parselib"})
	res, _ := scanWith(t, dir, "--osv-dir", fixture(t, "pub/app-vulnerable/osv"))
	d := one(t, res)
	if len(d.Advisories) != 1 {
		t.Fatalf("got %d advisories, want 1", len(d.Advisories))
	}
	equal(t, "status, fixed", []string{d.Advisories[0].Status, d.Advisories[0].Fixed}, []string{"affected", "1.0.1"})

	checked, _ := check(t, 0, "--dir", fixture(t, "pub/app-fixed/app"), "--osv-dir", fixture(t, "pub/app-fixed/osv"))
	equal(t, "check by hand, affected", []int{checked.CheckByHand, checked.Affected}, []int{2, 0})
}

func TestPubOsvRequest(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(data))
		_, _ = w.Write([]byte("{}"))
	}))
	defer server.Close()
	old := osvBaseURL
	osvBaseURL = server.URL
	defer func() { osvBaseURL = old }()

	entries := hostedEntry("open", `"direct main"`) + pubEntry("secret", `"direct main"`, "git", "      url: \"https://pub.dev\"\n") +
		pubEntry("corp", `"direct main"`, "hosted", "      url: \"https://pub.corp.example\"\n")
	dir := pubDir(t, entries, map[string]string{"app": "open secret corp"})
	scanWith(t, dir)
	// The manifest says public; the lock file knows better.
	manifest := manifestFile(t, `{"version": 1, "kept": [{"ecosystem": "pub", "module": "open", "reason": "x"},
		{"ecosystem": "pub", "module": "secret", "reason": "x"}, {"ecosystem": "pub", "module": "corp", "reason": "x"}],
		"entries": [{"ecosystem": "pub", "module": "secret", "version": "1.0.0", "origin": "public", "mode": "vendored", "path": "x", "packages": [{"path": "secret", "symbols": []}]}]}`)
	check(t, 0, "--ecosystem", "pub", "--manifest", manifest, "--dir", dir)
	if len(bodies) != 1 {
		t.Fatalf("got the requests %q, want one", bodies)
	}
	contains(t, bodies[0], `"ecosystem":"Pub"`)
	contains(t, bodies[0], `"name":"open"`)
}
