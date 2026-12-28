package main

import (
	"regexp"
	"sort"
	"strings"
)

// jsImport is one import of a JS/TS file.
type jsImport struct {
	Spec  string   // the module text as written
	Names []string // the imported names, "*" for the module as a whole
}

const jsString = "['\"`]([^'\"`\n]+)['\"`]"

var (
	jsFrom       = regexp.MustCompile(`\bimport\b([\w$\s{},*]*?)\bfrom\s*` + jsString)
	jsExportFrom = regexp.MustCompile(`\bexport\b(\s*(?:type\s*)?(?:\*(?:\s*as\s+[\w$]+)?|\{[^{}]*\})\s*)from\s*` + jsString)
	jsBare       = regexp.MustCompile(`\bimport\s*` + jsString)
	jsDynamic    = regexp.MustCompile(`\bimport\s*\(\s*` + jsString + `\s*[,)]`)
	jsRequire    = regexp.MustCompile(`\brequire(?:\.resolve)?\s*\(\s*` + jsString + `\s*\)`)

	jsAsNamespace = regexp.MustCompile(`\*\s*as\s+([\w$]+)`)
	jsBraces      = regexp.MustCompile(`\{([^{}]*)\}`)
	jsMember      = regexp.MustCompile(`^\s*\??\.\s*([\w$]+)`)
	jsAssigned    = regexp.MustCompile(`(?:^|[^\w$.])([\w$]+)\s*=\s*$`)
	jsDestructed  = regexp.MustCompile(`\{([^{}]*)\}\s*=\s*$`)
)

// jsImports returns the imports of a JS/TS file in the order of the file.
//
// ponytail: a scanner, not a parser. It can take text inside a string or a regular
// expression for an import, which only makes a package look used. Upgrade to a real
// parser if that ever matters.
func jsImports(src []byte) []jsImport {
	text := string(blankComments(src, false))
	type found struct {
		pos int
		imp jsImport
	}
	var all []found
	add := func(pos int, spec string, names []string) {
		if !strings.Contains(spec, "${") {
			all = append(all, found{pos, jsImport{spec, unique(names)}})
		}
	}
	for _, re := range []*regexp.Regexp{jsFrom, jsExportFrom} {
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			add(m[0], text[m[4]:m[5]], clauseNames(text[m[2]:m[3]], text))
		}
	}
	for _, m := range jsBare.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], text[m[2]:m[3]], nil)
	}
	for _, m := range jsDynamic.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], text[m[2]:m[3]], []string{"*"})
	}
	for _, m := range jsRequire.FindAllStringSubmatchIndex(text, -1) {
		// What stands before is searched in a window, so that a big file stays fast.
		before := text[max(0, m[0]-4000):m[0]]
		names := []string{"*"}
		if member := jsMember.FindStringSubmatch(text[m[1]:]); member != nil {
			names = member[1:]
		} else if parts := jsDestructed.FindStringSubmatch(before); parts != nil {
			names = listNames(parts[1])
		} else if v := jsAssigned.FindStringSubmatch(before); v != nil {
			names = append(names, membersOf(v[1], text)...)
		}
		add(m[0], text[m[2]:m[3]], names)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].pos < all[j].pos })
	imports := []jsImport{}
	for _, f := range all {
		imports = append(imports, f.imp)
	}
	return imports
}

// clauseNames returns the names in what stands between import or export and from.
func clauseNames(clause, text string) []string {
	var names []string
	if ns := jsAsNamespace.FindStringSubmatch(clause); ns != nil {
		names = append(append(names, "*"), membersOf(ns[1], text)...)
	} else if strings.Contains(clause, "*") {
		names = append(names, "*")
	}
	braces := jsBraces.FindStringSubmatch(clause)
	if braces != nil {
		names = append(names, listNames(braces[1])...)
	}
	// What is left in front of the braces or the star is the default import.
	head, _, _ := strings.Cut(clause, "{")
	head, _, _ = strings.Cut(head, "*")
	words := strings.Fields(strings.ReplaceAll(head, ",", " "))
	if len(words) > 0 && words[0] == "type" && (len(words) > 1 || head != clause) && !strings.Contains(head, ",") {
		words = words[1:]
	}
	if len(words) > 0 {
		names = append([]string{"default"}, names...)
	}
	return names
}

// listNames returns the outside names of the items in braces: "a, b as c, d: e, f = 1".
func listNames(list string) []string {
	var names []string
	for _, item := range strings.Split(list, ",") {
		item, _, _ = strings.Cut(item, ":")
		item, _, _ = strings.Cut(item, "=")
		words := strings.Fields(item)
		if len(words) > 1 && words[0] == "type" && words[1] != "as" {
			words = words[1:]
		}
		switch {
		case len(words) == 0:
		case strings.HasPrefix(words[0], "..."):
			names = append(names, "*")
		default:
			names = append(names, words[0])
		}
	}
	return names
}

// membersOf returns m for every name.m in text.
func membersOf(name, text string) []string {
	var members []string
	re := regexp.MustCompile(`(?:^|[^\w$.])` + regexp.QuoteMeta(name) + `\s*\??\.\s*([A-Za-z_$][\w$]*)`)
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		members = append(members, m[1])
	}
	return members
}

// unique returns the items without repetitions, in the same order; never nil.
func unique(items []string) []string {
	seen, out := set{}, []string{}
	for _, it := range items {
		if !seen[it] {
			seen.add(it)
			out = append(out, it)
		}
	}
	return out
}

var nodeBuiltins = func() set {
	s := set{}
	s.add(strings.Fields(`assert async_hooks buffer child_process cluster console constants crypto
		dgram diagnostics_channel dns domain events fs http http2 https inspector module net os path
		perf_hooks process punycode querystring readline repl stream string_decoder sys timers tls
		trace_events tty url util v8 vm wasi worker_threads zlib`)...)
	return s
}()

// packageOf splits an import spec into the package name and the path inside the package. The
// name is empty when the spec is a file or a module built into Node.
func packageOf(spec string) (name, subpath string) {
	if spec == "" || spec[0] == '.' || spec[0] == '/' || strings.HasPrefix(spec, "node:") {
		return "", ""
	}
	name, subpath, slash := strings.Cut(spec, "/")
	if spec[0] == '@' {
		second := ""
		second, subpath, _ = strings.Cut(subpath, "/")
		return name + "/" + second, subpath
	}
	// "events/" with nothing behind the slash is how a file asks for the package.
	if nodeBuiltins[name] && !(slash && subpath == "") {
		return "", ""
	}
	return name, subpath
}
