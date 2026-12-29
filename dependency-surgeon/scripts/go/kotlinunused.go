package main

import (
	"bytes"
	"errors"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	// Any words in small letters: later versions of the languages can have more modifiers. All on
	// one line, or a line such as "package a" would count as one more declaration.
	jvmModifiers = `^[ \t]*(?:[a-z][a-z-]*[ \t]+)*`
	ktReceiver   = `(?:<[^(){}=]*>\s*)?(?:(?:\((?:[^()]|\([^()]*\))*\)|[\w.]+)(?:<[^(){}=]*>)?\??\s*\.\s*)?`
	javaType     = `[\w.]+(?:<[^(){};=]*>)?(?:\s*\[\s*\])*[ \t]+`
)

// Called by the language, by its library, or by programs that look for the name.
var jvmIgnored = set{
	"main": true, "toString": true, "hashCode": true, "equals": true, "compareTo": true, "invoke": true, "getValue": true,
	"setValue": true, "component1": true, "component2": true, "component3": true, "component4": true, "component5": true,
	"iterator": true, "next": true, "hasNext": true, "get": true, "set": true, "contains": true, "finalize": true, "clone": true,
	"readObject": true, "writeObject": true, "writeReplace": true, "readResolve": true, "CREATOR": true, "Companion": true,
	"serialVersionUID": true,
}

// ponytail: counts mentions, not references. It reports candidates; the compiler and the tests
// are the judge when one is deleted. Entries of an enum are not looked at.
var kotlinLang = lang{
	source:   jvmMentions,
	declares: func(name string) bool { return path.Ext(name) == ".kt" },
	prepare:  prepareJVM,
	declPatterns: []declPattern{
		{"type", regexp.MustCompile(jvmModifiers + `(?:class|interface|object|typealias)\s+([\pL_][\pL\pN_]*)`)},
		{"variable", regexp.MustCompile(jvmModifiers + `(?:val|var)\s+` + ktReceiver + `([\pL_][\pL\pN_]*)\s*(?:[:=;]|by\b|get\b|$)`)},
	},
	longPatterns: []declPattern{
		{"function", regexp.MustCompile(jvmModifiers + `fun\s+` + ktReceiver + `([\pL_][\pL\pN_]*)\s*\(`)},
	},
	ignoreNames: jvmIgnored,
	ignoreLines: jvmIgnoredLines,
}

var javaLang = lang{
	source:   jvmMentions,
	declares: func(name string) bool { return path.Ext(name) == ".java" },
	prepare:  prepareJVM,
	declPatterns: []declPattern{
		{"type", regexp.MustCompile(jvmModifiers + `(?:class|@?interface|enum|record)\s+([\pL_$][\pL\pN_$]*)`)},
		{"field", regexp.MustCompile(jvmModifiers + javaType + `([\pL_$][\pL\pN_$]*)\s*(?:=[^=]|=$|;)`)},
	},
	longPatterns: []declPattern{
		{"method", javaMethod},
	},
	keywords: set{
		"if": true, "for": true, "while": true, "switch": true, "return": true, "new": true, "catch": true, "else": true, "throw": true,
		"assert": true, "case": true, "yield": true, "package": true, "import": true, "break": true, "continue": true, "do": true,
		"goto": true, "instanceof": true,
	},
	ignoreNames: jvmIgnored,
	ignoreLines: javaIgnoredLines,
	exempt:      javaOwnMentions,
}

// jvmMentions reports whether the words in a file count: code, and what names code from outside.
func jvmMentions(name string) bool {
	return slices.Contains([]string{".kt", ".java", ".groovy", ".kts", ".gradle", ".xml", ".pro", ".properties", ".c", ".cc", ".cpp", ".h"}, path.Ext(name)) ||
		strings.Contains(name, "META-INF/services/")
}

var (
	propertyRead  = regexp.MustCompile(`\.\s*([\pL_][\pL\pN_]*)`)
	propertyCall  = regexp.MustCompile(`(?:\.|::)\s*(?:get|set|is)(\p{Lu}[\pL\pN_]*)`)
	jvmAnnotation = regexp.MustCompile(`(?m)^[ \t]*(?:[a-z][a-z-]*[ \t]+)*@(?:\w+:)?[\pL_][\pL\pN_.]*`)
	jvmNextNote   = regexp.MustCompile(`^\s*@(?:\w+:)?[\pL_][\pL\pN_.]*`)
	jvmUnnamed    = regexp.MustCompile(`(?m)^[ \t]*(?:[a-z][a-z-]*\s+)*(?:override|operator)\s`)
	javaTypeBody  = regexp.MustCompile(`(?m)^[ \t]*(?:[a-z][a-z-]*\s+)*(?:class|@?interface|enum|record)\s+([\pL_$][\pL\pN_$]*)[^{};]*\{`)
)

// prepareJVM leaves the words that can be a use, and adds those that a use has another form of,
// one to a line at the end.
func prepareJVM(name string, src []byte) []byte {
	ext := path.Ext(name)
	if ext != ".kt" && ext != ".java" && ext != ".groovy" && ext != ".xml" {
		return src
	}
	out, more := src, []string(nil)
	if ext != ".xml" {
		out = blankKotlin(name, src)
		// Class.forName("a.b.C")
		text := blankJVM(name, src, false)
		for i := range text {
			if text[i] == out[i] && text[i] != '\n' {
				text[i] = ' '
			}
		}
		for _, c := range jvmClassName.FindAll(text, -1) {
			if bytes.Contains(c, []byte(".")) {
				more = append(more, string(c))
			}
		}
	}
	// Kotlin writes x.title for getTitle() of a Java class, and Java x.getTitle() for title of a
	// Kotlin class.
	if ext == ".java" || ext == ".groovy" {
		for _, m := range propertyCall.FindAllSubmatch(out, -1) {
			p := string(m[1])
			more = append(more, strings.ToLower(p[:1])+p[1:], "is"+p)
		}
	}
	if ext != ".java" {
		for _, m := range propertyRead.FindAllSubmatch(out, -1) {
			p := strings.ToUpper(string(m[1][:1])) + string(m[1][1:])
			more = append(more, "get"+p, "set"+p)
		}
	}
	if len(more) == 0 {
		return out
	}
	return []byte(string(out) + "\n" + strings.Join(more, "\n"))
}

var (
	javaMethod = regexp.MustCompile(jvmModifiers + `(?:<[^(){};=]*>\s*)?` + javaType + `([\pL_$][\pL\pN_$]*)` +
		`\s*\((?:[^(){};]|\([^(){};]*\))*\)\s*(?:throws\b[^(){};]*)?[{;]`)
	javaInherits    = regexp.MustCompile(`\b(?:extends|implements)\b`)
	javaNew         = regexp.MustCompile(`\bnew\s+[\pL_$][\pL\pN_$.]*\s*(?:<[^(){};]*>)?\s*\(`)
	javaNotOverride = regexp.MustCompile(`\b(?:private|static)\b`)
)

// javaIgnoredLines adds the methods that can override one: Java asks for no word that says so.
func javaIgnoredLines(text []byte) map[int]bool {
	lines := jvmIgnoredLines(text)
	body := func(start int) {
		in := bytes.Clone(text[start:placeholderEnd(text, start)])
		depth := 0
		for i, c := range in { // what is deeper belongs to something else
			switch {
			case c == '}':
				depth--
			case c == '{':
				depth++
			case depth > 0 && c != '\n':
				in[i] = ' '
			}
		}
		for i := 1; i < len(in); i++ { // line by line, as in findUnusedNames
			if in[i-1] != '\n' {
				continue
			}
			if m := javaMethod.FindSubmatchIndex(in[i:]); m != nil && !javaNotOverride.Match(in[i:i+m[2]]) {
				lines[1+bytes.Count(text[:start+i+m[2]], []byte("\n"))] = true
			}
		}
	}
	for _, m := range javaTypeBody.FindAllSubmatchIndex(text, -1) {
		if javaInherits.Match(text[m[3]:m[1]]) {
			body(m[1])
		}
	}
	for _, m := range javaNew.FindAllIndex(text, -1) {
		end := braceEnd(text, m[1]-1)
		if rest := bytes.TrimLeft(text[end:], " \t\r\n"); len(rest) > 0 && rest[0] == '{' {
			body(len(text) - len(rest) + 1)
		}
	}
	return lines
}

// jvmIgnoredLines returns the lines of declarations that something else can call: those with an
// annotation, overrides, operators and constructors.
func jvmIgnoredLines(text []byte) map[int]bool {
	lines := map[int]bool{}
	at := func(i int) { lines[1+bytes.Count(text[:min(i, len(text))], []byte("\n"))] = true }
	for _, m := range jvmAnnotation.FindAllIndex(text, -1) {
		if bytes.HasSuffix(text[m[0]:m[1]], []byte("@interface")) {
			continue
		}
		at(m[0])
		for i := m[1]; ; {
			if i < len(text) && text[i] == '(' {
				i = braceEnd(text, i)
			}
			if next := jvmNextNote.FindIndex(text[i:]); next != nil && !bytes.HasSuffix(text[i:i+next[1]], []byte("@interface")) {
				i += next[1]
				continue
			}
			at(i + len(text[i:]) - len(bytes.TrimLeft(text[i:], " \t\r\n")))
			break
		}
	}
	for _, m := range jvmUnnamed.FindAllIndex(text, -1) {
		at(m[0])
		at(m[1])
	}
	for _, m := range javaTypeBody.FindAllSubmatchIndex(text, -1) {
		constructor := regexp.MustCompile(`(?m)^[ \t]*(?:[a-z]+[ \t]+)*` + regexp.QuoteMeta(string(text[m[2]:m[3]])) + `\s*\(`)
		body := text[m[1]:placeholderEnd(text, m[1])]
		for _, c := range constructor.FindAllIndex(body, -1) {
			at(m[1] + c[1])
		}
	}
	return lines
}

// javaOwnMentions returns the name of a type once for every mention in its own body: a type that
// only its constructors name is not in use.
func javaOwnMentions(text []byte) []byte {
	var out []byte
	for _, m := range javaTypeBody.FindAllSubmatchIndex(text, -1) {
		name := string(text[m[2]:m[3]])
		for _, id := range identifiers(text[m[1]:placeholderEnd(text, m[1])]) {
			if id.name == name {
				out = append(out, name+" "...)
			}
		}
	}
	return out
}

func unusedJVM(dir, root string) ([]Unused, error) {
	if !isGradleRoot(root) {
		return nil, errors.New("--module-root must be the root folder of the Gradle project")
	}
	skip := func(rel string) bool {
		name := path.Base(rel)
		return name == "node_modules" || strings.HasPrefix(name, ".") ||
			name == "build" && skipGradleDir(filepath.Join(root, filepath.FromSlash(rel)))
	}
	found, err := findUnusedNames(kotlinLang, dir, root, skip)
	if err != nil && !errors.Is(err, errNoSource) {
		return nil, err
	}
	java, javaErr := findUnusedNames(javaLang, dir, root, skip)
	if javaErr != nil && (err != nil || !errors.Is(javaErr, errNoSource)) {
		return nil, javaErr
	}
	found = append(found, java...)
	sort.SliceStable(found, func(i, j int) bool { return found[i].File < found[j].File })
	if found == nil {
		found = []Unused{}
	}
	return found, nil
}
