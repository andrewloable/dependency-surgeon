package main

import (
	"archive/zip"
	"bytes"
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

// maxZipEntry is the most that is read of one file in an archive.
const maxZipEntry = 64 << 20

// readZipEntry unpacks one file of an archive in memory. The size that an archive claims can be
// wrong, so what comes out is counted too.
func readZipEntry(f *zip.File) ([]byte, error) {
	tooLarge := fmt.Errorf("%s is larger than %d MiB", f.Name, maxZipEntry>>20)
	if f.UncompressedSize64 > maxZipEntry {
		return nil, tooLarge
	}
	r, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name, err)
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxZipEntry+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name, err)
	}
	if len(data) > maxZipEntry {
		return nil, tooLarge
	}
	return data, nil
}

// gradleContent is what the files of a library say about it.
type gradleContent struct {
	dir       string // empty when it is not in the cache
	artifact  bool   // a .jar or .aar is there
	source    bool   // the sources are there
	lines     int
	packages  set // of its classes
	resources set
	flags     set
	files     set // the license files in it
	notices   set
	guesses   set // the licenses of these files
	headers   set
}

// classFlags finds names in the constants of a compiled class. They are there in plain text,
// whatever version of Java the class is for. The sources are seldom in the cache.
var classFlags = map[string]*regexp.Regexp{
	"reflect":     regexp.MustCompile(`java/lang/reflect/(?:Method|Field|Constructor|Proxy|InvocationHandler)|kotlin/reflect/(?:full|jvm)/|\x00\x07forName`),
	"net":         regexp.MustCompile(`java/net/(?:URL\b|URLConnection|Http|(?:Server|Datagram|Multicast)?Socket|InetAddress|http/)|javax/net/|java/nio/channels/\w*(?:Socket|Datagram)|android/net/(?:http/|LocalSocket)|android/webkit/`),
	"exec":        regexp.MustCompile(`java/lang/(?:ProcessBuilder|Process\b)`),
	"fs":          regexp.MustCompile(`java/io/(?:File\b|File(?:In|Out)putStream|FileReader|FileWriter|RandomAccessFile)|java/nio/file/Files|kotlin/io/FilesKt`),
	"jni":         regexp.MustCompile(`\x00\x0bloadLibrary`),
	"dex_loading": regexp.MustCompile(`dalvik/system/\w*(?:ClassLoader|DexFile)|java/net/URLClassLoader`),
}

var (
	manifestAdds   = regexp.MustCompile(`<(?:uses-permission[\w-]*|permission|activity(?:-alias)?|service|receiver|provider)\b`)
	manifestStarts = regexp.MustCompile(`<provider\b`)
	nativeEntry    = regexp.MustCompile(`(?i)\.(?:so|dll|dylib|jnilib)$`)
)

// readArchive adds what a .jar or .aar has. An .aar has its classes in a .jar of its own.
func (c *gradleContent) readArchive(r *zip.Reader, inner bool) error {
	for _, f := range r.File {
		name := f.Name
		if strings.HasSuffix(name, "/") {
			continue
		}
		base := path.Base(name)
		read := func(use func(data []byte)) error {
			data, err := readZipEntry(f)
			if err == nil {
				use(data)
			}
			return err
		}
		var err error
		switch {
		case strings.HasSuffix(name, ".class"):
			if m := strings.TrimPrefix(name, "META-INF/versions/"); m != name { // for a later Java
				_, name, _ = strings.Cut(m, "/")
			}
			if base == "module-info.class" {
				continue
			}
			if dir := path.Dir(name); dir != "." && base != "package-info.class" && !strings.HasPrefix(name, "META-INF/") {
				c.packages.add(strings.ReplaceAll(dir, "/", "."))
			}
			err = read(func(data []byte) {
				for flag, re := range classFlags {
					if !c.flags[flag] && re.Match(data) {
						c.flags.add(flag)
					}
				}
			})
		case !inner && (name == "classes.jar" || strings.HasPrefix(name, "libs/") && strings.HasSuffix(name, ".jar")):
			var in *zip.Reader
			var inErr error
			err = read(func(data []byte) { in, inErr = zip.NewReader(bytes.NewReader(data), int64(len(data))) })
			if err == nil && inErr != nil {
				err = fmt.Errorf("%s: %w", name, inErr)
			}
			if err == nil {
				err = c.readArchive(in, true)
			}
		case nativeEntry.MatchString(name):
			c.flags.add("native")
		case !inner && name == "AndroidManifest.xml":
			err = read(func(data []byte) {
				data = xmlComment.ReplaceAll(data, nil)
				if manifestAdds.Match(data) {
					c.flags.add("manifest")
				}
				if manifestStarts.Match(data) {
					c.flags.add("initializer")
				}
			})
		case name == "META-INF/services/javax.annotation.processing.Processor", strings.HasPrefix(name, "META-INF/services/") && strings.HasSuffix(name, "SymbolProcessorProvider"):
			c.flags.add("annotation_processor")
		case strings.HasPrefix(name, "META-INF/services/"):
			c.flags.add("service_loader")
		case strings.HasPrefix(name, "META-INF/proguard/"), strings.HasPrefix(name, "META-INF/com.android.tools/"),
			!inner && name == "proguard.txt" && f.UncompressedSize64 > 0:
			c.flags.add("proguard_rules")
		case !inner && resourceFolder.MatchString(name):
			c.flags.add("resources")
			if strings.HasPrefix(name, "res/values") {
				err = read(func(data []byte) { c.resources.add(resourcesIn(name, data)...) })
			} else {
				c.resources.add(resourcesIn(name, nil)...)
			}
		case !inner && strings.HasPrefix(name, "assets/"):
			c.flags.add("resources")
		case path.Dir(name) == "META-INF" || path.Dir(name) == ".":
			err = c.readLicenseEntry(f)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *gradleContent) readLicenseEntry(f *zip.File) error {
	name := strings.ToUpper(path.Base(f.Name))
	if strings.HasPrefix(name, "NOTICE") {
		c.notices.add(f.Name)
		return nil
	}
	for _, prefix := range []string{"LICENSE", "LICENCE", "COPYING", "UNLICENSE"} {
		if strings.HasPrefix(name, prefix) {
			data, err := readZipEntry(f)
			if err != nil {
				return err
			}
			c.files.add(f.Name)
			c.guesses.add(guessSPDX(string(data)))
			return nil
		}
	}
	return nil
}

// readSources counts the lines of a -sources.jar.
func (c *gradleContent) readSources(r *zip.Reader) error {
	for _, f := range r.File {
		if ext := path.Ext(f.Name); ext != ".java" && ext != ".kt" {
			continue
		}
		src, err := readZipEntry(f)
		if err != nil {
			return err
		}
		c.source = true
		c.lines += countLines(src)
		if id := headerSPDX(src); id != "" {
			c.headers.add(id)
		}
	}
	return nil
}

// content reads the files of a library in the cache.
func (p *gradleProject) content(l *gradleLib) (*gradleContent, error) {
	c := &gradleContent{packages: set{}, resources: set{}, flags: set{}, files: set{}, notices: set{}, guesses: set{}, headers: set{}}
	files, err := p.cached(l.module, l.version)
	if err != nil {
		return nil, err
	}
	for _, name := range sortedKeys(files) {
		if c.dir == "" {
			c.dir = filepath.Dir(filepath.Dir(files[name]))
		}
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		if ext != ".jar" && ext != ".aar" || strings.HasSuffix(stem, "-javadoc") {
			continue
		}
		r, err := zip.OpenReader(files[name])
		if err == nil {
			if strings.HasSuffix(stem, "-sources") {
				err = c.readSources(&r.Reader)
			} else {
				c.artifact = true
				err = c.readArchive(&r.Reader, ext == ".jar")
			}
			r.Close()
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", files[name], err)
		}
	}
	return c, nil
}

// pomLicenses finds the usual licenses in a name or an address. Others are unknown.
var pomLicenses = []struct {
	spdx string
	re   *regexp.Regexp
}{
	{"Apache-2.0", regexp.MustCompile(`\b(?:apache|asl)\b.*\b(?:v(?:ersion)?[ .]?)?2(?:\.0)?\b`)},
	{"MIT", regexp.MustCompile(`^(?:the )?mit(?: licen[sc]e)?(?: \(mit\))?$|/licenses/mit(?:-license)?(?:\.\w+)?/?$`)},
	{"BSD-2-Clause", regexp.MustCompile(`bsd[- ]2[- ]clause|2[- ]clause bsd|simplified bsd`)},
	{"BSD-3-Clause", regexp.MustCompile(`bsd[- ]3[- ]clause|3[- ]clause bsd|(?:new|revised|modified) bsd`)},
	{"EPL-1.0", regexp.MustCompile(`(?:eclipse public licen[sc]e|\bepl\b).*\b(?:v)?1(?:\.0)?\b|/epl-v10`)},
	{"EPL-2.0", regexp.MustCompile(`(?:eclipse public licen[sc]e|\bepl\b).*\b(?:v)?2(?:\.0)?\b|/epl-v20|/epl-2\.0`)},
	{"AGPL-3.0", regexp.MustCompile(`affero|\bagpl`)},
	{"LGPL-2.1", regexp.MustCompile(`(?:lesser general public|\blgpl).*2\.1`)},
	{"LGPL-3.0", regexp.MustCompile(`(?:lesser general public|\blgpl).*3`)},
	{"GPL-2.0", regexp.MustCompile(`(?:gnu general public|\bgpl).*2`)},
	{"GPL-3.0", regexp.MustCompile(`(?:gnu general public|\bgpl).*3`)},
}

// licenseField returns the license that a description names, itself or in the next parent that
// names one: "" for none, "unknown", or "multiple" when it names several. A description does not
// say whether one may choose between them.
func (m *mavenPom) licenseField() string {
	for ; m != nil && len(m.Licenses) == 0; m = m.parent {
	}
	if m == nil {
		return ""
	}
	found := set{}
	for _, l := range m.Licenses {
		one := set{}
		for _, text := range []string{l.Name, l.URL} {
			text = strings.ToLower(strings.Join(strings.Fields(text), " "))
			extra := strings.Contains(text, "commons clause") || strings.Contains(text, " with ") && !strings.Contains(text, "gpl") && !strings.Contains(text, "gnu")
			for _, known := range pomLicenses {
				if known.re.MatchString(text) && !extra {
					one.add(known.spdx)
				}
			}
			if extra {
				one.add("unknown")
			}
		}
		if len(one) == 0 {
			one.add("unknown")
		}
		found.add(one.sorted()...)
	}
	if len(found) > 1 {
		return "multiple"
	}
	return found.sorted()[0]
}

// license joins what the description and the files in the archive say.
func (c *gradleContent) license(pom *mavenPom) License {
	l := License{Files: c.files.sorted(), NoticeFiles: c.notices.sorted(), SPDX: "none", HeaderSPDX: c.headers.sorted()}
	guesses := c.guesses.sorted()
	switch {
	case len(guesses) == 1:
		l.SPDX = guesses[0]
	case len(guesses) > 1:
		l.SPDX = "multiple"
	case pom == nil && !c.artifact:
		l.SPDX = "unknown"
	}
	l.Category = licenseCategory(l.SPDX)
	if field := pom.licenseField(); field != "" {
		l = withLicenseField(l, guesses, field)
	}
	return l
}

var (
	gradleCompile   = regexp.MustCompile(`(?i)compileClasspath$`)
	gradleProcessor = regexp.MustCompile(`(?i)annotationProcessor|^kapt|^ksp|ProcessorClasspath$`)
	gradleTest      = regexp.MustCompile(`(?:^t|T)est(?:[^a-z]|$)`)
)

// anyConfig reports whether the library is locked for a configuration of the app that re matches.
func (l *gradleLib) anyConfig(re *regexp.Regexp) bool {
	for config := range l.configs {
		if re.MatchString(config) && !gradleToolStart.MatchString(config) {
			return true
		}
	}
	return false
}

// testOnly reports whether the library is for the tests alone. The configurations of plugins
// say nothing about that, unless there are no others.
func (l *gradleLib) testOnly() bool {
	app := inGradleApp(l)
	for config := range l.configs {
		if app && (!gradleAppConfig.MatchString(config) || gradleToolStart.MatchString(config)) {
			continue
		}
		if !gradleTest.MatchString(config) {
			return false
		}
	}
	return true
}

// buildOnly reports whether only the code generators need the library.
func (l *gradleLib) buildOnly() bool {
	if !inGradleApp(l) {
		return false
	}
	for config := range l.configs {
		if gradleAppConfig.MatchString(config) && !gradleToolStart.MatchString(config) && !gradleProcessor.MatchString(config) {
			return false
		}
	}
	return true
}

// startsItself reports whether Android or Java can run code of the library that nobody calls.
func (c *gradleContent) startsItself() bool {
	return c.flags["manifest"] || c.flags["initializer"] || c.flags["service_loader"]
}

// usedUnseen reports whether the app can use a library that it names without a word in its
// source: a processor, something that is there only at run time, or a list of versions. The same goes for one that cannot be looked into. A
// library that is taken for unused by mistake compiles without it and fails when it runs.
func (l *gradleLib) usedUnseen(c *gradleContent) bool {
	return l.named && (l.anyConfig(gradleProcessor) || !l.anyConfig(gradleCompile) ||
		len(c.packages) == 0 && (len(l.needs) == 0 || c.flags["resources"] || c.flags["native"]))
}

// loadGradleNames reads the files of the app, and returns the libraries in them that were added
// by hand.
func loadGradleNames(dir string, build []gradleFile) (*jvmNames, []string, error) {
	n := &jvmNames{chains: set{}, packages: set{}, resources: set{}, defined: set{}}
	for _, f := range build { // such as the class that runs the tests
		for _, c := range jvmClassName.FindAll(gradleCoordinate.ReplaceAll(f.text, nil), -1) {
			n.chains.add(string(c))
		}
	}
	var byHand []string
	err := filepath.WalkDir(dir, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if file != dir && skipGradleDir(file) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		ext := path.Ext(rel)
		if (ext == ".jar" || ext == ".aar") && path.Base(rel) != "gradle-wrapper.jar" {
			byHand = append(byHand, rel)
		}
		if resourceFolder.MatchString(rel) && ext != ".xml" {
			n.defined.add(resourcesIn(rel, nil)...)
		}
		code := ext == ".java" || ext == ".kt" || ext == ".groovy" || slices.Contains(jvmSettings, ext)
		if !code && !strings.Contains(rel, "META-INF/services/") || !e.Type().IsRegular() {
			return nil
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		n.read(rel, withoutBOM(src))
		return nil
	})
	return n, byHand, err
}

// guessPackages returns the packages that a library that is not in the cache can have.
func guessPackages(module string) []string {
	group, name, _ := strings.Cut(module, ":")
	name, _, _ = strings.Cut(name, "-")
	return []string{group, group + "." + name, strings.TrimPrefix(group, "org.jetbrains.")}
}

// standsFor returns the libraries that a library without classes is there for: the one that has
// its files, or else all that it needs. Nearly everything needs the library of Kotlin itself, so
// that one says nothing.
func (l *gradleLib) standsFor() []*gradleLib {
	var files, needs []*gradleLib
	for _, q := range l.needs {
		if l.filesIn[q.module] {
			files = append(files, q)
		}
		if !strings.HasPrefix(q.module, "org.jetbrains.kotlin:kotlin-stdlib") {
			needs = append(needs, q)
		}
	}
	if files != nil {
		return files
	}
	return needs
}

// pointer reports whether another library in the lock files has the files of this one.
func (l *gradleLib) pointer() bool {
	return slices.ContainsFunc(l.needs, func(q *gradleLib) bool { return l.filesIn[q.module] })
}

func scanGradle(dir, home string) (*ScanResult, error) {
	p, err := loadGradle(dir, home)
	if err != nil {
		return nil, err
	}
	names, byHand, err := loadGradleNames(dir, p.build)
	if err != nil {
		return nil, err
	}
	contents := map[*gradleLib]*gradleContent{}
	owners := map[string][]*gradleLib{} // by package
	for _, l := range p.libs {
		c, err := p.content(l)
		if err != nil {
			return nil, err
		}
		contents[l] = c
		if !c.artifact && !l.pointer() && !l.platform {
			c.flags.add("not_restored")
			c.packages.add(guessPackages(l.module)...)
		}
		for name := range c.packages {
			owners[name] = append(owners[name], l)
		}
	}
	packages, symbols := map[*gradleLib]set{}, map[*gradleLib]set{}
	for _, l := range p.libs {
		packages[l], symbols[l] = set{}, set{}
	}
	for name := range names.packages { // the classes of its own package need no import
		for _, l := range owners[name] {
			packages[l].add(name)
		}
	}
	for chain := range names.chains {
		// The longest name of a package in it counts.
		for name, rest := chain, "*"; name != ""; {
			if libs := owners[name]; libs != nil {
				for _, l := range libs {
					packages[l].add(name)
					symbols[l].add(name + "." + rest)
				}
				break
			}
			if names.packages[name] {
				break
			}
			i := strings.LastIndexByte(name, '.')
			if i < 0 {
				break
			}
			name, rest = name[:i], name[i+1:]
		}
	}
	// A library without classes stands for the ones it needs.
	var through func(l *gradleLib, seen map[*gradleLib]bool, visit func(*gradleLib))
	through = func(l *gradleLib, seen map[*gradleLib]bool, visit func(*gradleLib)) {
		if seen[l] {
			return
		}
		seen[l] = true
		visit(l)
		if len(contents[l].packages) == 0 {
			for _, q := range l.standsFor() {
				through(q, seen, visit)
			}
		}
	}
	var active []*gradleLib
	for _, l := range p.libs {
		c, used := contents[l], false
		for name := range c.resources {
			used = used || names.resources[name] && !names.defined[name]
		}
		through(l, map[*gradleLib]bool{}, func(q *gradleLib) {
			// An empty library can bring one that Android or Java starts by itself.
			used = used || len(packages[q]) > 0 || l.named && contents[q].startsItself()
		})
		if used || l.usedUnseen(c) || l.named && c.flags["not_restored"] {
			active = append(active, l)
		}
	}
	open := func(*gradleLib) bool { return false }
	used := reachGradle(active, open)
	reached := gradleModules(reachGradle(p.roots, open))
	res := &ScanResult{AppModule: p.name, Reachability: "none", UsageConfidence: "low", NotCovered: byHand, Dependencies: []*Dependency{}}
	for _, l := range p.libs {
		c := contents[l]
		pom, err := p.readPom(l.module, l.version, 0)
		if err != nil {
			return nil, err
		}
		d := &Dependency{
			Module: l.module, Version: l.version, Dir: c.dir, Direct: slices.Contains(p.roots, l), Used: used[l], TestOnly: l.testOnly(), BuildOnly: l.buildOnly(),
			LinesTotal: c.lines, LinesImported: c.lines, License: c.license(pom),
		}
		mentioned, syms := set{}, set{}
		through(l, map[*gradleLib]bool{}, func(q *gradleLib) {
			mentioned.add(packages[q].sorted()...)
			syms.add(symbols[q].sorted()...)
		})
		d.Packages, d.Symbols = mentioned.sorted(), syms.sorted()
		d.PackagesInBuild = d.Packages
		if l.platform && !c.artifact {
			c.flags.add("platform")
		}
		if c.artifact && !c.source && len(c.packages) > 0 {
			c.flags.add("binary_only")
		}
		for at := pom; at != nil && !c.source; at = at.parent {
			if strings.TrimSpace(at.SCM.URL+at.SCM.Connection) != "" {
				c.flags.add("source_available")
			}
		}
		d.Flags = c.flags.sorted()
		without, only := gradleModules(reachGradle(p.roots, func(q *gradleLib) bool { return q == l })), set{}
		for module := range reached {
			if module != l.module && !without[module] {
				only.add(module)
			}
		}
		d.OnlyNeededByThis = only.sorted()
		res.Dependencies = append(res.Dependencies, d)
	}
	return res, nil
}

func gradleModules(libs map[*gradleLib]bool) set {
	out := set{}
	for l := range libs {
		out.add(l.module)
	}
	return out
}
