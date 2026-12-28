package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const csTitle = "using App.ThirdParty.MiniLib;\npublic static class Title\n{\n    public static string Make(string s) => Text.Truncate(Text.Slugify(s), 20);\n}\n"

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(fixture(t, name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// unusedInCS returns what is unused in an app with the given source files.
func unusedInCS(t *testing.T, files ...string) []string {
	t.Helper()
	return unusedOf(t, "nuget", tree(t, append(files, "App.csproj", "<Project />")...), ".")
}

func TestCSUnusedAfterCopy(t *testing.T) {
	text := readFixture(t, "nuget/app-mit/lib/Example.MiniLib/Text.cs")
	root := tree(t, "App.csproj", "", "src/Title.cs", csTitle, "ThirdParty/Example.MiniLib/Text.cs", text)
	unused := []string{"Reverse", "IsPalindrome", "CountWords", "Capitalize", "Repeat", "PadLeft", "PadRight", "Center"}
	equal(t, "unused", unusedOf(t, "nuget", root, "ThirdParty"), unused)

	// The second round: without these methods nothing needs MaxWidth.
	for _, name := range unused {
		start := strings.LastIndex(text[:strings.Index(text, " "+name+"(")], "    public")
		end := start + strings.Index(text[start:], "\n    }") + len("\n    }\n")
		text = text[:start] + text[end:]
	}
	write(t, text, root, "ThirdParty", "Example.MiniLib", "Text.cs")
	equal(t, "second round", unusedOf(t, "nuget", root, "ThirdParty"), []string{"MaxWidth"})
}

func TestCSUnusedType(t *testing.T) {
	equal(t, "unused", unusedInCS(t, "a.cs", `
internal sealed class Helper { }
abstract class Base { }
class Used : Base { }
public record struct Pair(int A);
enum Mode { A }
var u = new Used();
`), []string{"Helper", "Pair", "Mode"})
}

func TestCSUnusedMethodForms(t *testing.T) {
	equal(t, "unused", unusedInCS(t, "a.cs", `
class C {
    static Dictionary<string, List<int>> A(
        int x = 1, (int, int) y = default)
    {
    }
    int[]? B() => 1;
    async Task<T> D<T>(T t) where T : new() => t;
    public override string ToString() => "";
    abstract void E();
    int field = 1;
}
var c = new C();
`), []string{"A", "B", "D"})
}

func TestCSUnusedOverloads(t *testing.T) {
	equal(t, "unused", unusedInCS(t, "a.cs", "int Parse(string s) { }\nint Parse(int n) { }\nvar x = Parse(1);\n"), []string{})
	equal(t, "never called", unusedInCS(t, "a.cs", "int Parse(string s) { }\nint Parse(int n) { }\n"), []string{"Parse", "Parse"})
}

func TestCSUnusedStringDoesNotKeep(t *testing.T) {
	equal(t, "unused", unusedInCS(t, "a.cs", "void Hidden() { }\nvar x = \"Hidden\";\n"), []string{"Hidden"})
}

func TestCSUnusedInterpolationKeeps(t *testing.T) {
	equal(t, "unused", unusedInCS(t, "a.cs", "int Now() { }\nvar x = $\"at {Now()}\";\n"), []string{})
}

func TestCSUnusedKeywordsNotMethods(t *testing.T) {
	equal(t, "unused", unusedInCS(t, "a.cs", `
if (x) {
} else if (y) {
}
return Foo(1);
using (var s = Open()) {
}
await Bar(2) => {
new Thing(1) { A = 2 };
foreach (var a in b) {
}
`), []string{})
}

func TestCSUnusedBadArgs(t *testing.T) {
	surgeon(t, 2, "unused", "--ecosystem", "nuget")
	surgeon(t, 2, "unused", "--ecosystem", "nuget", "--dir", tree(t, "a.cs", ""))
}

func TestBlankCS(t *testing.T) {
	for src, want := range map[string]string{
		`a /* b */ c // d`:                      `a c`,
		"#region it's \"x\na":                   `a`,
		`f("b \" c") d`:                         `f(" ") d`,
		`f(@"b\") d`:                            `f(@" ") d`,
		`f(@"b "" c") d`:                        `f(@" ") d`,
		`f('"') d; g('\'') e`:                   `f(' ') d; g(' ') e`,
		`f($"at {Now():HH} {{no}} x") d`:        `f($" {Now():HH} ") d`,
		`f($"{(a ? "b" : $"{c} no")}") d`:       `f($"{(a ? " " : $"{c} ")}") d`,
		`f($@"no\{a} ""no""") d`:                `f($@" {a} ") d`,
		`f("""no "no" {no}""") d`:               `f(""" """) d`,
		`f($$"""no {no} {{a}} "no" """) d`:      `f($$""" {{a}} """) d`,
		`f("") + @class + "" d`:                 `f("") + @class + "" d`,
		"f(\"not closed\nd":                     `f(" d`,
		`a } b "c" d`:                           `a } b " " d`,
		`f($"{new { a = 1 }.a} no") d`:          `f($"{new { a = 1 }.a} ") d`,
		"f(@\"no // no\n no\", \"no /* no\") d": `f(@" ", " ") d`,
	} {
		equal(t, src, strings.Join(strings.Fields(string(blankCS([]byte(src)))), " "), want)
	}
	equal(t, "line breaks", strings.Count(string(blankCS([]byte("@\"\r\n\" /*\n*/ \"\"\"\n\"\"\""))), "\n"), 3)
}

// Cut-off source must not end in a panic.
func TestBlankCSCutOff(t *testing.T) {
	src := `a $"b {c("\"", '\'')} \" d" @"e""" $$"""{{f}} """ /* g */ // h`
	for i := range src {
		blankCS([]byte(src[:i]))
		blankCS([]byte(src[i:]))
	}
}

func TestCSUnusedOperatorsAndIndexers(t *testing.T) {
	equal(t, "unused", unusedInCS(t, "a.cs", `
class C {
    public static C operator +(C a, C b) { }
    public static bool operator true(C a) { }
    public static implicit operator int(C a) => 1;
    public int this[int i] { get { } }
    #region it's "quoted
    [Obsolete("no")]
    public static int Old() => 1;
    #endregion
}
var c = new C();
`), []string{"Old"})
}
