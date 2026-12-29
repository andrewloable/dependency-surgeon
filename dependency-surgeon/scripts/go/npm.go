package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// npmEntry is one item of "packages" in package-lock.json.
type npmEntry struct {
	Name                 string            `json:"name"` // set when it differs from the folder
	Version              string            `json:"version"`
	Resolved             string            `json:"resolved"`
	Link                 bool              `json:"link"`
	Dev                  bool              `json:"dev"`
	Optional             bool              `json:"optional"`
	HasInstallScript     bool              `json:"hasInstallScript"`
	Bin                  map[string]string `json:"bin"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`

	Extraneous bool `json:"extraneous"`

	unread bool // the lockfile does not have all of this, and the package is not installed
}

// npmTreeItem is one item of the tree "dependencies", the other form of package-lock.json.
type npmTreeItem struct {
	Version      string                     `json:"version"`  // or the address of what is not from a registry
	Resolved     any                        `json:"resolved"` // some files have false here
	Dev          bool                       `json:"dev"`
	Optional     bool                       `json:"optional"`
	Extraneous   bool                       `json:"extraneous"`
	Requires     map[string]json.RawMessage `json:"requires"`
	Dependencies map[string]*npmTreeItem    `json:"dependencies"` // what is in its own node_modules
}

// npmNode is one installed package, the app itself or a workspace of it.
type npmNode struct {
	key     string // where it is, relative to the app, with "/"
	name    string // of the folder, as the app imports it; empty for the app and its workspaces
	module  string // the real name, another one when the package is installed under an alias
	private bool
	entry   *npmEntry // of the package itself, never of a link to it
}

// npmProject is what package.json and package-lock.json say about an app.
type npmProject struct {
	name    string
	scripts map[string]string
	nodes   map[string]*npmNode // by key; a link's key leads to the node it points at
	own     []*npmNode          // the app and its workspaces
}

const npmRegistry = "https://registry.npmjs.org/"

func loadNpm(dir string) (*npmProject, error) {
	data, err := os.ReadFile(filepath.Join(dir, "package-lock.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no package-lock.json in %s", dir)
	}
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages     map[string]*npmEntry    `json:"packages"`
		Requires     any                     `json:"requires"`
		Dependencies map[string]*npmTreeItem `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, fmt.Errorf("package-lock.json: %w", err)
	}
	// The form counts, not the number in lockfileVersion.
	asTree := len(lock.Packages) == 0
	if asTree && lock.Dependencies == nil && !emptyNpmLock(data) || !asTree && lock.Packages[""] == nil {
		return nil, errors.New(`package-lock.json has an unknown form: neither "packages" with the app in it, nor a tree of "dependencies"`)
	}
	if data, err = os.ReadFile(filepath.Join(dir, "package.json")); err != nil {
		return nil, err
	}
	var app struct {
		Name    string            `json:"name"`
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &app); err != nil {
		return nil, fmt.Errorf("package.json: %w", err)
	}
	if asTree {
		if lock.Packages, err = npmTreePackages(dir, data, lock.Dependencies, lock.Requires == true); err != nil {
			return nil, err
		}
	}

	p := &npmProject{name: app.Name, scripts: app.Scripts, nodes: map[string]*npmNode{}}
	p.nodes[""] = &npmNode{entry: lock.Packages[""]}
	p.own = []*npmNode{p.nodes[""]}
	for _, key := range sortedKeys(lock.Packages) {
		e := lock.Packages[key]
		_, name, installed := cutLast(key, "node_modules/")
		if !installed || e == nil {
			continue // the app, or the body of a link
		}
		n := &npmNode{key: key, name: name, private: !strings.HasPrefix(e.Resolved, npmRegistry), entry: e}
		if e.Link {
			target := lock.Packages[e.Resolved]
			if old := p.nodes[e.Resolved]; old != nil {
				p.nodes[key] = old
				continue
			}
			if target != nil {
				n.key, n.entry = e.Resolved, target
				if !strings.HasPrefix(e.Resolved, "..") {
					n.name = ""
					p.own = append(p.own, n)
				}
				p.nodes[e.Resolved] = n
			}
		}
		p.nodes[key] = n
	}
	for _, n := range p.nodes {
		n.module = n.name
		if n.name != "" && n.entry.Name != "" {
			n.module = n.entry.Name
		}
	}
	if asTree {
		return p, p.checkTree()
	}
	return p, nil
}

// emptyNpmLock reports whether a lockfile without packages is that of an app that needs none:
// npm then writes only these fields.
func emptyNpmLock(data []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields["lockfileVersion"] == nil {
		return false
	}
	for name := range fields {
		switch name {
		case "name", "version", "lockfileVersion", "requires", "packages", "dependencies":
		default:
			return false
		}
	}
	return true
}

// npmManifest is what the tree form of the lockfile leaves to the package.json of a package.
type npmManifest struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Bin                  json.RawMessage   `json:"bin"`
	Gypfile              *bool             `json:"gypfile"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
}

// readNpmManifest reads the package.json in dir, nil when there is none.
func readNpmManifest(dir string) (*npmManifest, error) {
	file := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := &npmManifest{}
	// A field of an unexpected type stays empty, as in loadNpmPackage.
	var odd *json.UnmarshalTypeError
	if err := json.Unmarshal(withoutBOM(data), m); err != nil && !errors.As(err, &odd) {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return m, nil
}

// bins returns the commands of the package. One without a name has that of the package.
func (m *npmManifest) bins() map[string]string {
	var bins map[string]string
	var file string
	if json.Unmarshal(m.Bin, &file) == nil && file != "" {
		return map[string]string{path.Base(m.Name): file}
	}
	if json.Unmarshal(m.Bin, &bins) != nil {
		return nil
	}
	return bins
}

var npmArchive = regexp.MustCompile(`(?i)\.(?:tgz|tar\.gz|tar)$`)

// npmTreePackages turns the tree form of the lockfile into the form with "packages". The tree
// does not have everything: the needs of the app are in app, its package.json, and the peer
// dependencies and commands of a package are in its own. withNeeds says that the tree has the
// needs of the packages; the first files of this form do not.
func npmTreePackages(dir string, app []byte, tree map[string]*npmTreeItem, withNeeds bool) (map[string]*npmEntry, error) {
	root := npmManifest{}
	if err := json.Unmarshal(app, &root); err != nil {
		return nil, fmt.Errorf("package.json: %w", err)
	}
	packages := map[string]*npmEntry{"": {}}
	root.complete(packages[""])
	var add func(folder string, items map[string]*npmTreeItem) error
	add = func(folder string, items map[string]*npmTreeItem) error {
		for _, name := range sortedKeys(items) {
			item := items[name]
			if item == nil {
				return fmt.Errorf("package-lock.json: nothing is known about %s", name)
			}
			key := path.Join(folder, "node_modules", name)
			target, link := strings.CutPrefix(item.Version, "file:")
			if link = link && !npmArchive.MatchString(target); link {
				target = path.Clean(strings.ReplaceAll(target, "\\", "/")) // relative to the app
				packages[key] = &npmEntry{Resolved: target, Link: true}
				key = target
			}
			installed := filepath.Join(dir, filepath.FromSlash(key))
			m, err := readNpmManifest(installed)
			if err != nil {
				return err
			}
			e := &npmEntry{Version: item.Version, Dev: item.Dev, Optional: item.Optional, Extraneous: item.Extraneous, unread: m == nil}
			e.Resolved, _ = item.Resolved.(string)
			if len(item.Requires) > 0 {
				e.Dependencies = map[string]string{}
				for name := range item.Requires {
					e.Dependencies[name] = ""
				}
			}
			switch real, alias := strings.CutPrefix(item.Version, "npm:"); {
			case m == nil && link && !strings.HasPrefix(key, ".."):
				return fmt.Errorf("package-lock.json names the folder %s, but there is no %s/package.json", key, key)
			case m == nil && !link && !withNeeds && item.Requires == nil:
				return fmt.Errorf("package-lock.json does not say what %s needs, and it is not installed: %s", name, runNpmInstall)
			case link && m != nil:
				e.Name, e.Version = m.Name, m.Version
				m.complete(e)
			case alias:
				if at := strings.LastIndex(real, "@"); at > 0 {
					e.Name, e.Version = real[:at], real[at+1:]
				}
			case strings.ContainsAny(item.Version, ":/"): // an archive, a web or a git address
				if e.Resolved == "" {
					e.Resolved = item.Version
				}
				if m != nil {
					e.Name, e.Version = m.Name, m.Version
				}
			}
			if m != nil && !link {
				if !withNeeds && item.Requires == nil {
					e.Dependencies = m.Dependencies
				}
				e.OptionalDependencies, e.PeerDependencies, e.Bin = m.OptionalDependencies, m.PeerDependencies, m.bins()
				// npm builds such a package when it installs it.
				_, err := os.Stat(filepath.Join(installed, "binding.gyp"))
				e.HasInstallScript = err == nil && (m.Gypfile == nil || *m.Gypfile)
			}
			packages[key] = e
			if err := add(key, item.Dependencies); err != nil {
				return err
			}
		}
		return nil
	}
	return packages, add("", tree)
}

// complete sets what a package.json says about the app, or about a folder that it refers to.
func (m *npmManifest) complete(e *npmEntry) {
	e.Bin, e.Dependencies, e.DevDependencies = m.bins(), m.Dependencies, m.DevDependencies
	e.OptionalDependencies, e.PeerDependencies = m.OptionalDependencies, m.PeerDependencies
}

const runNpmInstall = `install the packages first, or write the lockfile again with "npm install --package-lock-only --ignore-scripts"`

// checkTree returns an error when a need is known of which the tree form does not have the
// package, and when the tree has a package without anything that is known to need it.
func (p *npmProject) checkTree() error {
	reached := p.reach(p.own, func(*npmNode) bool { return false })
	unread := false
	for _, key := range sortedKeys(p.nodes) {
		n := p.nodes[key]
		unread = unread || n.entry.unread && reached[n]
		if n.entry.unread || strings.HasPrefix(n.key, "..") {
			continue // what a folder outside needs can be installed there
		}
		lists := []map[string]string{n.entry.Dependencies}
		if n.name == "" {
			lists = append(lists, n.entry.DevDependencies)
		}
		for _, list := range lists {
			for _, name := range sortedKeys(list) {
				if _, optional := n.entry.OptionalDependencies[name]; !optional && p.resolve(n.key, name) == nil {
					return fmt.Errorf("package-lock.json does not have %s, which %s names: run npm install", name, path.Join(n.key, "package.json"))
				}
			}
		}
	}
	for _, key := range sortedKeys(p.nodes) {
		if n := p.nodes[key]; unread && !reached[n] && !n.entry.Extraneous {
			return fmt.Errorf("package-lock.json does not say what needs %s: %s", n.name, runNpmInstall)
		}
	}
	return nil
}

// cutLast cuts s around the last sep.
func cutLast(s, sep string) (before, after string, found bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// resolve returns the package that name means in the folder key, or nil when it is not
// installed.
func (p *npmProject) resolve(key, name string) *npmNode {
	for {
		k := "node_modules/" + name
		if key != "" {
			k = key + "/" + k
		}
		if n := p.nodes[k]; n != nil {
			return n
		}
		if key == "" {
			return nil
		}
		before, _, found := cutLast(key, "node_modules/")
		if !found {
			before = "" // a workspace, or the target of a link
		}
		key = strings.TrimSuffix(before, "/")
	}
}

// needs returns the packages that n needs and that are installed.
func (p *npmProject) needs(n *npmNode) []*npmNode {
	lists := []map[string]string{n.entry.Dependencies, n.entry.OptionalDependencies, n.entry.PeerDependencies}
	if n.name == "" {
		lists = append(lists, n.entry.DevDependencies)
	}
	var out []*npmNode
	for _, list := range lists {
		for name := range list {
			if q := p.resolve(n.key, name); q != nil {
				out = append(out, q)
			}
		}
	}
	return out
}

// reach returns everything that can be reached from start through the packages' needs. It does
// not enter packages for which closed is true.
func (p *npmProject) reach(start []*npmNode, closed func(*npmNode) bool) map[*npmNode]bool {
	seen := map[*npmNode]bool{}
	for queue := append([]*npmNode{}, start...); len(queue) > 0; queue = queue[1:] {
		if n := queue[0]; !seen[n] && !closed(n) {
			seen[n] = true
			queue = append(queue, p.needs(n)...)
		}
	}
	return seen
}

func thirdPartyNames(nodes map[*npmNode]bool) set {
	names := set{}
	for n := range nodes {
		if n.name != "" {
			names.add(n.module)
		}
	}
	return names
}

// guardNpm is the dependency guard for npm. It reads only package.json and the lockfile.
func guardNpm(dir, _ string, kept []Kept) (unlisted, keptUnused []string, err error) {
	p, err := loadNpm(dir)
	if err != nil {
		return nil, nil, err
	}
	allowed, installed, unused := set{}, set{}, set{}
	for _, n := range p.nodes {
		installed.add(n.module)
	}
	for _, k := range kept {
		allowed.add(k.Module)
		if !installed[k.Module] {
			unused.add(k.Module)
		}
	}
	reached := p.reach(p.own, func(n *npmNode) bool { return n.name != "" && allowed[n.module] })
	return thirdPartyNames(reached).sorted(), unused.sorted(), nil
}

// originNpm goes by the addresses in the lockfile.
func originNpm(dir, _ string) (func(module string) origin, error) {
	p, err := loadNpm(dir)
	if err != nil {
		return nil, err
	}
	origins := map[string]origin{}
	for _, n := range p.nodes {
		if n.private {
			origins[n.module] = private
		} else if origins[n.module] == unknownOrigin {
			origins[n.module] = public
		}
	}
	return func(module string) origin { return origins[module] }, nil
}

// jsSource matches the source files of JS/TS, type declarations (.d.ts) included.
var jsSource = regexp.MustCompile(`\.[cm]?[jt]s$|\.[jt]sx$`)

var jsTypes = regexp.MustCompile(`\.d\.[cm]?ts$`)

func isJS(file string) bool { return jsSource.MatchString(file) && !jsTypes.MatchString(file) }

// skipJSDir reports whether a folder, given by its path in the app, holds no source of the app.
// In copied code dist and the like are source.
func skipJSDir(rel string) bool {
	name := path.Base(rel)
	switch name {
	case "node_modules":
		return true
	case "dist", "build", "out", "coverage":
		return !strings.Contains("/"+rel, "/thirdparty/")
	}
	return strings.HasPrefix(name, ".")
}

// walkJS calls visit with every JS/TS source file under root and its path relative to root.
func walkJS(root string, skip func(rel string) bool, visit func(rel string, src []byte)) error {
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
		if !isJS(file) {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		visit(rel, data)
		return nil
	})
}

// npmUse is what the app's source imports of one package.
type npmUse struct{ specs, symbols set }

// uses returns the packages that the app's source imports.
func (p *npmProject) uses(dir string) (map[*npmNode]npmUse, error) {
	uses := map[*npmNode]npmUse{}
	err := walkJS(dir, skipJSDir, func(rel string, src []byte) {
		owner := "" // the innermost workspace that the file belongs to
		for _, w := range p.own {
			if strings.HasPrefix(rel, w.key+"/") && len(w.key) > len(owner) {
				owner = w.key
			}
		}
		for _, imp := range jsImports(src) {
			name, _ := packageOf(imp.Spec)
			n := p.resolve(owner, name)
			if n == nil {
				continue
			}
			if uses[n].specs == nil {
				uses[n] = npmUse{set{}, set{}}
			}
			uses[n].specs.add(imp.Spec)
			for _, s := range imp.Names {
				uses[n].symbols.add(imp.Spec + "." + s)
			}
		}
	})
	return uses, err
}

var (
	npmConfigFile = regexp.MustCompile(`\.(json|js|cjs|mjs|yml|yaml)$|^\..*rc$`)
	npmWord       = regexp.MustCompile(`[\w@.-]+`)
)

// usedByTools returns the packages that a script runs or a configuration file names, and the
// types of packages in active.
func (p *npmProject) usedByTools(dir string, active []*npmNode) ([]*npmNode, error) {
	words := set{}
	for _, s := range p.scripts {
		words.add(npmWord.FindAllString(s, -1)...)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	config := ""
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || name == "package.json" || name == "package-lock.json" || !npmConfigFile.MatchString(name) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		config += string(data) + "\n"
	}
	names := set{"node": true}
	for _, n := range active {
		names.add(n.name)
	}
	var out []*npmNode
	for _, key := range sortedKeys(p.nodes) {
		n := p.nodes[key]
		if n.name == "" {
			continue
		}
		used := false
		for bin := range n.entry.Bin {
			used = used || words[bin]
		}
		for _, q := range []string{`"`, `'`} {
			used = used || strings.Contains(config, q+n.name+q) || strings.Contains(config, q+n.name+"/")
		}
		if t, ok := strings.CutPrefix(n.name, "@types/"); ok {
			// The types of @scope/name are in @types/scope__name.
			if scope, rest, scoped := strings.Cut(t, "__"); scoped {
				t = "@" + scope + "/" + rest
			}
			used = used || names[t]
		}
		if used {
			out = append(out, n)
		}
	}
	return out, nil
}

func scanNpm(dir, _ string) (*ScanResult, error) {
	p, err := loadNpm(dir)
	if err != nil {
		return nil, err
	}
	for _, key := range sortedKeys(p.nodes) {
		if e := p.nodes[key].entry; e.unread && !e.Optional {
			return nil, fmt.Errorf("package-lock.json does not say everything about %s, and %s is not installed: %s", p.nodes[key].name, p.nodes[key].name, runNpmInstall)
		}
	}
	uses, err := p.uses(dir)
	if err != nil {
		return nil, err
	}
	open := func(*npmNode) bool { return false }
	active := []*npmNode{}
	for n := range uses {
		active = append(active, n)
	}
	tools, err := p.usedByTools(dir, active)
	if err != nil {
		return nil, err
	}
	used := p.reach(append(active, tools...), open)
	direct := map[*npmNode]bool{}
	for _, own := range p.own {
		for _, n := range p.needs(own) {
			direct[n] = true
		}
	}
	// The packages that something else than the app's own imports leads to.
	needed := map[*npmNode]bool{}
	for _, n := range tools {
		needed[n] = true
	}
	for n := range used {
		for _, q := range p.needs(n) {
			needed[q] = true
		}
	}
	reached := p.reach(p.own, open)

	// One record for all places where the same version of a package is installed.
	res := &ScanResult{AppModule: p.name, Reachability: "files", Dependencies: []*Dependency{}}
	groups := map[string][]*npmNode{}
	seen := map[*npmNode]bool{}
	for _, key := range sortedKeys(p.nodes) {
		if n := p.nodes[key]; n.name != "" && !seen[n] {
			seen[n] = true
			id := n.module + "\x00" + n.entry.Version
			groups[id] = append(groups[id], n)
		}
	}
	for _, id := range sortedKeys(groups) {
		nodes := groups[id]
		sort.SliceStable(nodes, func(i, j int) bool { return len(nodes[i].key) < len(nodes[j].key) })
		first := nodes[0]
		d := &Dependency{
			Module: first.module, Version: first.entry.Version, Flags: []string{},
			Dir: filepath.Join(dir, filepath.FromSlash(first.key)), TestOnly: true,
		}
		specs, symbols, same, byImport := set{}, set{}, map[*npmNode]bool{}, true
		for _, n := range nodes {
			same[n] = true
			d.Direct = d.Direct || direct[n]
			d.Used = d.Used || used[n]
			d.TestOnly = d.TestOnly && n.entry.Dev
			byImport = byImport && !needed[n]
			specs.add(uses[n].specs.sorted()...)
			symbols.add(uses[n].symbols.sorted()...)
		}
		d.Packages, d.PackagesInBuild, d.Symbols = specs.sorted(), specs.sorted(), symbols.sorted()
		without := thirdPartyNames(p.reach(p.own, func(n *npmNode) bool { return same[n] }))
		only := set{}
		for name := range thirdPartyNames(reached) {
			if name != d.Module && !without[name] {
				only.add(name)
			}
		}
		d.OnlyNeededByThis = only.sorted()

		pkg, err := loadNpmPackage(d.Dir)
		if err == nil && pkg == nil { // for another platform, or not installed yet
			d.License, err = findLicense("")
		} else if err == nil {
			err = pkg.measure(d, first, byImport)
		}
		if err != nil {
			return nil, err
		}
		reachable := d.LinesImported
		d.LinesReachable = &reachable
		res.Dependencies = append(res.Dependencies, d)
	}
	return res, nil
}
