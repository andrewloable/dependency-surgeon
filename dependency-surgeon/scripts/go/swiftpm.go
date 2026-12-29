package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// swiftPackage is one package of Package.resolved.
type swiftPackage struct {
	name     string // the address without its scheme, or the identity
	version  string // a revision when there is no version
	revision string // empty for a package of a registry
	registry bool
	ids      []string // the names that a manifest can mean it by, see swiftIdentity
	folder   string   // the name of its folder in checkouts
	dir      string
	file     string // the Package.resolved that has it
	named    bool   // the app names it
	needs    []*swiftPackage
	texts    [][]byte // its manifests without comments
}

// swiftProject is what the files of SwiftPM and Xcode say about an app.
type swiftProject struct {
	dir      string
	xcode    bool // the root has an Xcode project or workspace, and no Package.swift
	packages []*swiftPackage
	roots    []*swiftPackage // see findRoots
	byID     map[string]*swiftPackage

	own         []string          // the folders and files with the source of the app; one can be inside another
	named       set               // the identities that the app's own files name
	needsLock   string            // a file of the app that names a package from elsewhere
	mustBeThere map[string]string // identity -> the Xcode project in the root that names it
	seen        set               // the manifests and Xcode projects that were read
}

// swiftNeed is one .package( ) of a manifest. Both are empty when it is not a plain text.
type swiftNeed struct {
	id   string
	path string // of a package in a folder
}

const swiftResolved = "xcshareddata/swiftpm/Package.resolved"

var (
	swiftManifest = regexp.MustCompile(`^Package(?:@swift-.*)?\.swift$`)
	swiftCall     = regexp.MustCompile(`\.\s*package\s*\(`)
	swiftLabel    = regexp.MustCompile(`\b(url|path|id)\s*:\s*`)
	swiftText     = regexp.MustCompile(`^#*"([^"\\\n]*)"`)
	swiftAnyText  = regexp.MustCompile(`"([^"\\\n]*[/:][^"\\\n]*)"`)
	swiftSCP      = regexp.MustCompile(`^(?:[^@/\s]+@)?([^:/\\\s]{2,}):(.*)$`)
	swiftRevision = regexp.MustCompile(`^[0-9a-fA-F]{7,}$`)
	swiftRelease  = regexp.MustCompile(`^\d+\.\d+\.\d+(?:[-+].*)?$`)

	xcodeRemote     = regexp.MustCompile(`\bisa"?\s*[=:]\s*"?XCRemoteSwiftPackageReference\b`)
	xcodeRepository = regexp.MustCompile(`\brepositoryURL"?\s*[=:]\s*(?:"((?:[^"\\\n]|\\.)*)"|([^\s;,"]+))`)
	xcodeLocal      = regexp.MustCompile(`\brelativePath"?\s*[=:]\s*(?:"((?:[^"\\\n]|\\.)*)"|([^\s;,"]+))`)
	xcodePath       = regexp.MustCompile(`\bpath"?\s*[=:]\s*(?:"((?:[^"\\\n]|\\.)*)"|([^\s;,"]+))`)
	xcodeEscape     = regexp.MustCompile(`\\(.)`)
)

const (
	swiftResolveHint = `run "swift package resolve" first`
	xcodeResolveHint = `run "xcodebuild -resolvePackageDependencies -clonedSourcePackagesDirPath DIR" first (a workspace also needs -workspace and -scheme) and name DIR with --packages-dir`
)

func (p *swiftProject) hint() string {
	if p.xcode {
		return xcodeResolveHint
	}
	return swiftResolveHint
}

// xcodeFolders returns the Xcode projects and workspaces in dir. They are folders.
func xcodeFolders(dir string) (projects, workspaces []string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		switch filepath.Ext(e.Name()) {
		case ".xcodeproj":
			projects = append(projects, filepath.Join(dir, e.Name()))
		case ".xcworkspace":
			workspaces = append(workspaces, filepath.Join(dir, e.Name()))
		}
	}
	return projects, workspaces
}

// swiftLocks returns the places in dir where the Package.resolved of the app can be.
func swiftLocks(dir string) []string {
	var files []string
	if hasFile("Package.swift")(dir) {
		files = append(files, filepath.Join(dir, "Package.resolved"))
	}
	projects, workspaces := xcodeFolders(dir)
	for _, f := range projects {
		files = append(files, filepath.Join(f, "project.xcworkspace", filepath.FromSlash(swiftResolved)))
	}
	for _, f := range workspaces {
		files = append(files, filepath.Join(f, filepath.FromSlash(swiftResolved)))
	}
	return files
}

// isSwiftRoot does not take every Xcode project: its libraries can all come from CocoaPods.
func isSwiftRoot(dir string) bool {
	if hasFile("Package.swift")(dir) {
		return true
	}
	for _, file := range swiftLocks(dir) {
		if _, err := os.Stat(file); err == nil {
			return true
		}
	}
	projects, _ := xcodeFolders(dir)
	for _, f := range projects {
		if data, err := os.ReadFile(filepath.Join(f, "project.pbxproj")); err == nil && xcodeRemote.Match(data) {
			return true
		}
	}
	return false
}

// swiftAddress splits the address of a repository into the host, in lower case, and the path as
// it is written, without .git. The host is empty for a folder on this computer.
func swiftAddress(address string) (host, path string) {
	path = strings.TrimSpace(address)
	if scheme, rest, ok := strings.Cut(path, "://"); ok {
		rest, _, _ = strings.Cut(rest, "?")
		rest, _, _ = strings.Cut(rest, "#")
		host, path, _ = strings.Cut(rest, "/")
		host = host[strings.LastIndex(host, "@")+1:]
		if strings.EqualFold(scheme, "file") {
			host = ""
		}
	} else if m := swiftSCP.FindStringSubmatch(path); m != nil {
		host, path = m[1], m[2]
	}
	path = strings.TrimSuffix(strings.TrimRight(path, "/"), ".git")
	return strings.ToLower(host), strings.TrimLeft(path, "/")
}

// swiftName returns the name of a package as the advisory service writes it. A folder on this
// computer gives only its last part.
func swiftName(address string) string {
	host, path := swiftAddress(address)
	if host == "" {
		return swiftFolder(address)
	}
	return host + "/" + path
}

// swiftFolder returns the name of the package's folder in checkouts.
func swiftFolder(address string) string {
	_, path := swiftAddress(address)
	return path[strings.LastIndexAny(path, `/\`)+1:]
}

// swiftIdentity returns what SwiftPM knows a package by. Two ways to write an address have the
// same one.
func swiftIdentity(address string) string { return strings.ToLower(swiftFolder(address)) }

// swiftInDatabase reports whether the advisory service can know the package: it has an address,
// which one of a registry or in a folder has not, and a version, not only a revision.
func swiftInDatabase(module, version string) bool {
	return strings.Contains(module, "/") && swiftRelease.MatchString(version)
}

// safeName reports whether a name from a file can be the name of a folder.
func safeName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\:`) &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f })
}

// swiftPin is a package in either form of Package.resolved.
type swiftPin struct {
	Package, RepositoryURL                     string // the older form
	Identity, Kind, Location, OriginalLocation string
	State                                      struct{ Version, Branch, Revision string }
}

// readSwiftLock reads one Package.resolved. It goes by the form of the file: the number of its
// version changes with SwiftPM. Anything else is an error, because a package that is overlooked
// would look like one that is gone.
func readSwiftLock(file string) ([]*swiftPackage, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var lock struct {
		Pins   *[]swiftPin
		Object struct{ Pins *[]swiftPin }
	}
	if err := json.Unmarshal(withoutBOM(data), &lock); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	pins := lock.Pins
	older := pins == nil
	if older {
		pins = lock.Object.Pins
	}
	if pins == nil || !older && lock.Object.Pins != nil {
		return nil, fmt.Errorf("%s: not in a form that is known: it needs one list of pins", file)
	}
	var out []*swiftPackage
	for i, pin := range *pins {
		bad := func(what string) error { return fmt.Errorf("%s: pin %d: %s", file, i+1, what) }
		if older {
			pin.Kind, pin.Location = "remoteSourceControl", pin.RepositoryURL
			pin.Identity = swiftIdentity(pin.Location)
		}
		q := &swiftPackage{file: file, version: pin.State.Version, revision: pin.State.Revision}
		if q.version == "" {
			q.version = q.revision
		}
		if q.version == "" {
			return nil, bad("it has no version and no revision")
		}
		if pin.Identity == "" {
			return nil, bad("it has no identity and no address")
		}
		q.ids = []string{strings.ToLower(pin.Identity)}
		switch pin.Kind {
		case "remoteSourceControl", "localSourceControl":
			host, path := swiftAddress(pin.Location)
			q.name, q.folder = swiftName(pin.Location), swiftFolder(pin.Location)
			parts := []string{q.folder}
			if host != "" {
				parts = strings.Split(path, "/")
			}
			for _, part := range parts {
				if !safeName(part) {
					return nil, bad("its address is not one of a package")
				}
			}
			q.ids = append(q.ids, swiftIdentity(pin.Location))
			if pin.OriginalLocation != "" { // Location is that of a mirror
				q.ids = append(q.ids, swiftIdentity(pin.OriginalLocation))
			}
		case "registry":
			q.name, q.registry = pin.Identity, true
			scope, name, ok := strings.Cut(pin.Identity, ".")
			if !ok || !safeName(scope) || !safeName(name) || !safeName(q.version) {
				return nil, bad("its identity or version is not one of a registry")
			}
		default:
			return nil, bad(fmt.Sprintf("the kind %q is not known", pin.Kind))
		}
		out = append(out, q)
	}
	return out, nil
}

// loadLocks reads every Package.resolved of the app.
func (p *swiftProject) loadLocks() (found bool, err error) {
	p.byID = map[string]*swiftPackage{}
	for _, file := range swiftLocks(p.dir) {
		pins, err := readSwiftLock(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		found = true
		for _, q := range pins {
			known := p.byID[q.ids[0]]
			if known == nil {
				p.packages = append(p.packages, q)
				for _, id := range q.ids {
					if p.byID[id] == nil {
						p.byID[id] = q
					}
				}
				continue
			}
			if !strings.EqualFold(known.name, q.name) || known.version != q.version || known.revision != q.revision {
				return false, fmt.Errorf("%s and %s do not agree about the package %s: resolve the packages again, or remove the file that is not in use", known.file, file, q.name)
			}
		}
	}
	slices.SortFunc(p.packages, func(a, b *swiftPackage) int { return strings.Compare(a.name, b.name) })
	return found, nil
}

// swiftNeeds returns what the manifests in dir name, and their text without comments. A package
// can have one for each version of Swift, and they can name different packages. A manifest is a
// program: it is read as text and never run.
func swiftNeeds(dir string) (needs []swiftNeed, texts [][]byte, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		file := filepath.Join(dir, e.Name())
		if !swiftManifest.MatchString(e.Name()) {
			continue
		}
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			return nil, nil, fmt.Errorf("%s is not a file that can be read", file)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		text, code := blankSwift(data, false), blankSwift(data, true)
		texts = append(texts, text)
		for _, m := range swiftCall.FindAllIndex(code, -1) {
			end := braceEnd(code, m[1]-1)
			label := swiftLabel.FindSubmatchIndex(code[m[1]:end])
			if label == nil {
				continue
			}
			var need swiftNeed
			value := swiftText.FindSubmatch(text[m[1]+label[1] : end])
			switch kind := string(code[m[1]+label[2] : m[1]+label[3]]); {
			case kind == "path" && value == nil:
				continue
			case kind == "path":
				need.path = string(value[1])
			case kind == "id" && value != nil:
				need.id = strings.ToLower(string(value[1]))
			case value != nil:
				need.id = swiftIdentity(string(value[1]))
			}
			needs = append(needs, need)
		}
	}
	if texts == nil {
		return nil, nil, fmt.Errorf("%s has no Package.swift", dir)
	}
	return needs, texts, nil
}

// swiftOwnManifests returns an error when a manifest in a checkout is a link to a file outside it,
// or too large.
func swiftOwnManifests(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !swiftManifest.MatchString(e.Name()) {
			continue
		}
		info, err := os.Stat(swiftFolderIn(dir, e.Name()))
		if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return fmt.Errorf("%s is not a file that can be read", filepath.Join(dir, e.Name()))
		}
	}
	return nil
}

// readOwn reads the manifests of a package that belongs to the app, and those of the packages in
// folders that it names. used is false when it is not certain that the app uses it.
func (p *swiftProject) readOwn(dir string, used bool) error {
	dir = filepath.Clean(dir)
	key := fmt.Sprint(used, dir)
	if p.seen[key] || !hasFile("Package.swift")(dir) { // a manifest can name a folder that is only there at times
		return nil
	}
	p.seen.add(key)
	p.own = append(p.own, dir)
	needs, texts, err := swiftNeeds(dir)
	if err != nil {
		return err
	}
	for _, need := range needs {
		if need.path != "" {
			path := filepath.FromSlash(need.path)
			if !filepath.IsAbs(path) {
				path = filepath.Join(dir, path)
			}
			if err := p.readOwn(path, used); err != nil {
				return err
			}
			continue
		}
		p.named.add(need.id)
		if used && p.needsLock == "" {
			p.needsLock = filepath.Join(dir, "Package.swift")
		}
	}
	// The address can also be in a constant. One name too many here hides nothing.
	for _, text := range texts {
		for _, m := range swiftAnyText.FindAllSubmatch(text, -1) {
			p.named.add(swiftIdentity(string(m[1])))
		}
	}
	return nil
}

// xcodeValues returns the values that re finds in a project.pbxproj.
func xcodeValues(re *regexp.Regexp, data []byte) []string {
	var out []string
	for _, m := range re.FindAllSubmatch(data, -1) {
		out = append(out, xcodeEscape.ReplaceAllString(string(m[1]), "$1")+string(m[2]))
	}
	return out
}

// readXcode reads an Xcode project. paths gets the last part of every path in it.
func (p *swiftProject) readXcode(project string, used bool, paths set) error {
	project = filepath.Clean(project)
	key := fmt.Sprint(used, project)
	if p.seen[key] {
		return nil
	}
	p.seen.add(key)
	p.own = append(p.own, filepath.Dir(project))
	file := filepath.Join(project, "project.pbxproj")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	addresses := xcodeValues(xcodeRepository, data)
	if len(addresses) < len(xcodeRemote.FindAll(data, -1)) {
		return fmt.Errorf("%s: cannot read the addresses of its packages in this form", file)
	}
	for _, a := range addresses {
		id := swiftIdentity(a)
		p.named.add(id)
		if used {
			p.mustBeThere[id] = file
			if p.needsLock == "" {
				p.needsLock = file
			}
		}
	}
	for _, path := range xcodeValues(xcodePath, data) {
		paths.add(filepath.Base(filepath.FromSlash(path)))
	}
	for _, path := range xcodeValues(xcodeLocal, data) {
		if err := p.readOwn(filepath.Join(filepath.Dir(project), filepath.FromSlash(path)), used); err != nil {
			return err
		}
	}
	return p.readOutside(filepath.Dir(project), data)
}

var (
	xcodeRemark   = regexp.MustCompile(`/\*[^*]*\*/`)
	xcodeISA      = regexp.MustCompile(`\bisa\b`)
	xcodeInner    = regexp.MustCompile(`\{[^{}]*\}`)
	xcodeObject   = regexp.MustCompile(`"?([\w-]+)"?\s*[=:]\s*\{([^{}]*\bisa\b[^{}]*)\}`)
	xcodeChildren = regexp.MustCompile(`\bchildren"?\s*[=:]\s*[(\[]([^)\]]*)[)\]]`)
	xcodeTree     = regexp.MustCompile(`\bsourceTree"?\s*[=:]\s*"?<?(\w+)`)
	xcodeWord     = regexp.MustCompile(`[\w-]+`)
)

// readOutside finds the files and folders of an Xcode project in dir that are outside the app's
// folder. The path of each is relative to the group around it.
func (p *swiftProject) readOutside(dir string, data []byte) error {
	type object struct{ path, tree, parent string }
	objects := map[string]*object{}
	parents := map[string]string{}
	one := func(re *regexp.Regexp, in []byte) string {
		if found := xcodeValues(re, in); found != nil {
			return found[0]
		}
		return ""
	}
	groups := set{}
	data = xcodeInner.ReplaceAllFunc(xcodeRemark.ReplaceAll(data, nil), func(in []byte) []byte {
		if xcodeISA.Match(in) {
			return in
		}
		return nil // an object can have settings in brackets of their own
	})
	for _, m := range xcodeObject.FindAllSubmatch(data, -1) {
		id, o := string(m[1]), &object{path: one(xcodePath, m[2])}
		if tree := xcodeTree.FindSubmatch(m[2]); tree != nil {
			o.tree = string(tree[1])
		}
		if children := xcodeChildren.FindSubmatch(m[2]); children != nil {
			groups.add(id)
			for _, child := range xcodeWord.FindAll(children[1], -1) {
				parents[string(child)] = id
			}
		}
		objects[id] = o
	}
	var place func(id string, depth int) string
	place = func(id string, depth int) string {
		o := objects[id]
		if o == nil || depth > 100 {
			return dir
		}
		path := filepath.FromSlash(o.path)
		switch {
		case filepath.IsAbs(path):
			return path
		case o.tree == "group":
			return filepath.Join(place(parents[id], depth+1), path)
		case o.tree == "SOURCE_ROOT":
			return filepath.Join(dir, path)
		}
		return "" // a part of the system, or something that is built
	}
	for _, id := range sortedKeys(objects) {
		if groups[id] || objects[id].path == "" || objects[id].tree == "" {
			continue // the files in a group count, not all of its folder
		}
		path := place(id, 0)
		if path == "" || swiftWithin(p.dir, path) {
			continue
		}
		if filepath.Ext(path) == ".xcodeproj" {
			if err := p.readXcode(path, false, set{}); err != nil {
				return err
			}
			continue
		}
		p.own = append(p.own, path)
		if err := p.readOwn(path, true); err != nil { // an older Xcode has local packages like this
			return err
		}
	}
	return nil
}

// xcodeGroup is a group of contents.xcworkspacedata, or the workspace itself.
type xcodeGroup struct {
	Location string `xml:"location,attr"`
	Files    []struct {
		Location string `xml:"location,attr"`
	} `xml:"FileRef"`
	Groups []xcodeGroup `xml:"Group"`
}

// items returns the full paths of everything in the group. base is the folder of the workspace.
func (g xcodeGroup) items(base, in string) []string {
	at := func(location string) string {
		kind, path, _ := strings.Cut(location, ":")
		path = filepath.FromSlash(path)
		switch kind {
		case "absolute":
			return path
		case "container":
			return filepath.Join(base, path)
		}
		return filepath.Join(in, path)
	}
	var out []string
	for _, f := range g.Files {
		out = append(out, at(f.Location))
	}
	for _, sub := range g.Groups {
		out = append(out, sub.items(base, at(sub.Location))...)
	}
	return out
}

// loadXcode reads the Xcode projects and local packages of the app: those in the root, those
// that its workspaces name, and those in the folders below, which may or may not be in use.
func (p *swiftProject) loadXcode(packages string) error {
	projects, workspaces := xcodeFolders(p.dir)
	paths := set{}
	for _, w := range workspaces {
		file := filepath.Join(w, "contents.xcworkspacedata")
		data, err := os.ReadFile(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var g xcodeGroup
		if err := xml.Unmarshal(withoutBOM(data), &g); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		for _, item := range g.items(p.dir, p.dir) {
			if filepath.Ext(item) == ".xcodeproj" {
				projects = append(projects, item)
			} else if err := p.readOwn(item, true); err != nil {
				return err
			}
		}
	}
	for _, project := range projects {
		if err := p.readXcode(project, true, paths); err != nil {
			return err
		}
	}
	return filepath.WalkDir(p.dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.IsDir() || path == p.dir {
			return err
		}
		if swiftForeign(path, packages) {
			return filepath.SkipDir
		}
		if filepath.Ext(path) == ".xcodeproj" {
			if err := p.readXcode(path, false, paths); err != nil {
				return err
			}
			return filepath.SkipDir
		}
		return p.readOwn(path, paths[e.Name()])
	})
}

// swiftForeign reports whether a folder below the app has files that are not the app's own.
func swiftForeign(path, packages string) bool {
	switch name := filepath.Base(path); {
	case strings.HasPrefix(name, "."), name == "Pods", name == "Carthage", name == "node_modules", name == "DerivedData",
		name == "SourcePackages", filepath.Ext(name) == ".xcworkspace", packages != "" && sameFile(path, packages):
		return true
	}
	_, err := os.Stat(filepath.Join(path, "checkouts"))
	return err == nil && hasFile("workspace-state.json")(path) // the packages of SwiftPM, in a folder of any name
}

func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// loadSwift reads the app in dir. packages is the folder that holds checkouts.
func loadSwift(dir, packages string) (*swiftProject, error) {
	dir = filepath.Clean(dir)
	p := &swiftProject{dir: dir, named: set{}, seen: set{}, mustBeThere: map[string]string{}}
	projects, workspaces := xcodeFolders(dir)
	p.xcode = !hasFile("Package.swift")(dir)
	if p.xcode && len(projects)+len(workspaces) == 0 {
		return nil, fmt.Errorf("no Package.swift and no Xcode project in %s", dir)
	}
	if err := p.readOwn(dir, true); err != nil {
		return nil, err
	}
	p.own = append(p.own, dir)
	if len(projects)+len(workspaces) > 0 {
		if err := p.loadXcode(packages); err != nil {
			return nil, err
		}
	}
	found, err := p.loadLocks()
	if err != nil {
		return nil, err
	}
	// SwiftPM writes no Package.resolved for an app without packages from elsewhere.
	if !found && p.needsLock != "" {
		return nil, fmt.Errorf("%s names packages, and there is no Package.resolved: %s", p.needsLock, p.hint())
	}
	for _, id := range sortedKeys(p.mustBeThere) {
		if p.byID[id] == nil {
			return nil, fmt.Errorf("%s names the package %s, which is not in Package.resolved: %s", p.mustBeThere[id], id, p.hint())
		}
	}
	for id := range p.named {
		if q := p.byID[id]; q != nil {
			q.named = true
		}
	}
	if len(p.packages) == 0 {
		return p, nil
	}
	if packages == "" {
		if p.xcode && p.needsLock == "" { // Xcode can leave the file behind with the last package
			return nil, fmt.Errorf("%s has packages, but no project of the app names one: when none is left, delete the file; otherwise %s", p.packages[0].file, xcodeResolveHint)
		}
		if p.xcode {
			return nil, errors.New("Xcode keeps the packages outside the app: " + xcodeResolveHint)
		}
		packages = filepath.Join(dir, ".build")
	}
	for _, q := range p.packages {
		if err := p.findCheckout(q, packages); err != nil {
			return nil, err
		}
		if err := swiftOwnManifests(q.dir); err != nil {
			return nil, err
		}
		needs, texts, err := swiftNeeds(q.dir)
		q.texts = texts
		if err != nil {
			return nil, fmt.Errorf("package %s: %w: %s", q.name, err, p.hint())
		}
		for _, need := range needs {
			// One that is not in Package.resolved is only for the package's own tests or documentation.
			if r := p.byID[need.id]; r != nil && r != q && !slices.Contains(q.needs, r) {
				q.needs = append(q.needs, r)
			}
		}
	}
	p.findRoots()
	return p, nil
}

// findCheckout sets the folder of a package.
func (p *swiftProject) findCheckout(q *swiftPackage, packages string) error {
	missing := fmt.Errorf("package %s %s is not in %s: %s", q.name, q.version, packages, p.hint())
	in, folder := filepath.Join(packages, "checkouts"), q.folder
	if q.registry {
		scope, name, _ := strings.Cut(q.name, ".")
		in, folder = filepath.Join(packages, "registry", "downloads", scope, name), q.version
	}
	entries, err := os.ReadDir(in)
	if errors.Is(err, os.ErrNotExist) {
		return missing
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		// The address can be written in another way there.
		if e.IsDir() && (e.Name() == folder || q.dir == "" && strings.EqualFold(e.Name(), folder)) {
			q.dir = filepath.Join(in, e.Name())
		}
	}
	if q.dir == "" {
		return missing
	}
	head, err := os.ReadFile(filepath.Join(q.dir, ".git", "HEAD"))
	if at := strings.TrimSpace(string(head)); err == nil && !q.registry && swiftRevision.MatchString(at) && !strings.EqualFold(at, q.revision) {
		return fmt.Errorf("%s has another revision of %s than Package.resolved: %s", q.dir, q.name, p.hint())
	}
	return nil
}

// findRoots sets the packages that the app asks for: those that its own files name, and those
// that nothing else explains. So every package can be reached from a root, and a need that was
// not found in a manifest hides nothing.
func (p *swiftProject) findRoots() {
	needed := map[*swiftPackage]bool{}
	for _, q := range p.packages {
		for _, r := range q.needs {
			needed[r] = true
		}
	}
	for _, q := range p.packages {
		if q.named || !needed[q] {
			p.roots = append(p.roots, q)
		}
	}
	for _, q := range p.packages { // left over are circles
		if !reachSwift(p.roots, func(*swiftPackage) bool { return false })[q] {
			p.roots = append(p.roots, q)
		}
	}
}

// reachSwift returns everything that start leads to. It does not enter packages for which closed
// is true.
func reachSwift(start []*swiftPackage, closed func(*swiftPackage) bool) map[*swiftPackage]bool {
	seen := map[*swiftPackage]bool{}
	for queue := slices.Clone(start); len(queue) > 0; queue = queue[1:] {
		if q := queue[0]; !seen[q] && !closed(q) {
			seen[q] = true
			queue = append(queue, q.needs...)
		}
	}
	return seen
}

// guardSwift is the dependency guard for SwiftPM. Names are the same in upper and lower case.
func guardSwift(dir, packages string, kept []Kept) (unlisted, keptUnused []string, err error) {
	p, err := loadSwift(dir, packages)
	if err != nil {
		return nil, nil, err
	}
	present, allowed, unused, reached := set{}, set{}, set{}, set{}
	for _, q := range p.packages {
		present.add(strings.ToLower(q.name))
	}
	for _, k := range kept {
		name := strings.ToLower(k.Module)
		allowed.add(name)
		if !present[name] {
			unused.add(k.Module)
		}
	}
	for q := range reachSwift(p.roots, func(q *swiftPackage) bool { return allowed[strings.ToLower(q.name)] }) {
		reached.add(q.name)
	}
	return reached.sorted(), unused.sorted(), nil
}

// originSwift knows of no package whether everybody can read it: an address does not say so.
func originSwift(_, _ string) (func(module string) origin, error) {
	return func(string) origin { return unknownOrigin }, nil
}
