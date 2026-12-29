package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// goModule is one object of "go list -m -json".
type goModule struct {
	Path, Version, Dir string
	Main, Indirect     bool
}

// goPackage is one object of "go list -json".
type goPackage struct {
	ImportPath, Name, Dir string
	Standard              bool
	Module                *goModule

	GoFiles, CgoFiles, SFiles, IgnoredGoFiles []string
	TestGoFiles, XTestGoFiles                 []string
	EmbedPatterns                             []string
	Imports, TestImports, XTestImports        []string
}

// Dependency is the record of one third-party module.
type Dependency struct {
	Module           string     `json:"module"`
	Version          string     `json:"version"`
	Dir              string     `json:"dir"`
	Direct           bool       `json:"direct"`
	Used             bool       `json:"used"`
	TestOnly         bool       `json:"test_only"`
	BuildOnly        bool       `json:"build_only,omitempty"` // it runs in the compiler and is not in the app
	Packages         []string   `json:"packages"`
	PackagesInBuild  []string   `json:"packages_in_build"`
	Symbols          []string   `json:"symbols"`
	LinesTotal       int        `json:"lines_total"`
	LinesImported    int        `json:"lines_imported"`
	LinesReachable   *int       `json:"lines_reachable"` // nil when deadcode gave no answer
	OnlyNeededByThis []string   `json:"only_needed_by_this"`
	License          License    `json:"license"`
	Flags            []string   `json:"flags"`
	Advisories       []Advisory `json:"advisories"` // nil when they were not looked up
}

// ScanResult is the output of "surgeon scan".
type ScanResult struct {
	Ecosystem         string        `json:"ecosystem"`
	AppModule         string        `json:"app_module"`
	DeadcodeAvailable bool          `json:"deadcode_available"`
	DeadcodeError     string        `json:"deadcode_error,omitempty"`
	Reachability      string        `json:"reachability"`               // functions, files or none
	UsageConfidence   string        `json:"usage_confidence,omitempty"` // low when "used" is a guess
	NotCovered        []string      `json:"not_covered,omitempty"`      // libraries that were added by hand
	Dependencies      []*Dependency `json:"dependencies"`

	// publicNames are the patterns of --public.
	publicNames string
	// dead holds the unreachable functions per import path, nil when deadcode gave no answer.
	dead map[string]set
}

func runScan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	eco := fs.String("ecosystem", "", "go, npm, nuget, cargo, pub, gradle, swiftpm or cocoapods (default: found from the project file)")
	dir := fs.String("dir", ".", "root folder of the app")
	packages := fs.String("packages-dir", "", packagesDirHelp)
	osvDir := fs.String("osv-dir", "", "read advisories from saved files in this folder, not from the network")
	offline := fs.Bool("offline", false, "do not look up advisories")
	publicNames := fs.String("public", "", "patterns like those of GOPRIVATE, with commas between them: modules that are public although the project does not say so; their names are sent to the advisory service")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if *offline && *osvDir != "" {
		return fail(stderr, errors.New("--offline and --osv-dir exclude each other"))
	}
	if *offline && *publicNames != "" {
		return fail(stderr, errors.New("--offline and --public exclude each other"))
	}
	e, err := findEcosystem(*eco, *dir)
	if err == nil {
		err = e.supports(e.scan != nil)
	}
	if err == nil {
		err = e.checkPackagesDir(*packages)
	}
	if err != nil {
		return fail(stderr, err)
	}
	res, err := e.scan(*dir, *packages)
	if err == nil && !*offline {
		res.publicNames = *publicNames
		err = addAdvisories(e, *dir, *packages, *osvDir, res, stderr)
	}
	if err != nil {
		return fail(stderr, err)
	}
	res.Ecosystem = e.name
	return writeJSON(stdout, stderr, res)
}

// flagExit returns the exit code for an error of FlagSet.Parse, which has already printed it.
func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

// set is a set of strings.
type set map[string]bool

func (s set) add(items ...string) {
	for _, it := range items {
		s[it] = true
	}
}

// sorted returns the items in order; never nil, so that JSON shows [].
func (s set) sorted() []string {
	out := make([]string, 0, len(s))
	for it := range s {
		out = append(out, it)
	}
	sort.Strings(out)
	return out
}

// build is what the go command says about an app: its modules, and the packages of its build
// including tests.
type build struct {
	mods     []*goModule
	pkgs     map[string]*goPackage // by import path
	app      []*goPackage
	byModule map[string][]*goPackage // third-party packages
}

func loadBuild(dir string) (*build, error) {
	b := &build{byModule: map[string][]*goPackage{}}
	err := goList(dir, func(d *json.Decoder) error {
		m := new(goModule)
		b.mods = append(b.mods, m)
		return d.Decode(m)
	}, "-m", "-json", "all")
	if err != nil {
		return nil, err
	}
	if b.pkgs, err = listPackages(dir, "-test"); err != nil {
		return nil, err
	}
	for _, path := range sortedKeys(b.pkgs) {
		p := b.pkgs[path]
		if p.Module.Main {
			b.app = append(b.app, p)
		} else {
			b.byModule[p.Module.Path] = append(b.byModule[p.Module.Path], p)
		}
	}
	return b, nil
}

func scan(dir, _ string) (*ScanResult, error) {
	b, err := loadBuild(dir)
	if err != nil {
		return nil, err
	}
	runtimePkgs, err := listPackages(dir)
	if err != nil {
		return nil, err
	}
	res := &ScanResult{Dependencies: []*Dependency{}}
	symbols, err := appSymbols(b.app, b.pkgs)
	if err != nil {
		return nil, err
	}
	imported := set{}
	for _, p := range b.app {
		imported.add(p.Imports...)
	}

	for _, m := range b.mods {
		if m.Main {
			if res.AppModule == "" {
				res.AppModule = m.Path
			}
			continue
		}
		mp := b.byModule[m.Path]
		d := &Dependency{
			Module: m.Path, Version: m.Version, Dir: m.Dir,
			Direct: !m.Indirect, Used: len(mp) > 0, TestOnly: len(mp) > 0,
		}
		if d.LinesTotal, err = totalLines(m.Dir); err != nil {
			return nil, err
		}
		if d.License, err = findLicense(m.Dir); err != nil {
			return nil, err
		}
		packages, inBuild, syms, flags, headers := set{}, set{}, set{}, set{}, set{}
		for _, p := range mp {
			inBuild.add(p.ImportPath)
			if imported[p.ImportPath] {
				packages.add(p.ImportPath)
			}
			if runtimePkgs[p.ImportPath] != nil {
				d.TestOnly = false
			}
			for name := range symbols[p.ImportPath] {
				syms.add(p.ImportPath + "." + name)
			}
			flags.add(packageFlags(p)...)
			files, err := sourceFiles(p)
			if err != nil {
				return nil, err
			}
			for _, src := range files {
				d.LinesImported += countLines(src)
				flags.add(fileFlags(src)...)
				if id := headerSPDX(src); id != "" {
					headers.add(id)
				}
			}
		}
		d.Packages, d.PackagesInBuild, d.Symbols = packages.sorted(), inBuild.sorted(), syms.sorted()
		d.OnlyNeededByThis = b.onlyNeededBy(m.Path)
		d.Flags, d.License.HeaderSPDX = flags.sorted(), headers.sorted()
		res.Dependencies = append(res.Dependencies, d)
	}
	sort.Slice(res.Dependencies, func(i, j int) bool {
		return res.Dependencies[i].Module < res.Dependencies[j].Module
	})
	addReachability(dir, res, b.byModule)
	res.Reachability = "none"
	if res.DeadcodeAvailable {
		res.Reachability = "functions"
	}
	return res, nil
}

// reachedModules walks the import graph from the app's own packages, tests included, and
// returns the third-party modules it comes across. It does not enter packages of the modules
// in closed.
func (b *build) reachedModules(closed set) set {
	reached, seen := set{}, set{}
	queue := append([]*goPackage{}, b.app...)
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p.ImportPath] || closed[p.Module.Path] {
			continue
		}
		seen.add(p.ImportPath)
		if !p.Module.Main {
			reached.add(p.Module.Path)
		}
		for _, imp := range p.Imports {
			if q := b.pkgs[imp]; q != nil {
				queue = append(queue, q)
			}
		}
	}
	return reached
}

// onlyNeededBy returns the modules that leave the build when module leaves it.
func (b *build) onlyNeededBy(module string) []string {
	reached, only := b.reachedModules(set{module: true}), set{}
	for m := range b.byModule {
		if m != module && !reached[m] {
			only.add(m)
		}
	}
	return only.sorted()
}

// goList runs "go list" in dir and calls decode for each JSON object it prints.
// -mod=readonly makes it look at the module cache even when the app has a vendor folder.
func goList(dir string, decode func(*json.Decoder) error, args ...string) error {
	out, err := goCommand(dir, append([]string{"list", "-mod=readonly"}, args...)...)
	if err != nil {
		return err
	}
	for d := json.NewDecoder(bytes.NewReader(out)); d.More(); {
		if err := decode(d); err != nil {
			return fmt.Errorf("reading the output of go list: %w", err)
		}
	}
	return nil
}

func goCommand(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, errOut.String())
	}
	return out, nil
}

// listPackages returns the packages of the build outside the standard library, by import
// path. For the app's own packages Imports also holds the imports of the tests when flags
// has -test.
func listPackages(dir string, flags ...string) (map[string]*goPackage, error) {
	pkgs := map[string]*goPackage{}
	args := append(append([]string{"-deps"}, flags...), "-json", "./...")
	err := goList(dir, func(d *json.Decoder) error {
		p := new(goPackage)
		if err := d.Decode(p); err != nil {
			return err
		}
		if p.Standard || p.Module == nil {
			return nil
		}
		// With -test a package can appear again as "path [path.test]".
		p.ImportPath, _, _ = strings.Cut(p.ImportPath, " ")
		if strings.HasSuffix(p.ImportPath, ".test") {
			return nil
		}
		if p.Module.Main && len(flags) > 0 {
			p.Imports = append(append(p.Imports, p.TestImports...), p.XTestImports...)
		}
		for i, imp := range p.Imports {
			p.Imports[i], _, _ = strings.Cut(imp, " ")
		}
		if old := pkgs[p.ImportPath]; old != nil {
			old.Imports = append(old.Imports, p.Imports...)
			return nil
		}
		pkgs[p.ImportPath] = p
		return nil
	}, args...)
	return pkgs, err
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// appSymbols returns, per third-party import path, the names the app's files refer to.
func appSymbols(app []*goPackage, pkgs map[string]*goPackage) (map[string]set, error) {
	names := map[string]string{}
	for path, p := range pkgs {
		if !p.Module.Main {
			names[path] = p.Name
		}
	}
	symbols := map[string]set{}
	for _, p := range app {
		for _, files := range [][]string{p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles} {
			for _, name := range files {
				f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.Dir, name), nil, 0)
				if err != nil {
					return nil, err
				}
				fileSymbols(f, names, symbols)
			}
		}
	}
	return symbols, nil
}

// importNames returns the import path behind each name that f knows an import by. A dot
// import is listed in dots. names gives the package name of each import path of interest;
// other imports are left out.
func importNames(f *ast.File, names map[string]string) (byName map[string]string, dots []string) {
	byName = map[string]string{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		name, ok := names[path]
		if err != nil || !ok {
			continue
		}
		if imp.Name != nil {
			name = imp.Name.Name
		}
		switch name {
		case "_":
		case ".":
			dots = append(dots, path)
		default:
			byName[name] = path
		}
	}
	return byName, dots
}

// fileSymbols adds the names that f uses from the packages in names to symbols.
//
// ponytail: syntactic only, no type checking. Finds pkg.Name references, not
// method calls on values of library types. Reachability comes from deadcode.
// Upgrade to go/types if method-level detail is ever needed.
func fileSymbols(f *ast.File, names map[string]string, symbols map[string]set) {
	add := func(path, name string) {
		if symbols[path] == nil {
			symbols[path] = set{}
		}
		symbols[path].add(name)
	}
	byName, dots := importNames(f, names)
	for _, path := range dots {
		add(path, "*")
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			// Obj is set when the name is a local declaration that hides the import.
			if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil && byName[x.Name] != "" {
				add(byName[x.Name], sel.Sel.Name)
			}
		}
		return true
	})
}
