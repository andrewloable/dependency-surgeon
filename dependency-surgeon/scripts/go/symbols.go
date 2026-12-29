package main

import (
	"errors"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path"
	"path/filepath"
	"strings"
)

func runSymbols(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("symbols", flag.ContinueOnError)
	fs.SetOutput(stderr)
	eco := fs.String("ecosystem", "go", "go, npm, nuget, cargo, pub, gradle, swiftpm or cocoapods")
	dir := fs.String("dir", "", "folder with the code (required)")
	importPath := fs.String("import-path", "", "import path the folder has in the library (required)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if *dir == "" || *importPath == "" {
		return fail(stderr, errors.New("symbols needs --dir and --import-path"))
	}
	e, err := findEcosystem(*eco, *dir)
	if err == nil {
		err = e.supports(e.symbols != nil)
	}
	if err != nil {
		return fail(stderr, err)
	}
	pkgs, err := e.symbols(*dir, *importPath)
	if err != nil {
		return fail(stderr, err)
	}
	return writeJSON(stdout, stderr, map[string][]Package{"packages": pkgs})
}

// declaredSymbols lists the functions and methods declared in dir and below it, in the
// notation of advisories: Func and Type.Method.
func declaredSymbols(dir, importPath string) ([]Package, error) {
	symbols := map[string]set{}
	err := walkGo(dir, func(file string) error {
		if strings.HasSuffix(file, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, filepath.Dir(file))
		if err != nil {
			return err
		}
		p := path.Join(importPath, filepath.ToSlash(rel))
		if symbols[p] == nil {
			symbols[p] = set{}
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			switch {
			case !ok || fn.Name.Name == "_":
			case fn.Recv != nil && len(fn.Recv.List) > 0:
				symbols[p].add(receiverType(fn.Recv.List[0].Type) + "." + fn.Name.Name)
			case fn.Name.Name != "init":
				symbols[p].add(fn.Name.Name)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	pkgs := []Package{}
	for _, p := range sortedKeys(symbols) {
		pkgs = append(pkgs, Package{p, symbols[p].sorted()})
	}
	return pkgs, nil
}

// receiverType returns the type name of a receiver without *, parentheses and type parameters.
func receiverType(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}
