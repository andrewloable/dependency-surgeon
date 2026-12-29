package main

import (
	"bytes"
	"regexp"
	"strings"
)

// blankObjC returns src with its comments blanked, which do not nest in Objective-C and C. With
// texts the contents of texts are blanked too. Line ends and lengths stay.
func blankObjC(src []byte, texts bool) []byte {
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
			end := objcLineEnd(src, i)
			blank(i, end)
			i = end
		case bytes.HasPrefix(rest, []byte("/*")):
			end := blockCommentEnd(src, i, false)
			blank(i, end)
			i = end
		case rest[0] == '"' || rest[0] == '\'':
			from, end := objcTextEnd(src, i)
			if texts && from < end {
				blank(from, end)
			}
			i = max(end, i) + 1
		default:
			i++
		}
	}
	return out
}

// objcLineEnd returns the end of the line at i. A backslash before it joins the next line.
func objcLineEnd(src []byte, i int) int {
	for ; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i = objcEscapeEnd(src, i) - 1
		case '\n', '\r':
			return i
		}
	}
	return len(src)
}

// objcEscapeEnd returns the position after the backslash at i and the character behind it, which
// can be a line end of two characters.
func objcEscapeEnd(src []byte, i int) int {
	if bytes.HasPrefix(src[i+1:], []byte("\r\n")) {
		return i + 3
	}
	return min(i+2, len(src))
}

// objcRawText is the start of a raw text of C++, which can go over many lines.
var objcRawText = regexp.MustCompile(`^"([^\s()\\"]{0,16})\(`)

// objcTextEnd returns where the contents of the text whose quote is at i start and end. A quote
// that starts no text, such as the one in "#error don't", gives an end of 0.
func objcTextEnd(src []byte, i int) (from, end int) {
	word := i
	for word > 0 && isWordByte(src[word-1]) {
		word--
	}
	switch prefix := string(src[word:i]); {
	case src[i] == '"' && strings.HasSuffix(prefix, "R") && len(prefix) <= 3:
		if m := objcRawText.FindSubmatch(src[i:]); m != nil {
			from = i + len(m[0])
			last := append(append([]byte(")"), m[1]...), '"')
			if n := bytes.Index(src[from:], last); n >= 0 {
				return from, from + n + len(last) - 1
			}
		}
	case src[i] == '\'' && prefix != "" && prefix != "L" && prefix != "u" && prefix != "U" && prefix != "u8":
		return 0, 0 // don't, or 1'000 in C++
	}
	for end = i + 1; end < len(src); {
		switch src[end] {
		case src[i]:
			return i + 1, end
		case '\\':
			end = objcEscapeEnd(src, end)
		case '\n', '\r':
			return 0, 0
		default:
			end++
		}
	}
	return 0, 0
}

var (
	objcModule    = regexp.MustCompile(`@\s*import\s+([^\s.;]+)`)
	objcInclusion = regexp.MustCompile(`(?:^|[\r\n])[ \t]*#[ \t]*(?:import|include|include_next)[ \t]*(?:"([^"\r\n]*)"|<([^>\r\n]*)>)`)
)

// objcInclude is one line #import or #include.
type objcInclude struct {
	name   string // the path in it
	angled bool   // it is in < >
}

func objcIncludes(src []byte) []objcInclude {
	src = withoutBOM(src)
	var out []objcInclude
	for _, m := range objcInclusion.FindAllSubmatchIndex(blankObjC(src, true), -1) {
		if m[2] >= 0 {
			out = append(out, objcInclude{name: string(src[m[2]:m[3]])})
		} else {
			out = append(out, objcInclude{string(src[m[4]:m[5]]), true})
		}
	}
	return out
}

// objcModules returns the modules of the lines @import X.
func objcModules(src []byte) []string {
	names := set{}
	for _, m := range objcModule.FindAllSubmatch(blankObjC(src, true), -1) {
		names.add(string(m[1]))
	}
	return names.sorted()
}

// objcImports returns the modules of the lines @import X and #import <X/...>, and the headers of
// the lines #import "..." and #import <...> without a folder. #include counts like #import.
func objcImports(src []byte) (modules, headers []string) {
	mods, heads := set{}, set{}
	mods.add(objcModules(src)...)
	for _, inc := range objcIncludes(src) {
		if module, _, ok := strings.Cut(inc.name, "/"); ok && inc.angled {
			mods.add(module)
		} else {
			heads.add(inc.name)
		}
	}
	return mods.sorted(), heads.sorted()
}
