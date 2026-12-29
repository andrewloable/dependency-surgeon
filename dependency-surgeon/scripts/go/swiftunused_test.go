package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unusedInApple returns what is unused in an app with the given files.
func unusedInApple(t *testing.T, files ...string) []string {
	t.Helper()
	return unusedOf(t, "cocoapods", tree(t, append(files, "Podfile", "")...), ".")
}

func TestSwiftUnused(t *testing.T) {
	equal(t, "unused", unusedInApple(t, "a.swift", `
import Foundation
import IdleStruct
public class UsedClass { }
public final class IdleClass { static let shared = IdleClass() }
struct UsedStruct { }
package struct IdleStruct<T: Sendable>: ~Copyable where T: Hashable { }
enum UsedEnum { case a }
indirect enum IdleEnum { case idleCase }
actor UsedActor { }
actor IdleActor { }
protocol UsedP { associatedtype Item }
protocol IdleP: AnyObject { func askedIdle() }
typealias UsedAlias = Int
typealias IdleAlias = Int
public func usedF() { let local = 1; func inner() { } }
public func idleF<T>(_ x: [T]) async throws(MyError) -> some UsedP
    where T: UsedP
{ return if x { 1 } else { 2 } }
futureword func idleFuture() { }
let usedLet = 1
private let idleLet = { (a: Int) in a }(1)
var idleVar: any UsedP { get async { 1 } }
class Box: UsedP {
    var usedV = 1
    lazy var idleLazy: Int = { 1 }()
    private(set) var idleSet = 1
    class func idleClassFunc() { }
    static func idleStatic() { }
    nonisolated func `+"`idleQuoted`"+`() { }
    func usedM() { }
    enum IdleInner { }
}
extension String { func idleOnString() { } }
let r = /\{"/
func afterPattern() { }
`, "b.swift", "f(UsedClass(), UsedStruct(), UsedEnum.a, UsedActor(), UsedAlias(), usedF(), usedLet, Box().usedM(), Box().usedV, r, MyError())"),
		[]string{"IdleClass", "shared", "IdleStruct", "IdleEnum", "IdleActor", "IdleP", "askedIdle", "IdleAlias", "idleF", "idleFuture", "idleLet",
			"idleVar", "idleLazy", "idleSet", "idleClassFunc", "idleStatic", "idleQuoted", "IdleInner", "idleOnString", "afterPattern"})
}

func TestObjcUnused(t *testing.T) {
	equal(t, "unused", unusedInApple(t, "a.h", `
#ifndef A_H
#define A_H
#define USED_MACRO 1
#define IDLE_MACRO(x) \
    (x + 1)
#define A_SWITCH
@class Used, Idle;
NS_ASSUME_NONNULL_BEGIN
extern "C" {
FOUNDATION_EXPORT NSString *usedFunction(void);
FOUNDATION_EXPORT NSArray<NSString *> *idleGeneric(int a);
extern NSString * _Nullable idleFunction(int a, void (^b)(int, void (^)(void))) __attribute__((deprecated("x")));
}
static inline BOOL idleInline(int a) { return a; }
@protocol UsedP <NSObject>
- (void)usedAsked;
- (void)idleAsked:(int)a;
@end
@protocol IdleP;
@protocol IdleP <NSObject>
@end
@interface Used : NSObject <UsedP> { int ivar; }
@property (nonatomic) int size;
- (void)usedMethod:(int)a with:(int)b;
- (nullable NSArray<Used *> *)idleMethod:(void (^)(int a))a
                                    with:(int)b;
+ (instancetype)idleClassMethod;
- (void)setSize:(int)size;
@end
@interface Panel : UIView <UsedP>
@end
@interface Idle : NSObject
@end
#endif
`, "a.m", `
#import "a.h"
@implementation Used
- (void)usedMethod:(int)a with:(int)b { [self usedAsked]; USED_MACRO; usedFunction(); x.size; }
- (NSArray<Used *> *)idleMethod:(void (^)(int a))a with:(int)b { if (a) { } return nil; }
+ (instancetype)idleClassMethod { return nil; }
- (void)idleOnlyInCode { }
- (void)idleAsked:(int)a { }
- (NSString *)description { return @"}"; }
static void idleStatic(void) { }
@end
NSString *idleFunction(int a, void (^b)(int, void (^)(void))) { return nil; }
int main(void) { [Panel new]; [[Used new] usedMethod:1 with:2]; }
`),
		[]string{"IDLE_MACRO", "idleGeneric", "idleFunction", "idleInline", "idleAsked", "IdleP", "idleMethod", "idleClassMethod", "Idle",
			"idleOnlyInCode", "idleStatic"})
}

func TestAppleUnusedKinds(t *testing.T) {
	dir := tree(t, "Podfile", "", "a.swift", "class A {\n  func b() {}\n}\n\nlet c = 1\n", "a.h", "#define D 1\n@interface E : NSObject\n- (void)f;\n@end\nvoid g(void);\n")
	found, err := unusedApple(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "found", found, []Unused{{"D", "macro", "a.h", 1}, {"E", "type", "a.h", 2}, {"f", "method", "a.h", 3}, {"g", "function", "a.h", 5},
		{"A", "type", "a.swift", 1}, {"b", "function", "a.swift", 2}, {"c", "variable", "a.swift", 5}})
}

func TestSwiftUsedFromStoryboard(t *testing.T) {
	src := "class XView: UIView { }\nclass Idle: UIView { }\n"
	for name, text := range map[string]string{
		"Main.storyboard":                       `<view customClass="XView" customModule="App"/>`,
		"X.xib":                                 `<view customClass="XView"/>`,
		"Info.plist":                            "<string>$(PRODUCT_MODULE_NAME).XView</string>",
		"M.xcdatamodeld/M.xcdatamodel/contents": `<entity representedClassName="XView"/>`,
		"App.xcconfig":                          "OTHER = Idle\nINFOPLIST_KEY_NSPrincipalClass = XView",
	} {
		equal(t, name, unusedInApple(t, "a.swift", src, name, text), []string{"Idle"})
	}
}

func TestSwiftUsedFromObjc(t *testing.T) {
	equal(t, "unused", unusedInApple(t, "a.swift", "class Badge { }\nclass Idle { }\n", "b.m", "#import \"Idle.h\"\n#pragma mark - Idle\n// Idle\n/* /* Idle */\nvoid main(void) { [Badge new]; }"), []string{"Idle"})
}

// Swift has another name for many methods in Objective-C.
func TestObjcUsedFromSwift(t *testing.T) {
	header := `@interface Kit : NSObject
- (void)tintedWithColor:(UIColor *)c;
- (void)addItem:(Item *)i;
- (void)getSizeWithCompletionHandler:(H)h;
+ (instancetype)kitWithURLString:(NSString *)s;
- (NSString *)stringByTrimming:(int)n;
- (void)old NS_SWIFT_NAME(new());
- (void)idleThing:(int)n;
- (void)idleWithRect:(int)n;
@end
`
	calls := "k.tinted(with: c); k.add(i); await k.size(); Kit(urlString: s); k.trimming(1); k.new()"
	equal(t, "Swift", unusedInApple(t, "a.h", header, "b.swift", calls), []string{"idleThing", "idleWithRect"})
	equal(t, "no Swift", unusedInApple(t, "a.h", header, "b.m", "Kit"), []string{"tintedWithColor", "addItem", "getSizeWithCompletionHandler",
		"kitWithURLString", "stringByTrimming", "old", "idleThing", "idleWithRect"})
	equal(t, "protocol in Objective-C", unusedInApple(t, "a.h", "@protocol Source <NSObject>\n- (void)fetchInContext:(C *)c;\n@end\n",
		"a.m", "void main(void) { [x fetchInContext:c]; }", "b.swift", "class Feed: Source {\n  func fetch(in c: C) { }\n  private func idle() { }\n}\nFeed()"), []string{"idle"})
}

func TestObjcImplementationIsNoUse(t *testing.T) {
	equal(t, "unused", unusedInApple(t, "K.h", "@class Kit;\n@interface Kit : NSObject\n- (Kit *)make;\n@end\n@interface Kit (More)\n@end\n",
		"K.m", "#import \"K.h\"\n@interface Kit ()\n@end\n@implementation Kit\n- (Kit *)make { return [Kit new]; }\n@end\n@implementation Kit (More)\n@end\n"), []string{"Kit", "make"})
	// A C function between the methods can be what the app calls.
	equal(t, "function", unusedInApple(t, "K.m", "@interface Kit : NSObject\n@end\n@implementation Kit\nvoid start(void) { [Kit new]; }\n- (void)x { }\n@end\n", "b.m", "void main(void) { start(); a.x; }"), []string{})
}

func TestSelectorText(t *testing.T) {
	src := "@interface Kit : NSObject\n- (void)doIt;\n- (void)idle;\n@end\n"
	equal(t, "Objective-C", unusedInApple(t, "K.h", src, "b.m", `void main(void) { [Kit new]; NSSelectorFromString(@"doIt"); }`), []string{"idle"})
	equal(t, "Swift", unusedInApple(t, "K.h", src, "b.swift", `Kit(); Selector("doIt")`), []string{"idle"})
	equal(t, "class", unusedInApple(t, "a.swift", "class A { }\nclass B { }\n", "b.m", `void main(void) { NSClassFromString(@"App.A"); }`), []string{"B"})
}

// The language or the system calls these.
func TestSwiftNotReported(t *testing.T) {
	equal(t, "unused", unusedInApple(t, "a.swift", `
@objc func a() { }
@IBAction func b() { }
@available(iOS 13, *)
@IBOutlet weak var c: Int!
@_cdecl("d") public func d() { }
@available(iOS 13, *) @discardableResult func idle1() { }
@inlinable func idle2() { }
@FutureMacro(x: 1) struct E { func e() { } }
@main struct F { static func main() { } }
@objcMembers class G: NSObject { func g() { } ; private func g1() { } }
class G2: G { func g2() { } }
@objc extension String { func h() { } }
class I: UIView { override func i() { } ; dynamic func j() { } }
@resultBuilder struct K { static func buildFuture() { } ; static func idle3() { } }
struct L: Codable { let l: Int; private let l2: Int; var idle4: Int { 1 } }
struct M: Equatable { var m = 1 { didSet { } } }
class N: XCTestCase { func testN() { } }
struct O { @Test func o() { } }
struct P: AppIntent { }
#Preview("x") { let p = 1 }
extension Int { static func + (a: Int, b: Int) -> Int { 1 } ; subscript(x: Int) -> Int { 1 } }
class Q { init() { } ; deinit { } ; var description: String { "" } ; func hash() { } ; func encode() { } ; enum CodingKeys { } }
`, "b.swift", "G2(); I(); K(); L(); M(); Q()"), []string{"idle1", "idle2", "idle3", "idle4"})
}

// What a protocol asks for can be in use without its name. The protocol can be anywhere above or
// below the type.
func TestSwiftProtocolMembers(t *testing.T) {
	main := "\nf(A(), B(), C(), D(), S.self)\n"
	for name, src := range map[string]string{
		"on the type":        "class A: NSObject, UITableViewDelegate { func tableView() { }\n private func idle() { } }",
		"from the module":    "class A: UIKit.UITableViewDelegate { func tableView() { }\n private func idle() { } }",
		"on an extension":    "class A { func tableView() { }\n private func idle() { } }\nextension A: Known { }\nprotocol Known: Outside { }",
		"in an extension":    "class A { }\nextension A: Equatable { func tableView() { }\n private func idle() { } }",
		"on a class above":   "class A: B { func tableView() { }\n private func idle() { } }\nclass B: Outside { }",
		"on a class below":   "class A { func tableView() { }\n private func idle() { } }\nclass B: A, Outside { }",
		"through an alias":   "class A: Both { func tableView() { }\n private func idle() { } }\ntypealias Both = Codable &\n  Outside",
		"helper of protocol": "protocol S { }\nextension S { func tableView() { }\n private func idle() { } }\nclass A: S, Outside { }",
		"name of an enum":    "class A: ButtonStyle { func tableView() { }\n private func idle() { } }\nstruct D { enum ButtonStyle { } }\nf(D.ButtonStyle())",
	} {
		equal(t, name, unusedInApple(t, "a.swift", src+main), []string{"idle"})
	}
	equal(t, "of the app", unusedInApple(t, "a.swift", "protocol S: Sendable { func idle1() }\nstruct A: S, View { func idle1() { }\n func idle2() { } }"+main), []string{"idle1", "idle1", "idle2"})
	equal(t, "class of the system", unusedInApple(t, "a.swift", "class A: UIViewController { func idle() { } }"+main), []string{"idle"})
	equal(t, "alias", unusedInApple(t, "a.swift", "typealias Button = NSButton\nextension Button: S { }\nprotocol S { }"), []string{})
}

func TestObjcNotReported(t *testing.T) {
	equal(t, "unused", unusedInApple(t, "a.h", `
@interface A : UIView <UITableViewDelegate>
- (void)tableView:(id)t didSelect:(id)x;
- (void)idle1;
- (id)initWithX:(int)x;
- (void)setTitle:(NSString *)t;
- (void)setURL:(NSString *)t;
- (void)setIdle2:(NSString *)t;
- (id)objectForKeyedSubscript:(id)k;
- (IBAction)tap:(id)sender;
@end
@protocol Exported <JSExport>
- (void)calledFromScript;
@end
`, "a.m", `
@implementation A
- (void)layoutSubviews { }
- (void)tableView:(id)t didSelect:(id)x { }
@end
@implementation NSBundle (X)
- (void)swapped { }
@end
@interface B : NSObject
@end
@implementation B
+ (void)load { }
@end
@interface C : NSObject
@end
@implementation C
EXPORT_MODULE(c)
- (void)idle3 { }
@end
__attribute__((constructor)) static void start(void) { }
#define FLAG 1
#import <Lib/Lib.h>
#define MAKE_(a, b) a ## b
#define MAKE(a, b) MAKE_(a, b)
void main(void) { A.x.title = 1; [x setValue:a forKey:@"URL"]; MAKE(part_of_, 1)(); id<Exported> e; }
void part_of_1(void) { }
`), []string{"idle1", "setIdle2", "idle3"})
}

func TestAppleFolders(t *testing.T) {
	src := "func f() { }\nfunc g() { }\nfunc h() { }\n"
	root := tree(t, "App.xcodeproj/project.pbxproj", "/* f in a file g */", "Lib/a.swift", src, "Lib/Build/b.swift", "f()", "Pods/P/p.swift", "func g() { }",
		"Carthage/c.swift", "g()", "DerivedData/d.swift", "g()", ".build/e.swift", "g()", "build/f.swift", "g()", "SourcePackages/g.swift", "g()")
	for _, ecosystem := range []string{"swiftpm", "cocoapods"} {
		equal(t, "app without packages", unusedOf(t, ecosystem, root, "Lib"), []string{"g", "h"})
	}
	equal(t, "folder asked about", unusedOf(t, "cocoapods", root, "Pods/P"), []string{})
	write(t, "h()", root, "Pods", "Q", "q.swift")
	equal(t, "beside the folder asked about", unusedOf(t, "swiftpm", root, "Pods/P"), []string{})
	_, errOut := surgeon(t, 2, "unused", "--ecosystem", "swiftpm", "--dir", root, "--module-root", filepath.Join(root, "Lib"))
	contains(t, errOut, "--module-root must be")
	_, errOut = surgeon(t, 2, "unused", "--ecosystem", "swiftpm", "--dir", tree(t, "a.xib", ""), "--module-root", root)
	contains(t, errOut, "no source files")
}

// A package can link its headers from a second folder. A link to nothing is no error.
func TestAppleLinks(t *testing.T) {
	root := tree(t, "Podfile", "", "Lib/a.h", "void f(void);\n")
	for link, target := range map[string]string{"b.h": "a.h", "c.h": "gone.h"} {
		if err := os.Symlink(target, filepath.Join(root, "Lib", link)); err != nil {
			t.Skip("no links here: ", err)
		}
	}
	equal(t, "unused", unusedOf(t, "cocoapods", root, "Lib"), []string{"f"})
}

// Package.swift names the modules, which often have the name of a type. It uses no code.
func TestSwiftManifestIsNoUse(t *testing.T) {
	root := tree(t, "Package.swift", "// swift-tools-version:99.1\nimport PackageDescription\nlet package = Package(name: \"Kit\")\n", "Sources/Kit/a.swift", "struct Kit { }\n",
		"Package@swift-98.swift", "import PackageDescription\nlet package = Package(name: \"Kit\")\n")
	equal(t, "unused", unusedOf(t, "swiftpm", root, "."), []string{"Kit"})
}

// Brackets that do not fit mean that the file was not understood: it then declares nothing.
func TestSwiftUnclearFile(t *testing.T) {
	equal(t, "unused", unusedInApple(t, "a.swift", "func f() { }\n}\nfunc g() { }\n", "b.swift", "struct S {\n func h() { }\n", "c.swift", "func i() { }"), []string{"i"})
}

func TestAppleUnusedAfterCopy(t *testing.T) {
	names := []string{"isPalindrome", "countWords", "capitalize", "padLeft", "padRight", "center"}
	for _, c := range []struct{ app, lib, ecosystem string }{
		{"swiftpm/app-mit/app/Sources/App/", "swiftpm/app-mit/lib/minilib/1.0.0/Sources/Minilib/", "swiftpm"},
		{"cocoapods/app-mit/app/App/", "cocoapods/app-mit/app/Pods/ExampleMiniLib/Sources/", "cocoapods"},
	} {
		files := []string{"App.xcodeproj/project.pbxproj", ""}
		for prefix, from := range map[string]string{"App/": c.app, "App/ThirdParty/": c.lib} {
			entries, err := os.ReadDir(filepath.FromSlash(fixture(t, strings.TrimSuffix(from, "/"))))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if !e.IsDir() {
					files = append(files, prefix+e.Name(), readFixture(t, from+e.Name()))
				}
			}
		}
		equal(t, c.ecosystem, unusedOf(t, c.ecosystem, tree(t, files...), "App/ThirdParty"), names)
	}
}
