package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Called by the language, by its library or by the system, which look for the name.
var appleIgnored = set{
	"init": true, "deinit": true, "main": true, "body": true, "Body": true, "description": true, "debugDescription": true,
	"hash": true, "hashValue": true, "encode": true, "CodingKeys": true, "id": true, "ID": true, "rawValue": true, "RawValue": true,
	"stringValue": true, "intValue": true, "allCases": true, "AllCases": true, "wrappedValue": true, "projectedValue": true,
	"makeIterator": true, "next": true, "startIndex": true, "endIndex": true, "index": true, "formIndex": true, "indices": true, "distance": true,
	"count": true, "isEmpty": true, "first": true, "last": true, "underestimatedCount": true, "withContiguousStorageIfAvailable": true,
	"withContiguousMutableStorageIfAvailable": true, "Element": true, "Index": true, "Indices": true, "Iterator": true, "SubSequence": true,
	"Key": true, "Value": true, "ArrayLiteralElement": true, "ExtendedGraphemeClusterLiteralType": true, "UnicodeScalarLiteralType": true,
	"StringLiteralType": true, "IntegerLiteralType": true, "FloatLiteralType": true, "BooleanLiteralType": true, "StringInterpolation": true, "replaceSubrange": true, "reserveCapacity": true,
	"callAsFunction": true, "dynamicallyCall": true, "appendInterpolation": true, "appendLiteral": true, "customMirror": true,
	"unownedExecutor": true, "objectWillChange": true, "animatableData": true, "copy": true, "mutableCopy": true,
	"supportsSecureCoding": true, "load": true, "initialize": true, "dealloc": true, "isEqual": true, "copyWithZone": true,
	"mutableCopyWithZone": true, "encodeWithCoder": true, "countByEnumeratingWithState": true, "observeValueForKeyPath": true,
	"observeValue": true, "valueForKey": true, "valueForUndefinedKey": true, "setValue": true, "setNilValueForKey": true,
	"respondsToSelector": true, "conformsToProtocol": true, "isKindOfClass": true, "isProxy": true, "superclass": true, "class": true,
	"forwardInvocation": true, "forwardingTargetForSelector": true, "methodSignatureForSelector": true, "doesNotRecognizeSelector": true,
	"resolveInstanceMethod": true, "resolveClassMethod": true, "automaticallyNotifiesObserversForKey": true, "retain": true, "release": true,
	"autorelease": true, "retainCount": true, "allocWithZone": true, "alloc": true, "new": true, "awakeFromNib": true,
	"objectForKeyedSubscript": true, "objectAtIndexedSubscript": true, "setObject": true, // x[y] calls them
	"prepareForInterfaceBuilder": true, "awakeAfterUsingCoder": true, "classForCoder": true, "replacementObjectForCoder": true,
}

// Types from outside whose members, if a type has to write any, are all in appleIgnored.
var appleKnown = set{
	"Sendable": true, "Copyable": true, "Escapable": true, "BitwiseCopyable": true, "AnyObject": true, "Actor": true, "Error": true,
	"CustomStringConvertible": true, "CustomDebugStringConvertible": true, "LosslessStringConvertible": true, "Identifiable": true,
	"CaseIterable": true, "Comparable": true, "RawRepresentable": true, "OptionSet": true, "CodingKey": true, "NSObject": true,
	"NSObjectProtocol": true, "NSCopying": true, "NSMutableCopying": true, "NSCoding": true, "NSSecureCoding": true, "NSFastEnumeration": true,
	"Sequence": true, "IteratorProtocol": true, "Collection": true, "MutableCollection": true, "BidirectionalCollection": true,
	"RandomAccessCollection": true,
	"View":                   true, "ViewModifier": true, "ObservableObject": true, "String": true, "Substring": true, "Character": true, "Float": true,
	"Double": true, "CGFloat": true, "Int": true, "Int8": true, "Int16": true, "Int32": true, "Int64": true, "UInt": true, "UInt8": true,
	"UInt16": true, "UInt32": true, "UInt64": true,
}

// The compiler writes code for these that reads every stored property.
var appleReadsAll = set{"Codable": true, "Encodable": true, "Decodable": true, "Equatable": true, "Hashable": true}

// Attributes that do not make anything else call a declaration. Any other one can.
var appleHarmless = set{
	"available": true, "discardableResult": true, "inlinable": true, "inline": true, "usableFromInline": true, "frozen": true,
	"MainActor": true, "Sendable": true, "preconcurrency": true, "backDeployed": true, "nonobjc": true, "propertyWrapper": true,
	"resultBuilder": true, "dynamicMemberLookup": true, "dynamicCallable": true, "ViewBuilder": true, "unchecked": true,
	"escaping": true, "autoclosure": true, "convention": true, "warn_unqualified_access": true, "_alwaysEmitIntoClient": true,
	"_transparent": true, "_disfavoredOverload": true, "_specialize": true, "globalActor": true, "retroactive": true,
}

var (
	// A class of the system, not a protocol: Swift wants the word override for its methods.
	appleClass = regexp.MustCompile(`^(?:UI|NS|CA|WK|MK|SK|AV)\w*(?:View|Controller|Control|Cell|Layer|Button|Label|Field|Window|Recognizer|Operation)$`)
	// Tools and the system find the types with such a parent by themselves.
	appleFound    = regexp.MustCompile(`(?:TestCase|Provider|Intent|IntentsPackage|Entity|Enum|Extension|Widget|Bundle|ManagedObject|URLProtocol|ValueTransformer|MigrationPolicy|Document|Plugin)$`)
	appleSender   = regexp.MustCompile(`^[A-Z]{0,3}([A-Z]\w*?)(?:Delegate|DataSource)\w*$`)
	appleCallback = regexp.MustCompile(`(?:Delegate|DataSource)$`)

	appleSwiftImport   = regexp.MustCompile(`(?m)^[ \t]*(?:@\w+(?:\([^)\n]*\))?[ \t]+)*(?:[a-z]+[ \t]+)?import[ \t]+[\w.]+[ \t]*;?[ \t]*\r?$|\bcanImport[ \t]*\([^)\n]*\)`)
	appleSwiftManifest = regexp.MustCompile(`(?m)^[ \t]*(?:[a-z]+[ \t]+)?import[ \t]+PackageDescription\b`)
	appleSwiftRegexp   = regexp.MustCompile(`(?:[=(,:\[{]|\breturn|\bin)\s*(/[^\s/*](?:[^/\\\n]|\\.)*/)`)
	appleDotted        = regexp.MustCompile(`\.\s*([\pL_][\pL\pN_]*)`)
	appleSwiftCall     = regexp.MustCompile(`([\pL_][\pL\pN_]*)\s*\(`)
	appleSwiftLabel    = regexp.MustCompile(`[(,]\s*([\pL_][\pL\pN_]*)\s*:`)
	appleComputed      = regexp.MustCompile(`^[^\n={;]*\{\s*(?:[^dw\s]|d[^i]|w[^i])`)
	appleSwiftWhere    = regexp.MustCompile(`\bwhere\b`)
	appleSwiftGeneric  = regexp.MustCompile(`<[^<>]*>`)

	appleObjcNoMention  = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:import|include|include_next|pragma[ \t]+mark)\b.*$|^[ \t]*@import\b[^;\n]*|\b__has_include(?:_next)?[ \t]*\([^)\n]*\)`)
	appleObjcDirective  = regexp.MustCompile(`(?m)^[ \t]*#(?:.*\\\r?\n)*.*$`)
	appleObjcInclude    = regexp.MustCompile(`(?m)^[ \t]*(?:#[ \t]*(?:import|include)|@import)\b`)
	appleObjcDefine     = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*define[ \t]+([A-Za-z]\w*)(?:\([^)\n]*\))?[ \t]*([^\s])?`)
	appleObjcMacro      = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*define[ \t]+(\w+)\(((?:.*\\\r?\n)*.*)$`)
	appleObjcCall       = regexp.MustCompile(`(\w+)\s*\(([^()]*)`)
	appleObjcPasted     = regexp.MustCompile(`(\w*)\s*##\s*(\w*)`)
	appleObjcForward    = regexp.MustCompile(`@(?:class|protocol)\s+[\w\s,<>]*;`)
	appleObjcType       = regexp.MustCompile(`@(interface|implementation|protocol)\s+(\w+)`)
	appleObjcMarker     = regexp.MustCompile(`@(?:end|optional|required|public|private|protected|package)\b`)
	appleObjcMethod     = regexp.MustCompile(`(?m)^[ \t]*[-+]\s*(\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\))?\s*([A-Za-z_]\w*)`)
	appleObjcMacroLine  = regexp.MustCompile(`(?m)^[ \t]*([A-Z][A-Z0-9_]*[A-Z0-9])[ \t]*\(`)
	appleObjcQuietMacro = regexp.MustCompile(`^(?:NS|API|CF|UI|CG)_`)
	appleObjcMacroCall  = regexp.MustCompile(`\b(?:__attribute__|_*[A-Z][A-Z0-9_]*)\s*\((?:[^()]|\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\))*\)`)
	appleObjcFunction   = regexp.MustCompile(`^\s*((?:\w+(?:\s*<[^(){};]*>)?[\s*]+)+)(\w+)\s*\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\)[\s\w]*$`)
	appleObjcNoResult   = regexp.MustCompile(`\b(?:typedef|template|return|else|if|for|while|do|switch|case|goto|sizeof|using|new|delete|throw|operator)\b`)
	appleObjcCalled     = regexp.MustCompile(`\b(?:_*constructor_*|_*destructor_*|_*used_*|_*section_*|_*alias_*|_*ifunc_*)\b`)
	appleObjcRenamed    = regexp.MustCompile(`SWIFT_NAME|REFINED_FOR_SWIFT|\bswift_name\b|\bswift_private\b`)
	appleAsmName        = regexp.MustCompile(`\b_(\w)`)
)

// appleDecl is one declaration in Swift, Objective-C or C.
type appleDecl struct {
	name, kind string
	at         int    // the place of the name
	owner      string // the type that it is a member of, "" for none
	keep       bool   // something else can call it
	private    bool   // cannot be what a protocol asks for
	static     bool
	stored     bool // a property that takes room in its type
	asked      bool // what a protocol asks for
	inType     bool // Objective-C: stands in an @interface or @protocol and not in the code
	inCode     bool // Objective-C: the body of a method; C: the body of a function
	renamed    bool // has another name in Swift
}

// appleFile is what one file declares.
type appleFile struct {
	src       []byte
	decls     []appleDecl
	noMention map[int]string // words that are no use of the name, by place
}

// appleTree collects what the files of the app say about each other.
//
// ponytail: counts mentions, not references, and knows types by their last name only. It reports
// candidates; the compiler and the tests are the judge when one is deleted.
type appleTree struct {
	files    map[string]*appleFile
	parents  map[string]set // what a type takes over; "@name" stands for an attribute of it
	children map[string][]string
	declared set               // types of the app that another one can take over
	protocol map[string]string // the protocols of the app, with their language: a name in the other one can differ
	inHeader map[string]set    // the methods that the @interface of a class has
	cHeader  set               // C functions that a header names
	alias    set               // names from a typealias
	keepType set               // the runtime finds these classes
	dotted   set               // x of a.x, and words that can stand for a property
	calls    set               // names that Swift calls
	labels   set               // the labels in the calls of Swift
	swift    bool              // the app has Swift
	pasted   [2]set            // the starts and ends of names that macros put together
	cTexts   [][]byte          // the files that can have macros
}

func appleNewTree() *appleTree {
	return &appleTree{files: map[string]*appleFile{}, parents: map[string]set{}, declared: set{}, protocol: map[string]string{}, inHeader: map[string]set{},
		cHeader: set{}, alias: set{}, keepType: set{}, dotted: set{}, calls: set{}, labels: set{}}
}

func (t *appleTree) addParents(name string, parents ...string) {
	if t.parents[name] == nil {
		t.parents[name] = set{}
	}
	t.parents[name].add(parents...)
}

var (
	appleObjcExt = []string{".h", ".m", ".mm", ".c", ".pch"}
	appleCxxExt  = []string{".cc", ".cpp", ".cxx", ".hh", ".hpp", ".hxx", ".inc", ".inl", ".def"}
	// These name classes and methods from outside.
	appleNames = []string{".storyboard", ".xib", ".nib", ".plist", ".intentdefinition", ".sdef", ".pbxproj", ".xcconfig", ".s", ".S"}
)

func appleSource(name string) bool {
	ext := path.Ext(name)
	return ext == ".swift" || slices.Contains(appleObjcExt, ext) || slices.Contains(appleCxxExt, ext) || slices.Contains(appleNames, ext) ||
		strings.Contains(name, ".xcdatamodel/") || strings.Contains(name, ".xcmappingmodel/") || strings.Contains(name, ".nib/")
}

// prepare returns the text of a file whose words count as mentions, and remembers what the file
// declares.
func (t *appleTree) prepare(name string, src []byte) []byte {
	ext := path.Ext(name)
	switch {
	case ext == ".swift":
		if appleSwiftManifest.Match(src) && strings.HasPrefix(path.Base(name), "Package") {
			return nil // says how to build the code, uses none of it
		}
		t.swift = true
		text := appleBlankMatches(blankSwift(src, false), appleSwiftImport)
		code := bytes.Clone(text)
		for _, m := range appleSwiftRegexp.FindAllSubmatchIndex(text, -1) {
			// A quote in a pattern starts no text. The blanker does not know patterns between two slashes.
			line := text[bytes.LastIndexByte(text[:m[2]], '\n')+1 : m[2]]
			if bytes.Count(text[m[2]:m[3]], []byte(`"`))%2 == 1 && bytes.Count(line, []byte(`"`))%2 == 0 {
				appleBlankRange(code, m[2], m[3])
			}
		}
		code = blankSwift(code, true)
		for _, m := range appleSwiftRegexp.FindAllSubmatchIndex(code, -1) {
			appleBlankRange(code, m[2], m[3])
		}
		t.addWords(text, code)
		appleAddMatches(t.calls, appleDotted, code)
		appleAddMatches(t.calls, appleSwiftCall, code)
		appleAddMatches(t.labels, appleSwiftLabel, code)
		t.files[name] = t.readSwift(text, code)
		return text
	case slices.Contains(appleObjcExt, ext) || slices.Contains(appleCxxExt, ext):
		text := blankObjC(src, false)
		t.cTexts = append(t.cTexts, text)
		includes := appleObjcInclude.FindAllIndex(text, -1)
		text = appleBlankMatches(text, appleObjcNoMention)
		code := blankObjC(text, true)
		t.addWords(text, code)
		if slices.Contains(appleObjcExt, ext) {
			last := -1
			if len(includes) > 0 {
				last = includes[len(includes)-1][0]
			}
			t.files[name] = t.readObjC(text, code, ext == ".h" || ext == ".pch", last)
		}
		return text
	case ext == ".pbxproj" || ext == ".xcconfig":
		// Only the settings that end up in Info.plist: the rest names files, not code.
		var out []byte
		for _, line := range bytes.SplitAfter(src, []byte("\n")) {
			if bytes.Contains(line, []byte("INFOPLIST_KEY_")) {
				out = append(out, line...)
			}
		}
		return out
	case ext == ".s" || ext == ".S":
		return appleAsmName.ReplaceAll(src, []byte(" $1"))
	}
	t.addAll(src)
	return src
}

func (t *appleTree) addAll(text []byte) {
	for _, id := range identifiers(text) {
		t.dotted.add(id.name)
	}
}

// addWords remembers the words after a dot and those in texts, where code has the texts blanked.
func (t *appleTree) addWords(text, code []byte) {
	appleAddMatches(t.dotted, appleDotted, code)
	texts := bytes.Clone(text)
	for i := range texts {
		if texts[i] == code[i] && texts[i] != '\n' {
			texts[i] = ' '
		}
	}
	t.addAll(texts)
}

func appleAddMatches(to set, re *regexp.Regexp, text []byte) {
	for _, m := range re.FindAllSubmatch(text, -1) {
		to.add(string(m[1]))
	}
}

func appleBlankRange(text []byte, from, to int) {
	for ; from < to; from++ {
		if text[from] != '\n' && text[from] != '\r' {
			text[from] = ' '
		}
	}
}

func appleBlankMatches(text []byte, re *regexp.Regexp) []byte {
	out := bytes.Clone(text)
	for _, m := range re.FindAllIndex(text, -1) {
		appleBlankRange(out, m[0], m[1])
	}
	return out
}

// appleSwiftScope is the body of a type or an extension that is being read.
type appleSwiftScope struct {
	name    string
	start   int
	adds    bool // an extension that adds a protocol
	keep    bool // something else can call every member
	asks    bool // the body of a protocol
	added   bool // an extension
	builder bool // the compiler calls the build functions
}

// readSwift finds the declarations of a file, but not those inside of functions. code is text with
// the texts blanked.
func (t *appleTree) readSwift(text, code []byte) *appleFile {
	f := &appleFile{src: text, noMention: map[int]string{}}
	var scopes []appleSwiftScope
	words, attributes := set{}, set{} // in front of the next declaration
	for i := 0; i < len(code); {
		c := code[i]
		switch {
		case c == '{' || c == '(':
			i = braceEnd(code, i)
			continue
		case c == '}':
			if len(scopes) == 0 {
				return &appleFile{} // not understood
			}
			s := scopes[len(scopes)-1]
			scopes = scopes[:len(scopes)-1]
			f.addOwn(code, s.name, s.start, i)
			i++
			continue
		case c == '@' || c == '#':
			end := appleWordEnd(code, i+1)
			if c == '@' {
				for end < len(code) && code[end] == '.' {
					end = appleWordEnd(code, end+1)
				}
				attributes.add(appleLastName(string(code[i+1 : end])))
			}
			i = max(end, i+1)
			continue
		case c == '`':
			i = appleWordEnd(code, i+1) + 1
			continue
		case !isWordByte(c):
			i++
			continue
		}
		end := appleWordEnd(code, i)
		word := string(code[i:end])
		if i > 0 && code[i-1] == '.' {
			i = end
			continue
		}
		at := end + len(code[end:]) - len(bytes.TrimLeft(code[end:], " \t\r\n`"))
		name := string(code[at:appleWordEnd(code, at)])
		i = end
		switch word {
		case "class":
			switch name {
			case "func", "var", "let", "subscript", "override", "final", "public", "private", "internal", "fileprivate", "open", "package", "dynamic":
				words.add("static")
				continue
			}
		case "struct", "enum", "actor", "protocol", "extension", "typealias", "func", "var", "let":
		case "import":
			i = lineEnd(code, i)
			words, attributes = set{}, set{}
			continue
		case "init", "deinit", "subscript", "case", "associatedtype", "macro", "operator", "precedencegroup":
			words, attributes = set{}, set{}
			continue
		default:
			if word != "private" || code[min(at, len(code)-1)] != '(' {
				words.add(word)
			}
			continue
		}
		if word == "actor" && (name == "" || at < len(code) && !isWordByte(code[at])) {
			continue
		}
		d := appleDecl{name: name, at: at, private: words["private"], static: words["static"], keep: words["override"] || words["dynamic"]}
		strange := ""
		for a := range attributes {
			if !appleHarmless[a] {
				d.keep = true
				if a != "objc" && a != "main" {
					strange = a
				}
			}
		}
		if len(scopes) > 0 {
			s := scopes[len(scopes)-1]
			d.owner, d.asked = s.name, s.asks
			if attributes["Test"] {
				t.keepType.add(s.name) // the test tool finds a suite by its tests
			}
			d.keep = d.keep || s.keep || s.adds && !d.private || s.builder && strings.HasPrefix(name, "build")
		}
		d.kind = "type"
		switch word {
		case "func":
			d.kind = "function"
		case "var", "let":
			d.kind = "variable"
			d.keep = d.keep || strings.HasPrefix(name, "_")
			d.stored = d.owner != "" && !d.static && !scopes[len(scopes)-1].added && !appleComputed.Match(code[at:])
		}
		builder, objc := attributes["resultBuilder"], attributes["objc"]
		words, attributes = set{}, set{}
		if word != "extension" {
			if name == "" || name[0] >= '0' && name[0] <= '9' {
				continue
			}
			f.decls = append(f.decls, d)
			i = at + len(name)
		}
		switch word {
		case "func", "var", "let":
			continue
		case "typealias":
			end := lineEnd(code, at)
			for end < len(code) && bytes.HasSuffix(bytes.TrimSpace(code[at:end]), []byte("&")) || bytes.HasPrefix(bytes.TrimSpace(code[end:]), []byte("&")) {
				end = lineEnd(code, end+1)
			}
			if _, of, ok := strings.Cut(string(code[at:end]), "="); ok {
				t.declared.add(name)
				t.alias.add(name)
				t.addParents(name, appleSwiftParents(of)...)
			}
			continue
		}
		open := at
		for open < len(code) && code[open] != '{' && code[open] != '}' {
			if code[open] == '(' {
				open = braceEnd(code, open)
			} else {
				open++
			}
		}
		if open == len(code) || code[open] == '}' {
			return &appleFile{}
		}
		head := string(code[at:open])
		if w := appleSwiftWhere.FindStringIndex(head); w != nil {
			head = head[:w[0]]
		}
		head = appleWithoutGenerics(head)
		s := appleSwiftScope{start: open + 1, added: word == "extension", builder: builder, asks: word == "protocol"}
		of, parents, _ := strings.Cut(head, ":")
		if word == "extension" {
			if strings.HasPrefix(strings.TrimSpace(of), "[") {
				of, parents = "Array", ""
				s.adds = strings.Contains(head[strings.LastIndex(head, "]")+1:], ":")
			}
			of = strings.Trim(strings.TrimSpace(of), "`?")
			name = appleLastName(of)
			s.adds = s.adds || strings.TrimSpace(parents) != ""
			s.keep = objc || strange != "" || appleCallback.MatchString(name)
			f.addOwn(code, name, at, at+strings.Index(string(code[at:open])+":", ":"))
		} else {
			if word == "class" || word == "protocol" {
				t.declared.add(name) // another type with the name of an enum is one of the system
			}
		}
		if word == "protocol" {
			t.protocol[name] = "swift"
		}
		s.name = name
		t.addParents(name, appleSwiftParents(parents)...)
		if strange != "" && word != "extension" {
			t.addParents(name, "@"+strange)
		}
		scopes = append(scopes, s)
		i = open + 1
	}
	if len(scopes) > 0 {
		return &appleFile{}
	}
	return f
}

// addOwn takes note of the mentions of a type in its own body: a type that nothing else names is
// not in use.
func (f *appleFile) addOwn(code []byte, name string, from, to int) {
	for i := from; i < to; {
		if !isWordByte(code[i]) {
			i++
			continue
		}
		end := appleWordEnd(code, i)
		if string(code[i:end]) == name {
			f.noMention[i] = name
		}
		i = end
	}
}

func appleWordEnd(code []byte, i int) int {
	for i < len(code) && isWordByte(code[i]) {
		i++
	}
	return i
}

func appleLastName(name string) string { return name[strings.LastIndex(name, ".")+1:] }

func appleWithoutGenerics(text string) string {
	for {
		next := appleSwiftGeneric.ReplaceAllString(strings.ReplaceAll(text, "->", ""), "")
		if next == text {
			return text
		}
		text = next
	}
}

// appleSwiftParents reads a list such as "A, @unchecked B & m.C<D>".
func appleSwiftParents(text string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(appleWithoutGenerics(text), func(r rune) bool { return r == ',' || r == '&' }) {
		if ids := identifiers([]byte(part)); len(ids) > 0 {
			out = append(out, ids[len(ids)-1].name)
		}
	}
	return out
}

// appleObjcRegion is what stands between @interface, @implementation or @protocol and @end.
type appleObjcRegion struct {
	kind, name string
	start, end int
	category   bool
}

// readObjC finds the declarations of a file in Objective-C or C. includes is the place of the last
// #import: a #define before it can be meant for the file that comes in.
func (t *appleTree) readObjC(text, code []byte, header bool, includes int) *appleFile {
	f := &appleFile{src: text, noMention: map[int]string{}}
	for _, m := range appleObjcDefine.FindAllSubmatchIndex(code, -1) {
		if m[4] >= 0 && m[0] > includes {
			f.decls = append(f.decls, appleDecl{name: string(code[m[2]:m[3]]), kind: "macro", at: m[2]})
		}
	}
	code = appleBlankMatches(code, appleObjcDirective)
	for _, m := range appleObjcForward.FindAllIndex(code, -1) {
		for i := m[0] + 1; i < m[1]; i++ {
			if isWordByte(code[i]) {
				end := appleWordEnd(code, i)
				f.noMention[i] = string(code[i:end])
				i = end
			}
		}
		appleBlankRange(code, m[0], m[1])
	}
	var regions []appleObjcRegion
	for _, m := range appleObjcType.FindAllSubmatchIndex(code, -1) {
		r := appleObjcRegion{kind: string(code[m[2]:m[3]]), name: string(code[m[4]:m[5]]), start: m[0], end: len(code)}
		if end := bytes.Index(code[m[1]:], []byte("@end")); end >= 0 {
			r.end = m[1] + end
		}
		to := t.readObjCHead(&r, code, m[5])
		f.noMention[m[4]] = r.name
		if r.kind != "implementation" && !r.category {
			before := code[:m[0]]
			before = before[bytes.LastIndexAny(before, ";}")+1:]
			before = before[bytes.LastIndex(before, []byte("@end"))+1:]
			t.declared.add(r.name)
			if r.kind == "protocol" {
				t.protocol[r.name] = "objc"
			}
			f.decls = append(f.decls, appleDecl{name: r.name, kind: "type", at: m[4], inType: true,
				renamed: appleObjcRenamed.Match(before), keep: bytes.Contains(before, []byte("objc_runtime_name"))})
		}
		appleBlankRange(code, m[0], to)
		regions = append(regions, r)
	}
	code = appleBlankMatches(code, appleObjcMarker)
	region := func(i int) *appleObjcRegion {
		for j := range regions {
			if regions[j].start <= i && i < regions[j].end {
				return &regions[j]
			}
		}
		return nil
	}
	start := 0
	for i := 0; i < len(code); {
		switch code[i] {
		case '(':
			i = braceEnd(code, i)
			continue
		case '}':
			start = i + 1 // the end of extern "C" { or of a namespace
		case ';':
			t.readObjCPart(f, code, start, i, i, region(i), header)
			start = i + 1
		case '{':
			part := bytes.TrimSpace(code[start:i])
			if bytes.HasSuffix(part, []byte(`"`)) || bytes.HasPrefix(part, []byte("namespace")) {
				start = i + 1
				break
			}
			end := braceEnd(code, i)
			t.readObjCPart(f, code, start, i, end, region(i), header)
			i, start = end, end
			continue
		}
		i++
	}
	return f
}

// readObjCHead reads what follows the name of a type and returns where it ends.
func (t *appleTree) readObjCHead(r *appleObjcRegion, code []byte, i int) int {
	space := func() {
		for i < len(code) && bytes.IndexByte([]byte(" \t\r\n"), code[i]) >= 0 {
			i++
		}
	}
	angle := func() string {
		from := i
		for depth := 0; i < len(code); i++ {
			if code[i] == '<' {
				depth++
			} else if code[i] == '>' {
				if depth--; depth == 0 {
					i++
					break
				}
			}
		}
		return string(code[from+1 : max(from+1, i-1)])
	}
	list := func() {
		t.addParents(r.name, appleSwiftParents(angle())...)
	}
	t.addParents(r.name)
	space()
	if i < len(code) && code[i] == '<' {
		if text := angle(); r.kind == "protocol" || bytes.IndexAny(bytes.TrimLeft(code[i:], " \t\r\n"), ":(") != 0 && !strings.Contains(text, "__") {
			t.addParents(r.name, appleSwiftParents(text)...)
		}
		space()
	}
	if i < len(code) && code[i] == '(' {
		// The code of a method in an implementation can start with a bracket, the one of a class cannot.
		r.category = true
		i = braceEnd(code, i)
		space()
	}
	if i < len(code) && code[i] == ':' {
		i++
		space()
		end := appleWordEnd(code, i)
		t.addParents(r.name, string(code[i:end]))
		i = end
		space()
		for i < len(code) && code[i] == '<' {
			list()
			space()
		}
	} else if i < len(code) && code[i] == '<' {
		list()
	}
	return i
}

// readObjCPart reads one method or C function. Its head is code[start:head], and its body, if it
// has one, ends at end.
func (t *appleTree) readObjCPart(f *appleFile, code []byte, start, head, end int, r *appleObjcRegion, header bool) {
	part := code[start:head]
	hasBody := end > head
	if r != nil {
		m := appleObjcMethod.FindSubmatchIndex(part)
		before := part
		if m != nil {
			before = part[:m[0]]
		}
		for _, macro := range appleObjcMacroLine.FindAllSubmatch(before, -1) {
			if !appleObjcQuietMacro.Match(macro[1]) {
				t.keepType.add(r.name) // it can hold a method that makes the class known
			}
		}
		if m != nil {
			d := appleDecl{name: string(part[m[4]:m[5]]), kind: "method", at: start + m[4], owner: r.name, inType: r.kind != "implementation", inCode: hasBody, asked: r.kind == "protocol",
				renamed: appleObjcRenamed.Match(part)}
			if m[2] >= 0 {
				d.keep = bytes.Contains(part[m[2]:m[3]], []byte("IBAction")) || bytes.Contains(part[m[2]:m[3]], []byte("IBSegueAction"))
			}
			d.static = part[bytes.IndexAny(part[m[0]:], "-+")+m[0]] == '+'
			if d.name == "load" && d.static {
				t.keepType.add(r.name)
			}
			if d.inType {
				if t.inHeader[r.name] == nil {
					t.inHeader[r.name] = set{}
				}
				t.inHeader[r.name].add(d.name)
			}
			f.decls = append(f.decls, d)
			f.addOwn(code, r.name, start+m[0], end)
			return
		}
		if r.kind != "implementation" {
			t.addAll(part) // the name of a @property
			return
		}
	}
	plain := appleBlankMatches(part, appleObjcMacroCall)
	m := appleObjcFunction.FindSubmatchIndex(plain)
	if m == nil || appleObjcNoResult.Match(plain[m[2]:m[3]]) {
		return
	}
	d := appleDecl{name: string(plain[m[4]:m[5]]), kind: "function", at: start + m[4], inCode: hasBody, inType: header,
		keep: appleObjcCalled.Match(part), renamed: appleObjcRenamed.Match(part)}
	if header {
		t.cHeader.add(d.name)
	}
	f.decls = append(f.decls, d)
}

// outside calls visit for every type from elsewhere that name takes over, directly or not. For a
// protocol of the app the argument is its language with a colon.
func (t *appleTree) outside(name string, seen set, visit func(parent string)) {
	if seen[name] {
		return
	}
	seen.add(name)
	for p := range t.parents[name] {
		if t.declared[p] && p != name {
			if l := t.protocol[p]; l != "" {
				visit(l + ":")
			}
			t.outside(p, seen, visit)
		} else {
			visit(p)
		}
	}
}

// family calls visit for the types from elsewhere that name or a type below it takes over: a
// member of name can be what they ask for.
func (t *appleTree) family(name string, visit func(parent string)) {
	if t.children == nil {
		t.children = map[string][]string{}
		for child, parents := range t.parents {
			for p := range parents {
				t.children[p] = append(t.children[p], child)
			}
		}
	}
	above, below := set{}, set{}
	var down func(name string)
	down = func(name string) {
		if below[name] {
			return
		}
		below.add(name)
		t.outside(name, above, visit)
		if t.declared[name] {
			for _, child := range t.children[name] {
				down(child)
			}
		}
	}
	down(name)
}

// above calls visit for the types from elsewhere that can be the reason for a member. For what a
// protocol asks for, the types that adopt it do not matter.
func (t *appleTree) above(d appleDecl, visit func(parent string)) {
	if d.asked {
		t.outside(d.owner, set{}, visit)
	} else {
		t.family(d.owner, visit)
	}
}

// canBeCalled reports whether a type from outside can be the reason for a member.
func (t *appleTree) canBeCalled(d appleDecl) bool {
	found := false
	t.above(d, func(p string) {
		switch {
		case p == "swift:":
		case strings.HasPrefix(p, "@"):
			found = true
		case appleReadsAll[p]:
			found = found || d.stored
		case appleKnown[p] || strings.HasPrefix(p, "ExpressibleBy") || appleClass.MatchString(p):
		default:
			found = found || d.stored || !d.private
		}
	})
	return found
}

// foundByRuntime reports whether something looks for a type without its name.
func (t *appleTree) foundByRuntime(name string) bool {
	found := t.keepType[name]
	t.outside(name, set{}, func(p string) { found = found || appleFound.MatchString(p) })
	return found
}

// methodReported reports whether a method in Objective-C is of the app itself. The language has no word
// for a method that replaces one of the system.
func (t *appleTree) methodReported(d appleDecl) bool {
	if strings.HasPrefix(d.name, "init") || strings.HasPrefix(d.name, "keyPathsForValuesAffecting") {
		return false
	}
	if p, ok := strings.CutPrefix(d.name, "set"); ok && p != "" && (t.dotted[p] || t.dotted[strings.ToLower(p[:1])+p[1:]]) {
		return false // x.title = calls setTitle:
	}
	ok := true
	t.above(d, func(p string) {
		if m := appleSender.FindStringSubmatch(p); m != nil && strings.HasPrefix(strings.ToLower(d.name), strings.ToLower(m[1])) {
			ok = false
		}
		if !appleKnown[p] && p != "objc:" && (!d.inType || d.asked && p != "swift:") {
			ok = false
		}
	})
	if !d.inType && !t.declared[d.owner] { // a category on a class of the system
		return false
	}
	return ok && !t.calledFromSwift(d)
}

// calledFromSwift reports whether Swift, which writes image(withTint: x) for imageWithTint:, can
// mean the method.
func (t *appleTree) calledFromSwift(d appleDecl) bool {
	if !t.swift {
		return false
	}
	words := appleCamelWords(d.name)
	for from := range words {
		if from > 0 && words[from] != "By" && words[from] != "With" && words[from-1] != "By" && words[from-1] != "With" && (from != 1 || words[0] != "get") {
			continue
		}
		for to := from + 1; to <= len(words); to++ {
			first := words[from]
			if strings.ToUpper(first) == first {
				first = strings.ToLower(first)
			} else {
				first = strings.ToLower(first[:1]) + first[1:]
			}
			name := first + strings.Join(words[from+1:to], "")
			if name == "with" || name == "by" {
				continue
			}
			if t.calls[name] || from > 0 && t.labels[name] {
				return true
			}
		}
	}
	return false
}

// appleCamelWords splits setURLString into set, URL and String.
func appleCamelWords(name string) []string {
	upper := func(i int) bool { return i < len(name) && name[i] >= 'A' && name[i] <= 'Z' }
	var out []string
	start := 0
	for i := 1; i < len(name); i++ {
		if upper(i) && (!upper(i-1) || i+1 < len(name) && !upper(i+1)) {
			out = append(out, name[start:i])
			start = i
		}
	}
	return append(out, name[start:])
}

// find returns the declarations of a file that are reported when nothing mentions them.
func (t *appleTree) find(name string) (declared []Unused, noMention []string) {
	f := t.files[name]
	if f == nil {
		return nil, nil
	}
	swift := path.Ext(name) == ".swift"
	own := map[int]string{}
	for at, word := range f.noMention {
		if !t.alias[word] { // "extension Alias" is a use of the alias
			own[at] = word
		}
	}
	for _, d := range f.decls {
		if d.keep || appleIgnored[d.name] || strings.HasPrefix(d.name, "__") || !swift && t.isPasted(d.name) || d.renamed && t.swift {
			continue
		}
		report := true
		switch {
		case d.kind == "type" && t.foundByRuntime(d.name):
			continue
		case d.kind == "method":
			// The code of a method that its class declares is the same declaration.
			if !d.inType && t.declares(d.owner, d.name, set{}) {
				report = false
			} else if !t.methodReported(d) {
				continue
			}
		case d.kind == "function" && !swift:
			report = d.inType || d.inCode && !t.cHeader[d.name]
		case swift && d.owner != "" && t.canBeCalled(d):
			continue
		}
		own[d.at] = d.name
		if report {
			declared = append(declared, Unused{d.name, d.kind, name, 1 + bytes.Count(f.src[:d.at], []byte("\n"))})
		}
	}
	sort.SliceStable(declared, func(i, j int) bool { return declared[i].Line < declared[j].Line })
	for _, word := range own {
		noMention = append(noMention, word)
	}
	return declared, noMention
}

// declares reports whether a class, or a type of the app that it takes over, has the method.
func (t *appleTree) declares(class, method string, seen set) bool {
	if seen[class] {
		return false
	}
	seen.add(class)
	if t.inHeader[class][method] {
		return true
	}
	for p := range t.parents[class] {
		if t.declares(p, method, seen) {
			return true
		}
	}
	return false
}

// readPasted collects the parts of names that macros put together with ##. A macro can hand its
// arguments on to another one that does it.
func (t *appleTree) readPasted() {
	t.pasted = [2]set{{}, {}}
	pastes := set{}
	bodies := map[string]string{}
	for _, text := range t.cTexts {
		for _, m := range appleObjcPasted.FindAllSubmatch(text, -1) {
			t.pasted[0].add(string(m[1]))
			t.pasted[1].add(string(m[2]))
		}
		for _, m := range appleObjcMacro.FindAllSubmatch(text, -1) {
			name := string(m[1])
			bodies[name] += " " + string(m[2])
			if bytes.Contains(m[2], []byte("##")) {
				pastes.add(name)
			}
		}
	}
	for before := -1; before != len(pastes); {
		before = len(pastes)
		for name, body := range bodies {
			for _, m := range appleObjcCall.FindAllStringSubmatch(body, -1) {
				if pastes[m[1]] {
					pastes.add(name)
				}
			}
		}
	}
	if len(pastes) == 0 {
		return
	}
	for _, text := range t.cTexts {
		for _, m := range appleObjcCall.FindAllSubmatch(text, -1) {
			if pastes[string(m[1])] {
				for _, id := range identifiers(m[2]) {
					t.pasted[0].add(id.name)
					t.pasted[1].add(id.name)
				}
			}
		}
	}
}

// isPasted reports whether a macro can put the name together with ##.
func (t *appleTree) isPasted(name string) bool {
	if t.pasted[0] == nil {
		t.readPasted()
	}
	for i := 3; i <= len(name); i++ {
		if t.pasted[0][name[:i]] || t.pasted[1][name[len(name)-i:]] {
			return true
		}
	}
	return false
}

func unusedApple(dir, root string) ([]Unused, error) {
	projects, workspaces := xcodeFolders(root)
	if !isSwiftRoot(root) && !isPodRoot(root) && len(projects)+len(workspaces) == 0 {
		return nil, errors.New("--module-root must be the root folder of the app: the one with Package.swift, the Podfile or the Xcode project")
	}
	asked, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	top, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	t := appleNewTree()
	return findUnusedNames(lang{
		source: func(name string) bool {
			return appleSource(name) && !appleSecondName(filepath.Join(top, filepath.FromSlash(name)), top)
		},
		declares: func(name string) bool {
			return path.Ext(name) == ".swift" || slices.Contains(appleObjcExt, path.Ext(name))
		},
		prepare: t.prepare,
		find:    t.find,
	}, dir, root, func(rel string) bool {
		folder := filepath.Join(top, filepath.FromSlash(rel))
		return !within(folder, asked) && appleSkipDir(folder)
	})
}

// appleSecondName reports whether a file is a link to a file that is read anyway, or to none. Packages
// link their headers from a folder "include".
func appleSecondName(file, root string) bool {
	info, err := os.Lstat(file)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return false
	}
	target, err := filepath.EvalSymlinks(file)
	if err != nil {
		return true
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return within(root, target)
}

// appleSkipDir reports whether a folder holds packages or the output of a build, not code of the app.
func appleSkipDir(dir string) bool {
	switch name := filepath.Base(dir); name {
	case "Pods", "Carthage", "DerivedData", "SourcePackages", "node_modules":
		return true
	case "build", "Build":
		// Beside the project it is output. Elsewhere it can be a folder with code.
		parent := filepath.Dir(dir)
		projects, workspaces := xcodeFolders(parent)
		return len(projects)+len(workspaces) > 0 || hasFile("Package.swift", "Podfile")(parent)
	default:
		return strings.HasPrefix(name, ".") || filepath.Ext(name) == ".docc"
	}
}
