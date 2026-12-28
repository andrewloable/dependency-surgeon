package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

const libDir = "internal/thirdparty/lib"

// module writes a module example.com/app with the given files and returns its folder.
func module(t *testing.T, files map[string]string) string {
	t.Helper()
	tmp := t.TempDir()
	write(t, "module example.com/app\n\ngo 1.22\n", tmp, "go.mod")
	for name, src := range files {
		write(t, src, tmp, filepath.FromSlash(name))
	}
	return tmp
}

// unusedNames runs "surgeon unused" and returns "kind name" for each item.
func unusedNames(t *testing.T, root, dir string) []string {
	t.Helper()
	text, _ := surgeon(t, 0, "unused", "--module-root", root, "--dir", filepath.Join(root, filepath.FromSlash(dir)))
	var res struct{ Unused []Unused }
	if err := json.Unmarshal([]byte(text), &res); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, u := range res.Unused {
		names = append(names, u.Kind+" "+u.Name)
		if strings.Contains(u.File, `\`) || !strings.HasPrefix(u.File, dir+"/") || u.Line == 0 {
			t.Errorf("bad position %s:%d", u.File, u.Line)
		}
	}
	return names
}

// unusedInLib is unusedNames for a module whose library is one file with the given source.
func unusedInLib(t *testing.T, src string) []string {
	t.Helper()
	return unusedNames(t, module(t, map[string]string{libDir + "/lib.go": "package lib\n\n" + src}), libDir)
}

func TestUnusedBasic(t *testing.T) {
	root := module(t, map[string]string{
		libDir + "/lib.go": `package lib

const A = 1

const B = 2

type T struct{}

var V = 3

type U struct{}

func F() int { return A }
`,
		"main.go":    "package main\n\nimport \"example.com/app/internal/thirdparty/lib\"\n\nfunc main() { println(lib.V) }\n",
		"other/o.go": "package other\n\nimport . \"example.com/app/internal/thirdparty/lib\"\n\nvar X U\n",
	})
	equal(t, "unused", unusedNames(t, root, libDir), []string{"const B", "type T"})
}

func TestUnusedNamedImport(t *testing.T) {
	root := module(t, map[string]string{
		libDir + "/lib.go": "package lib\n\nvar V = 3\n",
		"main.go":          "package main\n\nimport x \"example.com/app/internal/thirdparty/lib\"\n\nfunc main() { println(x.V) }\n",
	})
	equal(t, "unused", unusedNames(t, root, libDir), []string{})
}

func TestUnusedAfterPrune(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, fixture(t, "app-mit/lib/minilib.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var kept []ast.Decl
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			switch fn.Name.Name {
			case "Slugify", "Truncate", "isAlnum":
			default:
				continue
			}
		}
		kept = append(kept, d)
	}
	f.Decls = kept
	var src bytes.Buffer
	if err := printer.Fprint(&src, fset, f); err != nil {
		t.Fatal(err)
	}
	root := module(t, map[string]string{
		"internal/thirdparty/example.com/minilib/minilib.go": src.String(),
		"main.go": `package main

import "example.com/app/internal/thirdparty/example.com/minilib"

func main() { println(minilib.Truncate(minilib.Slugify("x"), 3)) }
`,
	})
	equal(t, "unused", unusedNames(t, root, "internal/thirdparty/example.com/minilib"),
		[]string{"const MaxWidth", "type Options", "type Counter"})
}

func TestUnusedTypeWithMethod(t *testing.T) {
	equal(t, "unused", unusedInLib(t, "type T struct{}\n\nfunc (T) M() {}\n"), []string{})
}

func TestUnusedIgnoresFunctions(t *testing.T) {
	equal(t, "unused", unusedInLib(t, "func F() {}\n"), []string{})
}

func TestUnusedEmpty(t *testing.T) {
	root := module(t, map[string]string{libDir + "/lib.go": "package lib\n"})
	text, _ := surgeon(t, 0, "unused", "--module-root", root, "--dir", filepath.Join(root, libDir))
	equal(t, "output", text, "{\n  \"unused\": []\n}\n")
}

func TestUnusedBadArgs(t *testing.T) {
	surgeon(t, 2, "unused")
	tmp := t.TempDir()
	surgeon(t, 2, "unused", "--dir", tmp, "--module-root", tmp)
	root := module(t, map[string]string{"main.go": "package main\n"})
	surgeon(t, 2, "unused", "--dir", filepath.Join(root, "missing"), "--module-root", root)
}

func TestUnusedPathsUseSlash(t *testing.T) {
	root := module(t, map[string]string{libDir + "/sub/s.go": "package sub\n\nvar X int\n"})
	text, _ := surgeon(t, 0, "unused", "--module-root", root, "--dir", filepath.Join(root, libDir))
	contains(t, text, `"file": "internal/thirdparty/lib/sub/s.go"`)
}

func TestUnusedConstUsedByConst(t *testing.T) {
	equal(t, "unused", unusedInLib(t, "const A = 1\nconst B = A + 1\n\nfunc F() int { return B }\n"), []string{})
}

func TestUnusedEmbeddedType(t *testing.T) {
	equal(t, "unused", unusedInLib(t, "type Base struct{}\ntype T struct{ Base }\n\nfunc F(T) {}\n"), []string{})
}

// Deleting a constant from such a block would silently change the ones that follow it.
func TestUnusedPositionalConst(t *testing.T) {
	const use = "\nfunc F() int { return B }\n"
	equal(t, "iota", unusedInLib(t, "const (\n\tA = iota\n\tB\n)\n"+use), []string{})
	equal(t, "repeated value", unusedInLib(t, "const (\n\tX = 2\n\tA = 1\n\tB\n)\n"+use), []string{})
	equal(t, "whole block unused", unusedInLib(t, "const (\n\tA = iota\n\tB\n)\n"), []string{"const A", "const B"})
	equal(t, "independent values", unusedInLib(t, "const (\n\tA = 1\n\tB = 2\n)\n"+use), []string{"const A"})
}
