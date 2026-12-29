package main

import (
	"bytes"
	"errors"
	"path"
	"regexp"
	"strings"
)

const (
	dartType   = `(?:[\w$.]+(?:<[^(){};=]*>)?|\([^(){};]*\))\??\s+`
	dartParams = `\s*(?:<[^(){};=]*>)?\s*\((?:[^(){};]|\([^(){};]*\)|\{(?:[^{}]|\{[^{}]*\})*\})*\)\s*`
	dartField  = `(?:static|late|final|const|var|external|covariant|abstract)\s+`
)

// ponytail: counts mentions, not references. It reports candidates; "dart analyze" is the judge
// when one is deleted. A named extension is not reported: its members are in use without its name.
var dartLang = lang{
	source:  func(name string) bool { return strings.HasSuffix(name, ".dart") },
	prepare: func(_ string, src []byte) []byte { return dartMentions(src) },
	// The first pattern that finds a name on a line gives its kind.
	declPatterns: []declPattern{
		{"type", regexp.MustCompile(`^\s*(?:(?:abstract|sealed|base|interface|final|mixin)\s+)*class\s+([\w$]+)`)},
		{"type", regexp.MustCompile(`^\s*(?:(?:base\s+)?mixin|enum|extension\s+type(?:\s+const)?)\s+([\w$]+)`)},
		{"type", regexp.MustCompile(`^\s*typedef\s+([\w$]+)\s*(?:<.*>)?\s*=`)},
		{"function", regexp.MustCompile(`^\s*(?:(?:external|static)\s+)*(?:` + dartType + `)?get\s+([\w$]+)\s*(?:async\*?\s*|sync\*\s*)?(?:\{|=>|;|$)`)},
		{"variable", regexp.MustCompile(`^\s*(?:(?:` + dartField + `)+(?:` + dartType + `)?|` + dartType + `)([\w$]+)\s*(?:=[^=>]|=$|;)`)},
	},
	longPatterns: []declPattern{
		{"function", regexp.MustCompile(`^[ \t]*(?:(?:external|static)\s+)*(?:` + dartType + `)?([\w$]+)` + dartParams + `(?:async\*?\s*|sync\*\s*)?(?:\{|=>)`)},
		{"function", regexp.MustCompile(`^[ \t]*(?:(?:external|static)\s+)*` + dartType + `([\w$]+)` + dartParams + `;`)},
	},
	keywords: set{
		"if": true, "for": true, "while": true, "switch": true, "return": true, "catch": true, "await": true, "throw": true,
		"else": true, "new": true, "assert": true, "case": true, "in": true, "is": true, "as": true, "yield": true, "part": true,
		"import": true, "library": true, "super": true, "this": true, "operator": true, "do": true, "when": true,
	},
	// Called by the language or by libraries that look for the name. "class" is that of "mixin class".
	ignoreNames: set{
		"main": true, "toString": true, "hashCode": true, "noSuchMethod": true, "toJson": true, "call": true, "class": true, "_": true,
	},
	ignoreLines: dartIgnored,
	exempt:      dartOwnMentions,
}

var (
	dartExport     = regexp.MustCompile(`(?m)(?:^|;)\s*export\s*r?['"][^;]*;`)
	dartAnnotation = regexp.MustCompile(`@(?:override|pragma)\b`)
	dartMoreNotes  = regexp.MustCompile(`^(?:\([^()]*\))?(?:\s*@[\w$.]+(?:\([^()]*\))?)*\s*`)
	dartTypeBody   = regexp.MustCompile(`(?m)^\s*(?:(?:abstract|sealed|base|interface|final|mixin)\s+)*(?:class|enum|extension\s+type(?:\s+const)?)\s+([\w$]+)[^{};]*\{`)
)

// dartMentions returns the code of a file. Texts do not count, the code in their ${ } does, and
// what an export line shows or hides is no use of it.
func dartMentions(src []byte) []byte {
	text := blankDart(src, true)
	b := &dartBlanker{out: text}
	for _, m := range dartExport.FindAllIndex(text, -1) {
		b.blank(m[0], m[1])
	}
	return text
}

// dartIgnored returns the lines of declarations that something else calls: overrides, entry
// points of the runtime, and constructors.
func dartIgnored(text []byte) map[int]bool {
	lines := map[int]bool{}
	at := func(i int) { lines[1+bytes.Count(text[:i], []byte("\n"))] = true }
	for _, m := range dartAnnotation.FindAllIndex(text, -1) {
		at(m[1] + len(dartMoreNotes.Find(text[m[1]:])))
	}
	for _, body := range dartBodies(text) {
		constructor := regexp.MustCompile(`(?m)^[ \t]*(?:(?:const|factory|external)\s+)*` + regexp.QuoteMeta(body.name) + `(?:\.[\w$]+)?\s*\(`)
		for _, m := range constructor.FindAllIndex(text[body.start:body.end], -1) {
			at(body.start + m[1])
		}
	}
	return lines
}

type dartBody struct {
	name       string
	start, end int
}

func dartBodies(text []byte) []dartBody {
	var out []dartBody
	for _, m := range dartTypeBody.FindAllSubmatchIndex(text, -1) {
		out = append(out, dartBody{string(text[m[2]:m[3]]), m[1], placeholderEnd(text, m[1])})
	}
	return out
}

// dartOwnMentions returns the name of a type once for every mention in its own body: a type
// that only its constructors name is not in use.
func dartOwnMentions(text []byte) []byte {
	var out []byte
	for _, body := range dartBodies(text) {
		for _, id := range identifiers(text[body.start:body.end]) {
			if id.name == body.name {
				out = append(out, id.name+" "...)
			}
		}
	}
	return out
}

func unusedDart(dir, root string) ([]Unused, error) {
	if !hasFile("pubspec.yaml")(root) {
		return nil, errors.New("--module-root must be the folder of the app's pubspec.yaml")
	}
	return findUnusedNames(dartLang, dir, root, func(rel string) bool {
		return rel == "build" || strings.HasPrefix(path.Base(rel), ".")
	})
}
