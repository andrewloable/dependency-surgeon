package main

import (
	"errors"
	"path"
	"regexp"
	"strings"
)

const rustVis = `^\s*(?:pub(?:\s*\([^)]*\))?\s+)?`

// ponytail: counts mentions, not references. It reports candidates; the compiler is
// the judge when one is deleted, and its own dead_code warnings find the rest.
var rustLang = lang{
	source:  func(name string) bool { return strings.HasSuffix(name, ".rs") },
	prepare: func(_ string, src []byte) []byte { return blankRust(src, true) },
	declPatterns: []declPattern{
		{"function", regexp.MustCompile(rustVis + `(?:(?:default|const|async|unsafe|extern(?:\s*"[^"]*")?)\s+)*fn\s+(?:r#)?([\pL_][\pL\pN_]*)`)},
		{"type", regexp.MustCompile(rustVis + `(?:unsafe\s+)?(?:struct|enum|union|trait|type)\s+(?:r#)?([\pL_][\pL\pN_]*)`)},
		{"const", regexp.MustCompile(rustVis + `(?:const|static(?:\s+mut)?)\s+([\pL_][\pL\pN_]*)\s*:`)},
		{"macro", regexp.MustCompile(`^\s*macro_rules!\s*([\pL_][\pL\pN_]*)`)},
		{"module", regexp.MustCompile(rustVis + `mod\s+(?:r#)?([\pL_][\pL\pN_]*)`)},
	},
	// Called by the language or through its standard traits. A const _ has no name.
	ignoreNames: set{
		"main": true, "new": true, "default": true, "drop": true, "fmt": true, "from": true, "into": true, "eq": true,
		"hash": true, "clone": true, "next": true, "deref": true, "_": true,
	},
	ignoreLines: func(text []byte) map[int]bool {
		fns, lines := rustFunctions(text)
		for _, f := range fns {
			if f.keep {
				lines[f.line] = true
			}
		}
		return lines
	},
	exempt: rustOwnMentions,
}

var rustImpl = regexp.MustCompile(`(?m)^[ \t]*(?:unsafe\s+)?impl\b`)

// rustOwnMentions returns the name of a type once for every mention in its own impl blocks:
// a type that only its own functions name is not in use.
func rustOwnMentions(text []byte) []byte {
	var out []byte
	for _, m := range rustImpl.FindAllIndex(text, -1) {
		open := headerEnd(text, m[1])
		name, _ := implType(string(text[m[1]:open]))
		for _, id := range identifiers(text[m[0]:blockEnd(text, open)]) {
			if id.name == name {
				out = append(out, name+" "...)
			}
		}
	}
	return out
}

func unusedRust(dir, root string) ([]Unused, error) {
	if !hasFile("Cargo.toml")(root) {
		return nil, errors.New("--module-root must be the folder of the app's Cargo.toml")
	}
	return findUnusedNames(rustLang, dir, root, func(rel string) bool { return skipRustDir(path.Base(rel)) })
}
