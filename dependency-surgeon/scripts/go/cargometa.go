package main

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// measure fills in the size, the flags and the license of d.
func (c *crate) measure(d *Dependency) error {
	flags, headers := set{}, set{}
	library, _ := c.library()
	script, _ := c.target("custom-build")
	if script != "" {
		flags.add("build_script")
	}
	if file, _ := c.target("proc-macro"); file != "" {
		flags.add("proc_macro")
	}
	if c.Links != "" {
		flags.add("ffi")
	}
	inCrate := func(file string) string {
		rel, err := filepath.Rel(c.dir(), file)
		if file == "" || err != nil {
			return ""
		}
		return filepath.ToSlash(rel)
	}
	// Most crates have all their source in src. In the others it is next to the library file.
	onlySrc := strings.HasPrefix(inCrate(library), "src/")
	skip := func(rel string) bool {
		switch rel {
		case "tests", "benches", "examples", "target":
			return true
		}
		return strings.HasPrefix(path.Base(rel), ".")
	}
	err := walkRust(c.dir(), skip, func(rel string, src []byte) {
		if rel == "build.rs" {
			flags.add("build_script")
		} else if onlySrc && !strings.HasPrefix(rel, "src/") && rel != inCrate(script) {
			return
		}
		d.LinesTotal += countLines(src)
		flags.add(rustFileFlags(src)...)
		if id := headerSPDX(src); id != "" {
			headers.add(id)
		}
	})
	if err != nil {
		return err
	}
	d.LinesImported = d.LinesTotal
	if d.License, err = c.license(); err != nil {
		return err
	}
	d.Flags, d.License.HeaderSPDX = flags.sorted(), headers.sorted()
	return nil
}

var (
	rustUnsafe = regexp.MustCompile(`\bunsafe\b`)
	rustFFI    = regexp.MustCompile(`\bextern\s*(?:"(?:C|system|stdcall|cdecl)[^"]*"\s*(?:\{|fn\b)|\{)|#\s*\[\s*(?:unsafe\s*\(\s*)?link\b`)
	rustFlags  = map[string]string{"net": "net", "process": "exec", "fs": "fs", "env": "env"} // by module of std
)

// rustFileFlags returns the risk flags that show in one source file.
func rustFileFlags(src []byte) []string {
	flags := set{}
	if rustUnsafe.Match(blankRust(src, true)) {
		flags.add("unsafe")
	}
	if rustFFI.Match(blankRust(src, false)) {
		flags.add("ffi")
	}
	for use := range rustUses(src, set{"std": true})["std"] {
		if flag := rustFlags[strings.Split(use, "::")[1]]; flag != "" {
			flags.add(flag)
		}
	}
	return flags.sorted()
}

// license returns the license that Cargo.toml names, together with what the files say.
func (c *crate) license() (License, error) {
	l, guesses, err := readLicenses(c.dir())
	if err != nil {
		return l, err
	}
	// "/" between identifiers is an old way to write OR.
	field := strings.Join(strings.FieldsFunc(c.License, func(r rune) bool { return r == '/' }), " OR ")
	field = strings.Join(strings.Fields(field), " ")
	if name := filepath.FromSlash(c.LicenseFile); field == "" && name != "" {
		field = "unknown"
		if filepath.IsLocal(name) {
			if data, err := os.ReadFile(filepath.Join(c.dir(), name)); err == nil {
				field = guessSPDX(string(data))
				files := set{filepath.ToSlash(name): true}
				files.add(l.Files...)
				l.Files = files.sorted()
			}
		}
	}
	return withLicenseField(l, guesses, field), nil
}

// rustStatus says whether the app calls a function that the advisory names. When it uses the
// crate in a way that does not show the function, a person has to look.
func rustStatus(a Advisory, d *Dependency) string {
	if !d.Used {
		return "not_affected"
	}
	for _, imp := range a.Imports {
		for _, use := range d.Symbols {
			if use == imp.Path+"::*" {
				return "affected"
			}
			for _, function := range imp.Symbols {
				if use == function || strings.HasPrefix(function, use+"::") || strings.HasPrefix(use, function+"::") {
					return "affected"
				}
			}
		}
	}
	return "check_by_hand"
}
