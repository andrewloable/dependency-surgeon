package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// lang says how to read the source of one language.
type lang struct {
	source        func(name string) bool // is this a source file
	nestedComment bool                   // do /* */ comments nest
	stringsCount  bool                   // does a name inside a string count as a mention
	declPatterns  []declPattern
	// exempt returns the parts of a file whose mentions do not count for what the file
	// itself declares; nil when there are none.
	exempt func(text []byte) []byte
}

// declPattern finds declarations of one kind, line by line. Group 1 is the declared name.
type declPattern struct {
	kind string
	re   *regexp.Regexp
}

// ident is one word of the source.
type ident struct {
	name string
	line int
}

// identifiers returns every word that can be a name.
func identifiers(src []byte) []ident {
	var out []ident
	line := 1
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			line++
		}
		if !isWordByte(src[i]) || src[i] >= '0' && src[i] <= '9' {
			continue
		}
		start := i
		for i < len(src) && isWordByte(src[i]) {
			i++
		}
		out = append(out, ident{string(src[start:i]), line})
		i--
	}
	return out
}

// isWordByte takes every byte of a character outside ASCII for a letter.
func isWordByte(b byte) bool {
	return b == '_' || b == '$' || b >= 0x80 || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// findUnusedNames returns the declarations in the files under dir whose name is mentioned
// nowhere else in the files under root. skipDir gets the path of a folder relative to root.
func findUnusedNames(l lang, dir, root string, skipDir func(rel string) bool) ([]Unused, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return nil, err
	}
	files := map[string][]byte{} // the prepared text of the files under dir
	count := map[string]int{}
	err = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			if path != root && skipDir(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !l.source(rel) {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src = blankComments(src, l.nestedComment)
		if !l.stringsCount {
			src = blankStrings(src)
		}
		for _, id := range identifiers(src) {
			count[id.name]++
		}
		if within(dir, path) {
			files[rel] = src
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("--dir has no source files that belong to the app")
	}
	found := []Unused{}
	for _, rel := range sortedKeys(files) {
		var declared []Unused
		own := map[string]int{} // mentions that are no use of the name
		for i, line := range strings.Split(string(files[rel]), "\n") {
			for _, p := range l.declPatterns {
				if m := p.re.FindStringSubmatch(line); m != nil {
					declared = append(declared, Unused{m[1], p.kind, rel, i + 1})
					own[m[1]]++
				}
			}
		}
		if l.exempt != nil {
			for _, id := range identifiers(l.exempt(files[rel])) {
				own[id.name]++
			}
		}
		for _, d := range declared {
			if count[d.Name] <= own[d.Name] {
				found = append(found, d)
			}
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].File != found[j].File {
			return found[i].File < found[j].File
		}
		return found[i].Line < found[j].Line
	})
	return found, nil
}

// blankStrings replaces the contents of strings by spaces. Comments must be blank already.
func blankStrings(src []byte) []byte {
	out := bytes.Clone(src)
	for i := 0; i < len(src); {
		if src[i] != '\'' && src[i] != '"' && src[i] != '`' {
			i++
			continue
		}
		end := stringEnd(src, i)
		for j := i + 1; j < end-1; j++ {
			if out[j] != '\n' && out[j] != '\r' {
				out[j] = ' '
			}
		}
		i = end
	}
	return out
}

// blankComments replaces the text of // and /* */ comments by spaces. It keeps line breaks and
// the contents of strings. With nested set, block comments nest.
func blankComments(src []byte, nested bool) []byte {
	out := bytes.Clone(src)
	blank := func(from, to int) {
		for ; from < to; from++ {
			if out[from] != '\n' && out[from] != '\r' {
				out[from] = ' '
			}
		}
	}
	for i := 0; i < len(src); {
		switch rest := src[i:]; {
		case bytes.HasPrefix(rest, []byte("//")):
			end := lineEnd(src, i)
			blank(i, end)
			i = end
		case bytes.HasPrefix(rest, []byte("/*")):
			end := blockCommentEnd(src, i, nested)
			blank(i, end)
			i = end
		case rest[0] == '\'' || rest[0] == '"' || rest[0] == '`':
			i = stringEnd(src, i)
		case rest[0] == '/' && startsRegexp(out[:i]):
			i = regexpEnd(src, i)
		default:
			i++
		}
	}
	return out
}

func lineEnd(src []byte, i int) int {
	if n := bytes.IndexByte(src[i:], '\n'); n >= 0 {
		return i + n
	}
	return len(src)
}

func blockCommentEnd(src []byte, i int, nested bool) int {
	depth := 1
	for i += 2; i < len(src); i++ {
		switch {
		case bytes.HasPrefix(src[i:], []byte("*/")):
			i++
			if depth--; depth == 0 {
				return i + 1
			}
		case nested && bytes.HasPrefix(src[i:], []byte("/*")):
			i++
			depth++
		}
	}
	return len(src)
}

// stringEnd returns the position after the string that starts at i. Only a back-tick string
// goes on after the end of the line.
func stringEnd(src []byte, i int) int {
	quote := src[i]
	for i++; i < len(src); i++ {
		switch {
		case src[i] == '\\':
			i++
		case src[i] == quote:
			return i + 1
		case src[i] == '\n' && quote != '`':
			return i
		case quote == '`' && bytes.HasPrefix(src[i:], []byte("${")):
			i = placeholderEnd(src, i+2) - 1
		}
	}
	return len(src)
}

// placeholderEnd returns the position after the } that ends the ${ } whose content starts at i.
// The content is code and can hold strings, back-tick ones included.
func placeholderEnd(src []byte, i int) int {
	for depth := 1; i < len(src); i++ {
		switch src[i] {
		case '\'', '"', '`':
			i = stringEnd(src, i) - 1
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(src)
}

// startsRegexp reports whether a slash after before starts a regular expression literal of
// JavaScript and is not a division. In other languages a slash never stands in these places.
func startsRegexp(before []byte) bool {
	before = bytes.TrimRight(before, " \t\r\n")
	if len(before) == 0 || bytes.IndexByte([]byte("(,=:[!&|?{;+-*%~^>"), before[len(before)-1]) >= 0 {
		return true
	}
	for _, word := range []string{"return", "typeof", "case"} {
		if bytes.HasSuffix(before, []byte(word)) {
			return true
		}
	}
	return false
}

// regexpEnd returns the position after the regular expression that starts at i, or after the
// slash when the line does not hold a whole one.
func regexpEnd(src []byte, i int) int {
	inClass := false
	for j := i + 1; j < len(src) && src[j] != '\n'; j++ {
		switch {
		case src[j] == '\\':
			j++
		case src[j] == '[':
			inClass = true
		case src[j] == ']':
			inClass = false
		case src[j] == '/' && !inClass:
			return j + 1
		}
	}
	return i + 1
}
