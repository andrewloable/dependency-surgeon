package main

import (
	"strings"
	"testing"
)

func unusedInJVM(t *testing.T, files ...string) []string {
	t.Helper()
	return unusedOf(t, "gradle", tree(t, append(files, "settings.gradle.kts", "")...), ".")
}

func TestKotlinUnused(t *testing.T) {
	equal(t, "unused", unusedInJVM(t, "a.kt", `package a
fun usedF(x: Int) = x
fun idleF(x: Int): Int { return x }
private suspend fun <T : Any> List<T>.idleExt(
    a: Int, b: (Int) -> Unit = {},
) {}
fun (() -> Unit).idleOnFunction() {}
fun String?.idleNullable() = 1
futuremodifier fun idleFuture() {}
fun Map.Entry<String, List<Int>>.usedExt() = 1
val usedVal = 1
const val IDLE_CONST = 1
val String.idleProp: Int get() = 1
private val idleLazy by lazy { 1 }
var idleVar: String? = null
class Used { fun usedM() {} }
data class Idle(val x: Int)
sealed interface IdleI
fun interface IdleFun { fun usedG() }
object IdleObject { }
enum class IdleEnum { A }
typealias IdleAlias = Int
class After(val y: Int)
fun main() { usedF(usedVal); Used().usedM(); mapOf<String, List<Int>>().entries.first().usedExt(); usedG(); After(1).y; print(x) }
`), []string{"idleF", "idleExt", "idleOnFunction", "idleNullable", "idleFuture", "IDLE_CONST", "idleProp", "idleLazy", "idleVar",
		"Idle", "IdleI", "IdleFun", "IdleObject", "IdleEnum", "IdleAlias"})
}

func TestJavaUnused(t *testing.T) {
	equal(t, "unused", unusedInJVM(t, "A.java", `package app;
import java.util.List;
class A {
  static final int IDLE = 1;
  private int used = 1;
  A() { this(1); }
  public static <T> List<T> idleGeneric(
      List<T> a, int b) throws Exception, Error {
    return null;
  }
  int[] idleArray() { return null; }
  abstract void idleAbstract();
  void usedM() { if (used == 1) { return; } else if (x(1)) { } new B(1); break out; }
  boolean x(int i) { return usedM(); }
}
class B { B(int i) { } }
class Idle {
  private Idle() { Idle.class.getName(); }
}
record IdleRecord(int a) { }
enum IdleEnum { X }
non-sealed interface IdleInterface { }
@interface IdleNote { }
class Main { public static void main(String[] a) { new A(); new Main(); } }
class User { Main m() { return m(); } }
`), []string{"IDLE", "idleGeneric", "idleArray", "idleAbstract", "Idle", "IdleRecord", "IdleEnum", "IdleInterface", "IdleNote", "User"})
}

func TestJVMUnusedKinds(t *testing.T) {
	dir := tree(t, "build.gradle", "", "b.kt", "class A\nfun b() {}\nval c = 1\n", "a.java", "class D {\n  int e;\n  void f() {}\n}\n")
	found, err := unusedJVM(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "found", found, []Unused{{"D", "type", "a.java", 1}, {"e", "field", "a.java", 2}, {"f", "method", "a.java", 3},
		{"A", "type", "b.kt", 1}, {"b", "function", "b.kt", 2}, {"c", "variable", "b.kt", 3}})
}

// The address before the name must not be taken for a comment.
func TestKotlinUsedFromXML(t *testing.T) {
	src := "package p\nclass Badge\nclass Idle\n"
	equal(t, "layout", unusedInJVM(t, "a.kt", src, "res/layout/m.xml", `<x xmlns:a="http://x"><p.Badge/></x>`), []string{"Idle"})
	equal(t, "in a text", unusedInJVM(t, "a.kt", src, "res/layout/m.xml", `<x xmlns:a="http://x" a:layout_behavior="p.Badge"/>`), []string{"Idle"})
	equal(t, "rules", unusedInJVM(t, "a.kt", src, "rules.pro", "-keep class p.Badge"), []string{"Idle"})
	equal(t, "service", unusedInJVM(t, "a.kt", src, "resources/META-INF/services/p.I", "p.Badge"), []string{"Idle"})
	equal(t, "reflection", unusedInJVM(t, "a.kt", src, "b.java", `class B { B b = Class.forName("p.Badge") + "Idle"; }`+"\n// B"), []string{"Idle", "B"})
	equal(t, "build file", unusedInJVM(t, "a.kt", src, "app/build.gradle.kts", `application { mainClass = "p.Badge" }`), []string{"Idle"})
}

func TestKotlinAnnotated(t *testing.T) {
	equal(t, "unused", unusedInJVM(t, "a.kt", `
@Subscribe
fun a() {}
@Subscribe(x = [1, 2],
  y = f(1)) @Other
private fun b() {}
@Preview fun c() {}
@get:Json(name = "d")
val d = 1
override fun e() {}
public override
fun f2() {}
operator fun plus(x: Int) = 1
fun idle(@Note g: Int) {}
@Entity class H
fun idleAfter() {}
`, "A.java", `
class J {
  @Override public void run() {}
  @Inject
  J(int x) {}
  public @Nullable String k() { return null; }
  void idleJava(@Nullable String s) {}
}
@interface L {}
class M extends J {}
@L class N {}
`), []string{"idleJava", "M", "idle", "idleAfter"})
}

func TestKotlinTemplate(t *testing.T) {
	equal(t, "unused", unusedInJVM(t, "a.kt", "fun f() = 1\nval g = 2\nfun h() = 3\nfun main() { print(\"${f()} $g h\") }\n"), []string{"h"})
}

// Each language has its own form for the properties of the other one.
func TestJVMProperties(t *testing.T) {
	equal(t, "Kotlin uses Java", unusedInJVM(t, "J.java", "class J {\n  int getSize() { return 1; }\n  void setName(int x) { }\n  int getIdle() { return 1; }\n}\n",
		"a.kt", "fun main() { val j = J(); j.size; j.name = j; j }\n"), []string{"getIdle"})
	equal(t, "Java uses Kotlin", unusedInJVM(t, "a.kt", "val size = 1\nvar isOpen = 1\nval idle = 1\n",
		"J.java", "class J { public static void main(String[] a) { new J(); AKt.getSize(); AKt.setOpen(1); } }\nclass K { J j() { return j(); } }\nclass Q extends K { Q q() { return new K().j(); } }"),
		[]string{"Q", "idle"})
}

// A package can have the name "build". The output of the build does not count.
func TestJVMBuildFolder(t *testing.T) {
	equal(t, "unused", unusedInJVM(t, "a.kt", "fun f() {}\nfun g() {}\n", "src/main/java/x/build/B.kt", "fun main() { f() }\n", "build/generated/C.kt", "fun main() { g() }\n"), []string{"g"})
	jar := zipOf(t, "p/q/C.class", class())
	_, deps := gradleScan(t, gradleApp(t, ".jar", jar, "src/main/java/x/build/B.java", "import p.q.C;"))
	equal(t, "used", deps["g:a"].Used, true)
}

func TestJVMUnusedAfterCopy(t *testing.T) {
	text := readFixture(t, "gradle/app-mit/lib/minilib/1.0.0/com/example/minilib/Text.java")
	app := []string{"build.gradle.kts", ""}
	for _, f := range []string{"java/com/example/app/Title.java", "java/com/example/app/Main.java", "kotlin/com/example/app/Short.kt"} {
		app = append(app, "src/main/"+f, readFixture(t, "gradle/app-mit/app/src/main/"+f))
	}
	root := tree(t, append(app, "src/main/java/thirdparty/Text.java", text)...)
	// "reverse" is also a method of StringBuilder: a word count cannot tell them apart.
	unused := []string{"isPalindrome", "countWords", "capitalize", "padLeft", "padRight", "center"}
	equal(t, "unused", unusedOf(t, "gradle", root, "src/main/java/thirdparty"), unused)
	for _, name := range unused {
		start := strings.LastIndex(text[:strings.Index(text, " "+name+"(")], "    public")
		text = text[:start] + text[start+strings.Index(text[start:], "\n    }")+len("\n    }\n"):]
	}
	write(t, text, root, "src", "main", "java", "thirdparty", "Text.java")
	equal(t, "second round", unusedOf(t, "gradle", root, "src/main/java/thirdparty"), []string{"MAX_WIDTH", "repeat"})
}

func TestJVMUnusedBadArgs(t *testing.T) {
	surgeon(t, 2, "unused", "--ecosystem", "gradle", "--dir", tree(t, "a.kt", ""))
	_, errOut := surgeon(t, 2, "unused", "--dir", tree(t, "a.xml", ""), "--module-root", tree(t, "build.gradle", ""))
	contains(t, errOut, "no source files")
}

// Java needs no @Override, and older code often has none. Without the method the code still compiles.
func TestJavaOverrideWithoutAnnotation(t *testing.T) {
	dir := t.TempDir()
	write(t, "", dir, "settings.gradle")
	write(t, `package a;
class Cache extends LinkedHashMap<String, String> {
  protected boolean removeEldestEntry(Map.Entry<String, String> e) { return size() > 10; }
  private int unusedPrivate() { return 1; }
  static int unusedStatic() { return 1; }
  class Inner {
    int unusedInner() { return 1; }
  }
  Object o = new LinkedHashMap<String, String>(16, f(1)) {
    protected boolean removeOther(Map.Entry<String, String> e) { return true; }
  };
}
class Plain {
  int unusedPlain() { return new Cache().size(); }
  Object p = new int[] { 1 };
  Object q = new Plain();
}
`, dir, "src", "main", "java", "a", "Cache.java")
	found, err := unusedJVM(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, u := range found {
		if u.Kind == "method" {
			got = append(got, u.Name)
		}
	}
	equal(t, "methods", got, []string{"unusedPrivate", "unusedStatic", "unusedInner", "unusedPlain"})
}
