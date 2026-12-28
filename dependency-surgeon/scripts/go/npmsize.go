package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// npmPackage is what is on disk of one installed package.
type npmPackage struct {
	dir   string
	files map[string][]byte // the source files, by path relative to dir with "/"
	other set               // flags that the names of the files give
	json  struct {
		Name     string            `json:"name"`
		Main     string            `json:"main"`
		Module   json.RawMessage   `json:"module"`
		Browser  json.RawMessage   `json:"browser"`
		Exports  json.RawMessage   `json:"exports"`
		Scripts  map[string]string `json:"scripts"`
		Bin      json.RawMessage   `json:"bin"`
		Gypfile  bool              `json:"gypfile"`
		License  json.RawMessage   `json:"license"`
		Licenses json.RawMessage   `json:"licenses"`
	}
}

// loadNpmPackage reads the package in dir, nil when it is not installed.
func loadNpmPackage(dir string) (*npmPackage, error) {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	p := &npmPackage{dir: dir, files: map[string][]byte{}, other: set{}}
	if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		// A field of an unexpected type stays empty; the others are still read.
		var odd *json.UnmarshalTypeError
		if err := json.Unmarshal(data, &p.json); err != nil && !errors.As(err, &odd) {
			return nil, errors.New(filepath.Join(dir, "package.json") + ": " + err.Error())
		}
	}
	inPackage := func(rel string) bool { return path.Base(rel) == "node_modules" }
	err := walkJS(dir, inPackage, func(rel string, src []byte) { p.files[rel] = src })
	if err != nil {
		return nil, err
	}
	types := false
	err = filepath.WalkDir(dir, func(file string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case e.IsDir() && file != dir && inPackage(e.Name()):
			return filepath.SkipDir
		case strings.HasSuffix(file, ".node") || e.Name() == "binding.gyp":
			p.other.add("native")
		case strings.HasSuffix(file, ".wasm"):
			p.other.add("wasm")
		case jsTypes.MatchString(file):
			types = true
		}
		return nil
	})
	if types && len(p.files) == 0 {
		p.other.add("types_only")
	}
	return p, err
}

// find returns the file that a path without an extension, or a folder, stands for.
func (p *npmPackage) find(name string) (string, bool) {
	name = path.Clean(name)
	if name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) {
		return "", false
	}
	for _, end := range []string{"", ".js", ".mjs", ".cjs", ".ts", ".json", "/index.js"} {
		if info, err := os.Stat(filepath.Join(p.dir, filepath.FromSlash(name+end))); err == nil && !info.IsDir() {
			return path.Clean(name + end), true
		}
	}
	return "", false
}

// entries returns the files that the package gives to who imports subpath, "" for the package
// itself: the first that applies, or with all set those for every kind of import.
func (p *npmPackage) entries(subpath string, all bool) ([]string, bool) {
	if len(p.json.Exports) == 0 || string(p.json.Exports) == "null" {
		names := []string{subpath}
		if subpath == "" {
			names = []string{p.json.Main}
			if p.json.Main == "" {
				names = []string{"index.js"}
			}
			for _, raw := range []json.RawMessage{p.json.Module, p.json.Browser} { // for bundlers
				var name string
				switch {
				case !all || len(raw) == 0 || string(raw) == "null" || string(raw) == "false":
				case json.Unmarshal(raw, &name) != nil:
					return nil, false // a list of replacements: any file can be in use
				case name != "":
					names = append(names, name)
				}
			}
		}
		var files []string
		for _, name := range names {
			file, ok := p.find(name)
			if !ok {
				return nil, false
			}
			files = append(files, file)
		}
		return files, true
	}
	var byPath map[string]json.RawMessage
	target := p.json.Exports
	key := "."
	if subpath != "" {
		key = "./" + subpath
	}
	if json.Unmarshal(target, &byPath) == nil && hasDotKey(byPath) {
		target = byPath[key]
	} else if key != "." {
		return nil, false
	}
	return p.targets(target, all)
}

// targets follows the conditions of one item of "exports".
func (p *npmPackage) targets(target json.RawMessage, all bool) ([]string, bool) {
	var file string
	if json.Unmarshal(target, &file) == nil && file != "" {
		file, ok := p.find(file)
		return []string{file}, ok
	}
	var conditions map[string]json.RawMessage
	if json.Unmarshal(target, &conditions) != nil {
		return nil, false
	}
	if !all {
		for _, c := range []string{"import", "require", "node", "default"} {
			if conditions[c] != nil {
				return p.targets(conditions[c], false)
			}
		}
		return nil, false
	}
	var files []string
	for _, c := range sortedKeys(conditions) {
		if c == "types" {
			continue
		}
		more, ok := p.targets(conditions[c], true)
		if !ok {
			return nil, false
		}
		files = append(files, more...)
	}
	return files, len(files) > 0
}

func hasDotKey(m map[string]json.RawMessage) bool {
	for k := range m {
		if strings.HasPrefix(k, ".") {
			return true
		}
	}
	return false
}

// reachable returns the source files that the given import specs lead to. It returns all of
// them when it cannot follow an import. all is that of entries.
func (p *npmPackage) reachable(specs []string, all bool) map[string][]byte {
	var queue []string
	for _, spec := range specs {
		_, subpath := packageOf(spec)
		files, ok := p.entries(subpath, all)
		if !ok {
			return p.files
		}
		queue = append(queue, files...)
	}
	reached := map[string][]byte{}
	for ; len(queue) > 0; queue = queue[1:] {
		file := queue[0]
		src, isSource := p.files[file]
		if _, done := reached[file]; done || !isSource {
			continue
		}
		reached[file] = src
		if dynamicImport(jsText(src)) {
			return p.files
		}
		for _, imp := range jsImports(src) {
			if !strings.HasPrefix(imp.Spec, ".") {
				// Names of its own that a package can give its files.
				if name, _ := packageOf(imp.Spec); strings.HasPrefix(imp.Spec, "#") || name != "" && name == p.json.Name {
					return p.files
				}
				continue
			}
			next, ok := p.find(path.Join(path.Dir(file), imp.Spec))
			if !ok {
				return p.files
			}
			queue = append(queue, next)
		}
	}
	return reached
}

var (
	jsLoad      = regexp.MustCompile(`\b(?:require|import)\s*\(`)
	jsLoadPlain = regexp.MustCompile(`^\s*` + jsString + `\s*[,)]`)
)

// dynamicImport reports whether src, without its comments, loads a module by a computed name.
func dynamicImport(src []byte) bool {
	for _, m := range jsLoad.FindAllIndex(src, -1) {
		plain := jsLoadPlain.FindSubmatch(src[m[1]:])
		if plain == nil || strings.Contains(string(plain[1]), "${") {
			return true
		}
	}
	return false
}

var jsFlagPatterns = map[string]*regexp.Regexp{
	"eval": regexp.MustCompile(`\beval\s*\(|\bFunction\s*\(`),
	"net":  regexp.MustCompile(`\bfetch\s*\(|\bXMLHttpRequest\b|\bWebSocket\b`),
	"env":  regexp.MustCompile(`\bprocess\s*\.\s*env\b`),
	"wasm": regexp.MustCompile(`\bWebAssembly\s*\.`),
}

var jsFlagImports = map[string]string{
	"vm": "eval", "http": "net", "https": "net", "http2": "net", "net": "net", "tls": "net", "dgram": "net",
	"dns": "net", "child_process": "exec", "fs": "fs",
}

// jsFileFlags returns the risk flags that show in one source file.
func jsFileFlags(name string, src []byte) []string {
	flags := set{}
	text := jsText(src)
	for flag, re := range jsFlagPatterns {
		if re.Match(text) {
			flags.add(flag)
		}
	}
	if dynamicImport(text) {
		flags.add("dynamic_require")
	}
	for _, imp := range jsImports(src) {
		module, _, _ := strings.Cut(strings.TrimPrefix(imp.Spec, "node:"), "/")
		if flag := jsFlagImports[module]; flag != "" {
			flags.add(flag)
		}
	}
	if strings.HasSuffix(name, ".min.js") || len(src) > 300*countLines(src) {
		flags.add("minified")
	}
	return flags.sorted()
}

// flags returns the risk flags that do not depend on the content of the source files.
func (p *npmPackage) flags(n *npmNode) set {
	flags := set{}
	flags.add(p.other.sorted()...)
	for _, name := range []string{"preinstall", "install", "postinstall"} {
		if n.entry.HasInstallScript || p.json.Scripts[name] != "" {
			flags.add("install_scripts")
		}
	}
	if p.json.Gypfile {
		flags.add("native")
	}
	if bin := string(p.json.Bin); bin != "" && bin != "null" {
		flags.add("bin")
	}
	if strings.HasPrefix(n.module, "@types/") {
		flags.add("types_only")
	}
	return flags
}

// licenseField returns the license that package.json names, "" when it names none.
func (p *npmPackage) licenseField() string {
	var ids []string
	for _, raw := range []json.RawMessage{p.json.License, p.json.Licenses} {
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) != nil {
			list = []json.RawMessage{raw}
		}
		for _, item := range list {
			var id string
			if json.Unmarshal(item, &id) != nil {
				var old struct {
					Type string `json:"type"`
				}
				_ = json.Unmarshal(item, &old) // anything else names no license
				id = old.Type
			}
			if id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			break
		}
	}
	return strings.Join(ids, " OR ")
}

// measure fills in the size, the flags and the license of d. byImport says that only the app's
// own imports lead to the package.
func (p *npmPackage) measure(d *Dependency, n *npmNode, byImport bool) error {
	for _, src := range p.files {
		d.LinesTotal += countLines(src)
	}
	reached, risky := p.files, p.files
	switch {
	case !d.Used:
		reached, risky = nil, nil
	case byImport:
		// The lines are those of one kind of import. The flags look at every kind, so that a
		// package cannot show harmless code to one and other code to another.
		reached, risky = p.reachable(d.Packages, false), p.reachable(d.Packages, true)
	}
	flags, headers := p.flags(n), set{}
	for _, src := range reached {
		d.LinesImported += countLines(src)
	}
	for name, src := range risky {
		flags.add(jsFileFlags(name, src)...)
		if id := headerSPDX(src); id != "" {
			headers.add(id)
		}
	}
	files, guesses, err := readLicenses(p.dir)
	if err != nil {
		return err
	}
	d.License = withLicenseField(files, guesses, p.licenseField())
	d.Flags, d.License.HeaderSPDX = flags.sorted(), headers.sorted()
	return nil
}
