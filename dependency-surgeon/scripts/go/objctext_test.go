package main

import (
	"strings"
	"testing"
)

func TestBlankObjC(t *testing.T) {
	for src, want := range map[string]string{
		"a // b\nc":                           "a     \nc",
		"a // b \\\nc\nd":                     "a       \n \nd",
		"a // b \\\r\nc\r\nd":                 "a       \r\n \r\nd",
		"a // b\rc":                           "a     \rc",
		"/* /* a */ b":                        "           b",
		"/* a\nb */ c":                        "    \n     c",
		"/* open":                             "       ",
		`@"a // b" c`:                         `@"      " c`,
		`"a\"b" c "d"`:                        `"    " c " "`,
		`"a\\" c`:                             `"   " c`,
		"\"a\\\nb\" c":                        "\"  \n \" c",
		"\"a\\\r\nb\" c":                      "\"  \r\n \" c",
		`'"' a "b"`:                           `' ' a " "`,
		`'\'' a`:                              `'  ' a`,
		`L'x' a`:                              `L' ' a`,
		"#error don't\n@\"b\"; c":             "#error don't\n@\" \"; c",
		"#pragma mark 'open\nint a = 'b';":    "#pragma mark 'open\nint a = ' ';",
		"#pragma mark don't // c\nit's /*a*/": "#pragma mark don't     \nit's      ",
		"int a = 1'000; char b = 'c';":        "int a = 1'000; char b = ' ';",
		"\"open\nk \"a\"":                     "\"open\nk \" \"",
		"R\"x(a \" // )\"\nb)x\" k \"c\"":     "R\"x(         \n   \" k \" \"",
		`FOOR"(a" k`:                          `FOOR"  " k`,
		`"\`:                                  `"\`,
		`// \`:                                `    `,
		`'`:                                   `'`,
	} {
		equal(t, src, string(blankObjC([]byte(src), true)), want)
	}
	src := `"a // b" /* c */ 'd' R"(/*)"`
	equal(t, "texts stay", string(blankObjC([]byte(src), false)), strings.Replace(src, "/* c */", "       ", 1))
}

func TestObjcImports(t *testing.T) {
	modules, headers := objcImports([]byte("\ufeff#import <First/First.h>\r\n" + `
@import Mod;
@import Deep.Part.More;
  #  import <Kit/Sub/Kit.h> // why
#include <Inc/Inc.h>
#import "Own.h"
/* x */ #include "dir/Other.h"
#import <Plain.h>
#import <Kit/Again.h>
// #import <No1/No1.h>
/*
#import <No2/No2.h>
@import No3;
*/
NSString *s = @"@import No4;";
#error don't
#import "Last.h"
`))
	equal(t, "modules", strings.Join(modules, " "), "Deep First Inc Kit Mod")
	equal(t, "headers", strings.Join(headers, " "), "Last.h Own.h Plain.h dir/Other.h")
}
