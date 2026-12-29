package main

import (
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Unused is a package-level declaration that nothing refers to.
type Unused struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	File string `json:"file"`
	Line int    `json:"line"`
}

func runUnused(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("unused", flag.ContinueOnError)
	fs.SetOutput(stderr)
	eco := fs.String("ecosystem", "", "go, npm, nuget, cargo, pub, gradle, swiftpm or cocoapods (default: found from the project file)")
	dir := fs.String("dir", "", "folder with the copied code (required)")
	root := fs.String("module-root", ".", "root folder of the app module")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if *dir == "" {
		return fail(stderr, errors.New("unused needs --dir"))
	}
	e, err := findEcosystem(*eco, *root)
	if err == nil {
		err = e.supports(e.unused != nil)
	}
	if err != nil {
		return fail(stderr, err)
	}
	found, err := e.unused(*dir, *root)
	if err != nil {
		return fail(stderr, err)
	}
	return writeJSON(stdout, stderr, map[string][]Unused{"unused": found})
}

var moduleLine = regexp.MustCompile(`(?m)^module[ \t]+"?([^\s"]+)`)

// folder holds the parsed files of one package folder, external tests included.
type folder struct {
	candidates bool // inside the folder that is looked at
	name       string
	files      []*ast.File
}

func findUnused(dir, root string) ([]Unused, error) {
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, fmt.Errorf("--module-root must be the folder of the app's go.mod: %w", err)
	}
	m := moduleLine.FindSubmatch(mod)
	if m == nil {
		return nil, errors.New("go.mod has no module line")
	}
	if root, err = filepath.Abs(root); err != nil {
		return nil, err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	folders := map[string]*folder{} // by import path
	haveFiles := false
	err = walkGo(root, func(file string) error {
		f, err := parser.ParseFile(fset, file, nil, 0) // with object resolution, for fileSymbols
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(file))
		if err != nil {
			return err
		}
		imp := path.Join(string(m[1]), filepath.ToSlash(rel))
		if folders[imp] == nil {
			folders[imp] = &folder{candidates: within(dir, filepath.Dir(file))}
		}
		d := folders[imp]
		d.files = append(d.files, f)
		if !strings.HasSuffix(file, "_test.go") {
			d.name = f.Name.Name
		}
		haveFiles = haveFiles || d.candidates
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !haveFiles {
		return nil, errors.New("--dir has no Go files that belong to the app module")
	}

	referenced := references(folders)
	found := []Unused{}
	for imp, d := range folders {
		if !d.candidates {
			continue
		}
		for _, f := range d.files {
			for _, u := range unusedIn(f, referenced[imp]) {
				pos := fset.PositionFor(u.ident.Pos(), false)
				rel, err := filepath.Rel(root, pos.Filename)
				if err != nil {
					return nil, err
				}
				found = append(found, Unused{u.ident.Name, u.kind, filepath.ToSlash(rel), pos.Line})
			}
		}
	}
	sort.Slice(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Name < b.Name
	})
	return found, nil
}

// within reports whether path is dir or below it. Both are absolute.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// references returns the names that something refers to, per import path.
//
// ponytail: syntactic, errs towards "referenced". A same-named field or local
// keeps a declaration alive; the next prune round or a human removes it.
func references(folders map[string]*folder) map[string]set {
	names := map[string]string{}
	refs := map[string]set{}
	for imp, d := range folders {
		names[imp] = d.name
		refs[imp] = set{}
	}
	for imp, d := range folders {
		for _, f := range d.files {
			declared := map[*ast.Ident]bool{}
			for _, c := range declarations(f) {
				declared[c.ident] = true
			}
			used := set{}
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && !declared[id] {
					used.add(id.Name)
				}
				return true
			})
			// Inside its own package a name counts wherever it appears.
			refs[imp].add(used.sorted()...)
			// Other packages reach it as pkg.Name, or bare after a dot import.
			fileSymbols(f, names, refs)
			_, dots := importNames(f, names)
			for _, dot := range dots {
				refs[dot].add(used.sorted()...)
			}
		}
	}
	return refs
}

// declaration is a type, variable or constant declared at package level.
type declaration struct {
	ident *ast.Ident
	kind  string
	// linked is the declaring const block when the values in it depend on each other's
	// position (iota, or values repeated from the line above).
	linked *ast.GenDecl
}

func declarations(f *ast.File) []declaration {
	var out []declaration
	for _, decl := range f.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok == token.IMPORT {
			continue
		}
		var linked *ast.GenDecl
		if g.Tok == token.CONST && positional(g) {
			linked = g
		}
		for _, spec := range g.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				out = append(out, declaration{s.Name, "type", nil})
			case *ast.ValueSpec:
				for _, id := range s.Names {
					out = append(out, declaration{id, g.Tok.String(), linked})
				}
			}
		}
	}
	return out
}

func positional(g *ast.GenDecl) bool {
	found := false
	for _, spec := range g.Specs {
		if v, ok := spec.(*ast.ValueSpec); ok && len(v.Values) == 0 {
			return true
		}
		ast.Inspect(spec, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			found = found || ok && id.Name == "iota"
			return true
		})
	}
	return found
}

// unusedIn returns the declarations of f that are not in referenced. A constant whose
// removal would change the value of another one is left out while that other one is in use.
func unusedIn(f *ast.File, referenced set) []declaration {
	decls := declarations(f)
	inUse := map[*ast.GenDecl]bool{}
	for _, d := range decls {
		if d.linked != nil && referenced[d.ident.Name] {
			inUse[d.linked] = true
		}
	}
	var out []declaration
	for _, d := range decls {
		if d.ident.Name != "_" && !referenced[d.ident.Name] && !inUse[d.linked] {
			out = append(out, d)
		}
	}
	return out
}
