package main

import (
	"slices"
	"strings"
	"testing"
)

func unusedInRust(t *testing.T, src string) []string {
	t.Helper()
	return unusedOf(t, "cargo", tree(t, "Cargo.toml", "", "src/lib.rs", src), ".")
}

const rustTitle = "pub fn page_title(s: &str) -> String { minilib::truncate(&minilib::slugify(s), 9) }\n"

var minilibUnused = []string{"reverse", "is_palindrome", "count_words", "capitalize", "repeat", "pad_left", "pad_right", "center"}

func TestRustUnusedPathCrate(t *testing.T) {
	text := readFixture(t, "cargo/app-mit/app/vendor/minilib/src/lib.rs")
	got := unusedOf(t, "cargo", tree(t, "Cargo.toml", "", "src/lib.rs", rustTitle, "thirdparty/minilib/src/lib.rs", text), "thirdparty/minilib")
	for _, name := range append([]string{"Counter"}, minilibUnused...) {
		if !slices.Contains(got, name) {
			t.Errorf("%s is missing in %v", name, got)
		}
	}
	for _, name := range []string{"slugify", "truncate", "is_alnum", "DEFAULT_SEP", "MAX_WIDTH", "new"} {
		if slices.Contains(got, name) {
			t.Errorf("%s is reported", name)
		}
	}
}

func TestRustUnusedSecondRound(t *testing.T) {
	text := strings.ReplaceAll(readFixture(t, "cargo/app-mit/app/vendor/minilib/src/lib.rs"), "\r\n", "\n")
	text, _, ok := strings.Cut(text, "/// Returns the characters in the opposite order.")
	if !ok {
		t.Fatal("the fixture has changed")
	}
	root := tree(t, "Cargo.toml", "", "src/lib.rs", rustTitle, "thirdparty/minilib/src/lib.rs", text)
	equal(t, "unused", unusedOf(t, "cargo", root, "thirdparty/minilib"), []string{"MAX_WIDTH"})
}

func TestRustUnusedStringDoesNotKeep(t *testing.T) {
	equal(t, "unused", unusedInRust(t, `fn one() {}
fn two() {}
fn main() { print("one"); print(r#"two "quoted" two"#); print(b"one"); }
`), []string{"one", "two"})
}

func TestRustUnusedTraitImplNotReported(t *testing.T) {
	equal(t, "unused", unusedInRust(t, `struct T;
impl Display for T { fn fmt(&self) {} }
impl Shape for T {
    fn area(&self) {}
}
impl T {
    fn own(&self) {}
}
#[no_mangle]
pub extern "C" fn called_from_c() {}
#[test]
fn checks() {}
fn main() { let t = T; }
`), []string{"own"})
}

func TestRustUnusedLifetimes(t *testing.T) {
	equal(t, "unused", unusedInRust(t, `fn first<'a>(x: &'a str) -> &'a str { x }
fn second<'a, 'b: 'a>(x: &'a str, y: &'b str) -> &'a str { first(x) }
fn quote() -> char { '\'' }
fn lone() {}
fn main() { second("a", "b"); quote(); }
`), []string{"lone"})
}

func TestRustUnusedKinds(t *testing.T) {
	equal(t, "unused", unusedInRust(t, `pub(in crate::x) async unsafe fn a1() {}
pub enum B1 { X }
type C1 = u8;
static mut D1: u8 = 0;
macro_rules! e1 { () => {} }
mod f1 {}
const _: () = ();
const fn g1() {}
`), []string{"a1", "B1", "C1", "D1", "e1", "f1", "g1"})
}

func TestRustUnusedBadArgs(t *testing.T) {
	surgeon(t, 2, "unused", "--ecosystem", "cargo")
	root := tree(t, "src/lib.rs", "fn a() {}")
	surgeon(t, 2, "unused", "--ecosystem", "cargo", "--dir", root, "--module-root", root)
}
