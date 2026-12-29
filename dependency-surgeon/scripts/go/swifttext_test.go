package main

import (
	"strings"
	"testing"
)

func TestBlankSwift(t *testing.T) {
	for src, want := range map[string]string{
		`"a \(b) c"`:                        `"  \(b)  "`,
		`#"\(x)"#`:                          `#"    "#`,
		`#"y \#(x) z"#`:                     `#"  \#(x)  "#`,
		`"\(f("q", (1)))z"; k`:              `"\(f(" ", (1))) "; k`,
		"\"\"\"\n a \"b\" \\(c)\n\"\"\"; k": "\"\"\"\n       \\(c)\n\"\"\"; k",
		"#\"\"\"\n a \"\"\" b\n\"\"\"#; k":  "#\"\"\"\n        \n\"\"\"#; k",
		`#"""#; k // c`:                     `#" "#; k     `,
		`"a\"b"; k`:                         `"    "; k`,
		`"a\\"; k`:                          `"   "; k`,
		"\"open\nk":                         "\"    \nk",
		`/* /* a */ b */ k`:                 `                k`,
		"k // \"a\nm":                       "k      \nm",
		`"/* a */"; k`:                      `"       "; k`,
		"`a \"b`; k \"c\"":                  "`a \"b`; k \" \"",
		`#/a"b/#; "c"`:                      `#/   /#; " "`,
		"#/\na\"b\n/#; \"c\"":               "#/\n   \n/#; \" \"",
		"#if a // b\nk":                     "#if a     \nk",
		`#`:                                 `#`,
		`"\`:                                `" `,
		`"\(`:                               `"\(`,
	} {
		equal(t, src, string(blankSwift([]byte(src), true)), want)
	}
	src := `"a // b" /* c */ #"d"#`
	equal(t, "texts stay", string(blankSwift([]byte(src), false)), strings.Replace(src, "/* c */", "       ", 1))
}
