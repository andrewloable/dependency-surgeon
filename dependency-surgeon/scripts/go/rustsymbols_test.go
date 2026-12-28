package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

const cargoFixtures = "../../../testdata/cargo/"

func rustSymbolsOf(t *testing.T, dir, crate string) []string {
	t.Helper()
	text, _ := surgeon(t, 0, "symbols", "--ecosystem", "cargo", "--dir", dir, "--import-path", crate)
	var res struct{ Packages []Package }
	if err := json.Unmarshal([]byte(text), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Packages) != 1 || res.Packages[0].Path != crate {
		t.Fatalf("packages = %v, want one named %s", res.Packages, crate)
	}
	return res.Packages[0].Symbols
}

func TestRustSymbolsMinilib(t *testing.T) {
	equal(t, "symbols", rustSymbolsOf(t, cargoFixtures+"app-mit/app/vendor/minilib", "minilib"), []string{
		"minilib::Counter::add", "minilib::Counter::new", "minilib::Counter::value", "minilib::capitalize",
		"minilib::center", "minilib::count_words", "minilib::is_alnum", "minilib::is_palindrome", "minilib::pad_left",
		"minilib::pad_right", "minilib::repeat", "minilib::reverse", "minilib::slugify", "minilib::truncate",
	})
}

func TestRustSymbolsFixedSlice(t *testing.T) {
	file := cargoFixtures + "app-fixed/app/src/thirdparty/parselib.rs"
	equal(t, "symbols", rustSymbolsOf(t, file, "parselib"), []string{"parselib::parse_size"})
}

func TestRustSymbolsModulesAndImpls(t *testing.T) {
	root := tree(t, "src/lib.rs", `pub mod a;
mod b { pub fn f() {} }
pub struct Wrap<T>(T);
impl<T> Wrap<T> { fn get(&self) {} }
impl fmt::Display for Wrap<u8> { fn fmt(&self) {} }
impl<T, F: Fn(T) -> u8> From<F> for my::Other<T> where T: Copy { fn from(f: F) -> Self { Other } }
trait Shape { fn area(&self); fn twice(&self) -> [u8; 2] { [0; 2] } }
pub(crate) const unsafe extern "C" fn last() {}
`, "src/a.rs", "pub fn g() {}", "src/c/d.rs", "pub fn h() {}", "src/c/mod.rs", "fn i() {}")
	equal(t, "symbols", rustSymbolsOf(t, root, "x"), []string{
		"x::Other::from", "x::Shape::area", "x::Shape::twice", "x::Wrap::fmt", "x::Wrap::get",
		"x::a::g", "x::b::f", "x::c::d::h", "x::c::i", "x::last",
	})
}

func TestRustSymbolsSkipsNestedAndTests(t *testing.T) {
	root := tree(t, "lib.rs", `fn outer() { fn inner() {} if true { struct S; impl S { fn deep() {} } } }
#[cfg(test)]
mod tests { use super::*; fn helper() {} #[test] fn works() {} }
#[cfg(test)]
fn only_in_tests() {}
#[cfg(feature = "test")]
fn kept() {}
fn after() {}
`)
	equal(t, "symbols", rustSymbolsOf(t, root, "x"), []string{"x::after", "x::kept", "x::outer"})
}

func TestRustSymbolsBadArgs(t *testing.T) {
	surgeon(t, 2, "symbols", "--ecosystem", "cargo", "--dir", ".")
	surgeon(t, 2, "symbols", "--ecosystem", "cargo", "--import-path", "x")
	surgeon(t, 2, "symbols", "--ecosystem", "cargo", "--dir", t.TempDir(), "--import-path", "x")
	surgeon(t, 2, "symbols", "--ecosystem", "cargo", "--dir", filepath.Join(t.TempDir(), "no"), "--import-path", "x")
}

func TestRustSymbolsBraceInCharLiteral(t *testing.T) {
	root := tree(t, "lib.rs", "mod a { fn first() { let x = ('{', b'{', r#\"\"{\"#); } fn mid() { \"}}\"; } fn second() {} }\nfn third() {}\n")
	equal(t, "symbols", rustSymbolsOf(t, root, "x"), []string{"x::a::first", "x::a::mid", "x::a::second", "x::third"})
}

func TestRustSymbolsHardShapes(t *testing.T) {
	root := tree(t, "lib.rs", `impl<T: Clone> Foo<T> { fn generic() {} }
impl Foo for Vec<Bar> { fn on_vec() {} }
impl crate::a::Foo { pub(crate) async unsafe fn by_path() {} }
macro_rules! make { ($n:ident) => { fn hidden() {} impl Foo { fn $n() {} } } }
make! { fn generated() {} }
impl<T> Foo<T>
where
    T: Iterator<Item = [u8; 2]>,
{
    fn after_where<F>(f: F) -> Result<u8, ()>
    where
        F: Fn(&T) -> u8,
    {
        fn inner() {}
    }
}
impl<'a> dyn Shape + 'a { fn on_dyn() {} }
impl Shape for &'a mut Bar { fn on_ref() {} }
impl<const N: usize> Shape for [Bar; N] { fn on_array() {} }
unsafe impl Send for Bar {}
fn takes(x: impl Fn() -> u8) -> impl Iterator<Item = u8> { x }
extern "C" { fn from_c(); }
fn last() {}
`)
	equal(t, "symbols", rustSymbolsOf(t, root, "x"), []string{
		"x::Bar::on_ref", "x::Foo::after_where", "x::Foo::by_path", "x::Foo::generic", "x::Shape::on_dyn", "x::Vec::on_vec",
		"x::from_c", "x::generated", "x::last", "x::on_array", "x::takes",
	})
}
