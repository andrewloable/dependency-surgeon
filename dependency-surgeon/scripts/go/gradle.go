package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// gradleLib is one version of a library in the lock files.
type gradleLib struct {
	module, version string // module is "group:name"
	configs         set    // the configurations it is locked for, in all projects
	named           bool   // a build file names it
	needs           []*gradleLib
	needNames       set  // the modules its description names
	described       bool // the cache has a description of it
	filesIn         set  // the modules that have its files, one for each platform
	platform        bool // it has only versions, or only needs
}

// gradleProject is what the lock files, the build files and Gradle's cache say about an app.
type gradleProject struct {
	name    string
	libs    []*gradleLib // those of the app, by module and version
	roots   []*gradleLib // see findRoots
	origin  origin       // of every library: public, or unknown
	cache   []string     // the folders of the cache that hold the libraries
	build   []gradleFile
	catalog map[string][]string // alias in dotted form -> modules
}

// gradleFile is a build file. text has no comments; code has no texts either, and both have the
// length of the file.
type gradleFile struct {
	name string // the full path
	text []byte
	code []byte
}

var (
	gradleLockLine = regexp.MustCompile(`^([^:=\s]+):([^:=\s]+):([^:=\s]+)(?:=(.*))?$`)
	// The parts of a coordinate become names of folders.
	gradleName = regexp.MustCompile(`^[\pL\pN_][\pL\pN_.+~-]*$`)
	// The configurations that end up in the app or its tests, and those that generate its code.
	// The others belong to the plugins. Their names change with every version of a plugin, so
	// what counts is named here, not what does not.
	gradleAppConfig = regexp.MustCompile(`(?i)(?:compile|runtime)Classpath$|^coreLibraryDesugaring$|annotationProcessor|^kapt|ProcessorClasspath$`)
	// Never about the app: the inner tools of a plugin, and what the Kotlin plugin keeps for the editor.
	gradleToolStart = regexp.MustCompile(`^_|DependenciesMetadata$`)

	gradleCoordinate = regexp.MustCompile(`["']([\pL\pN_][\pL\pN_.+-]*):([\pL\pN_][\pL\pN_.+-]*)(?::[^"'\n]*)?["']`)
	gradleMapStyle   = regexp.MustCompile(`\bgroup\s*[:=]\s*["']([^"'\n]+)["']\s*,\s*(?:name|module)\s*[:=]\s*["']([^"'\n]+)["']`)
	gradleTwoTexts   = regexp.MustCompile(`\b\w+\s*\(\s*["']([\pL\pN_]+(?:\.[\pL\pN_-]+)+)["']\s*,\s*["']([\pL\pN_][\pL\pN_.-]*)["']`)
	gradleKotlin     = regexp.MustCompile(`\bkotlin\s*\(\s*["']([\w-]+)["']`)
	gradleChain      = regexp.MustCompile(`\b[A-Za-z_]\w*((?:\s*\.\s*[A-Za-z_]\w*)+)`)
	gradleFind       = regexp.MustCompile(`\bfind(?:Library|Bundle)\s*\(\s*["']([^"'\n]+)["']`)
	gradleRootName   = regexp.MustCompile(`\brootProject\.name\s*=\s*["']([^"'\n]+)["']`)
	gradleExclude    = regexp.MustCompile(`\bexclude\s*(?:\([^()]*\)|[^\n(){}]*)`)
	gradleInclude    = regexp.MustCompile(`\bincludeBuild\s*\(?\s*["']([^"'\n]+)["']`)
	gradleOtherRef   = regexp.MustCompile(`\bproject\s*\([^()]*\)`)
	gradleCall       = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*[({]`)
	gradleURL        = regexp.MustCompile(`["']((?:https?|file):[^"'\s]*|[^"'\s]*/[^"'\s]*)["']`)
	gradleReposWord  = regexp.MustCompile(`\brepositories\b`)
)

// gradlePublic are the repositories that hold only libraries that everybody can get.
var gradlePublic = set{
	"https://repo.maven.apache.org/maven2": true, "https://repo1.maven.org/maven2": true, "https://maven.google.com": true,
	"https://dl.google.com/dl/android/maven2": true, "https://plugins.gradle.org/m2": true, "https://jitpack.io": true,
	"https://www.jitpack.io": true, "https://jcenter.bintray.com": true,
}

const (
	gradleLockHint = "turn dependency locking on for all configurations (dependencyLocking { lockAllConfigurations() } in every project), run Gradle with --write-locks for the task dependencies of every project, then run again"
	gradleHomeHint = "build the app with Gradle first, or name Gradle's home folder with --packages-dir"
)

var isGradleRoot = hasFile("settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts")

// skipGradleDir reports whether a folder below the root holds nothing of the app: build output,
// or a build of its own, whose libraries the app gets under its own lock files. A folder "build"
// without build files beside it is a package of the source.
func skipGradleDir(dir string) bool {
	name := filepath.Base(dir)
	return name == "build" && hasFile("*.gradle", "*.gradle.kts")(filepath.Dir(dir)) || name == "node_modules" || strings.HasPrefix(name, ".") || hasFile("settings.gradle", "settings.gradle.kts")(dir)
}

// readGradleScript blanks the comments and texts of a build file.
func readGradleScript(name string, src []byte) gradleFile {
	f := gradleFile{name: name, text: blankComments(src, strings.HasSuffix(name, ".kts") || strings.HasSuffix(name, ".kt"))}
	f.code = bytes.Clone(f.text)
	for i := 0; i < len(f.code); {
		if c := f.code[i]; c != '"' && c != '\'' {
			i++
			continue
		}
		end := stringEnd(f.code, i)
		for j := i; j < end; j++ {
			if f.code[j] != '\n' {
				f.code[j] = ' '
			}
		}
		i = end
	}
	return f
}

// braceEnd returns the place behind the bracket that closes the one at i.
func braceEnd(code []byte, i int) int {
	depth := 0
	for ; i < len(code); i++ {
		switch code[i] {
		case '{', '(':
			depth++
		case '}', ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(code)
}

// blocks returns the contents of every "word { }" in the file.
func (f gradleFile) blocks(word string) []gradleFile {
	var out []gradleFile
	re := regexp.MustCompile(`\b` + word + `\s*(?:\([^(){}]*\)\s*)?\{`)
	for at := 0; ; {
		m := re.FindIndex(f.code[at:])
		if m == nil {
			return out
		}
		open := at + m[1] - 1
		end := braceEnd(f.code, open)
		out = append(out, gradleFile{f.name, f.text[open:end], f.code[open:end]})
		at = end
	}
}

// without returns the file without the blocks of the given words.
func (f gradleFile) without(words ...string) gradleFile {
	out := gradleFile{f.name, bytes.Clone(f.text), bytes.Clone(f.code)}
	re := regexp.MustCompile(`\b(?:` + strings.Join(words, "|") + `)\s*\{`)
	for {
		m := re.FindIndex(out.code)
		if m == nil {
			return out
		}
		for i := m[0]; i < braceEnd(f.code, m[1]-1); i++ {
			if out.code[i] != '\n' {
				out.text[i], out.code[i] = ' ', ' '
			}
		}
	}
}

// modules returns the libraries that the file names, as "group:name".
func (f gradleFile) modules(catalog map[string][]string) set {
	out := set{}
	f.text = gradleExclude.ReplaceAll(f.text, nil)
	for _, re := range []*regexp.Regexp{gradleCoordinate, gradleMapStyle, gradleTwoTexts} {
		for _, m := range re.FindAllSubmatch(f.text, -1) {
			out.add(string(m[1]) + ":" + string(m[2]))
		}
	}
	for _, m := range gradleKotlin.FindAllSubmatch(f.text, -1) {
		out.add("org.jetbrains.kotlin:kotlin-" + string(m[1]))
	}
	for _, m := range gradleChain.FindAllSubmatch(f.code, -1) {
		alias := strings.TrimPrefix(strings.Join(strings.Fields(string(m[1])), ""), ".")
		for {
			out.add(catalog[alias]...)
			i := strings.LastIndex(alias, ".") // "libs.okio.get" ends with a call
			if i < 0 || catalog[alias] != nil {
				break
			}
			alias = alias[:i]
		}
	}
	for _, m := range gradleFind.FindAllSubmatch(f.text, -1) {
		alias := gradleAlias(string(m[1]))
		out.add(catalog[alias]...)
		out.add(catalog["bundles."+alias]...)
	}
	return out
}

// gradleAlias returns the form that an alias of a version catalog has in a build file.
func gradleAlias(name string) string { return strings.NewReplacer("-", ".", "_", ".").Replace(name) }

var (
	tomlTable  = regexp.MustCompile(`(?m)^\s*\[\s*([\w."-]+)\s*\]\s*$`)
	tomlLib    = regexp.MustCompile(`(?m)^\s*["']?([\w.-]+)["']?\s*=\s*(\{[^{}]*(?:\{[^{}]*\}[^{}]*)*\}|["'][^"'\n]*["'])`)
	tomlModule = regexp.MustCompile(`\bmodule\s*=\s*["']([^"':\n]+):([^"':\n]+)["']`)
	tomlGroup  = regexp.MustCompile(`\bgroup\s*=\s*["']([^"'\n]+)["']`)
	tomlName   = regexp.MustCompile(`\bname\s*=\s*["']([^"'\n]+)["']`)
	tomlShort  = regexp.MustCompile(`^["']([^"':\n]+):([^"':\n]+)(?::[^"'\n]*)?["']$`)
	tomlBundle = regexp.MustCompile(`(?m)^\s*["']?([\w.-]+)["']?\s*=\s*\[([^\]]*)\]`)
	tomlText   = regexp.MustCompile(`["']([^"'\n]+)["']`)
	tomlRemark = regexp.MustCompile(`(?m)(?:^|\s)#.*$`)
)

// readCatalog adds the libraries and bundles of a version catalog.
func readCatalog(data []byte, catalog map[string][]string) {
	text := string(tomlRemark.ReplaceAll(withoutBOM(data), nil))
	tables := map[string]string{}
	at := tomlTable.FindAllStringSubmatchIndex(text, -1)
	for i, m := range at {
		end := len(text)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		tables[text[m[2]:m[3]]] = text[m[1]:end]
	}
	for _, m := range tomlLib.FindAllStringSubmatch(tables["libraries"], -1) {
		c := tomlShort.FindStringSubmatch(m[2])
		if c == nil {
			c = tomlModule.FindStringSubmatch(m[2])
		}
		if g, n := tomlGroup.FindStringSubmatch(m[2]), tomlName.FindStringSubmatch(m[2]); c == nil && g != nil && n != nil {
			c = []string{"", g[1], n[1]}
		}
		if c != nil {
			alias := gradleAlias(m[1])
			catalog[alias] = append(catalog[alias], c[1]+":"+c[2])
		}
	}
	for _, m := range tomlBundle.FindAllStringSubmatch(tables["bundles"], -1) {
		alias := "bundles." + gradleAlias(m[1])
		for _, item := range tomlText.FindAllStringSubmatch(m[2], -1) {
			catalog[alias] = append(catalog[alias], catalog[gradleAlias(item[1])]...)
		}
	}
}

// loadGradleFiles reads the build files and the version catalogs. The plugins of the build, in
// buildSrc and in the builds that the settings include, can also name libraries and repositories
// for the app. Any other build below the root is none of this one.
func (p *gradleProject) loadGradleFiles(dir string) error {
	p.catalog = map[string][]string{}
	plugins := []string{"buildSrc"}
	for _, name := range []string{"settings.gradle", "settings.gradle.kts"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for _, m := range gradleInclude.FindAllSubmatch(readGradleScript(name, data).text, -1) {
			plugins = append(plugins, filepath.ToSlash(filepath.Clean(filepath.FromSlash(string(m[1])))))
		}
	}
	return filepath.WalkDir(dir, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		name, rel := e.Name(), filepath.ToSlash(rel)
		plugin := slices.ContainsFunc(plugins, func(p string) bool { return rel == p || strings.HasPrefix(rel, p+"/") })
		if e.IsDir() {
			if file != dir && skipGradleDir(file) && (!plugin || name == "build" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		script := strings.HasSuffix(name, ".gradle") || strings.HasSuffix(name, ".gradle.kts")
		if plugin { // its own build files are about the plugins themselves
			script = script && !strings.HasPrefix(name, "build.gradle") && !strings.HasPrefix(name, "settings.gradle") ||
				slices.Contains([]string{".kt", ".java", ".groovy"}, filepath.Ext(name))
		}
		toml := strings.HasSuffix(name, ".versions.toml")
		if !script && !toml {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if toml {
			readCatalog(data, p.catalog)
			return nil
		}
		f := readGradleScript(file, withoutBOM(data))
		if !plugin && !strings.HasPrefix(name, "settings.") && gradleMultiplatform(f) {
			return fmt.Errorf("%s is a Kotlin Multiplatform module; those are not supported", file)
		}
		if m := gradleRootName.FindSubmatch(f.text); m != nil && filepath.Dir(file) == filepath.Clean(dir) {
			p.name = string(m[1])
		}
		p.build = append(p.build, f)
		return nil
	})
}

var gradleMulti = regexp.MustCompile(`\bkotlin\s*\(\s*["']multiplatform["']\s*\)|["'](?:org\.jetbrains\.kotlin\.|kotlin-)multiplatform["']|\balias\s*\(?\s*[\w.]*(?i:multiplatform)[\w.]*`)

// gradleMultiplatform reports whether the file applies the plugin for Kotlin Multiplatform. Such
// a module has configurations for every platform, with names that are not read here.
func gradleMultiplatform(f gradleFile) bool {
	for _, m := range gradleMulti.FindAllIndex(f.text, -1) {
		rest := f.text[m[1]:lineEnd(f.text, m[1])]
		if !bytes.Contains(rest, []byte("apply false")) && !bytes.Contains(rest, []byte("apply(false)")) {
			return true
		}
	}
	return false
}

// gradleLocks returns the lines of the lock files of the project in dir, by configuration when
// the older layout has one file for each, and whether there is a lock file.
func gradleLocks(dir string) (files map[string]string, found bool, err error) {
	single := filepath.Join(dir, "gradle.lockfile")
	if _, err := os.Stat(single); err == nil {
		return map[string]string{single: ""}, true, nil // a newer Gradle ignores the folder
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	folder := filepath.Join(dir, "gradle", "dependency-locks")
	entries, err := os.ReadDir(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	files = map[string]string{}
	for _, e := range entries {
		// "buildscript-classpath" is about the plugins of the build.
		if config, ok := strings.CutSuffix(e.Name(), ".lockfile"); ok && !strings.HasPrefix(config, "buildscript-") && !strings.HasPrefix(config, "settings-") {
			files[filepath.Join(folder, e.Name())] = config
		}
	}
	return files, len(files) > 0, err
}

func loadGradle(dir, packages string) (*gradleProject, error) {
	p := &gradleProject{}
	if err := p.loadGradleFiles(dir); err != nil {
		return nil, err
	}
	folderRepos := p.readRepositories()
	named := set{}
	for _, f := range p.build {
		named.add(f.without("buildscript", "pluginManagement", "constraints", "resolutionStrategy", "publishing").modules(p.catalog).sorted()...)
	}
	if err := p.findCache(packages); err != nil {
		return nil, err
	}
	all := map[string]*gradleLib{} // by module and version
	keep := map[*gradleLib]bool{}
	found, missing := false, ""
	err := filepath.WalkDir(dir, func(folder string, e fs.DirEntry, err error) error {
		if err != nil || !e.IsDir() {
			return err
		}
		if folder != dir && skipGradleDir(folder) {
			return filepath.SkipDir
		}
		files, ok, err := gradleLocks(folder)
		if err != nil {
			return err
		}
		if !ok {
			return p.needsGradleLock(folder)
		}
		found = true
		inProject := map[string][]*gradleLib{}
		for _, file := range sortedKeys(files) {
			if err := readGradleLock(file, files[file], all, inProject); err != nil {
				return err
			}
		}
		for _, module := range sortedKeys(inProject) {
			for _, l := range inProject[module] {
				l.named = named[module]
				if l.needNames == nil {
					if l.needNames, l.described, err = p.needsOf(l); err != nil {
						return err
					}
				}
				if !l.described && missing == "" && (l.named || inGradleApp(l)) {
					missing = l.module + ":" + l.version
				}
				for _, need := range l.needNames.sorted() {
					for _, q := range inProject[need] {
						if q != l && l.meets(q) && !slices.Contains(l.needs, q) {
							l.needs = append(l.needs, q)
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("no gradle.lockfile under %s: %s", dir, gradleLockHint)
	}
	// Without its description the needs of a library are not known. Gradle never puts those from
	// a folder repository into its cache; what such a library needs then counts for itself.
	if missing != "" && !folderRepos {
		return nil, fmt.Errorf("%s is not in Gradle's cache: %s", missing, gradleHomeHint)
	}
	var queue []*gradleLib
	for _, key := range sortedKeys(all) {
		if l := all[key]; l.named && l.meets(l) || inGradleApp(l) {
			queue = append(queue, l)
		}
	}
	for ; len(queue) > 0; queue = queue[1:] {
		if l := queue[0]; !keep[l] {
			keep[l] = true
			queue = append(queue, l.needs...)
		}
	}
	for _, key := range sortedKeys(all) {
		if keep[all[key]] {
			p.libs = append(p.libs, all[key])
		}
	}
	p.findRoots()
	return p, nil
}

// meets reports whether both are locked for the same configuration, other than those for the
// inner tools of a plugin. One configuration never has two versions of a library.
func (l *gradleLib) meets(q *gradleLib) bool {
	for config := range l.configs {
		if q.configs[config] && !gradleToolStart.MatchString(config) {
			return true
		}
	}
	return false
}

// inGradleApp reports whether the library is locked for the app itself, not only for a plugin.
func inGradleApp(l *gradleLib) bool {
	for config := range l.configs {
		if gradleAppConfig.MatchString(config) && !gradleToolStart.MatchString(config) {
			return true
		}
	}
	return false
}

// readGradleLock adds the libraries of one lock file. config is set when the file is about one
// configuration.
func readGradleLock(file, config string, all map[string]*gradleLib, inProject map[string][]*gradleLib) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	for i, line := range strings.Split(string(withoutBOM(data)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || config == "" && strings.HasPrefix(line, "empty=") {
			continue
		}
		m := gradleLockLine.FindStringSubmatch(line)
		if m == nil || (config == "") == (m[4] == "") || !gradleName.MatchString(m[1]) || !gradleName.MatchString(m[2]) || !gradleName.MatchString(m[3]) {
			return fmt.Errorf("%s line %d: not in a form that Gradle writes", file, i+1)
		}
		module := m[1] + ":" + m[2]
		l := all[module+"\x00"+m[3]]
		if l == nil {
			l = &gradleLib{module: module, version: m[3], configs: set{}, filesIn: set{}}
			all[module+"\x00"+m[3]] = l
		}
		if !slices.Contains(inProject[module], l) {
			inProject[module] = append(inProject[module], l)
		}
		configs := []string{config}
		if config == "" {
			configs = strings.Split(m[4], ",")
		}
		for _, c := range configs {
			l.configs.add(strings.TrimSpace(c))
		}
	}
	return nil
}

// needsGradleLock returns an error when the project in folder names libraries and has no lock
// file: they would be missing without a word.
func (p *gradleProject) needsGradleLock(folder string) error {
	for _, f := range p.build {
		if filepath.Dir(f.name) != filepath.Clean(folder) || !strings.HasPrefix(filepath.Base(f.name), "build.gradle") {
			continue
		}
		// What a file says about all projects or about the build itself is not about this one.
		for _, block := range f.without("buildscript", "allprojects", "subprojects", "constraints", "resolutionStrategy").blocks("dependencies") {
			block.text = gradleOtherRef.ReplaceAll(block.text, nil)
			if len(block.modules(p.catalog)) > 0 {
				return fmt.Errorf("%s names libraries, and there is no gradle.lockfile next to it: %s", f.name, gradleLockHint)
			}
		}
	}
	return nil
}

// findRoots sets the libraries that the project asks for: those that a build file names, and
// those that nothing else in the lock files explains. So every library can be reached from a root,
// and one whose needs are not known hides nothing.
func (p *gradleProject) findRoots() {
	needed := map[*gradleLib]bool{}
	for _, l := range p.libs {
		for _, q := range l.needs {
			needed[q] = true
		}
	}
	for _, l := range p.libs {
		if l.named || !needed[l] {
			p.roots = append(p.roots, l)
		}
	}
	for _, l := range p.libs { // left over are circles
		if !reachGradle(p.roots, func(*gradleLib) bool { return false })[l] {
			p.roots = append(p.roots, l)
		}
	}
}

// reachGradle returns everything that start leads to. It does not enter libraries for which
// closed is true.
func reachGradle(start []*gradleLib, closed func(*gradleLib) bool) map[*gradleLib]bool {
	seen := map[*gradleLib]bool{}
	for queue := slices.Clone(start); len(queue) > 0; queue = queue[1:] {
		if l := queue[0]; !seen[l] && !closed(l) {
			seen[l] = true
			queue = append(queue, l.needs...)
		}
	}
	return seen
}

// findCache sets the folders that hold the libraries. Their names have a number that a later
// Gradle can change.
func (p *gradleProject) findCache(home string) (err error) {
	if home == "" {
		home = os.Getenv("GRADLE_USER_HOME")
	}
	if home == "" {
		if home, err = os.UserHomeDir(); err != nil {
			return err
		}
		home = filepath.Join(home, ".gradle")
	}
	modules, err := os.ReadDir(filepath.Join(home, "caches"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, m := range modules {
		if !strings.HasPrefix(m.Name(), "modules-") {
			continue
		}
		files, err := os.ReadDir(filepath.Join(home, "caches", m.Name()))
		if err != nil {
			return err
		}
		for _, f := range files {
			if strings.HasPrefix(f.Name(), "files-") && f.IsDir() {
				p.cache = append(p.cache, filepath.Join(home, "caches", m.Name(), f.Name()))
			}
		}
	}
	return nil
}

// cached returns the files of a library in the cache, by name.
func (p *gradleProject) cached(module, version string) (map[string]string, error) {
	group, name, _ := strings.Cut(module, ":")
	files := map[string]string{}
	for _, cache := range p.cache {
		dir := filepath.Join(cache, group, name, version)
		sums, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, sum := range sums {
			if !sum.IsDir() {
				continue
			}
			entries, err := os.ReadDir(filepath.Join(dir, sum.Name()))
			if err != nil {
				return nil, err
			}
			for _, e := range entries {
				files[e.Name()] = filepath.Join(dir, sum.Name(), e.Name())
			}
		}
	}
	return files, nil
}

// needsOf returns the modules that a library needs, and false when the cache has no description
// of it.
func (p *gradleProject) needsOf(l *gradleLib) (set, bool, error) {
	_, name, _ := strings.Cut(l.module, ":")
	files, err := p.cached(l.module, l.version)
	if err != nil {
		return nil, false, err
	}
	base := name + "-" + l.version
	if file := files[base+".module"]; file != "" {
		needs, err := l.moduleNeeds(file)
		return needs, err == nil, err
	}
	pom, err := p.readPom(l.module, l.version, 0)
	if pom == nil || err != nil {
		return set{}, false, err
	}
	l.platform = strings.TrimSpace(pom.Packaging) == "pom"
	return pom.needs(), true, nil
}

// moduleNeeds reads Gradle's own description of a library.
func (l *gradleLib) moduleNeeds(file string) (set, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	type target struct{ Group, Module string }
	var module struct {
		Variants []struct {
			Attributes   map[string]any
			Dependencies []target
			AvailableAt  *target `json:"available-at"`
		}
	}
	if err := json.Unmarshal(withoutBOM(data), &module); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	needs := set{}
	for _, v := range module.Variants {
		if kind, _ := v.Attributes["org.gradle.category"].(string); strings.HasSuffix(kind, "platform") {
			l.platform = true
		}
		if v.AvailableAt != nil {
			l.filesIn.add(v.AvailableAt.Group + ":" + v.AvailableAt.Module)
			v.Dependencies = append(v.Dependencies, *v.AvailableAt)
		}
		for _, d := range v.Dependencies {
			needs.add(d.Group + ":" + d.Module)
		}
	}
	return needs, nil
}

// mavenPom is the part of a .pom file that matters here.
type mavenPom struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
	Packaging  string `xml:"packaging"`
	Licenses   []struct {
		Name string `xml:"name"`
		URL  string `xml:"url"`
	} `xml:"licenses>license"`
	SCM struct {
		URL        string `xml:"url"`
		Connection string `xml:"connection"`
	} `xml:"scm"`
	Parent struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Version    string `xml:"version"`
	} `xml:"parent"`
	Dependencies []struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Scope      string `xml:"scope"`
		Optional   string `xml:"optional"`
	} `xml:"dependencies>dependency"`

	parent *mavenPom // nil when there is none or it is not in the cache
}

// readPom returns nil when the cache has no such file.
func (p *gradleProject) readPom(module, version string, depth int) (*mavenPom, error) {
	files, err := p.cached(module, version)
	if err != nil {
		return nil, err
	}
	_, name, _ := strings.Cut(module, ":")
	file := files[name+"-"+version+".pom"]
	if file == "" { // the name of a snapshot has a time instead
		for _, n := range sortedKeys(files) {
			if strings.HasSuffix(n, ".pom") {
				file = files[n]
			}
		}
	}
	if file == "" {
		return nil, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	pom := new(mavenPom)
	if err := unmarshalXML(data, pom); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if up := pom.Parent; depth < 20 && gradleName.MatchString(up.GroupID) && gradleName.MatchString(up.ArtifactID) && gradleName.MatchString(up.Version) {
		if pom.parent, err = p.readPom(up.GroupID+":"+up.ArtifactID, up.Version, depth+1); err != nil {
			return nil, err
		}
	}
	return pom, nil
}

func (m *mavenPom) group() string {
	if m.GroupID != "" {
		return m.GroupID
	}
	return m.Parent.GroupID
}

// needs returns what the library needs to be compiled with and to run, also by its parents.
func (m *mavenPom) needs() set {
	needs := set{}
	for at := m; at != nil; at = at.parent {
		for _, d := range at.Dependencies {
			if s := strings.TrimSpace(d.Scope); s != "" && s != "compile" && s != "runtime" || strings.TrimSpace(d.Optional) == "true" {
				continue
			}
			group := strings.TrimSpace(d.GroupID)
			switch group {
			case "${project.groupId}", "${pom.groupId}", "${groupId}":
				group = m.group()
			case "${project.parent.groupId}":
				group = m.Parent.GroupID
			}
			needs.add(group + ":" + strings.TrimSpace(d.ArtifactID))
		}
	}
	return needs
}

// unmarshalXML also takes files that are not in UTF-8 or have entities of HTML, as old
// descriptions do.
func unmarshalXML(data []byte, v any) error {
	if data = withoutBOM(data); !utf8.Valid(data) { // read it as Latin 1
		var out []byte
		for _, b := range data {
			out = utf8.AppendRune(out, rune(b))
		}
		data = out
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	return dec.Decode(v)
}

// readRepositories sets the origin: public when every repository of the build files is one that
// everybody can read, otherwise unknown, because a lock file does not say where a library came
// from. It returns whether a library can come from a folder.
func (p *gradleProject) readRepositories() (folder bool) {
	known, seen := true, false
	for _, f := range p.build {
		f = f.without("pluginManagement", "buildscript", "publishing")
		blocks := f.blocks("repositories")
		if len(blocks) != len(gradleReposWord.FindAll(f.code, -1)) {
			known = false // "repositories.maven(...)", or another form that is not read here
		}
		if bytes.Contains(f.code, []byte("mavenLocal")) || bytes.Contains(f.code, []byte("flatDir")) {
			folder = true
		}
		for _, b := range blocks {
			seen = true
			for i := 1; i < len(b.code); { // behind the bracket
				m := gradleCall.FindSubmatchIndex(b.code[i:])
				if m == nil {
					break
				}
				name, start := string(b.code[i+m[2]:i+m[3]]), i+m[1]-1
				end := braceEnd(b.code, start)
				if b.code[start] == '(' { // a block with settings can follow
					if rest := bytes.TrimLeft(b.code[end:], " \t"); len(rest) > 0 && rest[0] == '{' {
						end = braceEnd(b.code, len(b.code)-len(rest))
					}
				}
				switch name {
				case "google", "mavenCentral", "gradlePluginPortal", "jcenter", "filter":
				case "exclusiveContent", "forRepository", "forRepositories":
					end = start + 1 // the repository is inside
				case "maven":
					addresses := gradleURL.FindAllSubmatch(b.text[start:end], -1)
					for _, a := range addresses {
						address := string(a[1])
						known = known && gradlePublic[strings.TrimSuffix(address, "/")]
						folder = folder || !strings.HasPrefix(address, "http")
					}
					known = known && len(addresses) > 0
				default:
					known = false
				}
				i = end
			}
		}
	}
	if known && seen {
		p.origin = public
	}
	return folder
}

// guardGradle is the dependency guard for Gradle.
func guardGradle(dir, packages string, kept []Kept) (unlisted, keptUnused []string, err error) {
	p, err := loadGradle(dir, packages)
	if err != nil {
		return nil, nil, err
	}
	present, allowed, unused, reached := set{}, set{}, set{}, set{}
	for _, l := range p.libs {
		present.add(l.module)
	}
	for _, k := range kept {
		allowed.add(k.Module)
		if !present[k.Module] {
			unused.add(k.Module)
		}
	}
	for l := range reachGradle(p.roots, func(l *gradleLib) bool { return allowed[l.module] }) {
		reached.add(l.module)
	}
	return reached.sorted(), unused.sorted(), nil
}

func originGradle(dir, packages string) (func(module string) origin, error) {
	p, err := loadGradle(dir, packages)
	if err != nil {
		return nil, err
	}
	present := set{}
	for _, l := range p.libs {
		present.add(l.module)
	}
	return func(module string) origin {
		if present[module] {
			return p.origin
		}
		return unknownOrigin
	}, nil
}
