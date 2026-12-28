package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// rustFn is one function in Rust source.
type rustFn struct {
	path string // modules, type and name, joined by "::"
	line int
	keep bool // called by the language, by a trait or from outside, not by name
}

var (
	rustName      = regexp.MustCompile(`^\s+(?:r#)?([\pL_][\pL\pN_]*)`)
	rustTestAttr  = regexp.MustCompile(`^#!?\s*\[\s*cfg\s*\((?:\s*all\s*\()?\s*test\b`)
	rustKeepAttr  = regexp.MustCompile(`^#\s*\[\s*(?:unsafe\s*\(\s*)?(?:[\pL_][\pL\pN_:]*::)?(?:test|bench|no_mangle|export_name|proc_macro\w*|panic_handler|global_allocator|ctor)\b`)
	rustLastIdent = regexp.MustCompile(`([\pL_][\pL\pN_]*)\s*$`)
)

// rustFunctions returns the functions of a file whose comments and texts are blank, and the
// lines of its test modules.
//
// ponytail: tracks braces, not syntax. Macros that generate functions are not seen.
// Enough to match the function lists of advisories.
func rustFunctions(src []byte) (fns []rustFn, testLines map[int]bool) {
	type scope struct {
		name            string
		body, fromTrait bool // the body of a function; the implementation of a trait
		test            bool
	}
	testLines = map[int]bool{}
	stack := []scope{{}}
	var next scope // what the next brace opens
	line, test, keep := 1, false, false
	for i := 0; i < len(src); {
		top := stack[len(stack)-1]
		start, startLine := i, line
		switch c := src[i]; {
		case c == '#':
			i++
			if test = test || rustTestAttr.Match(src[start:]); !test {
				keep = keep || rustKeepAttr.Match(src[start:])
			}
		case c == '{':
			next.body, next.test = next.body || top.body, next.test || top.test
			stack = append(stack, next)
			next, test, keep = scope{}, false, false
			i++
		case c == '}':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			i++
		case c == ';':
			next, test, keep = scope{}, false, false
			i++
		case isWordByte(c):
			for i < len(src) && isWordByte(src[i]) {
				i++
			}
			word := string(src[start:i])
			m := rustName.FindSubmatch(src[i:])
			switch {
			case word == "macro_rules": // a pattern, not code
				i = blockEnd(src, headerEnd(src, i))
			case word == "mod" && m != nil, word == "trait" && m != nil:
				next = scope{name: string(m[1]), test: test}
				if test {
					testLines[line] = true
				}
				i = headerEnd(src, i)
			case word == "impl":
				end := headerEnd(src, i)
				name, isTrait := implType(string(src[i:end]))
				next = scope{name: name, fromTrait: isTrait, test: test}
				i = end
			case word == "fn" && m != nil:
				var names []string
				for _, s := range stack {
					if s.name != "" {
						names = append(names, s.name)
					}
				}
				if !top.body && !top.test && !test {
					fns = append(fns, rustFn{strings.Join(append(names, string(m[1])), "::"), line, keep || top.fromTrait})
				}
				next = scope{body: true}
				i = headerEnd(src, i)
			}
		default:
			i++
		}
		line += bytes.Count(src[start:i], []byte("\n"))
		if top.test {
			for l := startLine; l <= line; l++ {
				testLines[l] = true
			}
		}
	}
	return fns, testLines
}

// headerEnd returns the position of the { or ; that ends the header of an item.
func headerEnd(src []byte, i int) int {
	for depth := 0; i < len(src); i++ {
		switch src[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '{', ';':
			if depth <= 0 {
				return i
			}
		}
	}
	return len(src)
}

// blockEnd returns the position after the block whose { is at open.
func blockEnd(src []byte, open int) int {
	depth := 0
	for i := open; i < len(src); i++ {
		if src[i] == '{' {
			depth++
		} else if src[i] == '}' {
			depth--
		}
		if depth <= 0 {
			return i + 1
		}
	}
	return len(src)
}

// implType returns the type that an impl header is about, without its path and its generic
// arguments, and whether the header names a trait.
func implType(header string) (name string, isTrait bool) {
	var flat strings.Builder // the header without what is in angle brackets
	depth := 0
	for i, c := range header {
		switch {
		case c == '<':
			depth++
		case c == '>' && (i == 0 || header[i-1] != '-' && header[i-1] != '='):
			depth--
		case depth <= 0:
			flat.WriteRune(c)
		}
	}
	words := strings.Fields(flat.String())
	text := ""
	for _, w := range words {
		switch w {
		case "where":
			return lastIdent(text), isTrait
		case "for":
			text, isTrait = "", true
		default:
			text += " " + w
		}
	}
	return lastIdent(text), isTrait
}

func lastIdent(text string) string {
	text, _, _ = strings.Cut(text, "+") // dyn Trait + 'a
	if m := rustLastIdent.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// rustSymbols lists the functions in dir, a folder or one file, with the paths that advisories
// use: the crate name first.
func rustSymbols(dir, crate string) ([]Package, error) {
	symbols, files := set{}, 0
	add := func(module string, src []byte) {
		files++
		fns, _ := rustFunctions(blankRust(src, true))
		for _, f := range fns {
			symbols.add(crate + "::" + module + f.path)
		}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		src, err := os.ReadFile(dir)
		if err != nil {
			return nil, err
		}
		add("", src)
	} else {
		root := dir
		if info, err := fs.Stat(os.DirFS(dir), "src"); err == nil && info.IsDir() {
			root = filepath.Join(dir, "src")
		}
		skip := func(rel string) bool { return skipRustDir(path.Base(rel)) }
		if err := walkRust(root, skip, func(rel string, src []byte) {
			module := strings.TrimSuffix(rel, ".rs")
			switch path.Base(module) {
			case "lib", "main", "mod":
				module = path.Dir(module)
			}
			if module == "." {
				module = ""
			} else {
				module = strings.ReplaceAll(module, "/", "::") + "::"
			}
			add(module, src)
		}); err != nil {
			return nil, err
		}
	}
	if files == 0 {
		return nil, errors.New("no Rust source in " + dir)
	}
	return []Package{{Path: crate, Symbols: symbols.sorted()}}, nil
}
