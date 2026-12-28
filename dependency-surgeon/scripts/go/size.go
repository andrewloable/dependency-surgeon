package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// countLines returns the number of lines of a file.
func countLines(data []byte) int {
	n := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// walkGo calls visit for every .go file under root that belongs to the same module. Folders
// that the go command ignores, vendor folders and nested modules are left out.
func walkGo(root string, visit func(path string) error) error {
	return filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() {
			if strings.HasSuffix(path, ".go") {
				return visit(path)
			}
			return nil
		}
		if path == root {
			return nil
		}
		name := e.Name()
		if name == "testdata" || name == "vendor" || name[0] == '.' || name[0] == '_' {
			return filepath.SkipDir
		}
		if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
			return filepath.SkipDir
		}
		return nil
	})
}

// totalLines counts the lines of the non-test Go files of the module in dir.
func totalLines(dir string) (int, error) {
	if dir == "" { // a module that is in the graph but was never downloaded
		return 0, nil
	}
	total := 0
	err := walkGo(dir, func(path string) error {
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		total += countLines(data)
		return err
	})
	return total, err
}

// sourceFiles returns the content of the package's Go files in the build, by path.
func sourceFiles(p *goPackage) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, names := range [][]string{p.GoFiles, p.CgoFiles} {
		for _, name := range names {
			path := filepath.Join(p.Dir, name)
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			files[path] = data
		}
	}
	return files, nil
}

// deadPackage is one object of the output of "deadcode -json".
type deadPackage struct {
	Path  string
	Funcs []struct {
		Name     string
		Position struct {
			File string
			Line int
		}
	}
}

// runDeadcode runs the deadcode tool in dir and returns its JSON output.
var runDeadcode = func(dir, filter string) ([]byte, error) {
	bin, err := exec.LookPath("deadcode")
	if err != nil {
		return nil, fmt.Errorf("deadcode: %w", exec.ErrNotFound)
	}
	cmd := exec.Command(bin, "-test", "-json", "-filter", filter, "./...")
	cmd.Dir = dir
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		line, _, _ := strings.Cut(strings.TrimSpace(errOut.String()), "\n")
		if line == "" {
			line = "deadcode: " + err.Error()
		}
		return nil, errors.New(strings.TrimSpace(line))
	}
	return out, nil
}

// addReachability fills in lines_reachable and the deadcode fields of res.
func addReachability(dir string, res *ScanResult, byModule map[string][]*goPackage) {
	var used []string
	for _, d := range res.Dependencies {
		if d.Used {
			used = append(used, regexp.QuoteMeta(d.Module))
		}
	}
	var dead []deadPackage
	if len(used) == 0 {
		_, err := exec.LookPath("deadcode")
		res.DeadcodeAvailable = err == nil
	} else {
		out, err := runDeadcode(dir, "^("+strings.Join(used, "|")+")(/|$)")
		res.DeadcodeAvailable = !errors.Is(err, exec.ErrNotFound)
		if err == nil {
			err = json.Unmarshal(out, &dead)
		}
		if err != nil {
			if res.DeadcodeAvailable {
				res.DeadcodeError = err.Error()
			}
			return
		}
	}
	res.dead = map[string]set{}
	deadLines := map[string]int{}
	for _, p := range dead {
		if res.dead[p.Path] == nil {
			res.dead[p.Path] = set{}
		}
		for _, f := range p.Funcs {
			file := f.Position.File
			if !filepath.IsAbs(file) {
				file = filepath.Join(dir, file)
			}
			res.dead[p.Path].add(f.Name)
			deadLines[p.Path] += funcSpan(file, f.Position.Line)
		}
	}
	for _, d := range res.Dependencies {
		n := d.LinesImported
		for _, p := range byModule[d.Module] {
			n -= deadLines[p.ImportPath]
		}
		d.LinesReachable = &n
	}
}

// funcSpan returns the number of lines, doc comment included, of the function whose name is
// on the given line. It is 0 when there is none, as in generated code whose //line comments
// point at another file: too many reachable lines is the safe mistake.
func funcSpan(file string, line int) int {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return 0
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fset.PositionFor(fn.Name.Pos(), false).Line != line {
			continue
		}
		start := fn.Pos()
		if fn.Doc != nil {
			start = fn.Doc.Pos()
		}
		return fset.PositionFor(fn.End(), false).Line - fset.PositionFor(start, false).Line + 1
	}
	return 0
}

var fileFlagPatterns = map[string]*regexp.Regexp{
	"embed":      regexp.MustCompile(`(?m)^\s*//go:embed\s`),
	"init":       regexp.MustCompile(`(?m)^\s*func\s+init\s*\(`),
	"linkname":   regexp.MustCompile(`(?m)^\s*//go:linkname\s`),
	"generated":  regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.\r?$`),
	"build_tags": regexp.MustCompile(`(?m)^//go:build\s`),
}

// fileFlags returns the risk flags that show in the content of one file.
func fileFlags(src []byte) []string {
	flags := set{}
	for flag, re := range fileFlagPatterns {
		if re.Match(src) {
			flags.add(flag)
		}
	}
	return flags.sorted()
}

// packageFlags returns the risk flags that show in the go list record of a package.
func packageFlags(p *goPackage) []string {
	flags := set{}
	for flag, files := range map[string][]string{
		"cgo": p.CgoFiles, "asm": p.SFiles, "embed": p.EmbedPatterns, "build_tags": p.IgnoredGoFiles,
	} {
		if len(files) > 0 {
			flags.add(flag)
		}
	}
	for _, imp := range p.Imports {
		switch {
		case imp == "unsafe" || imp == "reflect" || imp == "plugin":
			flags.add(imp)
		case imp == "os/exec":
			flags.add("exec")
		case imp == "net" || strings.HasPrefix(imp, "net/"):
			flags.add("net")
		}
	}
	return flags.sorted()
}
