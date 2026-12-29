package main

import (
	"strings"
	"testing"
)

func TestBlankKotlin(t *testing.T) {
	for _, c := range []struct{ file, src, want string }{
		{"a.kt", `"$a ${b("c")} d"`, `" a ${b(" ")}  "`},
		{"a.java", `"$a ${b} d" + c`, `"         " + c`},
		{"a.kt", `/* a /* b */ c */ d`, `                  d`},
		{"a.java", `/* a /* b */ c`, `             c`},
		{"a.kt", `"""C:\""" + a`, `"""   """ + a`},
		{"a.kt", `"""a"""" + b`, `""" """" + b`},
		{"a.kt", `"""${a} "x" """ + b`, `"""${a}     """ + b`},
		{"a.java", `"""a \""" b""" + c`, `"""        """ + c`},
		{"a.kt", "fun `it's \"fine`() = a // b", "fun `it's \"fine`() = a     "},
		{"a.kt", `'"' + a + '\'' + b`, `' ' + a + '  ' + b`},
		{"a.kt", `"""""" + a`, `"""""" + a`},
		{"a.groovy", `'''x''' + a /* /* */ + b`, `''' ''' + a          + b`},
		{"a.kt", `"open`, `"    `},
		{"a.kt", "`open\na", "`open\na"},
	} {
		equal(t, c.src, string(blankKotlin(c.file, []byte(c.src))), c.want)
	}
}

func TestJVMNames(t *testing.T) {
	names := func(file, src string) *jvmNames {
		n := &jvmNames{chains: set{}, packages: set{}, resources: set{}, defined: set{}}
		n.read(file, []byte(src))
		return n
	}
	for _, c := range []struct {
		file, src string
		want      string
	}{
		{"a.java", "package x.y;\nimport static a.b.C.d;\nimport a.c.*;", "a.b.C a.b.C.d a.c"},
		{"a.kt", "import a.b.C as D\nval x = e . f\n  .G()", "a.b.C e.f.G kotlin"},
		{"a.java", `Class.forName("a.b.C"); // d.e.F`, "Class.forName a.b.C"},
		{"AndroidManifest.xml", `<!-- a.b.X --><activity android:name="a.b.C$D"/>`, "a.b.C"},
		{"rules.pro", "-keep class a.b.C { *; }\n-dontwarn d.e.**", "a.b.C"},
		{"src/main/resources/META-INF/services/a.b.I", "c.d.E", "c.d.E"},
		{"notes.txt", "a.b.C", ""},
	} {
		equal(t, c.file, strings.Join(names(c.file, c.src).chains.sorted(), " "), c.want)
	}
	equal(t, "package", names("a.java", "package x.y;").packages.sorted(), []string{"x.y"})
	n := names("res/layout/main.xml", `<a.b.V style="@style/Theme.A" x="?attr/col" y="?plain" z="@android:color/w"/>`)
	equal(t, "resources", n.resources.sorted(), []string{"Theme_A", "col", "plain", "w"})
	equal(t, "file", n.defined.sorted(), []string{"main"})
	equal(t, "values", names("app/src/main/res/values-de/x.xml", `<style name="My.Theme" parent="Up.T"/>`).defined.sorted(), []string{"My_Theme"})
	equal(t, "R", names("a.kt", "R.string.hello").resources.sorted(), []string{"hello"})
}
