package main

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"
)

// blankRust replaces the comments of Rust source by spaces and, with texts set, the contents of
// strings and characters too.
func blankRust(src []byte, texts bool) []byte {
	out := bytes.Clone(src)
	blank := func(from, to int) {
		for ; from < to; from++ {
			if out[from] != '\n' && out[from] != '\r' {
				out[from] = ' '
			}
		}
	}
	for i := 0; i < len(src); {
		rest := src[i:]
		end := i + 1
		switch {
		case bytes.HasPrefix(rest, []byte("//")):
			end = lineEnd(src, i)
			blank(i, end)
		case bytes.HasPrefix(rest, []byte("/*")):
			end = blockCommentEnd(src, i, true)
			blank(i, end)
		case isWordByte(src[i]):
			for end < len(src) && isWordByte(src[end]) {
				end++
			}
			// r"..." and r#"..."#, also with b or c in front.
			if word := string(src[i:end]); word == "r" || word == "br" || word == "cr" {
				hashes := end
				for hashes < len(src) && src[hashes] == '#' {
					hashes++
				}
				if hashes < len(src) && src[hashes] == '"' {
					closing := `"` + strings.Repeat("#", hashes-end)
					stop := len(src)
					end = len(src)
					if n := bytes.Index(src[hashes+1:], []byte(closing)); n >= 0 {
						stop = hashes + 1 + n
						end = stop + len(closing)
					}
					if texts {
						blank(hashes+1, stop)
					}
				}
			}
		case src[i] == '"':
			for end < len(src) && src[end] != '"' {
				if src[end] == '\\' {
					end++
				}
				end++
			}
			end = min(end, len(src))
			if texts {
				blank(i+1, end)
			}
			end = min(end+1, len(src))
		case src[i] == '\'':
			// 'a' is a character, 'a without a closing quote is a lifetime.
			stop := i + 1
			if stop < len(src) && src[stop] == '\\' {
				stop += 2
				for stop < len(src) && src[stop] != '\'' && src[stop] != '\n' {
					stop++
				}
			} else {
				_, size := utf8.DecodeRune(src[stop:])
				stop += size
			}
			if stop < len(src) && src[stop] == '\'' {
				if texts {
					blank(i+1, stop)
				}
				end = stop + 1
			}
		}
		i = end
	}
	return out
}

var (
	rustUse         = regexp.MustCompile(`\buse\s+([^;]+);`)
	rustExternCrate = regexp.MustCompile(`\bextern\s+crate\s+(?:r#)?([\pL_][\pL\pN_]*)`)
	rustPath        = regexp.MustCompile(`[\pL_][\pL\pN_]*(?:\s*::\s*[\pL_][\pL\pN_]*)+`)
	rustSpace       = regexp.MustCompile(`\s+`)
)

// rustUses returns, for each of the crate names, the paths by which the source uses the crate.
//
// ponytail: a scanner, not a parser. It sees paths that start with the crate name,
// not uses through a re-export or a glob import of another module. The compiler is
// the judge: removing the dependency and running cargo check finds every use.
func rustUses(src []byte, names set) map[string]set {
	text := blankRust(src, true)
	uses := map[string]set{}
	add := func(path string) {
		crate, _, _ := strings.Cut(path, "::")
		if !names[crate] {
			return
		}
		if path == crate {
			path += "::*"
		}
		if uses[crate] == nil {
			uses[crate] = set{}
		}
		uses[crate].add(path)
	}
	for _, m := range rustUse.FindAllSubmatch(text, -1) {
		useTree("", string(m[1]), add)
	}
	text = rustUse.ReplaceAll(text, nil)
	for _, m := range rustExternCrate.FindAllSubmatch(text, -1) {
		add(string(m[1]))
	}
	for _, p := range rustPath.FindAll(text, -1) {
		add(string(rustSpace.ReplaceAll(p, nil)))
	}
	return uses
}

// useTree calls add with every path of a use declaration. prefix ends with "::" or is empty.
func useTree(prefix, tree string, add func(path string)) {
	tree = strings.TrimSpace(tree)
	if before, inner, ok := strings.Cut(tree, "{"); ok {
		inner, _, _ = cutLast(inner, "}")
		prefix += strings.TrimPrefix(rustSpace.ReplaceAllString(before, ""), "::")
		depth, start := 0, 0
		for i, c := range inner + "," {
			switch {
			case c == '{':
				depth++
			case c == '}':
				depth--
			case c == ',' && depth == 0:
				useTree(prefix, inner[start:i], add)
				start = i + 1
			}
		}
		return
	}
	fields := strings.Fields(tree)
	if len(fields) == 0 {
		return
	}
	if i := len(fields) - 2; i > 0 && fields[i] == "as" {
		fields = fields[:i]
	}
	path := strings.ReplaceAll(prefix+strings.TrimPrefix(strings.Join(fields, ""), "::"), "r#", "")
	add(strings.TrimSuffix(path, "::self"))
}
