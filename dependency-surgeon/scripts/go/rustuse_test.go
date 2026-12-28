package main

import (
	"strings"
	"testing"
)

func minilibUses(src string) []string {
	return rustUses([]byte(src), set{"minilib": true})["minilib"].sorted()
}

func TestRustUseForms(t *testing.T) {
	for src, want := range map[string]string{
		"use minilib::a::b;":                               "minilib::a::b",
		"use minilib::{a, b::c, d as e};":                  "minilib::a minilib::b::c minilib::d",
		"use minilib::*;":                                  "minilib::*",
		"use minilib;":                                     "minilib::*",
		"use minilib as m;":                                "minilib::*",
		"use minilib::{self, a};":                          "minilib::* minilib::a",
		"use ::minilib::a;":                                "minilib::a",
		"pub(crate) use minilib::a;":                       "minilib::a",
		"use {minilib::a, other::b};":                      "minilib::a",
		"let x = minilib::a::B::new();":                    "minilib::a::B::new",
		"let x = minilib :: a::<u8>();":                    "minilib::a",
		"extern crate minilib;":                            "minilib::*",
		"#[macro_use] extern crate minilib as m;":          "minilib::*",
		"#[derive(Clone, minilib::Name)] struct S;":        "minilib::Name",
		"minilib::name!(1);":                               "minilib::name",
		"let minilib = 1; f(minilib);":                     "",
		"fn f() -> impl Iterator + use<'_> { minilib::a }": "minilib::a",
	} {
		equal(t, src, strings.Join(minilibUses(src), " "), want)
	}
}

func TestRustUseNestedBraces(t *testing.T) {
	equal(t, "uses", minilibUses("use minilib::{\n    slugify,\n    text::{pad_left, pad_right},\n};"),
		[]string{"minilib::slugify", "minilib::text::pad_left", "minilib::text::pad_right"})
}

func TestRustUseIgnoresCommentsAndStrings(t *testing.T) {
	equal(t, "uses", minilibUses(`// minilib::ghost();
/* outer /* inner */ minilib::phantom(); */
let s = "minilib::text";
let r = r#"a "minilib::raw" b"#;
minilib::slugify("a")`), []string{"minilib::slugify"})
}

func TestRustUseRename(t *testing.T) {
	equal(t, "uses", rustUses([]byte("ml::slugify(minilib::slugify(x))"), set{"ml": true}), map[string]set{"ml": {"ml::slugify": true}})
}

func TestRustUseNotPrefix(t *testing.T) {
	equal(t, "uses", minilibUses("minilibx::f(); my_minilib::f(); crate::minilib::f(); use other::minilib::g;"), []string{})
}

func TestBlankRust(t *testing.T) {
	for src, want := range map[string]string{
		`f("a \" b") c`:                         `f(" ") c`,
		`f(r"a\") c`:                            `f(r" ") c`,
		`f(r#"a " b"#) c`:                       `f(r#" "#) c`,
		`f(br##"a "# b"##) c`:                   `f(br##" "##) c`,
		`f(b"a") c`:                             `f(b" ") c`,
		`f('a', '\'', '\u{1F600}', '"', 'é') c`: `f(' ', ' ', ' ', ' ', ' ') c`,
		`fn f<'a>(x: &'a str) -> &'a str {}`:    `fn f<'a>(x: &'a str) -> &'a str {}`,
		`r#type + bar"x"`:                       `r#type + bar" "`,
		"f(\"a\nb\") c":                         "f(\" \") c",
		`a // "b`:                               `a`,
		`a /* /* */ " */ b`:                     `a b`,
	} {
		equal(t, src, strings.Join(strings.Fields(string(blankRust([]byte(src), true))), " "), want)
	}
	equal(t, "texts kept", string(blankRust([]byte(`"a" /* b */ 'c'`), false)), `"a"         'c'`)
	src := `a "b\"" r#"c"# 'd' '\'' <'e> /* f /* g */ */ // h`
	for i := range src { // cut-off source must not end in a panic
		blankRust([]byte(src[:i]), true)
		blankRust([]byte(src[i:]), true)
	}
}

func TestRustUseLifetimeNotChar(t *testing.T) {
	equal(t, "uses", minilibUses("fn f<'a>(x: &'a str) { minilib::slugify(x); }"), []string{"minilib::slugify"})
}
