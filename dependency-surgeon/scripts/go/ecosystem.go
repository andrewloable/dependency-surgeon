package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ecosystem is what the helper needs to know about one package ecosystem. A nil hook means
// that the helper cannot do this for the ecosystem. packages is the folder given with
// --packages-dir, "" for the usual place.
type ecosystem struct {
	name     string // the value of --ecosystem and in the manifest
	osvName  string // the name the advisory service uses, "" when it has no data for the ecosystem
	manifest string // default manifest path, relative to the app root, with "/"
	// packagesDir says whether --packages-dir means something for the ecosystem.
	packagesDir bool
	isRoot      func(dir string) bool
	scan        func(dir, packages string) (*ScanResult, error)
	guard       func(dir, packages string, kept []Kept) (unlisted, keptUnused []string, err error)
	origin      func(dir, packages string) (func(module string) origin, error)
	symbols     func(dir, importPath string) ([]Package, error)
	unused      func(dir, root string) ([]Unused, error)
}

var ecosystems = []*ecosystem{
	{
		name: "go", osvName: "Go", manifest: "internal/thirdparty/manifest.json", isRoot: hasFile("go.mod"),
		scan: scan, guard: unlistedModules, origin: originGo, symbols: declaredSymbols, unused: findUnused,
	},
	{
		name: "npm", osvName: "npm", manifest: "thirdparty/manifest.json", isRoot: hasFile("package.json"),
		scan: scanNpm, guard: guardNpm, origin: originNpm, unused: unusedJS,
	},
	{
		name: "nuget", osvName: "NuGet", manifest: "ThirdParty/manifest.json", isRoot: hasFile("*.csproj", "*.sln", "*.slnx"),
		scan: scanNuget, guard: guardNuget, origin: originNuget, unused: unusedCS, packagesDir: true,
	},
	{
		name: "cargo", osvName: "crates.io", manifest: "thirdparty/manifest.json", isRoot: hasFile("Cargo.toml"),
		scan: scanCargo, guard: guardCargo, origin: originCargo, symbols: rustSymbols, unused: unusedRust,
	},
	{
		name: "pub", osvName: "Pub", manifest: "thirdparty/manifest.json", isRoot: hasFile("pubspec.yaml"),
		scan: scanPub, guard: guardPub, origin: originPub, unused: unusedDart,
	},
	{
		name: "gradle", osvName: "Maven", manifest: "thirdparty/manifest.json", isRoot: isGradleRoot, scan: scanGradle, unused: unusedJVM,
		guard: guardGradle, origin: originGradle, packagesDir: true,
	},
	{
		name: "swiftpm", osvName: "SwiftURL", manifest: "ThirdParty/manifest.json", isRoot: isSwiftRoot, scan: scanSwift, unused: unusedApple,
		guard: guardSwift, origin: originSwift, packagesDir: true,
	},
	{
		name: "cocoapods", manifest: "ThirdParty/manifest.json", isRoot: isPodRoot, scan: scanPods, unused: unusedApple,
		guard: guardPods, origin: originPods,
	},
}

// origin says where a module comes from. Only public modules may be named to a public service.
type origin string

const (
	public        origin = "public"
	private       origin = "private"
	unknownOrigin origin = "" // no longer in use, and nothing recorded it
)

// hasFile returns a function that reports whether a folder holds a file that matches one of
// the patterns.
func hasFile(patterns ...string) func(dir string) bool {
	return func(dir string) bool {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			for _, p := range patterns {
				if ok, _ := filepath.Match(p, e.Name()); ok && !e.IsDir() {
					return true
				}
			}
		}
		return false
	}
}

// findEcosystem returns the ecosystem called name or, without a name, the one whose project
// file is in dir.
func findEcosystem(name, dir string) (*ecosystem, error) {
	var known, found []string
	var match *ecosystem
	for _, e := range ecosystems {
		if name == e.name {
			return e, nil
		}
		known = append(known, e.name)
		if e.isRoot(dir) {
			found = append(found, e.name)
			match = e
		}
	}
	switch {
	case name != "":
		return nil, fmt.Errorf("unknown ecosystem %q (known: %s)", name, strings.Join(known, ", "))
	case len(found) == 0:
		return nil, fmt.Errorf("no project file found in %s", dir)
	case len(found) > 1:
		return nil, fmt.Errorf("%s has project files of several ecosystems (%s): name one with --ecosystem",
			dir, strings.Join(found, ", "))
	}
	return match, nil
}

// supports returns an error unless the ecosystem has the hook that a command needs.
func (e *ecosystem) supports(hook bool) error {
	if !hook {
		return fmt.Errorf("ecosystem %s is not supported yet", e.name)
	}
	return nil
}

const packagesDirHelp = "nuget: global packages folder (default: $NUGET_PACKAGES, else .nuget/packages in the home folder); " +
	"gradle: Gradle's home folder (default: $GRADLE_USER_HOME, else .gradle in the home folder); " +
	"swiftpm: the folder that holds checkouts (default: .build in the root folder)"

func (e *ecosystem) checkPackagesDir(packages string) error {
	if packages == "" || e.packagesDir {
		return nil
	}
	var names []string
	for _, known := range ecosystems {
		if known.packagesDir {
			names = append(names, known.name)
		}
	}
	return fmt.Errorf("--packages-dir is for %s, not for %s", strings.Join(names, ", "), e.name)
}

// isRootNamed is isRoot for the ecosystem that the developer named, empty for none. An Xcode app
// whose last package or pod is gone can have nothing left that says SwiftPM or CocoaPods.
func (e *ecosystem) isRootNamed(dir, name string) bool {
	if (name == "swiftpm" || name == "cocoapods") && name == e.name {
		projects, workspaces := xcodeFolders(dir)
		if len(projects)+len(workspaces) > 0 {
			return true
		}
	}
	return e.isRoot(dir)
}

// appRoot returns the nearest folder, from the manifest's own upwards, that holds a project
// file: of the ecosystem called name, or of any when name is empty.
func appRoot(manifest, name string) (string, error) {
	if _, err := os.Stat(manifest); err != nil {
		return "", err
	}
	file, err := filepath.Abs(manifest)
	if err != nil {
		return "", err
	}
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		for _, e := range ecosystems {
			if (name == "" || name == e.name) && e.isRootNamed(dir, name) {
				return dir, nil
			}
		}
		if dir == filepath.Dir(dir) {
			return "", errors.New("found no root folder of an app above " + manifest + ", name it with --dir")
		}
	}
}
