package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// nugetNode is one entry of a packages.lock.json: a package, or a project of the app.
type nugetNode struct {
	Type         string            `json:"type"`
	Resolved     string            `json:"resolved"`
	Dependencies map[string]string `json:"dependencies"`

	id    string // as the lock file writes it
	needs []*nugetNode
}

func (n *nugetNode) isProject() bool { return n.Type == "Project" }

// key is the same for every entry of one version of a package. Ids ignore case.
func (n *nugetNode) key() string { return strings.ToLower(n.id) + "\x00" + strings.ToLower(n.Resolved) }

const nugetGallery = "https://api.nuget.org/v3/index.json"

// skipNugetDir reports whether a folder holds nothing that belongs to the app's source: build
// output, or an unpacked package. A folder is not skipped for the name "packages": it can hold
// projects.
func skipNugetDir(dir string) bool {
	switch name := strings.ToLower(filepath.Base(dir)); {
	case name == "bin", name == "obj", strings.HasPrefix(name, "."):
		return true
	}
	return hasFile(".nupkg.metadata", "*.nupkg", "*.nuspec")(dir) && !hasFile("*.*proj")(dir)
}

// walkNuget calls visit with every file of the app.
func walkNuget(dir string, visit func(file string) error) error {
	return filepath.WalkDir(dir, func(file string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case !e.IsDir():
			return visit(file)
		case file != dir && skipNugetDir(file):
			return filepath.SkipDir
		}
		return nil
	})
}

// withoutBOM drops the byte order mark that some Windows programs write.
func withoutBOM(data []byte) []byte { return bytes.TrimPrefix(data, []byte("\ufeff")) }

// loadNuget reads every lock file in dir and below it.
func loadNuget(dir string) ([]*nugetNode, error) {
	var nodes []*nugetNode
	found := false
	err := walkNuget(dir, func(file string) error {
		name := strings.ToLower(filepath.Base(file))
		if strings.HasSuffix(name, "proj") {
			return needsLock(file)
		}
		if !strings.HasPrefix(name, "packages.") || !strings.HasSuffix(name, ".lock.json") {
			return nil
		}
		found = true
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var lock struct {
			Dependencies map[string]map[string]*nugetNode `json:"dependencies"`
		}
		if err := json.Unmarshal(withoutBOM(data), &lock); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		byID := map[string]map[string]*nugetNode{}
		for framework, section := range lock.Dependencies {
			byID[framework] = map[string]*nugetNode{}
			for id, n := range section {
				if n == nil {
					return fmt.Errorf("%s: %s has no content", file, id)
				}
				n.id = id
				if !n.isProject() && (!nugetName.MatchString(id) || !nugetName.MatchString(n.Resolved)) {
					return fmt.Errorf("%s: %q %q is not a package id and a version", file, id, n.Resolved)
				}
				byID[framework][strings.ToLower(id)] = n
			}
		}
		for _, framework := range sortedKeys(lock.Dependencies) {
			// The section of a platform, such as net8.0/win-x64, adds to the one of its framework.
			base, _, _ := strings.Cut(framework, "/")
			for _, id := range sortedKeys(lock.Dependencies[framework]) {
				n := lock.Dependencies[framework][id]
				for _, need := range sortedKeys(n.Dependencies) {
					need = strings.ToLower(need)
					q := byID[framework][need]
					if q == nil {
						q = byID[base][need]
					}
					if q != nil {
						n.needs = append(n.needs, q)
					}
				}
				nodes = append(nodes, n)
			}
		}
		return nil
	})
	if err == nil && !found {
		err = fmt.Errorf("no packages.lock.json under %s: enable lock files (set RestorePackagesWithLockFile to true in the project file and restore), then run again", dir)
	}
	return nodes, err
}

// reachNuget returns the packages that start leads to, by id in lower case, each with its id as
// written. It does not enter packages for which closed is true.
func reachNuget(start []*nugetNode, closed func(*nugetNode) bool) map[string]string {
	ids, seen := map[string]string{}, map[*nugetNode]bool{}
	for queue := append([]*nugetNode{}, start...); len(queue) > 0; queue = queue[1:] {
		n := queue[0]
		if seen[n] || closed(n) {
			continue
		}
		seen[n] = true
		if id := strings.ToLower(n.id); !n.isProject() && ids[id] == "" {
			ids[id] = n.id
		}
		queue = append(queue, n.needs...)
	}
	return ids
}

// nugetRoots returns the entries that the app itself asks for, and its projects.
func nugetRoots(nodes []*nugetNode) []*nugetNode {
	var roots []*nugetNode
	for _, n := range nodes {
		if n.Type == "Direct" || n.isProject() {
			roots = append(roots, n)
		}
	}
	return roots
}

// guardNuget is the dependency guard for NuGet. It reads only the lock files.
func guardNuget(dir, _ string, kept []Kept) (unlisted, keptUnused []string, err error) {
	nodes, err := loadNuget(dir)
	if err != nil {
		return nil, nil, err
	}
	allowed, installed, unused := set{}, set{}, set{}
	for _, n := range nodes {
		if !n.isProject() {
			installed.add(strings.ToLower(n.id))
		}
	}
	for _, k := range kept {
		id := strings.ToLower(k.Module)
		allowed.add(id)
		if !installed[id] {
			unused.add(k.Module)
		}
	}
	reached := set{}
	for _, id := range reachNuget(nugetRoots(nodes), func(n *nugetNode) bool {
		return !n.isProject() && allowed[strings.ToLower(n.id)]
	}) {
		reached.add(id)
	}
	return reached.sorted(), unused.sorted(), nil
}

// nugetPackagesDir returns the global packages folder.
func nugetPackagesDir(given string) (string, error) {
	if given != "" {
		return given, nil
	}
	if dir := os.Getenv("NUGET_PACKAGES"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".nuget", "packages"), err
}

// nugetName matches a package id or a version. Both become names of folders.
var nugetName = regexp.MustCompile(`^[\pL\pN_][\pL\pN_.+-]*$`)

var packageReference = regexp.MustCompile(`<PackageReference\s`)

// needsLock returns an error when a project file names packages and has no lock file next to it:
// its packages would be missing without a word.
func needsLock(project string) error {
	data, err := os.ReadFile(project)
	if err != nil || !packageReference.Match(xmlComment.ReplaceAll(data, nil)) {
		return err
	}
	name := strings.TrimSuffix(filepath.Base(project), filepath.Ext(project))
	if hasFile("packages.lock.json", "packages."+strings.ReplaceAll(name, " ", "_")+".lock.json")(filepath.Dir(project)) {
		return nil
	}
	return fmt.Errorf("%s has packages and no packages.lock.json next to it: enable lock files (set RestorePackagesWithLockFile to true in the project file and restore), then run again", project)
}

func nugetPackageDir(packages, id, version string) string {
	return filepath.Join(packages, strings.ToLower(id), strings.ToLower(version))
}

// fromGallery reports whether the package in dir was restored from the public gallery.
func fromGallery(dir string) bool { return nugetSource(dir) == nugetGallery }

// nugetSource returns the address or the folder that the package in dir was restored from.
func nugetSource(dir string) string {
	var meta struct {
		Source string `json:"source"`
	}
	data, err := os.ReadFile(filepath.Join(dir, ".nupkg.metadata"))
	if err != nil || json.Unmarshal(withoutBOM(data), &meta) != nil {
		return ""
	}
	return meta.Source
}

// originNuget takes a package for private unless the packages folder proves that it comes from
// the public gallery.
func originNuget(dir, packages string) (func(module string) origin, error) {
	nodes, err := loadNuget(dir)
	if err != nil {
		return nil, err
	}
	if packages, err = nugetPackagesDir(packages); err != nil {
		return nil, err
	}
	origins := map[string]origin{}
	for _, n := range nodes {
		id := strings.ToLower(n.id)
		source := nugetSource(nugetPackageDir(packages, n.id, n.Resolved))
		if !n.isProject() && source != "" && !strings.Contains(source, "://") {
			continue // a folder says nothing about the origin: the manifest entry has to
		}
		if n.isProject() || source != nugetGallery {
			origins[id] = private
		} else if origins[id] == unknownOrigin {
			origins[id] = public
		}
	}
	return func(module string) origin { return origins[strings.ToLower(module)] }, nil
}

// nugetAppName returns the name of the project file in dir, or else of the solution file.
func nugetAppName(dir string) string {
	for _, pattern := range []string{".csproj", ".sln", ".slnx"} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if name, ok := strings.CutSuffix(e.Name(), pattern); ok && !e.IsDir() {
				return name
			}
		}
	}
	return ""
}

func scanNuget(dir, packages string) (*ScanResult, error) {
	nodes, err := loadNuget(dir)
	if err != nil {
		return nil, err
	}
	if packages, err = nugetPackagesDir(packages); err != nil {
		return nil, err
	}
	res := &ScanResult{AppModule: nugetAppName(dir), Reachability: "none", UsageConfidence: "low", Dependencies: []*Dependency{}}
	roots := nugetRoots(nodes)
	reached := reachNuget(roots, func(*nugetNode) bool { return false })
	mentioned, err := nugetMentions(dir)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*Dependency{}
	var used []*nugetNode
	for _, n := range nodes {
		if n.isProject() {
			continue
		}
		key := n.key()
		d := byKey[key]
		if d == nil {
			d = &Dependency{
				Module: n.id, Version: n.Resolved, Dir: nugetPackageDir(packages, n.id, n.Resolved),
			}
			byKey[key] = d
			res.Dependencies = append(res.Dependencies, d)

			without, only := reachNuget(roots, func(q *nugetNode) bool { return !q.isProject() && q.key() == key }), set{}
			for id, written := range reached {
				if without[id] == "" && id != strings.ToLower(n.id) {
					only.add(written)
				}
			}
			d.OnlyNeededByThis = only.sorted()
			if _, err := os.Stat(d.Dir); errors.Is(err, os.ErrNotExist) {
				d.Dir = ""
			} else if err != nil {
				return nil, err
			}
			namespaces := set{n.id: true}
			if d.Dir != "" {
				namespaces, err = describeNuget(d)
			} else {
				d.Flags = []string{"not_restored"}
				d.License, err = findLicense("")
			}
			if err != nil {
				return nil, err
			}
			for name := range namespaces {
				if !mentioned[name] {
					delete(namespaces, name)
				}
			}
			d.Packages = namespaces.sorted()
			d.PackagesInBuild, d.Symbols = d.Packages, d.Packages
		}
		d.Direct = d.Direct || n.Type == "Direct"
		if len(d.Packages) > 0 {
			used = append(used, n)
		}
	}
	usedIDs := reachNuget(used, func(*nugetNode) bool { return false })
	for _, d := range res.Dependencies {
		d.Used = usedIDs[strings.ToLower(d.Module)] != ""
	}
	sort.SliceStable(res.Dependencies, func(i, j int) bool {
		a, b := res.Dependencies[i], res.Dependencies[j]
		if x, y := strings.ToLower(a.Module), strings.ToLower(b.Module); x != y {
			return x < y
		}
		return a.Version < b.Version
	})
	return res, nil
}
