package main

import "testing"

func unusedInDart(t *testing.T, src string) []string {
	t.Helper()
	return unusedOf(t, "pub", tree(t, "pubspec.yaml", "name: app\n", "lib/a.dart", src), ".")
}

func TestDartUnused(t *testing.T) {
	src := `int usedF(int x) => x;
int idleF(int x) => x;
void idleLong(
  int a, {
  Map<String, int> b = const {},
  required void Function(int) c,
}) async {}
get idleGet => 1;
int get usedGet => 1;
set idleSet(int v) {}
const usedConst = 1;
const idleConst = 1;
final Map<String, List<int>> idleMap = {};
var idleVar;
late String? idleLate;
class Used { void usedM() {} }
abstract class Idle {
  const Idle(this.x);
  Idle.named() : x = 1 { print(x); }
  factory Idle.other() => Idle(1);
  final int x;
}
mixin IdleMixin {}
mixin class IdleBoth {}
enum IdleEnum { a, b }
extension type IdleId(int v) {}
extension Tools on String {
  String idleExt() => this;
}
typedef IdleFn = int Function(int);
abstract class Shape extends Used {
  double idleArea();
  static int idleStatic() { return 1; }
  (int, int)? idleRecord() { return null; }
}
Shape? shape;
void main() {
  if (usedF(1) == usedGet) { print(usedConst); }
  Used().usedM();
  print(shape);
}
`
	equal(t, "unused", unusedInDart(t, src), []string{"idleF", "idleLong", "idleGet", "idleSet", "idleConst", "idleMap",
		"idleVar", "idleLate", "Idle", "IdleMixin", "IdleBoth", "IdleEnum", "IdleId", "idleExt", "IdleFn", "idleArea", "idleStatic", "idleRecord"})
}

func TestDartUnusedKinds(t *testing.T) {
	dir := tree(t, "pubspec.yaml", "name: app\n", "lib/a.dart", "typedef A = int;\nint b() => 1;\nfinal c = 1;\nmixin class D {}\n")
	found, err := unusedDart(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "found", found, []Unused{{"A", "type", "lib/a.dart", 1}, {"b", "function", "lib/a.dart", 2},
		{"c", "variable", "lib/a.dart", 3}, {"D", "type", "lib/a.dart", 4}})
}

func TestDartUnusedText(t *testing.T) {
	equal(t, "unused", unusedInDart(t, `String helper(int x) => '';
const name = 1, other = 2;
const last = 3;
void word() {}
void main() { print('${helper('${1}'.length)} $name$last''é word'); print("$lasté"); }
`), []string{"word"})
}

func TestDartUnusedStrings(t *testing.T) {
	for name, text := range map[string]string{
		"raw": `const s = r'\';`, "raw dollar": `const s = r'${';`, "raw three quotes": `const s = r'''\''';`, "three quotes": `const s = '''it's "${1}" ''';`,
		"nested comment": `/* a /* b */ ' */`, "escape": `const s = '\'';`, "doc": "/// it's",
	} {
		got := unusedInDart(t, text+"\nvoid idle() {}\nvoid main() { print(s); }\n")
		equal(t, name, got, []string{"idle"})
	}
}

func TestDartUnusedKept(t *testing.T) {
	equal(t, "unused", unusedInDart(t, `class A extends B {
  @override
  @deprecated
  int area() => 1;
  @override int side() => 1;
  @override
  final int size = 1;
  bool operator ==(Object o) => true;
  String toString() => '';
  Map toJson() => {};
  void call() {}
}
@pragma('vm:entry-point')
void fromNative() {}
void main() { A(); }
`), []string{})
}

func TestDartUnusedExport(t *testing.T) {
	root := tree(t, "pubspec.yaml", "name: app\n", "lib/a.dart", "int f() => 1;\nint g() => 1;\n", "lib/b.dart", "export 'a.dart' show f;\n",
		"bin/m.dart", "import 'package:app/a.dart';\nvoid main() => g();\n")
	equal(t, "unused", unusedOf(t, "pub", root, "lib"), []string{"f"})
}

func TestDartUnusedFixture(t *testing.T) {
	read := func(name string) string { return readFixture(t, "pub/app-fixed/app/"+name) }
	const slice = "lib/src/thirdparty/parselib/parselib.dart"
	unused := func(more string) []string {
		return unusedOf(t, "pub", tree(t, "pubspec.yaml", "name: app\n", "bin/main.dart", read("bin/main.dart"),
			"lib/limit.dart", read("lib/limit.dart"), slice, read(slice)+more), "lib/src/thirdparty/parselib")
	}
	equal(t, "the slice", unused(""), []string{})
	equal(t, "with one more", unused("\nint parseDuration(String s) => 0;\n"), []string{"parseDuration"})
}

func TestDartUnusedNeedsRoot(t *testing.T) {
	if _, err := unusedDart(t.TempDir(), t.TempDir()); err == nil {
		t.Error("no error without a pubspec.yaml")
	}
}
