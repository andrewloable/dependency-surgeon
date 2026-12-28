package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// unusedOf runs "surgeon unused" for an ecosystem and returns the names it reports.
func unusedOf(t *testing.T, ecosystem, root, dir string) []string {
	t.Helper()
	text, _ := surgeon(t, 0, "unused", "--ecosystem", ecosystem, "--dir", filepath.Join(root, dir), "--module-root", root)
	var res struct{ Unused []Unused }
	if err := json.Unmarshal([]byte(text), &res); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, u := range res.Unused {
		names = append(names, u.Name)
	}
	return names
}

// tree writes files, given as names and contents in turn, below a new folder.
func tree(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for i := 0; i < len(files); i += 2 {
		write(t, files[i+1], dir, files[i])
	}
	return dir
}

// jsApp returns an app with the given files and lib.js as its only copied file.
func jsApp(t *testing.T, lib string, files ...string) []string {
	t.Helper()
	root := tree(t, append(files, "package.json", "{}", "src/thirdparty/lib.js", lib)...)
	return unusedOf(t, "npm", root, "src/thirdparty")
}

// copiedMinilib returns an app that has the npm package minilib copied in.
func copiedMinilib(t *testing.T) string {
	t.Helper()
	root := tree(t, "package.json", "{}", "src/title.js",
		"const { slugify, truncate } = require('./thirdparty/minilib');\nexports.title = (s) => truncate(slugify(s), 20);\nexports.title('');\n")
	copyDir(t, fixture(t, "npm/app-mit/app/node_modules/minilib"), filepath.Join(root, "src", "thirdparty", "minilib"))
	return root
}

func TestJSUnusedAfterPrune(t *testing.T) {
	equal(t, "unused", unusedOf(t, "npm", copiedMinilib(t), "src/thirdparty"), []string{
		"padLeft", "padRight", "center", "reverse", "isPalindrome", "countWords", "capitalize", "repeat"})
}

func TestJSUnusedSecondRound(t *testing.T) {
	root := copiedMinilib(t)
	lib := filepath.Join(root, "src", "thirdparty", "minilib", "lib")
	write(t, "const MAX_WIDTH = 80;\n\nmodule.exports = {};\n", lib, "pad.js")
	write(t, `const DEFAULT_SEP = '-';
function isAlnum(ch) { return ch !== ' '; }
function slugify(s) { return [...s].filter(isAlnum).join(DEFAULT_SEP); }
function truncate(s, n) { return s.slice(0, n); }
module.exports = { slugify, truncate };
`, lib, "text.js")
	equal(t, "unused", unusedOf(t, "npm", root, "src/thirdparty"), []string{"MAX_WIDTH"})
}

func TestJSUnusedStringKeepsName(t *testing.T) {
	equal(t, "unused", jsApp(t, "function secret() {}\n", "src/a.js", "handlers['secret']()"), []string{})
}

func TestJSUnusedOtherFileKeepsName(t *testing.T) {
	equal(t, "unused", jsApp(t, "function helper() {}\nmodule.exports = { helper };\n", "test/a.test.js", "helper()"), []string{})
}

func TestJSUnusedESM(t *testing.T) {
	equal(t, "unused", jsApp(t, "export function a() {}\nexport function b() {}\nfunction c() {}\nexport { c };\n", "src/a.js", "a()"), []string{"b", "c"})
}

// What is known outside under another name must not be reported.
func TestJSUnusedOtherOutsideName(t *testing.T) {
	equal(t, "default", jsApp(t, "export default function a() {}\n", "src/a.js", "import b from './thirdparty/lib.js'; b()"), []string{})
	equal(t, "as", jsApp(t, "function a() {}\nexport { a as b };\n", "src/a.js", "b()"), []string{})
	equal(t, "property", jsApp(t, "function a() {}\nmodule.exports = { b: a };\n", "src/a.js", "b()"), []string{})
	equal(t, "assignment", jsApp(t, "function a() {}\nexports.b = a;\n", "src/a.js", "b()"), []string{})
}

func TestJSUnusedKinds(t *testing.T) {
	equal(t, "unused", jsApp(t, `class A {}
export const B: number = 1;
exports.c = 1;
function d() {}
exports.d = d;
async function* e() {}
  function inner() {}
`), []string{"A", "B", "c", "d", "d", "e"})
}

func TestJSUnusedCommentDoesNotKeep(t *testing.T) {
	equal(t, "unused", jsApp(t, "function old() {}\n", "src/a.js", "// old()"), []string{"old"})
}

func TestJSUnusedSkipsNodeModules(t *testing.T) {
	equal(t, "unused", jsApp(t, "function old() {}\n", "node_modules/x/a.js", "old()"), []string{"old"})
}

// A dist folder is output in the app, but source in copied code.
func TestJSUnusedDistInCopiedCode(t *testing.T) {
	root := tree(t, "package.json", "{}", "src/thirdparty/x/dist/a.js", "export function a() {}\nexport function b() {}\n",
		"src/thirdparty/x/dist/b.js", "a()", "dist/out.js", "b()")
	equal(t, "unused", unusedOf(t, "npm", root, "src/thirdparty"), []string{"b"})
}

func TestJSUnusedBadArgs(t *testing.T) {
	surgeon(t, 2, "unused", "--ecosystem", "npm", "--module-root", projectDir(t, "package.json"))
	_, errOut := surgeon(t, 2, "unused", "--ecosystem", "npm", "--dir", ".", "--module-root", t.TempDir())
	contains(t, errOut, "package.json")
	surgeon(t, 2, "unused", "--dir", t.TempDir(), "--module-root", projectDir(t, "package.json"))
}

func TestGoUnusedUnchanged(t *testing.T) {
	equal(t, "unused", unusedInLib(t, "type T struct{}\n\nvar v T\n"), []string{"var v"})
}

func TestJSUnusedIndentedNotReported(t *testing.T) {
	equal(t, "unused", jsApp(t, "function outer() {\n  function inner() {}\n}\nclass C {\n  method() {}\n}\nouter(C);\n"), []string{})
}

func TestJSUnusedWindowsLineEndings(t *testing.T) {
	equal(t, "unused", jsApp(t, "function a() {}\r\n// a\r\nexports.b = b;\r\nfunction b() {}\r\n"), []string{"a", "b", "b"})
}
