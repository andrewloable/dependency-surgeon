package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const cratesIO = "registry+https://github.com/rust-lang/crates.io-index"

// lockCrate is one package of Cargo.lock.
type lockCrate struct {
	name, version, source string // no source: a package of the project
	needs                 []*lockCrate
}

var (
	lockField = regexp.MustCompile(`(?m)^(name|version|source) = "([^"]*)"`)
	lockNeeds = regexp.MustCompile(`(?ms)^dependencies = \[(.*?)\]`)
	lockItem  = regexp.MustCompile(`"([^"]+)"`)
)

// loadCargoLock reads Cargo.lock, which cargo writes in one fixed form.
func loadCargoLock(dir string) ([]*lockCrate, error) {
	data, err := os.ReadFile(filepath.Join(dir, "Cargo.lock"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no Cargo.lock in %s: run cargo generate-lockfile, then run again", dir)
	}
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	var crates []*lockCrate
	var needs [][]string
	for _, block := range strings.Split("\n"+text, "\n[[package]]\n")[1:] {
		block, _, _ = strings.Cut(block, "\n[") // sections after the packages
		c := &lockCrate{}
		for _, m := range lockField.FindAllStringSubmatch(block, -1) {
			switch m[1] {
			case "name":
				c.name = m[2]
			case "version":
				c.version = m[2]
			case "source":
				c.source = m[2]
			}
		}
		if c.name == "" || c.version == "" {
			return nil, fmt.Errorf("%s: a package without a name or version", filepath.Join(dir, "Cargo.lock"))
		}
		var items []string
		if m := lockNeeds.FindStringSubmatch(block); m != nil {
			for _, item := range lockItem.FindAllStringSubmatch(m[1], -1) {
				items = append(items, item[1])
			}
		}
		crates, needs = append(crates, c), append(needs, items)
	}
	for i, items := range needs {
		for _, item := range items { // name, name version, or name version (source)
			want := strings.Fields(item)
			for _, c := range crates {
				if c.name == want[0] && (len(want) < 2 || c.version == want[1]) &&
					// The lock file leaves the commit out of the source of a git dependency.
					(len(want) < 3 || strings.HasPrefix(c.source, strings.Trim(want[2], "()"))) {
					crates[i].needs = append(crates[i].needs, c)
				}
			}
		}
	}
	return crates, nil
}

// guardCargo is the dependency guard for cargo. It reads only Cargo.lock.
func guardCargo(dir, _ string, kept []Kept) (unlisted, keptUnused []string, err error) {
	crates, err := loadCargoLock(dir)
	if err != nil {
		return nil, nil, err
	}
	allowed, locked, unused := set{}, set{}, set{}
	var queue []*lockCrate
	for _, c := range crates {
		if c.source == "" {
			queue = append(queue, c)
		} else {
			locked.add(c.name)
		}
	}
	for _, k := range kept {
		allowed.add(k.Module)
		if !locked[k.Module] {
			unused.add(k.Module)
		}
	}
	reached, seen := set{}, map[*lockCrate]bool{}
	for ; len(queue) > 0; queue = queue[1:] {
		c := queue[0]
		if seen[c] || c.source != "" && allowed[c.name] {
			continue
		}
		seen[c] = true
		if c.source != "" {
			reached.add(c.name)
		}
		queue = append(queue, c.needs...)
	}
	return reached.sorted(), unused.sorted(), nil
}

// originCargo goes by the sources in Cargo.lock.
func originCargo(dir, _ string) (func(module string) origin, error) {
	crates, err := loadCargoLock(dir)
	if err != nil {
		return nil, err
	}
	origins := map[string]origin{}
	for _, c := range crates {
		if c.source == "" {
			continue // a crate of the project, or a copy as a path crate: its manifest entry knows
		}
		if c.source != cratesIO {
			origins[c.name] = private
		} else if origins[c.name] == unknownOrigin {
			origins[c.name] = public
		}
	}
	return func(module string) origin { return origins[module] }, nil
}

// crate is one object of "packages" in the output of cargo metadata.
type crate struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	ID           string `json:"id"`
	Source       string `json:"source"` // empty for a package of the project
	License      string `json:"license"`
	LicenseFile  string `json:"license_file"`
	Links        string `json:"links"`
	ManifestPath string `json:"manifest_path"`
	Targets      []struct {
		Kind    []string `json:"kind"`
		Name    string   `json:"name"`
		SrcPath string   `json:"src_path"`
	} `json:"targets"`

	deps []crateEdge
}

func (c *crate) dir() string { return filepath.Dir(c.ManifestPath) }

// target returns the source file and the name in source of the first target of one of the kinds.
func (c *crate) target(kinds ...string) (file, name string) {
	for _, t := range c.Targets {
		for _, k := range t.Kind {
			for _, want := range kinds {
				if k == want {
					return t.SrcPath, strings.ReplaceAll(t.Name, "-", "_")
				}
			}
		}
	}
	return "", ""
}

func (c *crate) library() (file, name string) {
	return c.target("lib", "rlib", "dylib", "cdylib", "staticlib", "proc-macro")
}

// crateEdge is a dependency of a crate.
type crateEdge struct {
	name     string // by which the source of the crate knows it
	to       *crate
	normal   bool // needed when the program or a build script runs, not only by tests
	forBuild bool // needed by a build script
}

// runCargoMetadata runs cargo in dir and returns the JSON of "cargo metadata". With all
// features on, it covers the same packages as Cargo.lock.
var runCargoMetadata = func(dir string) ([]byte, error) {
	cmd := exec.Command("cargo", "metadata", "--format-version", "1", "--offline", "--locked", "--all-features")
	cmd.Dir = dir
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("cargo is not installed or not on the PATH")
	}
	if err != nil {
		line, _, _ := strings.Cut(strings.TrimSpace(errOut.String()), "\n")
		return nil, fmt.Errorf("cargo metadata: %w: %s (when crates are missing: run cargo fetch, then run again)", err, line)
	}
	return out, nil
}

// loadCrates returns the name of the app and every crate of its build.
func loadCrates(dir string) (app string, crates []*crate, err error) {
	data, err := runCargoMetadata(dir)
	if err != nil {
		return "", nil, err
	}
	var meta struct {
		Packages []*crate `json:"packages"`
		Resolve  struct {
			Root  string `json:"root"`
			Nodes []struct {
				ID   string `json:"id"`
				Deps []struct {
					Name     string `json:"name"`
					Pkg      string `json:"pkg"`
					DepKinds []struct {
						Kind string `json:"kind"`
					} `json:"dep_kinds"`
				} `json:"deps"`
			} `json:"nodes"`
		} `json:"resolve"`
		WorkspaceRoot string `json:"workspace_root"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return "", nil, fmt.Errorf("reading the output of cargo metadata: %w", err)
	}
	app = filepath.Base(meta.WorkspaceRoot)
	byID := map[string]*crate{}
	for _, c := range meta.Packages {
		byID[c.ID] = c
		if c.ID == meta.Resolve.Root {
			app = c.Name
		}
	}
	for _, n := range meta.Resolve.Nodes {
		from := byID[n.ID]
		if from == nil {
			return "", nil, fmt.Errorf("cargo metadata has no package %s", n.ID)
		}
		for _, d := range n.Deps {
			e := crateEdge{name: d.Name, to: byID[d.Pkg]}
			if e.to == nil {
				return "", nil, fmt.Errorf("cargo metadata has no package %s", d.Pkg)
			}
			for _, k := range d.DepKinds {
				e.normal = e.normal || k.Kind != "dev"
				e.forBuild = e.forBuild || k.Kind == "build"
			}
			from.deps = append(from.deps, e)
		}
	}
	return app, meta.Packages, nil
}

// reachCrates returns what start leads to, with tests or without, not entering closed.
func reachCrates(start []*crate, tests bool, closed *crate) map[*crate]bool {
	seen := map[*crate]bool{}
	for queue := append([]*crate{}, start...); len(queue) > 0; queue = queue[1:] {
		c := queue[0]
		if seen[c] || c == closed {
			continue
		}
		seen[c] = true
		for _, e := range c.deps {
			if tests || e.normal {
				queue = append(queue, e.to)
			}
		}
	}
	return seen
}

func skipRustDir(name string) bool {
	return name == "target" || name == "vendor" || strings.HasPrefix(name, ".")
}

// walkRust calls visit with every Rust file under root, not entering folders for which skip is
// true. The path is relative to root, with "/".
func walkRust(root string, skip func(rel string) bool, visit func(rel string, src []byte)) error {
	return filepath.WalkDir(root, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			if file != root && skip(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(file) != ".rs" {
			return nil
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		visit(rel, src)
		return nil
	})
}

// crateUses returns the paths by which the project's source uses each crate. They start with
// the library name of the crate, also when the project gave it another name.
func crateUses(own []*crate) (map[*crate]set, error) {
	folders := set{}
	for _, c := range own {
		folders.add(c.dir())
	}
	uses := map[*crate]set{}
	for _, c := range own {
		names := set{}
		for _, e := range c.deps {
			names.add(e.name)
		}
		skip := func(rel string) bool {
			return skipRustDir(filepath.Base(rel)) || folders[filepath.Join(c.dir(), filepath.FromSlash(rel))]
		}
		err := walkRust(c.dir(), skip, func(_ string, src []byte) {
			found := rustUses(src, names)
			for _, e := range c.deps {
				_, library := e.to.library()
				for path := range found[e.name] {
					if uses[e.to] == nil {
						uses[e.to] = set{}
					}
					uses[e.to].add(library + strings.TrimPrefix(path, e.name))
				}
			}
		})
		if err != nil {
			return nil, err
		}
	}
	return uses, nil
}

func scanCargo(dir, _ string) (*ScanResult, error) {
	app, crates, err := loadCrates(dir)
	if err != nil {
		return nil, err
	}
	var own []*crate
	for _, c := range crates {
		if c.Source == "" {
			own = append(own, c)
		}
	}
	uses, err := crateUses(own)
	if err != nil {
		return nil, err
	}
	direct := map[*crate]bool{}
	var active []*crate
	for c := range uses {
		active = append(active, c)
	}
	for _, c := range own {
		for _, e := range c.deps {
			direct[e.to] = true
			if e.forBuild {
				active = append(active, e.to)
			}
		}
	}
	used, reached, outsideTests := reachCrates(active, false, nil), reachCrates(own, true, nil), reachCrates(own, false, nil)

	res := &ScanResult{AppModule: app, Reachability: "none", Dependencies: []*Dependency{}}
	for _, c := range crates {
		if c.Source == "" {
			continue
		}
		d := &Dependency{
			Module: c.Name, Version: c.Version, Dir: c.dir(), Direct: direct[c], Used: used[c], TestOnly: !outsideTests[c],
			Packages: []string{}, Symbols: uses[c].sorted(),
		}
		if len(uses[c]) > 0 {
			_, library := c.library()
			d.Packages = []string{library}
		}
		d.PackagesInBuild = d.Packages
		without, only := reachCrates(own, true, c), set{}
		for other := range reached {
			if other.Source != "" && other != c && !without[other] {
				only.add(other.Name)
			}
		}
		d.OnlyNeededByThis = only.sorted()
		if err := c.measure(d); err != nil {
			return nil, err
		}
		res.Dependencies = append(res.Dependencies, d)
	}
	sort.SliceStable(res.Dependencies, func(i, j int) bool {
		a, b := res.Dependencies[i], res.Dependencies[j]
		if a.Module != b.Module {
			return a.Module < b.Module
		}
		return a.Version < b.Version
	})
	return res, nil
}
