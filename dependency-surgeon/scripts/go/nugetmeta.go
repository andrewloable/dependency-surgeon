package main

import (
	"encoding/xml"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// nuspec is the description of a package. The zero value says nothing.
type nuspec struct {
	License struct {
		Type string `xml:"type,attr"`
		Text string `xml:",chardata"`
	} `xml:"metadata>license"`
	LicenseURL string `xml:"metadata>licenseUrl"`
	Repository struct {
		URL    string `xml:"url,attr"`
		Commit string `xml:"commit,attr"`
	} `xml:"metadata>repository"`
}

func readNuspec(dir, id string) nuspec {
	var n nuspec
	data, err := os.ReadFile(filepath.Join(dir, strings.ToLower(id)+".nuspec"))
	if err != nil || xml.Unmarshal(data, &n) != nil {
		return nuspec{}
	}
	return n
}

// license returns the license that the nuspec names, together with what the license files say.
func (n nuspec) license(dir string) (License, error) {
	l, guesses, err := readLicenses(dir)
	if err != nil {
		return l, err
	}
	field := ""
	text := strings.TrimSpace(n.License.Text)
	id, isID := strings.CutPrefix(strings.TrimSpace(n.LicenseURL), "https://licenses.nuget.org/")
	switch {
	case n.License.Type == "expression":
		field = text
	case n.License.Type == "file":
		field = "unknown"
		name := filepath.FromSlash(strings.ReplaceAll(text, `\`, "/"))
		if filepath.IsLocal(name) {
			if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
				field = guessSPDX(string(data))
				files := set{filepath.ToSlash(name): true}
				files.add(l.Files...)
				l.Files = files.sorted()
			}
		}
	case isID:
		if field, err = url.PathUnescape(id); err != nil {
			field = "unknown"
		}
	case n.LicenseURL != "" && len(l.Files) == 0:
		field = "unknown"
	}
	return withLicenseField(l, guesses, field), nil
}

// nugetDocType finds the types in the documentation file of a library.
var nugetDocType = regexp.MustCompile(`\bname\s*=\s*"T:([^"]+)\.[^".]+"`)

// describeNuget fills in the license, the flags and the size of a restored package, and returns
// the namespaces it seems to have.
func describeNuget(d *Dependency) (set, error) {
	spec := readNuspec(d.Dir, d.Module)
	flags, namespaces := set{}, set{}
	binary, source := false, false
	err := filepath.WalkDir(d.Dir, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(d.Dir, file)
		if err != nil {
			return err
		}
		rel = strings.ToLower(filepath.ToSlash(rel))
		top, _, _ := strings.Cut(rel, "/")
		if e.IsDir() {
			if rel == "analyzers" || rel == "tools" {
				flags.add(rel)
			}
			if ok, _ := path.Match("runtimes/*/native", rel); ok {
				flags.add("native")
			}
			return nil
		}
		switch ext := path.Ext(rel); {
		case ext == ".dll":
			binary = binary || top == "lib" || top == "ref"
		case ext == ".targets" || ext == ".props":
			if top == "build" || top == "buildtransitive" || top == "buildmultitargeting" {
				flags.add("build_targets")
			}
		case ext == ".cs":
			source = true
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			d.LinesTotal += countLines(data)
		case ext == ".xml" && top == "lib":
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			for _, m := range nugetDocType.FindAllSubmatch(data, -1) {
				namespaces.add(string(m[1]))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	d.LinesImported = d.LinesTotal
	if binary && !source {
		flags.add("binary_only")
	}
	if spec.Repository.URL != "" && spec.Repository.Commit != "" {
		flags.add("source_available")
	}
	d.Flags = flags.sorted()
	if len(namespaces) == 0 {
		// Few packages have ".Core" in their namespaces.
		namespaces.add(d.Module, strings.TrimSuffix(d.Module, ".Core"))
	}
	d.License, err = spec.license(d.Dir)
	return namespaces, err
}

var (
	csNamespace = regexp.MustCompile(`\bnamespace\s+[\pL\pN_.]+`)
	csUsing     = regexp.MustCompile(`\busing\s+(?:static\s+|[\pL\pN_]+\s*=\s*)?(?:global\s*::\s*)?([\pL\pN_.]+)\s*;`)
	csDotted    = regexp.MustCompile(`[\pL_][\pL\pN_]*(?:\s*\.\s*[\pL_][\pL\pN_]*)+`)
	csSpace     = regexp.MustCompile(`\s+`)
	csprojUsing = regexp.MustCompile(`<Using\s[^>]*\bInclude\s*=\s*"([^"]+)"`)
	xmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// nugetMentions returns every name in the app's source that can be a namespace of a package.
func nugetMentions(dir string) (set, error) {
	names := set{}
	prefixes := func(name string) { // of A.B.C these are A.B and A
		for i := strings.LastIndexByte(name, '.'); i > 0; i = strings.LastIndexByte(name, '.') {
			name = name[:i]
			names.add(name)
		}
	}
	err := walkNuget(dir, func(file string) error {
		ext := strings.ToLower(filepath.Ext(file))
		if ext != ".cs" && ext != ".csproj" {
			return nil
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		usings := csprojUsing
		if ext == ".cs" {
			usings = csUsing
			src = csNamespace.ReplaceAll(blankCS(src), nil)
			for _, name := range csDotted.FindAll(src, -1) {
				prefixes(string(csSpace.ReplaceAll(name, nil)))
			}
		} else {
			src = xmlComment.ReplaceAll(src, nil)
		}
		for _, m := range usings.FindAllSubmatch(src, -1) {
			names.add(string(m[1]))
			prefixes(string(m[1]))
		}
		return nil
	})
	return names, err
}
