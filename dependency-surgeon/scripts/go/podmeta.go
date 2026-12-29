package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	podSwift    = regexp.MustCompile(`(?i)\.swift$`)
	podC        = regexp.MustCompile(`(?i)\.(?:m|mm|c|cc|cpp|cxx|c\+\+|h|hh|hpp|hxx|h\+\+|pch|inc|inl|ipp|tpp|def|metal)$`)
	podCode     = regexp.MustCompile(`(?i)\.(?:swift|mm?|cc?|cpp|cxx|c\+\+|s|asm|metal)$`) // what is compiled
	podHeader   = regexp.MustCompile(`(?i)\.(?:h|hh|hpp|hxx|h\+\+|pch|inc|inl|ipp|tpp|def)$`)
	podLibrary  = regexp.MustCompile(`(?i)\.(?:framework|xcframework|a|dylib|tbd)$`)
	podResource = regexp.MustCompile(`(?i)\.(?:png|jpe?g|gif|pdf|svg|webp|heic|ttf|otf|ttc|wav|mp3|caf|aiff?|m4a|mp4|mov|xib|nib|storyboardc?|xcassets|imageset|colorset|dataset|symbolset|car|bundle|momd?|xcdatamodeld?|plist|json|html?|css|js|strings|stringsdict|metallib|mlmodelc?|scnassets)$`)
	podNoName   = regexp.MustCompile(`(?i)^(?:contents\.json|info\.plist|.*\.strings(?:dict)?|.*\.xcassets)$`) // resources that nobody names
	podScale    = regexp.MustCompile(`(?:@[23]x)?(?:~\w+)?$`)
	podSettings = regexp.MustCompile(`(?i)\.(?:sh|rb|ya?ml|xcconfig)$|^(?:Podfile|Makefile|Rakefile|Fastfile)$`)
	podLayout   = regexp.MustCompile(`(?i)\.(?:xib|storyboard|plist)$`)

	podModuleMap = regexp.MustCompile(`[{}]|\bmodule\s+(?:"([^"]+)"|(\w+))`)
	podNotInC    = regexp.MustCompile(`[^A-Za-z0-9_]`)

	podClass     = regexp.MustCompile(`@(?:interface|implementation)\s+(\w+)\s*(\(?)`)
	podSwiftType = regexp.MustCompile(`\bclass\s+(\w+)|@objc\s*\(\s*(\w+)\s*\)`)
	podCategory  = regexp.MustCompile(`@implementation\s+(\w+)\s*\(`)
	podLoad      = regexp.MustCompile(`(?m)^[ \t]*\+\s*(?:\([^)]*\)\s*)?(load|initialize)\b\s*(?:\{|[A-Z_])`)
	podStart     = regexp.MustCompile(`\b__attribute(?:__)?\s*\(\s*\((?:[^()]|\([^()]*\))*\b(?:constructor|__constructor__)\b|\[\[[^\]]*\bconstructor\b`)
	podInitList  = regexp.MustCompile(`__mod_init_func|__init_offsets`)

	podLiteral   = regexp.MustCompile(`"((?:[^"\\\r\n]|\\.)*)"`)
	podXMLText   = regexp.MustCompile(`>([^<>]+)<`)
	podNamed     = regexp.MustCompile(`(?:NSClassFromString|objc_\w*[cC]lass)\s*\(\s*@?"([^"\\\r\n]+)"`)
	podXIBClass  = regexp.MustCompile(`\bcustomClass\s*=\s*"([^"]+)"`)
	podXIBModule = regexp.MustCompile(`\bcustomModule\s*=\s*"([^"]+)"`)
	podPrefix    = regexp.MustCompile(`\b(?:GCC_PREFIX_HEADER|SWIFT_OBJC_BRIDGING_HEADER)"?\s*[=:]\s*(?:"((?:[^"\\]|\\.)*)"|([^\s;,"]+))`)
	podRootVar   = regexp.MustCompile(`^\$[({](?:SRCROOT|PROJECT_DIR|SOURCE_ROOT)[)}]/`)
	podInScript  = regexp.MustCompile(`(?:\bPods|PODS_ROOT[)}]?)["'\\]*/["'\\]*([^/"'\\\s;$]+)`)
	podScript    = regexp.MustCompile(`\bshellScript"?\s*[=:]\s*(?:"((?:[^"\\]|\\.)*)"|([^\s;,"]+))`)
	podOwnFolder = regexp.MustCompile(`(?i)^(?:(?:Build)?Headers|Local Podspecs|Target Support Files|Documentation|.*\.xcodeproj)$`)
	podBuildData = regexp.MustCompile(`(?i)^(?:XCBuildData|Build|Products|.*\.build|(?:Debug|Release)(?:-.*)?)$`)
)

// podReadFile reads a file unless it is too large, or something else than a file. Links are not
// followed.
func podReadFile(file string) ([]byte, error) {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxZipEntry {
		return nil, err
	}
	data, err := os.ReadFile(file)
	return withoutBOM(data), err
}

// podContent is what the files of a pod say about it. Names of modules, headers and resources
// are in lower case, because most disks of Macs do not tell the difference.
type podContent struct {
	dir       string // empty when it is not there
	files     []string
	names     set                 // of its modules and of the folders that its headers are found in
	named     bool                // names has more than guesses
	headers   map[string][]string // by the last part, the path in the pod
	classes   set
	resources set
	flags     set
	spdx      set // from the source files
	lines     int
	code      bool // it has source files
	swift     bool
	binary    bool
	acts      bool // it does something without being called
}

func (c *podContent) addNames(names ...string) {
	for _, name := range names {
		c.names.add(strings.ToLower(name))
	}
}

// podModuleName makes a name of a pod into one of a module, as CocoaPods does.
func podModuleName(name string) string {
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return podNotInC.ReplaceAllString(name, "_")
}

// podMapModules returns the modules of a .modulemap, without those inside others.
func podMapModules(src []byte) []string {
	var names []string
	depth := 0
	for _, m := range podModuleMap.FindAllSubmatch(blankObjC(src, false), -1) {
		switch string(m[0]) {
		case "{":
			depth++
		case "}":
			depth--
		default:
			if depth == 0 {
				names = append(names, string(m[1])+string(m[2]))
			}
		}
	}
	return names
}

// podResourceName returns the name under which code asks for a resource.
func podResourceName(file string) string {
	base := path.Base(file)
	return strings.ToLower(podScale.ReplaceAllString(strings.TrimSuffix(base, path.Ext(base)), ""))
}

// podClasses returns the classes that a source file has. Categories are none.
func podClasses(file string, text []byte) []string {
	var out []string
	if podSwift.MatchString(file) {
		for _, m := range podSwiftType.FindAllSubmatch(text, -1) {
			out = append(out, string(m[1])+string(m[2]))
		}
		return out
	}
	for _, m := range podClass.FindAllSubmatch(text, -1) {
		if len(m[2]) == 0 {
			out = append(out, string(m[1]))
		}
	}
	return out
}

// podFolder returns the folder of a pod without links, "" when it is not there. A link must not
// lead out of Pods.
func podFolder(pods, name string) (string, error) {
	root, err := filepath.EvalSymlinks(pods)
	if err == nil {
		var dir string
		if dir, err = filepath.EvalSymlinks(filepath.Join(root, name)); err == nil && isDir(dir) && podInside(dir, root) && dir != root {
			return dir, nil
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return "", err
}

// podInside reports whether file is root or in it. Both are full paths, or relative to the same.
func podInside(file, root string) bool {
	rel, err := filepath.Rel(root, file)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// podRead reads the folder of a pod.
func podRead(pods, name string) (*podContent, error) {
	c := &podContent{names: set{}, headers: map[string][]string{}, classes: set{}, resources: set{}, flags: set{}, spdx: set{}}
	c.addNames(name, podModuleName(name))
	root, err := podFolder(pods, name)
	if err != nil || root == "" {
		return c, err
	}
	c.dir = filepath.Join(pods, name)
	categories := set{}
	err = filepath.WalkDir(root, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil || file == root {
			return err
		}
		rel = filepath.ToSlash(rel)
		inLibrary := slices.ContainsFunc(strings.Split(path.Dir(rel), "/"), podLibrary.MatchString)
		if podLibrary.MatchString(rel) || inLibrary {
			c.binary = true
		}
		switch ext := strings.ToLower(path.Ext(rel)); {
		case e.IsDir() && (ext == ".framework" || ext == ".xcframework" || ext == ".swiftmodule"):
			c.addNames(strings.TrimSuffix(e.Name(), path.Ext(rel)))
			c.named = true
		case podResource.MatchString(rel) && !inLibrary:
			c.flags.add("resources")
			// What is in a bundle is found by the name of the bundle.
			if !podNoName.MatchString(e.Name()) && !strings.Contains(strings.ToLower(path.Dir(rel)), ".bundle") {
				c.resources.add(podResourceName(rel))
			}
		case e.Type().IsRegular() && !inLibrary && !podLibrary.MatchString(rel) && ext != "" && !strings.HasSuffix(rel, ".swift") && !isObjC(rel) && !podNoData.MatchString(e.Name()):
			c.flags.add("resources") // CocoaPods keeps only what the pod names: this is data that it reads
		}
		if !e.Type().IsRegular() {
			return nil
		}
		c.files = append(c.files, file)
		base := strings.ToLower(e.Name())
		isC, isSwift, isMap := podC.MatchString(base), podSwift.MatchString(base), strings.HasSuffix(base, ".modulemap")
		if !isC && !isSwift && !isMap && !podCode.MatchString(base) {
			return nil
		}
		c.headers[base] = append(c.headers[base], strings.ToLower(rel))
		src, err := podReadFile(file)
		if err != nil {
			return err
		}
		if isMap {
			c.addNames(podMapModules(src)...)
			c.named = true
			return nil
		}
		if !inLibrary {
			c.code = c.code || podCode.MatchString(base)
			c.swift = c.swift || isSwift
			c.lines += countLines(src)
			if id := headerSPDX(src); id != "" {
				c.spdx.add(id)
			}
		}
		if podInitList.Match(src) {
			c.flags.add("load_method")
			c.acts = true
		}
		if isSwift {
			c.classes.add(podClasses(base, blankSwift(src, true))...)
			return nil
		}
		text := blankObjC(src, true)
		c.classes.add(podClasses(base, text)...)
		for _, m := range podCategory.FindAllSubmatch(text, -1) {
			c.flags.add("category")
			categories.add(string(m[1]))
		}
		for _, m := range podLoad.FindAllSubmatch(text, -1) {
			c.flags.add("load_method")
			c.acts = c.acts || string(m[1]) == "load" // the other one waits for the first call
		}
		if podStart.Match(text) {
			c.flags.add("load_method")
			c.acts = true
		}
		return nil
	})
	for class := range categories {
		c.acts = c.acts || !c.classes[class] // it changes a class of somebody else
	}
	if c.binary {
		c.flags.add("binary")
	}
	return c, err
}

// podReadNames adds the names from the files that CocoaPods writes for the pods.
func podReadNames(pods string, contents map[string]*podContent) error {
	support := filepath.Join(pods, "Target Support Files")
	folders, err := os.ReadDir(support)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, f := range folders {
		// A pod can have several, such as Name-iOS. Old versions wrote Pods-App-Name.
		owner := ""
		for name := range contents {
			if (f.Name() == name || strings.HasPrefix(f.Name(), name+"-") ||
				strings.HasPrefix(f.Name(), "Pods-") && strings.HasSuffix(f.Name(), "-"+name)) && len(name) > len(owner) {
				owner = name
			}
		}
		if owner == "" || !f.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(support, f.Name()))
		if err != nil {
			return err
		}
		for _, m := range files {
			if filepath.Ext(m.Name()) != ".modulemap" {
				continue
			}
			src, err := podReadFile(filepath.Join(support, f.Name(), m.Name()))
			if err != nil {
				return err
			}
			contents[owner].addNames(podMapModules(src)...)
			contents[owner].named = true
		}
	}
	// The folders in which the app finds the headers can have names of their own.
	for name, c := range contents {
		for _, folder := range []string{"Headers/Public", "Headers"} {
			entries, err := os.ReadDir(filepath.Join(pods, filepath.FromSlash(folder), name))
			if err != nil {
				continue // most often it is not there
			}
			c.named = true
			for _, e := range entries {
				if e.IsDir() {
					c.addNames(e.Name())
				} else {
					base := strings.ToLower(e.Name())
					c.headers[base] = append(c.headers[base], base)
				}
			}
		}
	}
	return nil
}

// podSources is what the app's own files say.
type podSources struct {
	dir      string // the root of the app, without links
	pods     set    // the names of the pods, in lower case
	seen     set    // files and folders
	queue    []string
	code     set // the source files
	modules  set // that they import or name
	includes map[objcInclude]bool
	headers  map[string][]string // of the app, by the last part in lower case: the full paths
	words    set                 // texts in the code and settings, as names of resources
	named    set                 // classes that a text names
	scripts  set                 // pods whose folder a script or a setting names
	classes  set
	defined  set // resources of the app
	byHand   set
	gap      bool // a header that the project puts into every file is not there
}

func podIsPods(dir string) bool {
	return hasFile("Manifest.lock")(dir) || isDir(filepath.Join(dir, "Target Support Files")) || isDir(filepath.Join(dir, "Pods.xcodeproj"))
}

// podMixed reports whether a folder Pods has code of the app too. An app that is called "pods" has
// both in one folder, on a disk that does not tell upper from lower case.
func podMixed(dir string) bool {
	entries, _ := os.ReadDir(dir)
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return !e.IsDir() && podCode.MatchString(e.Name()) && !strings.HasPrefix(e.Name(), "Pods-") // old versions wrote Pods-dummy.m
	})
}

// skipDir reports whether a folder has code of others, or what tools write.
func (s *podSources) skipDir(dir string) bool {
	name, in := filepath.Base(dir), filepath.Dir(dir)
	if strings.EqualFold(filepath.Base(in), "Pods") && podIsPods(in) {
		return s.pods[strings.ToLower(name)] || podOwnFolder.MatchString(name)
	}
	switch strings.ToLower(name) {
	case "node_modules", "deriveddata", "carthage", "sourcepackages":
		return true
	case "pods":
		return podIsPods(dir) && !podMixed(dir)
	case "bundle":
		return filepath.Base(filepath.Dir(dir)) == "vendor"
	case "build":
		entries, _ := os.ReadDir(dir)
		return slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.IsDir() && podBuildData.MatchString(e.Name()) })
	}
	return strings.HasPrefix(name, ".")
}

// outside adds something that a project names and that is not in its folder.
func (s *podSources) outside(file string) {
	if filepath.Ext(file) == ".xcodeproj" {
		file = filepath.Dir(file)
	}
	file, err := filepath.EvalSymlinks(file)
	if err != nil || podInside(s.dir, file) || podInside(file, filepath.Join(s.dir, "Pods")) || podLibrary.MatchString(file) || isDir(file) && s.skipDir(file) {
		return
	}
	s.queue = append(s.queue, file)
}

// walk reads all files in root, and what the projects in it name elsewhere.
func (s *podSources) walk(root string) error {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	for s.queue = append(s.queue, root); len(s.queue) > 0; {
		root, s.queue = s.queue[0], s.queue[1:]
		err := filepath.WalkDir(root, func(file string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if s.seen[file] {
				if e.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			s.seen.add(file)
			if rel, err := filepath.Rel(s.dir, file); err == nil && podLibrary.MatchString(file) && podInside(file, s.dir) {
				s.byHand.add(filepath.ToSlash(rel))
			}
			switch ext := filepath.Ext(file); {
			case e.Type()&fs.ModeSymlink != 0:
				s.outside(file)
			case e.IsDir():
				if file != root && s.skipDir(file) {
					return filepath.SkipDir
				}
				if podResource.MatchString(file) {
					s.defined.add(podResourceName(filepath.ToSlash(file)))
				}
				switch ext {
				case ".xcodeproj":
					if err := s.readProject(filepath.Join(file, "project.pbxproj")); err != nil {
						return err
					}
					return filepath.SkipDir
				case ".xcworkspace":
					if err := s.readWorkspace(file); err != nil {
						return err
					}
					return filepath.SkipDir
				}
				if podLibrary.MatchString(file) {
					return filepath.SkipDir
				}
			case e.Type().IsRegular():
				return s.read(file)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *podSources) readProject(file string) error {
	data, err := podReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dir := filepath.Dir(filepath.Dir(file))
	for _, script := range xcodeValues(podScript, data) {
		s.readScript([]byte(script))
	}
	for _, name := range xcodeValues(podPrefix, data) {
		name = podRootVar.ReplaceAllString(name, "")
		if name == "" || strings.Contains(name, "$") {
			continue
		}
		header := filepath.FromSlash(name)
		if !filepath.IsAbs(header) {
			header = filepath.Join(dir, header)
		}
		if _, err := os.Stat(header); errors.Is(err, os.ErrNotExist) {
			s.gap = true
		} else {
			s.outside(header)
		}
	}
	for _, name := range xcodeValues(xcodePath, data) {
		if strings.HasPrefix(name, "../") {
			s.outside(filepath.Join(dir, filepath.FromSlash(name)))
		}
		s.readScript([]byte(name))
	}
	return nil
}

func (s *podSources) readWorkspace(dir string) error {
	data, err := podReadFile(filepath.Join(dir, "contents.xcworkspacedata"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var g xcodeGroup
	if err := xml.Unmarshal(data, &g); err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	in := filepath.Dir(dir)
	for _, item := range g.items(in, in) {
		s.outside(item)
	}
	return nil
}

func (s *podSources) readScript(text []byte) {
	for _, m := range podInScript.FindAllSubmatch(text, -1) {
		s.scripts.add(string(m[1]))
	}
}

func (s *podSources) addWords(re *regexp.Regexp, text []byte) {
	for _, m := range re.FindAllSubmatch(text, -1) {
		if len(m[1]) > 300 {
			continue
		}
		for _, part := range strings.Split(strings.TrimSpace(string(m[1])), "/") {
			s.words.add(strings.ToLower(part), podResourceName(part))
		}
	}
}

// addNamed adds texts of the form Class and Module.Class.
func (s *podSources) addNamed(re *regexp.Regexp, text []byte) {
	for _, m := range re.FindAllSubmatch(text, -1) {
		switch parts := strings.Split(strings.TrimSpace(string(m[1])), "."); len(parts) {
		case 1:
			s.named.add(parts[0])
		case 2:
			s.modules.add(parts[0])
			s.named.add(parts[1])
		}
	}
}

func (s *podSources) read(file string) error {
	base := filepath.Base(file)
	if podHeader.MatchString(base) {
		key := strings.ToLower(base)
		s.headers[key] = append(s.headers[key], strings.ToLower(filepath.ToSlash(file)))
	}
	if podResource.MatchString(base) {
		s.defined.add(podResourceName(base))
	}
	isC, isSwift, isLayout, isSettings := podC.MatchString(base), podSwift.MatchString(base), podLayout.MatchString(base), podSettings.MatchString(base)
	if !isC && !isSwift && !isLayout && !isSettings {
		return nil
	}
	src, err := podReadFile(file)
	if err != nil {
		return err
	}
	switch {
	case isLayout:
		s.addNamed(podXIBClass, src)
		for _, m := range podXIBModule.FindAllSubmatch(src, -1) {
			s.modules.add(string(m[1]))
		}
		s.addNamed(podXMLText, src)
		s.addWords(podXMLText, src)
		s.addWords(podLiteral, src)
		return nil
	case isSettings:
		s.readScript(src)
		return nil
	}
	s.code.add(file)
	var text []byte
	if isSwift {
		s.modules.add(swiftImports(src)...)
		text = blankSwift(src, false)
		s.classes.add(podClasses(base, blankSwift(src, true))...)
	} else {
		s.modules.add(objcModules(src)...)
		for _, inc := range objcIncludes(src) {
			s.includes[inc] = true
		}
		text = blankObjC(src, false)
		s.classes.add(podClasses(base, blankObjC(src, true))...)
	}
	s.addWords(podLiteral, text)
	s.addNamed(podNamed, text)
	return nil
}

// podUse is what the app's files name of a pod.
type podUse struct{ packages, symbols set }

// podFinder finds the pods that the app's files name.
type podFinder struct {
	contents map[string]*podContent
	owners   map[string][]string // the pods, by a name of a module
	uses     map[string]*podUse
}

func (f *podFinder) add(names []string, as string) bool {
	for _, name := range names {
		f.uses[name].packages.add(as)
	}
	return len(names) > 0
}

// module finds a pod by the name of a module, or of the folder of its headers.
func (f *podFinder) module(name string) bool {
	return f.add(f.owners[strings.ToLower(name)], name)
}

// where returns the pods for which ok is true.
func (f *podFinder) where(ok func(c *podContent) bool) []string {
	var out []string
	for name, c := range f.contents {
		if ok(c) {
			out = append(out, name)
		}
	}
	return out
}

// include finds the pods that a line #import can mean. The headers of the app come first.
func (f *podFinder) include(inc objcInclude, own map[string][]string) {
	name := strings.ToLower(path.Clean(strings.ReplaceAll(inc.name, `\`, "/")))
	for strings.HasPrefix(name, "../") {
		name = name[3:]
	}
	if _, in, ok := strings.Cut("/"+name, "/pods/"); ok {
		name = in
	}
	base := path.Base(name)
	folder, _, inFolder := strings.Cut(name, "/")
	written := inc.name
	if inFolder {
		written, _, _ = strings.Cut(inc.name, "/")
	}
	byName := func() bool {
		if owners := f.owners[folder]; owners != nil {
			if inc.angled {
				return f.add(owners, written)
			}
			return f.add(owners, inc.name)
		}
		return f.add(f.where(func(c *podContent) bool {
			return slices.ContainsFunc(c.headers[base], func(file string) bool { return strings.Contains("/"+file, "/"+folder+"/") })
		}), inc.name)
	}
	isOwn := func(name string) bool {
		return slices.ContainsFunc(own[base], func(file string) bool { return strings.HasSuffix(file, "/"+name) })
	}
	switch {
	case inFolder && inc.angled:
		if !byName() && !isOwn(name) { // without the names of the modules the header has to do
			f.add(f.where(func(c *podContent) bool { return !c.named && c.headers[base] != nil }), inc.name)
		}
		return
	case inFolder && !isOwn(name) && byName(), isOwn(base):
		return
	}
	for _, end := range []string{"-swift.h", "-umbrella.h"} { // these are written when the pod is built
		if module, ok := strings.CutSuffix(base, end); ok && f.add(f.owners[module], inc.name) {
			return
		}
	}
	f.add(f.where(func(c *podContent) bool { return c.headers[base] != nil }), inc.name)
}

// find looks up everything that the app's files name.
func (f *podFinder) find(s *podSources) {
	for name := range s.modules {
		f.module(name)
	}
	for inc := range s.includes {
		f.include(inc, s.headers)
	}
	for word := range s.words {
		if name, ok := strings.CutPrefix(word, "org.cocoapods."); ok { // the bundle of a pod
			f.module(name)
		}
	}
	for name, c := range f.contents {
		use := f.uses[name]
		if s.scripts[name] {
			use.packages.add("Pods/" + name)
		}
		for word := range s.named {
			if c.classes[word] && !s.classes[word] {
				use.symbols.add(word)
			}
		}
		for res := range c.resources {
			if len(res) > 2 && s.words[res] && !s.defined[res] {
				use.symbols.add(res)
			}
		}
	}

}

// podOwnDir returns the folder that a :path: means, "" when it is not known.
func podOwnDir(dir, name string) string {
	if name == "" || name[0] == '~' {
		return ""
	}
	file := filepath.FromSlash(name)
	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}
	if strings.HasSuffix(file, ".podspec") || strings.HasSuffix(file, ".podspec.json") {
		file = filepath.Dir(file)
	}
	if file, err := filepath.EvalSymlinks(file); err == nil && isDir(file) {
		return file
	}
	return ""
}

// podNoData matches files that are neither source nor data: documents, scripts and parts of the build.
var podNoData = regexp.MustCompile(`(?i)^(?:readme|licen[cs]e|copying|notice|change|history|authors|\.)|\.(?:md|mdown|markdown|rst|modulemap|podspec|pch|inc|inl|ipp|tpp|def|s|asm|sh|rb|py|pl)$`)

// podLicense is findLicense for a folder that can have links or files of any size.
func podLicense(dir string) (License, error) {
	if dir != "" {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return License{}, err
		}
		for _, e := range entries {
			name := strings.ToUpper(e.Name())
			info, err := e.Info()
			if err != nil {
				return License{}, err
			}
			if (strings.HasPrefix(name, "LICEN") || strings.HasPrefix(name, "COPYING") || strings.HasPrefix(name, "UNLICENSE")) &&
				!e.IsDir() && (!info.Mode().IsRegular() || info.Size() > maxZipEntry) {
				return License{Files: []string{e.Name()}, NoticeFiles: []string{}, SPDX: "unknown", Category: "ask", HeaderSPDX: []string{}}, nil
			}
		}
	}
	return findLicense(dir)
}

// podPlist reads a property list in the form that Xcode writes for its projects.
type podPlist struct {
	src []byte
	i   int
}

var podBadPlist = errors.New("not a property list")

// token returns the next sign or text. isText tells the text "{" from the sign.
func (p *podPlist) token() (text string, isText bool) {
	for p.i < len(p.src) {
		switch rest := p.src[p.i:]; {
		case bytes.HasPrefix(rest, []byte("//")):
			p.i = lineEnd(p.src, p.i)
		case bytes.HasPrefix(rest, []byte("/*")):
			p.i = blockCommentEnd(p.src, p.i, false)
		case bytes.IndexByte([]byte(" \t\r\n"), rest[0]) >= 0:
			p.i++
		case rest[0] == '"':
			var out []byte
			for p.i++; p.i < len(p.src) && p.src[p.i] != '"'; p.i++ {
				if p.src[p.i] == '\\' && p.i+1 < len(p.src) {
					p.i++
				}
				out = append(out, p.src[p.i])
			}
			p.i++
			return string(out), true
		case bytes.IndexByte([]byte("{}()=;,"), rest[0]) >= 0:
			p.i++
			return string(rest[:1]), false
		default:
			n := bytes.IndexAny(rest, " \t\r\n\"{}()=;,")
			if n < 0 {
				n = len(rest)
			}
			p.i += n
			return string(rest[:n]), true
		}
	}
	return "", false
}

// value returns a string, a []any or a map[string]any.
func (p *podPlist) value(depth int) (any, error) {
	text, isText := p.token()
	switch {
	case isText:
		return text, nil
	case depth > 50:
	case text == "{":
		dict := map[string]any{}
		for {
			key, isText := p.token()
			if !isText && key == "}" {
				return dict, nil
			}
			if sign, _ := p.token(); !isText || sign != "=" {
				return nil, podBadPlist
			}
			v, err := p.value(depth + 1)
			if err != nil {
				return nil, err
			}
			dict[key] = v
			if sign, _ := p.token(); sign != ";" {
				return nil, podBadPlist
			}
		}
	case text == "(":
		list := []any{}
		for {
			before := p.i
			if sign, isText := p.token(); !isText && sign == ")" {
				return list, nil
			}
			p.i = before
			v, err := p.value(depth + 1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
			if sign, isText := p.token(); isText || sign != "," && sign != ")" {
				return nil, podBadPlist
			} else if sign == ")" {
				return list, nil
			}
		}
	}
	return nil, podBadPlist
}

// podXMLValue reads the same in the form of XML, which old versions of CocoaPods wrote. A nil
// value is the end of a list.
func podXMLValue(d *xml.Decoder, depth int) (any, error) {
	for {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		if _, ok := t.(xml.EndElement); ok {
			return nil, nil
		}
		start, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		if depth > 50 {
			return nil, podBadPlist
		}
		switch start.Name.Local {
		case "plist":
			depth++
		case "dict", "array":
			list := []any{}
			for {
				v, err := podXMLValue(d, depth+1)
				if err != nil {
					return nil, err
				}
				if v == nil {
					break
				}
				list = append(list, v)
			}
			if start.Name.Local == "array" {
				return list, nil
			}
			dict := map[string]any{}
			for i := 0; i+1 < len(list); i += 2 {
				key, _ := list[i].(string)
				dict[key] = list[i+1]
			}
			return dict, nil
		default:
			var text string
			err := d.DecodeElement(&text, &start)
			return text, err
		}
	}
}

const podNoARC = "-fno-objc-arc"

// podsWithoutARC returns the pods with files for which the project turns automatic reference
// counting off.
func podsWithoutARC(pods string) (set, error) {
	out := set{}
	projects, _ := xcodeFolders(pods)
	for _, project := range projects {
		file := filepath.Join(project, "project.pbxproj")
		data, err := podReadFile(file)
		if errors.Is(err, os.ErrNotExist) || err == nil && !bytes.Contains(data, []byte(podNoARC)) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var root any
		if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
			root, err = podXMLValue(xml.NewDecoder(bytes.NewReader(data)), 0)
		} else {
			root, err = (&podPlist{src: data}).value(0)
		}
		top, _ := root.(map[string]any)
		objects, _ := top["objects"].(map[string]any)
		if err == nil && objects == nil {
			err = podBadPlist
		}
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w: %s", file, err, runPodInstall)
		}
		object := func(id string) map[string]any { o, _ := objects[id].(map[string]any); return o }
		parent := map[string]string{}
		for id := range objects {
			children, _ := object(id)["children"].([]any)
			for _, child := range children {
				if name, ok := child.(string); ok {
					parent[name] = id
				}
			}
		}
		for id := range objects {
			settings, _ := object(id)["settings"].(map[string]any)
			if !strings.Contains(fmt.Sprint(settings["COMPILER_FLAGS"]), podNoARC) {
				continue
			}
			at, _ := object(id)["fileRef"].(string)
			full := ""
			for step := 0; at != "" && step < 100; step++ {
				o := object(at)
				part, _ := o["path"].(string)
				full = path.Join(part, full)
				if tree, _ := o["sourceTree"].(string); tree != "<group>" && tree != "" {
					break
				}
				at = parent[at]
			}
			out.add(podRootName(full))
		}
	}
	return out, nil
}

func scanPods(dir, _ string) (*ScanResult, error) {
	p, err := loadPods(dir)
	if err != nil {
		return nil, err
	}
	pods := filepath.Join(dir, "Pods")
	contents := map[string]*podContent{}
	for name, n := range p.pods {
		if n.own {
			continue
		}
		if !isDir(pods) {
			return nil, fmt.Errorf("no Pods folder in %s: %s", dir, runPodInstall)
		}
		if contents[name], err = podRead(pods, name); err != nil {
			return nil, err
		}
	}
	if err := podReadNames(pods, contents); err != nil {
		return nil, err
	}
	noARC, err := podsWithoutARC(pods)
	if err != nil {
		return nil, err
	}

	root, err := filepath.EvalSymlinks(dir)
	if err == nil {
		root, err = filepath.Abs(root)
	}
	if err != nil {
		return nil, err
	}
	s := &podSources{dir: root, pods: set{}, seen: set{}, code: set{}, modules: set{}, includes: map[objcInclude]bool{}, headers: map[string][]string{},
		words: set{}, named: set{}, scripts: set{}, classes: set{}, defined: set{}, byHand: set{}}
	for name := range p.pods {
		s.pods.add(strings.ToLower(name))
	}
	if err := s.walk(root); err != nil {
		return nil, err
	}
	ownDirs := map[*pod]string{}
	for _, name := range sortedKeys(p.pods) {
		if n := p.pods[name]; n.own {
			if ownDirs[n] = podOwnDir(root, n.path); ownDirs[n] != "" {
				if err := s.walk(ownDirs[n]); err != nil {
					return nil, err
				}
			}
		}
	}

	f := &podFinder{contents: contents, owners: map[string][]string{}, uses: map[string]*podUse{}}
	for name, c := range contents {
		f.uses[name] = &podUse{set{}, set{}}
		for module := range c.names {
			f.owners[module] = append(f.owners[module], name)
		}
	}
	f.find(s)

	guessed := false
	var active []*pod
	for n, folder := range ownDirs {
		hasCode := false
		for file := range s.code {
			hasCode = hasCode || folder != "" && podInside(file, folder)
		}
		if !hasCode && len(n.needs) > 0 { // nothing tells what it uses
			guessed = true
			active = append(active, n)
		}
	}
	for name, use := range f.uses {
		if len(use.packages)+len(use.symbols) > 0 {
			active = append(active, p.pods[name])
		}
		guessed = guessed || contents[name].dir == ""
	}
	open := func(*pod) bool { return false }
	named := reachPods(active, open)
	for _, n := range p.roots {
		if n.own || named[n] {
			continue
		}
		// Without a name in the files that are there: it has nothing to name, cannot be looked into, or acts by itself.
		c := contents[n.name]
		unseen := s.gap || !c.code || c.swift && !c.named
		for q := range reachPods([]*pod{n}, open) {
			if c := contents[q.name]; c != nil && !named[q] {
				unseen = unseen || c.dir == "" || c.binary || c.acts
			}
		}
		if unseen {
			guessed = true
			active = append(active, n)
		}
	}
	used := reachPods(active, open)

	res := &ScanResult{AppModule: filepath.Base(root), Reachability: "none", NotCovered: s.byHand.sorted(), Dependencies: []*Dependency{}}
	if projects, _ := xcodeFolders(dir); len(projects) > 0 {
		res.AppModule = strings.TrimSuffix(filepath.Base(projects[0]), ".xcodeproj")
	}
	if guessed {
		res.UsageConfidence = "low"
	}
	reached := podThirdParty(reachPods(p.roots, open))
	for _, name := range sortedKeys(contents) {
		n, c := p.pods[name], contents[name]
		d := &Dependency{
			Module: name, Version: n.version, Dir: c.dir, Direct: slices.Contains(p.roots, n), Used: used[n],
			Packages: f.uses[name].packages.sorted(), Symbols: f.uses[name].symbols.sorted(), LinesTotal: c.lines,
		}
		d.PackagesInBuild = d.Packages
		if d.Used {
			d.LinesImported = c.lines
		}
		if d.License, err = podLicense(c.dir); err != nil {
			return nil, err
		}
		d.License.HeaderSPDX = c.spdx.sorted()
		flags := appleFlags(c.files)
		flags.add(c.flags.sorted()...)
		if c.dir == "" {
			flags.add("not_restored")
		}
		if noARC[name] {
			flags.add("arc_off")
		}
		if n.origin == public {
			flags.add("trunk_read_only")
		}
		d.Flags = flags.sorted()
		without, only := podThirdParty(reachPods(p.roots, func(q *pod) bool { return q == n })), set{}
		for other := range reached {
			if other != name && !without[other] {
				only.add(other)
			}
		}
		d.OnlyNeededByThis = only.sorted()
		res.Dependencies = append(res.Dependencies, d)
	}
	return res, nil
}

func podThirdParty(pods map[*pod]bool) set {
	names := set{}
	for n := range pods {
		if !n.own {
			names.add(n.name)
		}
	}
	return names
}
