package main

import (
	"strings"
	"testing"
)

func TestBlankComments(t *testing.T) {
	for _, tt := range [][2]string{
		{"a // b", "a"},
		{"'http://x' // y", "'http://x'"},
		{"/* a */ b /* c */", "b"},
		{"a /* b\nc */ d", "a\nd"},
		{`"/* not a comment */"`, `"/* not a comment */"`},
		{`'\'' // y`, `'\''`},
		{"x = /[/*]/; // y", "x = /[/*]/;"},
		{"a / b // y", "a / b"},
	} {
		equal(t, tt[0], strings.Join(strings.Fields(string(blankComments([]byte(tt[0]), false))), " "),
			strings.Join(strings.Fields(tt[1]), " "))
	}
	equal(t, "line breaks", strings.Count(string(blankComments([]byte("/*\n\r\n*/"), false)), "\n"), 2)
}

func TestBlankCommentsNested(t *testing.T) {
	src := []byte("/* a /* b */ c */ d")
	equal(t, "nested", strings.TrimSpace(string(blankComments(src, true))), "d")
	equal(t, "not nested", strings.TrimSpace(string(blankComments(src, false))), "c */ d")
}

func TestIdentifiers(t *testing.T) {
	names := []string{}
	for _, id := range identifiers([]byte("foo.bar_1($x,\n2y)")) {
		names = append(names, id.name)
	}
	equal(t, "names", names, []string{"foo", "bar_1", "$x", "y"})
	equal(t, "line", identifiers([]byte("a\nb"))[1].line, 2)
}

func TestBlankCommentsRegexAndURL(t *testing.T) {
	found := false
	for _, id := range identifiers(blankComments([]byte(`const u = "http://a/b"; const r = /\/\//; f();`), false)) {
		found = found || id.name == "f"
	}
	equal(t, "f found", found, true)
}
