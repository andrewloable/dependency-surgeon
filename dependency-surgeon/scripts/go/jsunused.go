package main

import (
	"bytes"
	"errors"
	"regexp"
)

// ponytail: counts mentions, not references. Any other mention of the name, even in
// a string or in an unrelated file, keeps a declaration. JavaScript has no build
// step to catch a wrong deletion, so this errs towards keeping.
var jsLang = lang{
	source:  isJS,
	prepare: func(_ string, src []byte) []byte { return jsText(src) },
	declPatterns: []declPattern{
		// A default export is left out: who imports it gives it a name of its own.
		{"function", regexp.MustCompile(`^(?:export\s+)?(?:async\s+)?function\s*\*?\s*([\w$]+)`)},
		{"class", regexp.MustCompile(`^(?:export\s+)?(?:abstract\s+)?class\s+([\w$]+)`)},
		{"const", regexp.MustCompile(`^(?:export\s+)?(?:const|let|var)\s+([\w$]+)\s*(?::[^=]*)?=`)},
		{"export", regexp.MustCompile(`^(?:module\.)?exports\.([\w$]+)\s*=`)},
	},
	exempt: jsExportLists,
}

var (
	jsExportList = regexp.MustCompile(`(?:\bmodule\.exports\s*=|\bexport)\s*\{([^{}]*)\}(\s*from\b)?`)
	jsExportSame = regexp.MustCompile(`(?m)^(?:module\.)?exports\.([\w$]+)\s*=\s*([\w$]+)\s*;?\s*$`)
)

// jsExportLists returns the names that a file only passes on: the items of its export lists,
// and b in "exports.b = b". An item with another outside name is in use under that name.
func jsExportLists(text []byte) []byte {
	var out []byte
	for _, m := range jsExportList.FindAllSubmatch(text, -1) {
		if m[2] != nil {
			continue
		}
		for _, item := range bytes.Split(m[1], []byte(",")) {
			if words := bytes.Fields(item); len(words) == 1 && !bytes.Contains(item, []byte(":")) {
				out = append(append(out, words[0]...), ' ')
			}
		}
	}
	for _, m := range jsExportSame.FindAllSubmatch(text, -1) {
		if bytes.Equal(m[1], m[2]) {
			out = append(append(out, m[2]...), ' ')
		}
	}
	return out
}

func unusedJS(dir, root string) ([]Unused, error) {
	if !hasFile("package.json")(root) {
		return nil, errors.New("--module-root must be the folder of the app's package.json")
	}
	return findUnusedNames(jsLang, dir, root, skipJSDir)
}
