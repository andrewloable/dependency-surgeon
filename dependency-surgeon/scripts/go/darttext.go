package main

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
)

// dartBlanker replaces parts of Dart source by spaces. Line breaks and positions stay.
type dartBlanker struct {
	src, out []byte
	texts    bool // blank the contents of strings too, but not the code in their ${ }

	kotlin, java, groovy bool // the language, when it is not Dart
}

// blankDart returns src without its comments and, with texts set, without the contents of its
// strings. The quotes stay.
func blankDart(src []byte, texts bool) []byte {
	b := &dartBlanker{src: src, out: bytes.Clone(src), texts: texts}
	b.code(0, false)
	return b.out
}

func (b *dartBlanker) blank(from, to int) {
	for ; from < to; from++ {
		if b.out[from] != '\n' && b.out[from] != '\r' {
			b.out[from] = ' '
		}
	}
}

// code reads code from i on. In a placeholder it stops after the } that ends it.
func (b *dartBlanker) code(i int, placeholder bool) int {
	depth := 0
	for i < len(b.src) {
		switch rest := b.src[i:]; {
		case bytes.HasPrefix(rest, []byte("//")):
			end := lineEnd(b.src, i)
			b.blank(i, end)
			i = end
		case bytes.HasPrefix(rest, []byte("/*")):
			end := blockCommentEnd(b.src, i, !b.java && !b.groovy)
			b.blank(i, end)
			i = end
		case rest[0] == '`' && b.kotlin: // a name can have quotes: fun `it's fine`()
			if end := bytes.IndexAny(rest[1:], "`\n"); end >= 0 {
				i += end
			}
			i += 2
		case rest[0] == '\'' || rest[0] == '"':
			raw := i > 0 && b.src[i-1] == 'r' && (i == 1 || !isWordByte(b.src[i-2]))
			i = b.text(i, raw)
		case rest[0] == '{':
			depth++
			i++
		case rest[0] == '}':
			i++
			if depth == 0 && placeholder {
				return i
			}
			depth--
		default:
			i++
		}
	}
	return i
}

// text reads the string that starts at i and returns the position after it. A string with one
// quote at each end does not go on after the end of the line.
func (b *dartBlanker) text(i int, raw bool) int {
	quote := b.src[i : i+1]
	if triple := bytes.Repeat(quote, 3); bytes.HasPrefix(b.src[i:], triple) {
		quote = triple
	}
	from := i + len(quote) // the start of what is not blanked yet
	done := func(to int) {
		if b.texts {
			b.blank(from, to)
		}
	}
	for i = from; i < len(b.src); {
		switch rest := b.src[i:]; {
		case bytes.HasPrefix(rest, quote):
			done(i)
			i += len(quote)
			for b.kotlin && len(quote) == 3 && i < len(b.src) && b.src[i] == '"' {
				i++ // of more than three quotes the last three end the text
			}
			return i
		case rest[0] == '\n' && len(quote) == 1:
			done(i)
			return i
		case raw:
			i++
		case rest[0] == '\\' && !(b.kotlin && len(quote) == 3):
			i += 2
		case b.java:
			i++
		case bytes.HasPrefix(rest, []byte("${")):
			done(i)
			i = b.code(i+2, true)
			from = i
		case rest[0] == '$':
			done(i + 1) // $name is a mention of name
			for i++; i < len(b.src) && isWordByte(b.src[i]) && b.src[i] != '$' && b.src[i] < 0x80; i++ {
			}
			from = i
		default:
			i++
		}
	}
	done(len(b.src))
	return len(b.src)
}

// dartImport is one address of an import, export or part line. A line with conditions has
// several.
type dartImport struct {
	uri   string
	part  bool
	names []string // behind "show"
}

var (
	dartDirective = regexp.MustCompile(`(?m)(?:^|;)\s*(?:@\w+(?:\([^)]*\))?\s*)*(import|export|part)\s*r?['"]`)
	dartQuoted    = regexp.MustCompile(`'''[^']*'''|"""[^"]*"""|'[^'\n]*'|"[^"\n]*"`)
	dartCondition = regexp.MustCompile(`\([^()]*\)`)
	dartShow      = regexp.MustCompile(`\bshow\s+([\w$]+(?:\s*,\s*[\w$]+)*)`)
	dartName      = regexp.MustCompile(`[\w$]+`)
)

// dartImports returns what the import, export and part lines of a file name. "part of" is
// none of them: it leads back to the file that names the part.
func dartImports(src []byte) []dartImport {
	var out []dartImport
	text := blankDart(src, true)
	for _, m := range dartDirective.FindAllSubmatchIndex(text, -1) {
		start := m[3]
		end := bytes.IndexByte(text[start:], ';')
		if end < 0 {
			continue
		}
		line := bytes.Clone(text[start : start+end])
		for _, c := range dartCondition.FindAllIndex(line, -1) {
			copy(line[c[0]:c[1]], bytes.Repeat([]byte(" "), c[1]-c[0]))
		}
		var names []string
		for _, show := range dartShow.FindAllSubmatch(line, -1) {
			names = append(names, dartName.FindAllString(string(show[1]), -1)...)
		}
		for _, q := range dartQuoted.FindAllIndex(line, -1) {
			uri := strings.Trim(string(src[start+q[0]:start+q[1]]), `'"`)
			if plain, err := url.PathUnescape(uri); err == nil {
				uri = plain
			}
			out = append(out, dartImport{uri: uri, part: string(text[m[2]:m[3]]) == "part", names: names})
		}
	}
	return out
}

// dartPackageOf splits "package:name/path". The name is empty for another kind of address.
func dartPackageOf(uri string) (name, file string) {
	rest, ok := strings.CutPrefix(uri, "package:")
	if !ok {
		return "", ""
	}
	name, file, _ = strings.Cut(rest, "/")
	return name, file
}
