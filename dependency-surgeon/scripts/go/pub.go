package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// pubNode is one package of pubspec.lock, or the app itself.
type pubNode struct {
	name, version string
	source        string // hosted, git, path or sdk; empty for the app
	url           string
	direct        bool
	needs         []*pubNode
	devNeeds      []*pubNode // of the app only
	dir           string     // empty when it is not known
}

// thirdParty reports whether the package is neither the project's own nor part of an SDK.
func (n *pubNode) thirdParty() bool { return n.source == "hosted" || n.source == "git" }

func (n *pubNode) own() bool { return n.source == "" || n.source == "path" }

func (n *pubNode) origin() origin {
	switch n.source {
	case "sdk":
		return unknownOrigin
	case "hosted":
		if n.url == "https://pub.dev" || n.url == "https://pub.dartlang.org" {
			return public
		}
	}
	return private
}

// pubProject is what the files of pub say about an app.
type pubProject struct {
	app   *pubNode
	nodes map[string]*pubNode // by name, without the app
}

var (
	pubKey        = regexp.MustCompile(`^( *)([\w.-]+):(?: +(.*))?$`)
	pubTopKey     = regexp.MustCompile(`(?m)^([\w-]+):`)
	pubName       = regexp.MustCompile(`(?m)^name:\s*["']?(\w+)`)
	pubWorkspace  = regexp.MustCompile(`(?m)^(?:workspace:|resolution:\s*["']?workspace\b)`)
	pubAssetOf    = regexp.MustCompile(`\bpackages/(\w+)/`)
	pubYAMLRemark = regexp.MustCompile(`(?m)(?:^|\s)#.*$`)
)

const runPubGet = `run "dart pub get" or "flutter pub get" first`

// loadPubLock reads pubspec.lock. Pub writes it in one form. Anything else is an error, because
// a package that is overlooked would look like one that is gone.
func loadPubLock(dir string) (map[string]*pubNode, error) {
	data, err := os.ReadFile(filepath.Join(dir, "pubspec.lock"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no pubspec.lock in %s: %s", dir, runPubGet)
	}
	if err != nil {
		return nil, err
	}
	nodes := map[string]*pubNode{}
	var node *pubNode
	section, field := "", ""
	for i, line := range strings.Split(string(withoutBOM(data)), "\n") {
		line = strings.TrimRight(line, "\r ")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := pubKey.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("pubspec.lock line %d: not in the form that pub writes", i+1)
		}
		key, value := m[2], m[3]
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		depth := len(m[1])
		switch {
		case depth == 0:
			section, node, field = key, nil, ""
		case section != "packages":
		case depth == 2 && value == "":
			node, field = &pubNode{name: key}, ""
			nodes[key] = node
		case depth == 4 && node != nil:
			field = key
			switch key {
			case "dependency":
				node.direct = strings.HasPrefix(value, "direct")
			case "source":
				node.source = value
			case "version":
				node.version = value
			}
		case depth == 6 && node != nil && field == "description":
			if key == "url" {
				node.url = strings.TrimSuffix(value, "/")
			}
		default:
			return nil, fmt.Errorf("pubspec.lock line %d: not in the form that pub writes", i+1)
		}
	}
	if section == "" {
		return nil, errors.New("pubspec.lock is empty: " + runPubGet)
	}
	for _, name := range sortedKeys(nodes) {
		switch nodes[name].source {
		case "hosted", "git", "path", "sdk":
		default:
			return nil, fmt.Errorf("pubspec.lock: package %s has the unknown source %q", name, nodes[name].source)
		}
	}
	return nodes, nil
}

func loadPub(dir string) (*pubProject, error) {
	spec, err := os.ReadFile(filepath.Join(dir, "pubspec.yaml"))
	if err != nil {
		return nil, err
	}
	spec = withoutBOM(spec)
	if pubWorkspace.Match(spec) {
		return nil, fmt.Errorf("%s belongs to a pub workspace; workspaces are not supported", dir)
	}
	p := &pubProject{app: &pubNode{dir: dir}}
	if m := pubName.FindSubmatch(spec); m != nil {
		p.app.name = string(m[1])
	}
	if p.nodes, err = loadPubLock(dir); err != nil || len(p.nodes) == 0 {
		return p, err
	}
	return p, p.loadGraph()
}

// pubNeeds is one package of package_graph.json.
type pubNeeds struct {
	Name, Version   string
	Dependencies    []string
	DevDependencies []string
}

var (
	pubVersion = regexp.MustCompile(`(?m)^version[ \t]*:[ \t]*["']?([^\s"'#]+)`)
	yamlKey    = regexp.MustCompile(`^(?:"(\w[\w.-]*)"|'(\w[\w.-]*)'|(\w[\w.-]*))[ \t]*:(?:[ \t]+(.*))?$`)
)

// pubspecGraph returns what package_graph.json would say, for a version of Dart that does not
// write it: from the pubspec.yaml of the app and of every package.
func (p *pubProject) pubspecGraph() ([]pubNeeds, error) {
	if err := p.loadDirs(); err != nil {
		return nil, err
	}
	var graph []pubNeeds
	for _, n := range append([]*pubNode{p.app}, sortedNodes(p.nodes)...) {
		if n.dir == "" {
			return nil, fmt.Errorf(".dart_tool/package_config.json does not have the package %s: %s", n.name, runPubGet)
		}
		spec, err := os.ReadFile(filepath.Join(n.dir, "pubspec.yaml"))
		if err != nil {
			return nil, fmt.Errorf("package %s: %w: %s", n.name, err, runPubGet)
		}
		g := pubNeeds{Name: n.name, Version: "0.0.0"} // what pub takes without a version
		if m := pubVersion.FindSubmatch(withoutBOM(spec)); m != nil {
			g.Version = string(m[1])
		}
		if g.Dependencies, err = pubspecNeeds(spec, "dependencies"); err == nil && n == p.app {
			g.DevDependencies, err = pubspecNeeds(spec, "dev_dependencies")
		}
		if err != nil {
			return nil, fmt.Errorf("package %s: %w", n.name, err)
		}
		graph = append(graph, g)
	}
	return graph, nil
}

func sortedNodes(nodes map[string]*pubNode) []*pubNode {
	var out []*pubNode
	for _, name := range sortedKeys(nodes) {
		out = append(out, nodes[name])
	}
	return out
}

// pubspecNeeds returns the names in one section of a pubspec.yaml. YAML has more forms than the
// one that is read here, a name per line. The others are an error, because a need that is
// overlooked would look like one that is not there.
func pubspecNeeds(spec []byte, section string) ([]string, error) {
	var names []string
	inside, found, depth := false, false, 0
	for i, line := range strings.Split(string(withoutBOM(spec)), "\n") {
		line = strings.TrimRight(line, "\r \t")
		text := strings.TrimLeft(line, " ")
		if text == "" || text[0] == '#' {
			continue
		}
		indent := len(line) - len(text)
		if !inside && indent > 0 || inside && depth > 0 && indent > depth {
			continue // belongs to the line above
		}
		bad := fmt.Errorf("pubspec.yaml line %d: cannot read the names in %s in this form", i+1, section)
		m := yamlKey.FindStringSubmatch(text)
		if indent == 0 {
			switch {
			case m != nil:
			case !inside && strings.ContainsRune("-]}%.", rune(text[0])): // an item, or the end of a list
				continue
			default:
				return nil, bad
			}
			if inside = m[1]+m[2]+m[3] == section; !inside {
				continue
			}
			value := strings.TrimSpace(pubYAMLRemark.ReplaceAllString(m[4], ""))
			if found || value != "" && value != "{}" && value != "null" && value != "~" {
				return nil, bad
			}
			found, depth = true, 0
			continue
		}
		if m == nil || depth > 0 && indent != depth {
			return nil, bad
		}
		depth = indent
		names = append(names, m[1]+m[2]+m[3])
	}
	return names, nil
}

// loadGraph adds who needs whom, which pubspec.lock does not say.
func (p *pubProject) loadGraph() error {
	data, err := os.ReadFile(filepath.Join(p.app.dir, ".dart_tool", "package_graph.json"))
	var graph struct{ Packages []pubNeeds }
	source := ".dart_tool"
	if errors.Is(err, os.ErrNotExist) {
		if graph.Packages, err = p.pubspecGraph(); err != nil {
			return fmt.Errorf("without .dart_tool/package_graph.json: %w", err)
		}
		source = ".dart_tool, which has no package_graph.json,"
	} else if err != nil {
		return err
	} else if err := json.Unmarshal(data, &graph); err != nil {
		return fmt.Errorf("package_graph.json: %w", err)
	}
	stale := func(name string) error {
		return fmt.Errorf("%s does not agree with pubspec.lock about the package %s: %s", source, name, runPubGet)
	}
	seen := set{}
	for _, g := range graph.Packages {
		n := p.nodes[g.Name]
		if n == nil && g.Name == p.app.name {
			n = p.app
		} else if n == nil || n.version != g.Version {
			return stale(g.Name)
		}
		seen.add(g.Name)
		for _, list := range []struct {
			names []string
			to    *[]*pubNode
		}{{g.Dependencies, &n.needs}, {g.DevDependencies, &n.devNeeds}} {
			for _, name := range list.names {
				q := p.nodes[name]
				if q == nil {
					return stale(name)
				}
				*list.to = append(*list.to, q)
			}
		}
	}
	if !seen[p.app.name] {
		return stale(p.app.name)
	}
	for _, name := range sortedKeys(p.nodes) {
		if !seen[name] {
			return stale(name)
		}
	}
	return nil
}

// loadDirs adds the folders of the packages.
func (p *pubProject) loadDirs() error {
	if len(p.nodes) == 0 {
		return nil
	}
	tool := filepath.Join(p.app.dir, ".dart_tool")
	data, err := os.ReadFile(filepath.Join(tool, "package_config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no .dart_tool/package_config.json in %s: %s", p.app.dir, runPubGet)
	}
	if err != nil {
		return err
	}
	var config struct {
		Packages []struct{ Name, RootURI string }
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return fmt.Errorf("package_config.json: %w", err)
	}
	for _, c := range config.Packages {
		if n := p.nodes[c.Name]; n != nil {
			if n.dir, err = folderOf(c.RootURI, tool); err != nil {
				return fmt.Errorf("package_config.json: package %s: %w", c.Name, err)
			}
		}
	}
	return nil
}

// folderOf returns the folder that a file: address, or one relative to base, means.
func folderOf(address, base string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	name := u.Path
	switch {
	case u.Scheme == "":
		return filepath.Join(base, filepath.FromSlash(name)), nil
	case u.Scheme != "file":
		return "", fmt.Errorf("%s is not a folder", address)
	case u.Host != "":
		name = "//" + u.Host + name
	case runtime.GOOS == "windows":
		name = strings.TrimPrefix(name, "/")
	}
	return filepath.FromSlash(name), nil
}

// reach returns everything that can be reached from start through the packages' needs. It does
// not enter packages for which closed is true.
func (p *pubProject) reach(start []*pubNode, closed func(*pubNode) bool) map[*pubNode]bool {
	seen := map[*pubNode]bool{}
	for queue := append([]*pubNode{}, start...); len(queue) > 0; queue = queue[1:] {
		if n := queue[0]; !seen[n] && !closed(n) {
			seen[n] = true
			queue = append(append(queue, n.needs...), n.devNeeds...)
		}
	}
	return seen
}

func pubThirdParty(nodes map[*pubNode]bool) set {
	names := set{}
	for n := range nodes {
		if n.thirdParty() {
			names.add(n.name)
		}
	}
	return names
}

// guardPub is the dependency guard for pub.
func guardPub(dir, _ string, kept []Kept) (unlisted, keptUnused []string, err error) {
	p, err := loadPub(dir)
	if err != nil {
		return nil, nil, err
	}
	allowed, unused := set{}, set{}
	for _, k := range kept {
		allowed.add(k.Module)
		if p.nodes[k.Module] == nil {
			unused.add(k.Module)
		}
	}
	reached := p.reach([]*pubNode{p.app}, func(n *pubNode) bool { return n.thirdParty() && allowed[n.name] })
	return pubThirdParty(reached).sorted(), unused.sorted(), nil
}

// originPub goes by pubspec.lock.
func originPub(dir, _ string) (func(module string) origin, error) {
	nodes, err := loadPubLock(dir)
	if err != nil {
		return nil, err
	}
	return func(module string) origin {
		if n := nodes[module]; n != nil {
			return n.origin()
		}
		return unknownOrigin
	}, nil
}

// walkDart calls visit with every Dart file under root and its path relative to root. It leaves
// out what tools write and folders that are packages of their own.
func walkDart(root string, visit func(rel string, src []byte)) error {
	return filepath.WalkDir(root, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if e.IsDir() {
			if file == root {
				return nil
			}
			_, err := os.Stat(filepath.Join(file, "pubspec.yaml"))
			if rel == "build" && hasFile("pubspec.yaml")(root) || strings.HasPrefix(e.Name(), ".") || err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() || !strings.HasSuffix(file, ".dart") {
			return nil
		}
		data, err := os.ReadFile(file)
		if err == nil {
			visit(filepath.ToSlash(rel), withoutBOM(data))
		}
		return err
	})
}

// pubUse is what the project's source imports of one package.
type pubUse struct{ uris, symbols set }

var dartGenerated = regexp.MustCompile(`\.(?:g|freezed|gr|mocks|config|pb)\.dart$`)

// uses returns the packages that the project's own source imports, and whether it has files
// that a code generator wrote.
func (p *pubProject) uses() (uses map[*pubNode]pubUse, generated bool, err error) {
	uses = map[*pubNode]pubUse{}
	for _, own := range p.ownPackages() {
		err := walkDart(own.dir, func(rel string, src []byte) {
			generated = generated || dartGenerated.MatchString(rel)
			for _, imp := range dartImports(src) {
				name, _ := dartPackageOf(imp.uri)
				n := p.nodes[name]
				if n == nil || n == own {
					continue
				}
				if uses[n].uris == nil {
					uses[n] = pubUse{set{}, set{}}
				}
				uses[n].uris.add(imp.uri)
				for _, s := range imp.names {
					uses[n].symbols.add(imp.uri + "." + s)
				}
			}
		})
		if err != nil {
			return nil, false, err
		}
	}
	return uses, generated, nil
}

// ownPackages returns the app and the packages that it refers to by folder.
func (p *pubProject) ownPackages() []*pubNode {
	own := []*pubNode{p.app}
	for _, name := range sortedKeys(p.nodes) {
		if n := p.nodes[name]; n.own() && isDir(n.dir) {
			own = append(own, n)
		}
	}
	return own
}

func isDir(name string) bool {
	info, err := os.Stat(name)
	return name != "" && err == nil && info.IsDir()
}

// usedByTools returns the packages that no source file has to import: those that a
// configuration file names, code generators when the project has generated files, and those that
// pub or Flutter builds into the app by themselves: plugins, build hooks, fonts and assets.
func (p *pubProject) usedByTools(direct map[*pubNode]bool, uses map[*pubNode]pubUse, generated bool) ([]*pubNode, error) {
	words := set{}
	for _, own := range p.ownPackages() {
		for _, name := range []string{"analysis_options.yaml", "build.yaml"} {
			data, err := os.ReadFile(filepath.Join(own.dir, name))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			words.add(dartName.FindAllString(pubYAMLRemark.ReplaceAllString(string(data), ""), -1)...)
		}
		// Some tools have their settings in pubspec.yaml or in a file with their own name.
		data, err := os.ReadFile(filepath.Join(own.dir, "pubspec.yaml"))
		if err != nil {
			return nil, err
		}
		for _, m := range pubTopKey.FindAllSubmatch(data, -1) {
			words.add(string(m[1]))
		}
		for _, m := range pubAssetOf.FindAllSubmatch(data, -1) {
			words.add(string(m[1]))
		}
		files, err := os.ReadDir(own.dir)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if name, ok := strings.CutSuffix(f.Name(), ".yaml"); ok {
				words.add(name)
			}
		}
	}
	var out []*pubNode
	for _, name := range sortedKeys(p.nodes) {
		n := p.nodes[name]
		_, err := os.Stat(filepath.Join(n.dir, "build.yaml"))
		builder := n.dir != "" && err == nil || name == "build_runner"
		use := words[name] || generated && builder
		if _, imported := uses[n]; direct[n] && !use && !imported && n.thirdParty() && isDir(n.dir) {
			flags, err := n.flags()
			if err != nil {
				return nil, err
			}
			use = flags["plugin"] || flags["assets"] || flags["build_hook"]
		}
		if direct[n] && use {
			out = append(out, n)
		}
	}
	return out, nil
}

func scanPub(dir, _ string) (*ScanResult, error) {
	p, err := loadPub(dir)
	if err == nil {
		err = p.loadDirs()
	}
	if err != nil {
		return nil, err
	}
	uses, generated, err := p.uses()
	if err != nil {
		return nil, err
	}
	// What the packages that the project refers to by folder need, it needs itself.
	direct := map[*pubNode]bool{}
	for _, n := range p.nodes {
		if n.direct {
			direct[n] = true
		}
		for _, q := range n.needs {
			if n.own() {
				direct[q] = true
			}
		}
	}
	tools, err := p.usedByTools(direct, uses, generated)
	if err != nil {
		return nil, err
	}
	open := func(*pubNode) bool { return false }
	active := append([]*pubNode{}, tools...)
	for n := range uses {
		active = append(active, n)
	}
	used := p.reach(active, open)
	// The packages that something else than the project's own imports leads to.
	needed := map[*pubNode]bool{}
	for _, n := range tools {
		needed[n] = true
	}
	for n := range used {
		for _, q := range n.needs {
			needed[q] = needed[q] || !n.own()
		}
	}
	start := []*pubNode{p.app}
	reached := pubThirdParty(p.reach(start, open))
	shipped := p.reach(p.app.needs, open)

	res := &ScanResult{AppModule: p.app.name, Reachability: "files", Dependencies: []*Dependency{}}
	for _, name := range sortedKeys(p.nodes) {
		n := p.nodes[name]
		if !n.thirdParty() {
			continue
		}
		d := &Dependency{
			Module: name, Version: n.version, Dir: n.dir, Flags: []string{},
			Direct: direct[n], Used: used[n], TestOnly: !shipped[n],
			Packages: uses[n].uris.sorted(), Symbols: uses[n].symbols.sorted(),
		}
		d.PackagesInBuild = d.Packages
		without := pubThirdParty(p.reach(start, func(q *pubNode) bool { return q == n }))
		only := set{}
		for other := range reached {
			if other != name && !without[other] {
				only.add(other)
			}
		}
		d.OnlyNeededByThis = only.sorted()
		if err := n.measure(d, !needed[n]); err != nil {
			return nil, err
		}
		reachable := d.LinesImported
		d.LinesReachable = &reachable
		res.Dependencies = append(res.Dependencies, d)
	}
	return res, nil
}
