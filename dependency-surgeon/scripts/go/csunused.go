package main

import (
	"bytes"
	"errors"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	csModifiers = `^[ \t]*(?:(?:public|internal|private|protected|static|sealed|abstract|partial|readonly|async|virtual|unsafe|extern|ref|file)\s+)*`
	csType      = `[\pL_][\pL\pN_.]*(?:<[^(){};]*>)?(?:\[[\s,]*\])*\??`
	csName      = `\s+([\pL_][\pL\pN_]*)`
)

// ponytail: counts mentions, not references, and finds methods with a line pattern.
// It reports candidates; the C# compiler is the judge when one is deleted.
var csLang = lang{
	source:  func(name string) bool { return strings.EqualFold(path.Ext(name), ".cs") },
	prepare: func(_ string, src []byte) []byte { return blankCS(src) },
	declPatterns: []declPattern{
		{"type", regexp.MustCompile(csModifiers + `(?:record\s+(?:struct|class)|class|struct|interface|enum|record)` + csName)},
		{"const", regexp.MustCompile(csModifiers + `const\s+` + csType + csName + `\s*=`)},
	},
	longPatterns: []declPattern{
		// An override is left out: it is called through its base class, and the compiler
		// accepts its deletion without a word.
		{"method", regexp.MustCompile(csModifiers + csType + csName +
			`\s*(?:<[^(){};]*>)?\s*\((?:[^(){};]|\([^(){};]*\))*\)\s*(?:where\b[^{};]*?)?(?:\{|=>)`)},
	},
	keywords: set{
		"if": true, "for": true, "while": true, "switch": true, "return": true, "new": true, "using": true, "lock": true,
		"catch": true, "foreach": true, "nameof": true, "typeof": true, "else": true, "await": true, "throw": true,
		"override": true, "case": true, "in": true, "when": true, "is": true, "fixed": true,
	},
}

func unusedCS(dir, root string) ([]Unused, error) {
	if !hasFile("*.csproj", "*.sln", "*.slnx")(root) {
		return nil, errors.New("--module-root must be the folder of the app's project or solution file")
	}
	return findUnusedNames(csLang, dir, root, func(rel string) bool { return skipNugetDir(filepath.Join(root, filepath.FromSlash(rel))) })
}

// blankCS replaces the comments, preprocessor lines and texts of C# source by spaces. The code
// inside an interpolated string stays.
func blankCS(src []byte) []byte {
	s := csScanner{src, bytes.Clone(src)}
	for i := 0; i < len(src); {
		i = s.code(i, 0) // comes back early only for a } too many
	}
	return s.out
}

type csScanner struct{ src, out []byte }

func (s csScanner) blank(from, to int) {
	for ; from < to; from++ {
		if s.out[from] != '\n' && s.out[from] != '\r' {
			s.out[from] = ' '
		}
	}
}

// run returns how many bytes c there are from i on.
func (s csScanner) run(i int, c byte) int {
	n := 0
	for i+n < len(s.src) && s.src[i+n] == c {
		n++
	}
	return n
}

// code reads code from i on and returns the position after the closing braces that end it:
// braces of them, or the end of the file when braces is 0.
func (s csScanner) code(i, braces int) int {
	lineStart := true // nothing but white space since the start of the line
	for depth := 0; i < len(s.src); {
		c := s.src[i]
		end := i + 1
		switch {
		case bytes.HasPrefix(s.src[i:], []byte("//")), c == '#' && lineStart:
			end = lineEnd(s.src, i)
			s.blank(i, end)
		case bytes.HasPrefix(s.src[i:], []byte("/*")):
			end = blockCommentEnd(s.src, i, false)
			s.blank(i, end)
		case c == '\'':
			if end = stringEnd(s.src, i); s.src[end-1] == '\'' {
				s.blank(i+1, end-1)
			}
		case c == '"' || c == '$' || c == '@':
			end = s.text(i)
		case c == '{':
			depth++
		case c == '}':
			if depth == 0 {
				return i + max(braces, 1)
			}
			depth--
		}
		lineStart = c == '\n' || lineStart && (c == ' ' || c == '\t' || c == '\r')
		i = end
	}
	return len(s.src)
}

// text blanks the string literal at i, prefixes included, and returns the position after it.
func (s csScanner) text(i int) int {
	dollars, verbatim := 0, false
	for ; i < len(s.src) && (s.src[i] == '$' || s.src[i] == '@'); i++ {
		if s.src[i] == '$' {
			dollars++
		} else {
			verbatim = true
		}
	}
	quotes := s.run(i, '"')
	raw := quotes >= 3
	switch {
	case quotes == 0: // @name
		return i
	case quotes == 2:
		return i + 2
	case !raw:
		quotes = 1
	}
	for i += quotes; i < len(s.src); {
		c, end := s.src[i], i+1
		switch {
		case c == '"':
			n := s.run(i, '"')
			if verbatim && n >= 2 {
				end = i + 2 // a quote in the text
			} else if n >= quotes {
				if !raw {
					n = 1
				}
				return i + n
			}
		case c == '\\' && !verbatim && !raw:
			end = min(i+2, len(s.src))
		case c == '\n' && !verbatim && !raw:
			return i // not closed
		case c == '{' && dollars > 0:
			n := s.run(i, '{')
			if !raw && n >= 2 {
				end = i + 2 // a brace in the text
			} else if n >= dollars {
				i = s.code(i+n, dollars)
				continue
			} else {
				end = i + n
			}
		}
		s.blank(i, end)
		i = end
	}
	return i
}
