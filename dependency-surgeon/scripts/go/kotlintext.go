package main

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"
)

// blankKotlin returns the source of a Kotlin, Java or Groovy file without its comments and
// without the contents of its texts. The code in "${ }" and the name in "$name" stay, except in
// Java, which has no such thing. The name of the file says which language it is.
func blankKotlin(name string, src []byte) []byte { return blankJVM(name, src, true) }

func blankJVM(name string, src []byte, texts bool) []byte {
	b := &dartBlanker{src: src, out: bytes.Clone(src), texts: texts}
	switch path.Ext(name) {
	case ".java":
		b.java = true
	case ".groovy":
		b.groovy = true
	default:
		b.kotlin = true
	}
	b.code(0, false)
	return b.out
}

var (
	jvmPackage = regexp.MustCompile(`(?m)^[ \t]*package\s+([\pL_][\pL\pN_]*(?:\s*\.\s*[\pL_][\pL\pN_]*)*)`)
	jvmChain   = regexp.MustCompile(`[\pL_][\pL\pN_]*(?:\s*\??\.\s*[\pL_][\pL\pN_]*)+`)
	jvmSpace   = regexp.MustCompile(`[\s?]+`)
	// A full class name in a text, a layout, a manifest or a settings file.
	jvmClassName = regexp.MustCompile(`\b[\pL_][\pL\pN_]*(?:\.[\pL_][\pL\pN_]*)*\.\p{Lu}[\pL\pN_]*`)

	resourceOf     = regexp.MustCompile(`@(?:[\w.]+:)?\w+/([\w.]+)|\?(?:[\w.]+:)?(?:attr/)?(\w+)|\bparent\s*=\s*"([\w.]+)"|\bR\s*\.\s*\w+\s*\.\s*(\w+)`)
	resourceName   = regexp.MustCompile(`\bname\s*=\s*"([\w.]+)"`)
	resourceFolder = regexp.MustCompile(`(?:^|/)res/([a-z]+)[^/]*/[^/]+$`)
)

// jvmNames is what the files of an app mention.
type jvmNames struct {
	chains    set // a.b.C, and longer
	packages  set // those the app declares
	resources set // names of resources, with _ for a dot
	defined   set // the resources that the app has itself
}

var jvmSettings = []string{".xml", ".pro", ".properties", ".yml", ".yaml", ".json", ".conf"}

// read adds the names in one file. file is its path with slashes.
func (n *jvmNames) read(file string, src []byte) {
	ext := path.Ext(file)
	switch {
	case ext == ".java" || ext == ".kt" || ext == ".groovy":
		code := blankKotlin(file, src)
		for _, m := range jvmPackage.FindAllSubmatch(code, -1) {
			n.packages.add(string(jvmSpace.ReplaceAll(m[1], nil)))
		}
		for _, c := range jvmChain.FindAll(jvmPackage.ReplaceAll(code, nil), -1) {
			n.chains.add(string(jvmSpace.ReplaceAll(c, nil)))
		}
		if ext == ".kt" {
			n.chains.add("kotlin") // imported without a word
		}
		src = blankJVM(file, src, false)
	case ext == ".xml":
		src = xmlComment.ReplaceAll(src, nil)
	case slices.Contains(jvmSettings, ext) || strings.Contains(file, "META-INF/services/"):
	default:
		return
	}
	for _, c := range jvmClassName.FindAll(src, -1) {
		n.chains.add(string(c))
	}
	n.addResources(file, src)
}

func (n *jvmNames) addResources(file string, src []byte) {
	for _, m := range resourceOf.FindAllSubmatch(src, -1) {
		for _, name := range m[1:] {
			if len(name) > 0 {
				n.resources.add(resourceKey(string(name)))
			}
		}
	}
	n.defined.add(resourcesIn(file, src)...)
}

func resourceKey(name string) string { return strings.ReplaceAll(name, ".", "_") }

// resourcesIn returns the names of the Android resources that a file defines.
func resourcesIn(file string, src []byte) []string {
	m := resourceFolder.FindStringSubmatch(file)
	if m == nil {
		return nil
	}
	if m[1] != "values" {
		name, _, _ := strings.Cut(path.Base(file), ".")
		return []string{name}
	}
	var out []string
	for _, m := range resourceName.FindAllSubmatch(src, -1) {
		out = append(out, resourceKey(string(m[1])))
	}
	return out
}
