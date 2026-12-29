package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// swiftImportItem is one import: the module, and with a kind as in "import struct X.Y" the one name
// that it takes from it.
type swiftImportItem struct{ module, only string }

var (
	// Any word can be the kind, so that a later Swift can have more of them.
	swiftImportLine = regexp.MustCompile("(?:^|[^\\w.`$])import\\s+(?:[a-z]+[ \\t]+)?`?([\\p{L}_][\\p{L}\\p{N}_]*)`?((?:\\s*\\.\\s*`?[\\p{L}_][\\p{L}\\p{N}_]*`?)*)")
	swiftImportKind = regexp.MustCompile("import\\s+[a-z]+[ \\t]+`?[\\p{L}_]")
)

// swiftImportList reads the imports of a Swift file.
func swiftImportList(src []byte) []swiftImportItem {
	code := blankSwift(withoutBOM(src), true)
	var out []swiftImportItem
	for _, m := range swiftImportLine.FindAllSubmatch(code, -1) {
		imp := swiftImportItem{module: string(m[1])}
		if path := strings.Split(string(m[2]), "."); len(path) > 1 && swiftImportKind.Match(m[0]) {
			imp.only = strings.Trim(path[1], " \t\r\n`")
		}
		out = append(out, imp)
	}
	return out
}

// swiftImports returns the names of the modules that a Swift file imports.
func swiftImports(src []byte) []string {
	names := set{}
	for _, imp := range swiftImportList(src) {
		names.add(imp.module)
	}
	return names.sorted()
}

// appleParts finds what a file is by the endings in its path, because some kinds are folders.
var appleParts = map[string]*regexp.Regexp{
	"binary":    regexp.MustCompile(`(?i)\.(?:xcframework|framework|artifactbundle)(?:/|$)|\.(?:a|o|dylib|so|tbd)$`),
	"resources": regexp.MustCompile(`(?i)\.(?:xcassets|bundle|lproj|xcdatamodeld?|xcmappingmodel)(?:/|$)|\.(?:storyboard|xib|nib|strings|stringsdict|xcstrings|metal|metallib|car|xcprivacy|png|jpe?g|gif|pdf|svg|ttf|otf|mlmodel|der|cer)$`),
	"asm":       regexp.MustCompile(`(?i)\.(?:s|asm)$`),
	"objc":      regexp.MustCompile(`\.(?:m|mm|M)$`),
	"c_code":    regexp.MustCompile(`(?i)\.(?:c|cc|cpp|cxx|c\+\+)$`),
}

var (
	appleHeader     = regexp.MustCompile(`(?i)\.(?:h|hh|hpp|hxx|pch|inc|inl)$`)
	appleObjCHeader = regexp.MustCompile(`@(?:interface|protocol|class|import)\b|#\s*import\b`)

	// appleFlagNames finds names in the source without its comments and texts.
	appleFlagNames = map[string]*regexp.Regexp{
		"dynamic_lookup": regexp.MustCompile(`\b(?:NS(?:Class|Selector|Protocol)FromString|dlopen|dlsym|objc_(?:getClass|lookUpClass|msgSend|allocateClassPair)|method_(?:exchangeImplementations|setImplementation)|class_(?:addMethod|replaceMethod)|performSelector)\b|\bdynamic\s+(?:\w+\s+)*(?:var|func|class|init|subscript)\b`),
		// Something that is read from a URL can be a file or come from the network.
		"net":  regexp.MustCompile(`\b(?:(?:NS)?URL(?:Session|Request|Connection)\w*|NSMutableURLRequest|NW(?:Connection|Listener|Browser|PathMonitor)\w*|nw_connection_\w+|CFSocket\w*|CFStreamCreatePair\w*|CFHTTP\w*|(?:NS)?NetService\w*|WK?WebView|UIWebView|SFSafariViewController|getaddrinfo|gethostbyname|curl_easy_\w+|sockaddr_in6?)|\b(?:[A-Z]\w*|init)\s*\(\s*contentsOf(?:URL)?\s*:|\b(?:data|string|dictionary|array)WithContentsOfURL\b|\bimport\s+(?:Network|CFNetwork|FoundationNetworking)\b`),
		"exec": regexp.MustCompile(`\bProcess\s*(?:\(|\.\s*(?:run|init)\b)|\b(?:NSTask|NSUserUnixTask|NSAppleScript|posix_spawnp?|popen|v?fork|exec(?:l|le|lp|v|ve|vp|vP))\s*\(|\[\s*(?:NSTask|NSAppleScript)\b|(?:^|[^.\w]|\b(?:Darwin|Glibc|Musl)\s*\.\s*)system\s*\(`),
		"fs":   regexp.MustCompile(`\b(?:(?:NS)?FileManager|(?:NS)?FileHandle|FileWrapper|fopen|fdopen|freopen|unlink|mkdir|opendir|contentsOfFile|writeTo(?:File|URL)|OutputStream|FileDescriptor)\b|\bwrite\s*\(\s*to(?:File)?\s*:|\w+WithContentsOf(?:File|URL)\b|\bcreateFile\b|\b(?:[A-Z]\w*|init)\s*\(\s*contentsOf(?:URL)?\s*:`),
	}
)

// readApple reads a source file. One that is too large, or no plain file, counts as empty.
func readApple(file string) ([]byte, error) {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxZipEntry {
		return nil, err
	}
	data, err := os.ReadFile(file)
	return withoutBOM(data), err
}

// isObjC reports whether a file is one of the C family.
func isObjC(file string) bool {
	return appleParts["objc"].MatchString(file) || appleParts["c_code"].MatchString(file) || appleHeader.MatchString(file)
}

// appleFlags returns the risk flags of files that belong to a package. A folder such as an
// .xcframework can be in the list too.
func appleFlags(files []string) set {
	flags := set{}
	plainHeader := false
	for _, file := range files {
		for flag, re := range appleParts {
			if re.MatchString(filepath.ToSlash(file)) {
				flags.add(flag)
			}
		}
		isSwift := strings.HasSuffix(file, ".swift")
		if !isSwift && !isObjC(file) {
			continue
		}
		src, err := readApple(file)
		if err != nil {
			continue
		}
		if isSwift {
			src = blankSwift(src, true)
		} else {
			src = blankObjC(src, true)
		}
		if appleHeader.MatchString(file) {
			if appleObjCHeader.Match(src) {
				flags.add("objc")
			} else if len(bytes.TrimSpace(src)) > 0 { // not only comments
				plainHeader = true
			}
		}
		for flag, re := range appleFlagNames {
			if !flags[flag] && re.Match(src) {
				flags.add(flag)
			}
		}
	}
	if plainHeader && !flags["objc"] { // a library in Objective-C has such headers as well
		flags.add("c_code")
	}
	return flags
}

// swiftTarget is one target of a package, as all its manifests together describe it.
type swiftTarget struct {
	name  string
	kind  string // target, executableTarget, testTarget, binaryTarget, macro, plugin, systemLibrary
	owner *swiftPackage

	command bool // a plugin that somebody starts by hand
	missing bool // a binary target that was not downloaded, or that has nothing to go by
	needs   set  // the names of targets and products
	whole   bool // its needs cannot be read, so it can need everything
	files   set  // full paths
	modules set  // the names that an import can have
	headers set  // the paths of its public headers, in lower case
	flags   set
}

// swiftContent is what the manifests and the folders of a package say.
type swiftContent struct {
	targets  map[string]*swiftTarget
	products map[string]set // the targets of each
	tool     bool           // a product is a program
	computed bool           // the manifest cannot be followed as a text
	unnamed  bool           // and that is so for names
	visible  []*swiftTarget // those that another package can get
}

var (
	swiftDefines = regexp.MustCompile(`\.\s*(\w*[tT]arget|macro|plugin|systemLibrary|library|executable)\s*\(`)
	swiftArgName = regexp.MustCompile(`^\s*(\w+)\s*:`)
	swiftLiteral = regexp.MustCompile(`^#*"([^"\\\n]*)"#*$`)
	swiftRefers  = regexp.MustCompile(`^(?:[\w.]*\.)?\s*(product|target|byName|plugin)\w*\s*\(`)
	swiftAlias   = regexp.MustCompile(`"([^"\\\n]+)"\s*:\s*"([^"\\\n]+)"`)
	swiftAliases = regexp.MustCompile(`\bmoduleAliases\s*:\s*\[([^\]]*)\]`)
	swiftAppName = regexp.MustCompile(`\bPackage\s*\(\s*name\s*:\s*"([^"\\\n]+)"`)
	swiftStrings = regexp.MustCompile(`"([^"\\\n]+)"`)
	swiftModule  = regexp.MustCompile(`\bmodule\s+"?([\p{L}_][\w-]*)`)
	swiftNotName = regexp.MustCompile(`[^\p{L}\p{N}_]`)
)

// swiftSpan is a part of a manifest: its text without comments, and the same without the
// contents of texts.
type swiftSpan struct{ text, code []byte }

func (s swiftSpan) part(from, to int) swiftSpan { return swiftSpan{s.text[from:to], s.code[from:to]} }

// literal returns the plain text that the span is.
func (s swiftSpan) literal() (string, bool) {
	m := swiftLiteral.FindSubmatch(bytes.TrimSpace(s.text))
	if m == nil {
		return "", false
	}
	return string(m[1]), true
}

// split cuts the span at the commas that are not inside brackets.
func (s swiftSpan) split() []swiftSpan {
	var out []swiftSpan
	depth, from := 0, 0
	add := func(to int) {
		if len(bytes.TrimSpace(s.code[from:to])) > 0 {
			out = append(out, s.part(from, to))
		}
		from = min(to+1, len(s.code))
	}
	for i, c := range s.code {
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				add(i)
			}
		}
	}
	add(len(s.code))
	return out
}

// args returns the arguments of a call by their labels.
func (s swiftSpan) args() map[string]swiftSpan {
	out := map[string]swiftSpan{}
	for _, arg := range s.split() {
		label := ""
		if m := swiftArgName.FindSubmatchIndex(arg.code); m != nil {
			label = string(arg.code[m[2]:m[3]])
			arg = arg.part(m[1], len(arg.code))
		}
		if _, ok := out[label]; !ok {
			out[label] = arg
		}
	}
	return out
}

// list returns the items of a list in brackets. ok is false for anything else, such as a
// variable or a sum of lists.
func (s swiftSpan) list() (items []swiftSpan, ok bool) {
	code := bytes.TrimSpace(s.code)
	if len(code) == 0 || code[0] != '[' {
		return nil, false
	}
	depth := 0
	for i, c := range code {
		switch c {
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth == 0 {
			if i != len(code)-1 {
				return nil, false
			}
			break
		}
	}
	if depth != 0 {
		return nil, false
	}
	from := bytes.IndexByte(s.code, '[')
	return s.part(from+1, from+len(code)-1).split(), true
}

// literals returns the texts of a list that has nothing else in it.
func (s swiftSpan) literals() ([]string, bool) {
	items, ok := s.list()
	var out []string
	for _, item := range items {
		text, isText := item.literal()
		ok = ok && isText
		out = append(out, text)
	}
	return out, ok
}

// call returns what is between the brackets of the call whose ( is the last byte before from.
func (s swiftSpan) call(from int) (args swiftSpan, end int) {
	end = braceEnd(s.code, from-1)
	return s.part(from, max(from, end-1)), end
}

// refer adds the names in a list of needs, and reports whether it could read all of them.
func (s swiftSpan) refer(names set) bool {
	items, ok := s.list()
	for _, item := range items {
		if name, isText := item.literal(); isText {
			names.add(name)
			continue
		}
		item = item.part(len(item.code)-len(bytes.TrimLeft(item.code, " \t\r\n")), len(item.code))
		m := swiftRefers.FindIndex(item.code)
		if m == nil {
			ok = false
			continue
		}
		in, _ := item.call(m[1])
		args := in.args()
		value, labelled := args["name"]
		if !labelled {
			value = args[""]
		}
		if name, isText := value.literal(); isText {
			names.add(name)
		} else {
			ok = false
		}
	}
	return ok
}

// swiftModuleName is the name that a target has in an import.
func swiftModuleName(name string) string {
	name = swiftNotName.ReplaceAllString(name, "_")
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		name = "_" + name[1:]
	}
	return name
}

// swiftWithin reports whether the full path is limit or below it.
func swiftWithin(limit, path string) bool {
	rel, err := filepath.Rel(limit, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// swiftWalk calls visit with every file below root: its path as root leads to it, and its full
// path without links. It follows links, but not to a place outside limit, unless that is empty.
// It does not enter a folder for which skip is true.
func swiftWalk(root, limit string, skip func(path string, folder bool) bool, visit func(path, full string) error) error {
	start, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	if start, err = filepath.Abs(start); err != nil {
		return err
	}
	if limit != "" {
		if limit, err = filepath.Abs(limit); err != nil {
			return err
		}
	}
	visits := map[string]int{}
	var walk func(path, full string) error
	walk = func(path, full string) error {
		// Links can lead to one folder in several ways, or round in circles.
		if visits[full]++; visits[full] > 3 {
			return nil
		}
		entries, err := os.ReadDir(full)
		if err != nil {
			return err
		}
		for _, e := range entries {
			path, full := filepath.Join(path, e.Name()), filepath.Join(full, e.Name())
			folder, regular := e.IsDir(), e.Type().IsRegular()
			if e.Type()&os.ModeSymlink != 0 {
				if full, err = filepath.EvalSymlinks(full); err != nil {
					continue
				}
				info, err := os.Stat(full)
				if err != nil || limit != "" && !swiftWithin(limit, full) {
					continue
				}
				folder, regular = info.IsDir(), info.Mode().IsRegular()
			}
			if skip(path, folder) {
				continue
			}
			if folder {
				err = walk(path, full)
			} else if regular {
				err = visit(path, full)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root, start)
}

// swiftSources are the folders where SwiftPM looks for targets.
var swiftSources = []string{"Sources", "Source", "src", "srcs"}

// swiftTargetDir returns the folder of a target for which the manifest names none, "" when it
// is not there.
func swiftTargetDir(root, kind, name string) string {
	in := swiftSources
	switch kind {
	case "testTarget":
		in = append([]string{"Tests"}, in...)
	case "plugin":
		in = append([]string{"Plugins"}, in...)
	}
	for _, folder := range in {
		if dir := swiftFolderIn(root, folder+"/"+name); isDir(dir) {
			return dir
		}
	}
	for _, folder := range in { // a package with one target can do without the last folder
		dir := swiftFolderIn(root, folder)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if dir != "" && !e.IsDir() && swiftSourceFile.MatchString(e.Name()) {
				return dir
			}
		}
	}
	return ""
}

// swiftFolderIn returns the full path of a folder or file that a manifest names, and "" when it
// is not there or outside the package.
func swiftFolderIn(root, path string) string {
	if filepath.IsAbs(filepath.FromSlash(path)) || strings.HasPrefix(path, "/") {
		return ""
	}
	limit, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	full, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil || !swiftWithin(limit, full) {
		return ""
	}
	return full
}

var swiftSourceFile = regexp.MustCompile(`(?i)\.(?:swift|m|mm|c|cc|cpp|cxx|c\+\+|h|hh|hpp|hxx|inc|inl|s|asm|metal)$`)

// isAppleBinary reports whether a file or folder is a library without source.
func isAppleBinary(path string) bool { return appleParts["binary"].MatchString(filepath.Base(path)) }

// readSwiftTargets reads what the manifests of a package define.
func readSwiftTargets(q *swiftPackage, texts [][]byte, packages string) (*swiftContent, error) {
	c := &swiftContent{targets: map[string]*swiftTarget{}, products: map[string]set{}}
	found := map[string]bool{}
	unsafe := false
	for _, text := range texts {
		all := swiftSpan{text, blankSwift(text, true)}
		inside := 0
		for _, m := range swiftDefines.FindAllSubmatchIndex(all.code, -1) {
			if m[0] < inside { // a need of the target around it
				continue
			}
			kind := string(all.code[m[2]:m[3]])
			in, end := all.call(m[1])
			args := in.args()
			if _, ok := args["package"]; ok { // a list of needs in a variable
				continue
			}
			name, named := args["name"].literal()
			targets, isProduct := args["targets"]
			if kind == "library" || kind == "executable" || kind == "plugin" && isProduct {
				c.tool = c.tool || kind == "executable"
				names, ok := targets.literals()
				c.computed = c.computed || !named || !ok
				if named {
					if c.products[name] == nil {
						c.products[name] = set{}
					}
					c.products[name].add(names...)
				}
				continue
			}
			inside = end
			if !named {
				c.computed, c.unnamed = true, true
				continue
			}
			t := c.targets[name]
			if t == nil {
				t = &swiftTarget{name: name, kind: kind, owner: q, needs: set{}, files: set{}, modules: set{}, headers: set{}, flags: set{}}
				c.targets[name] = t
			}
			if kind != "target" {
				t.kind = kind // a list of needs in a variable can say .target(name:) as well
			}
			if capability := args["capability"].code; bytes.Contains(capability, []byte("command")) || kind == "plugin" && !bytes.Contains(capability, []byte("buildTool")) {
				t.command = true
			}
			for _, label := range []string{"dependencies", "plugins"} {
				if needs, ok := args[label]; ok && !needs.refer(t.needs) {
					t.whole = true
				}
			}
			if _, ok := args["resources"]; ok {
				t.flags.add("resources")
			}
			if bytes.Contains(in.code, []byte("unsafeFlags")) {
				t.flags.add("unsafe_flags")
			}
			at, err := t.addFiles(args, packages)
			if err != nil {
				return nil, err
			}
			found[name] = found[name] || at
		}
		// Outside a target it can be for any of them.
		unsafe = unsafe || bytes.Contains(all.code, []byte("unsafeFlags"))
	}
	for _, name := range sortedKeys(c.targets) {
		t := c.targets[name]
		if !found[name] && t.kind != "testTarget" {
			if t.kind == "binaryTarget" {
				t.missing = true
			} else {
				c.computed = true
			}
		}
		if t.kind == "testTarget" {
			continue
		}
		t.modules.add(swiftModuleName(name))
		switch t.kind {
		case "binaryTarget":
			t.flags.add("binary")
		case "macro":
			t.flags.add("macro")
		case "plugin":
			t.flags.add("build_plugin")
		}
	}
	if unsafe && !c.anyFlag("unsafe_flags") {
		for _, t := range c.targets {
			t.flags.add("unsafe_flags")
		}
	}
	if q.ids != nil && (c.computed || len(c.targets) == 0) { // the app itself has no ids
		c.computed = true
		if err := c.addRest(q); err != nil {
			return nil, err
		}
	}
	c.findVisible()
	return c, nil
}

func (c *swiftContent) anyFlag(flag string) bool {
	for _, t := range c.targets {
		if t.flags[flag] {
			return true
		}
	}
	return false
}

// addRest adds a target without a name that has all files of the package but its tests.
func (c *swiftContent) addRest(q *swiftPackage) error {
	t := &swiftTarget{kind: "target", owner: q, whole: true, needs: set{}, files: set{}, modules: set{}, headers: set{}, flags: set{}}
	c.targets[""] = t
	if c.unnamed || len(c.targets) == 1 {
		c.unnamed = true
		for _, folder := range swiftSources { // each folder in it can be a target
			entries, _ := os.ReadDir(filepath.Join(q.dir, folder))
			for _, e := range entries {
				if e.IsDir() {
					t.modules.add(swiftModuleName(e.Name()))
				}
			}
		}
	}
	limit, err := filepath.EvalSymlinks(q.dir)
	if err != nil {
		return err
	}
	return swiftWalk(q.dir, limit, func(path string, folder bool) bool {
		return swiftNotSource(path, folder) || folder && isSwiftTest(filepath.Base(path))
	}, func(path, full string) error {
		if filepath.Dir(path) != filepath.Clean(q.dir) || !swiftManifest.MatchString(filepath.Base(path)) {
			return t.addFile(path, full, filepath.Join(q.dir, "include"))
		}
		return nil
	})
}

// isSwiftTest guesses from the name of a folder that it has tests.
func isSwiftTest(name string) bool { return strings.HasSuffix(name, "Tests") }

// swiftNotSource reports whether something in a package is not part of what is built.
func swiftNotSource(path string, folder bool) bool {
	name := filepath.Base(path)
	return strings.HasPrefix(name, ".") ||
		folder && (filepath.Ext(name) == ".docc" || filepath.Ext(name) == ".xcodeproj" || filepath.Ext(name) == ".xcworkspace")
}

// addFiles adds the files of one definition of the target, and reports whether there are any.
func (t *swiftTarget) addFiles(args map[string]swiftSpan, packages string) (bool, error) {
	root := t.owner.dir
	limit, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false, err
	}
	path, hasPath := args["path"]
	where, plain := path.literal()
	if t.kind == "binaryTarget" {
		found := false
		if hasPath && plain {
			if full := swiftFolderIn(root, where); full != "" && !strings.HasSuffix(full, ".zip") {
				if found, err = t.addBinary(full); err != nil {
					return false, err
				}
			}
		}
		if packages != "" && safeName(t.name) {
			for _, id := range t.owner.ids {
				for _, in := range []string{filepath.Join(id, t.name), id} {
					in = filepath.Join(packages, "artifacts", in)
					if !safeName(id) || found || !isDir(in) {
						continue
					}
					if found, err = t.addBinary(in); err != nil {
						return false, err
					}
				}
			}
		}
		return found, nil
	}
	dir := ""
	if hasPath && plain {
		dir = swiftFolderIn(root, where)
	} else if !hasPath {
		dir = swiftTargetDir(root, t.kind, t.name)
	}
	if !isDir(dir) {
		return false, nil
	}
	exclude, _ := args["exclude"].literals()
	only, limited := args["sources"].literals()
	limited = limited && len(only) > 0
	public, _ := args["publicHeadersPath"].literal()
	if public == "" {
		public = "include"
	}
	public = filepath.Join(dir, filepath.FromSlash(public))
	under := func(path string, places []string) bool {
		for _, place := range places {
			if place != "" && swiftWithin(filepath.Join(dir, filepath.FromSlash(place)), path) {
				return true
			}
		}
		return false
	}
	return true, swiftWalk(dir, limit, func(path string, folder bool) bool {
		if folder && isAppleBinary(path) {
			return true
		}
		return swiftNotSource(path, folder) || under(path, exclude)
	}, func(path, full string) error {
		if filepath.Dir(path) == filepath.Clean(limit) && swiftManifest.MatchString(filepath.Base(path)) {
			return nil
		}
		// A header counts wherever it is.
		if limited && swiftSourceFile.MatchString(path) && !appleHeader.MatchString(path) && !under(path, only) {
			return nil
		}
		return t.addFile(path, full, public)
	})
}

// addFile adds one file. public is the folder with the public headers.
func (t *swiftTarget) addFile(path, full, public string) error {
	t.files.add(full)
	if filepath.Ext(path) == ".modulemap" {
		return t.addModuleMap(full)
	}
	if t.kind == "systemLibrary" || swiftWithin(public, path) {
		if t.kind == "systemLibrary" && !swiftWithin(public, path) {
			public = filepath.Dir(path)
		}
		if rel, err := filepath.Rel(public, path); err == nil && appleHeader.MatchString(path) {
			t.headers.add(strings.ToLower(filepath.ToSlash(rel)))
		}
	}
	return nil
}

// addModuleMap adds the modules that a module map defines, not those inside them.
func (t *swiftTarget) addModuleMap(file string) error {
	src, err := readApple(file)
	if err != nil {
		return err
	}
	src = blankObjC(src, false)
	depth, at := 0, 0
	for _, m := range swiftModule.FindAllSubmatchIndex(src, -1) {
		between := src[at:m[0]]
		depth, at = depth+bytes.Count(between, []byte("{"))-bytes.Count(between, []byte("}")), m[0]
		if depth == 0 {
			t.modules.add(string(src[m[2]:m[3]]))
		}
	}
	return nil
}

// addBinary adds what the folder of a library without source says about its modules.
func (t *swiftTarget) addBinary(dir string) (bool, error) {
	found := false
	limit, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false, err
	}
	names := func(path string) {
		switch ext := filepath.Ext(path); ext {
		case ".framework", ".swiftmodule", ".xcframework", ".artifactbundle":
			t.modules.add(swiftModuleName(strings.TrimSuffix(filepath.Base(path), ext)))
			found = true
		}
	}
	names(limit)
	return found, swiftWalk(dir, limit, func(path string, folder bool) bool {
		if folder {
			names(path)
		}
		return strings.HasPrefix(filepath.Base(path), ".") || filepath.Ext(path) == ".dSYM"
	}, func(path, full string) error {
		if filepath.Ext(path) == ".modulemap" {
			return t.addModuleMap(full)
		}
		if i := strings.LastIndex(filepath.ToSlash(path), "/Headers/"); i >= 0 && appleHeader.MatchString(path) {
			t.headers.add(strings.ToLower(filepath.ToSlash(path)[i+len("/Headers/"):]))
		}
		return nil
	})
}

// findVisible sets the targets that a product leads to, and all but the tests when the products
// cannot be read.
func (c *swiftContent) findVisible() {
	seen := set{}
	var add func(name string)
	add = func(name string) {
		if t := c.targets[name]; t != nil && !seen[name] {
			seen.add(name)
			for need := range t.needs {
				add(need)
			}
			for other, o := range c.targets {
				if t.whole && o.kind != "testTarget" {
					add(other)
				}
			}
		}
	}
	for _, targets := range c.products {
		for name := range targets {
			add(name)
		}
	}
	for _, name := range sortedKeys(c.targets) {
		if t := c.targets[name]; seen[name] || t.kind != "testTarget" && (c.computed || len(seen) == 0) {
			c.visible = append(c.visible, t)
		}
	}
}

// importable reports whether another package can import the target.
func (t *swiftTarget) importable() bool { return t.kind != "plugin" && t.kind != "executableTarget" }

// swiftUse is what the app's own files say about a name.
type swiftUse struct {
	symbols set
	shipped bool // not only a test says it
}

// swiftUses is what the app's own files use, by the names of modules, headers and classes.
type swiftUses struct {
	modules map[string]*swiftUse
	folded  map[string]*swiftUse // modules of Objective-C imports, in lower case
	headers map[string]*swiftUse // in lower case
	classes map[string]*swiftUse
	plugins set               // names that can be those of a build plugin
	aliases map[string]string // the name in an import -> the real one
	byHand  set               // libraries that are not from a package
}

func swiftSay(names map[string]*swiftUse, name string, test bool, symbols ...string) {
	if names[name] == nil {
		names[name] = &swiftUse{symbols: set{}}
	}
	names[name].symbols.add(symbols...)
	names[name].shipped = names[name].shipped || !test
}

var (
	swiftMember      = regexp.MustCompile(`([\p{L}_][\p{L}\p{N}_]*)\s*(?:\.|::)\s*([\p{L}_][\p{L}\p{N}_]*)`)
	swiftByName      = regexp.MustCompile(`\b(?:NSClassFromString|objc_getClass|objc_lookUpClass)\b`)
	swiftClassText   = regexp.MustCompile(`"([\p{L}_][\p{L}\p{N}_]*)(\.[\p{L}_][\p{L}\p{N}_]*)?"`)
	swiftPlistClass  = regexp.MustCompile(`>\s*([\p{L}_][\p{L}\p{N}_]*)(\.[\p{L}_][\p{L}\p{N}_]*)?\s*<`)
	swiftBoardModule = regexp.MustCompile(`\bcustomModule="([^"]+)"`)
	swiftBoardClass  = regexp.MustCompile(`\bcustomClass="([^"]+)"`)
	xcodePlugin      = regexp.MustCompile(`"plugin:([^"\n]+)"`)
	objcClass        = regexp.MustCompile(`@(?:interface|implementation)\s+(\w+)|@objc\s*\(\s*(\w+)\s*\)|\bclass\s+(\w+)`)
	objcStarts       = regexp.MustCompile(`\+\s*\(\s*void\s*\)\s*load\b|__attribute__\s*\(\s*\(\s*(?:__)?constructor`)
)

// sayClass notes a class that is named in a text, with or without its module.
func (u *swiftUses) sayClass(first, second string, test bool) {
	if second != "" {
		swiftSay(u.modules, first, test)
	} else {
		swiftSay(u.classes, first, test)
	}
}

// readOwnFile reads one file of the app.
func (u *swiftUses) readOwnFile(path, full string, test bool) error {
	ext := strings.ToLower(filepath.Ext(path))
	isSwift := ext == ".swift"
	if !isSwift && !isObjC(path) && ext != ".storyboard" && ext != ".xib" && ext != ".plist" {
		return nil
	}
	src, err := readApple(full)
	if err != nil {
		return err
	}
	var text []byte
	switch {
	case isSwift:
		text = blankSwift(src, false)
		imported := set{}
		for _, imp := range swiftImportList(src) {
			imported.add(imp.module)
			symbol := imp.module + ".*"
			if imp.only != "" {
				symbol = imp.module + "." + imp.only
			}
			swiftSay(u.modules, imp.module, test, symbol)
		}
		for _, m := range swiftMember.FindAllSubmatch(blankSwift(src, true), -1) {
			if module := string(m[1]); imported[module] {
				swiftSay(u.modules, module, test, module+"."+string(m[2]))
			}
		}
	case isObjC(path):
		text = blankObjC(src, false)
		modules, headers := objcImports(src)
		for _, name := range modules {
			swiftSay(u.modules, name, test, name+".*")
			swiftSay(u.folded, strings.ToLower(name), test)
		}
		for _, name := range headers {
			swiftSay(u.headers, strings.ToLower(filepath.ToSlash(filepath.Clean(name))), test)
		}
	case ext == ".plist":
		for _, m := range swiftPlistClass.FindAllSubmatch(src, -1) {
			u.sayClass(string(m[1]), string(m[2]), test)
		}
	default:
		for _, m := range swiftBoardModule.FindAllSubmatch(src, -1) {
			swiftSay(u.modules, string(m[1]), test)
		}
		for _, m := range swiftBoardClass.FindAllSubmatch(src, -1) {
			swiftSay(u.classes, string(m[1]), test)
		}
	}
	if swiftByName.Match(text) {
		for _, m := range swiftClassText.FindAllSubmatch(text, -1) {
			u.sayClass(string(m[1]), string(m[2]), test)
		}
	}
	return nil
}

// uses reads the app's own source.
func (p *swiftProject) uses(packages string) (*swiftUses, error) {
	u := &swiftUses{modules: map[string]*swiftUse{}, folded: map[string]*swiftUse{}, headers: map[string]*swiftUse{}, classes: map[string]*swiftUse{},
		plugins: set{}, aliases: map[string]string{}, byHand: set{}}
	rel := func(path string) string {
		if r, err := filepath.Rel(p.dir, path); err == nil {
			return filepath.ToSlash(r)
		}
		return filepath.Base(path)
	}
	var tests []string // folders of tests that a manifest names
	slices.Sort(p.own)
	p.own = slices.Compact(p.own)
	for _, dir := range p.own {
		if !hasFile("Package.swift")(dir) {
			continue
		}
		_, texts, err := swiftNeeds(dir)
		if err != nil {
			return nil, err
		}
		for _, text := range texts {
			for _, m := range swiftStrings.FindAllSubmatch(text, -1) {
				u.plugins.add(string(m[1]))
			}
			u.addAliases(text)
		}
		c, err := readSwiftTargets(&swiftPackage{dir: dir}, texts, "")
		if err != nil {
			return nil, err
		}
		for _, t := range c.targets {
			if t.kind == "testTarget" {
				tests = append(tests, t.files.sorted()...)
			}
		}
	}
	isTest := set{}
	isTest.add(tests...)
	visit := func(root string) func(path, full string) error {
		return func(path, full string) error {
			if isAppleBinary(path) {
				u.byHand.add(rel(path))
				return nil
			}
			if filepath.Base(path) == "Cartfile" {
				u.byHand.add(rel(path))
			}
			if name := filepath.Base(path); name == "project.pbxproj" {
				src, err := readApple(full)
				if err != nil {
					return err
				}
				for _, m := range xcodePlugin.FindAllSubmatch(src, -1) {
					u.plugins.add(string(m[1]))
				}
				return nil
			} else if swiftManifest.MatchString(name) {
				return nil
			}
			below, err := filepath.Rel(p.dir, path)
			if err != nil || !swiftWithin(p.dir, path) {
				if below, err = filepath.Rel(root, path); err != nil {
					return err
				}
			}
			test := isTest[full]
			for dir := filepath.Dir(below); dir != "." && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
				test = test || isSwiftTest(filepath.Base(dir))
			}
			return u.readOwnFile(path, full, test)
		}
	}
	for _, root := range p.own {
		if isAppleBinary(root) {
			u.byHand.add(rel(root))
			continue
		}
		if p.covers(root, packages) {
			continue
		}
		if info, err := os.Stat(root); err != nil {
			continue // a manifest or project can name something that is only there at times
		} else if !info.IsDir() {
			if err := visit(filepath.Dir(root))(root, root); err != nil {
				return nil, err
			}
			continue
		}
		err := swiftWalk(root, "", func(path string, folder bool) bool {
			if folder && isAppleBinary(path) {
				u.byHand.add(rel(path))
				return true
			}
			return folder && swiftForeign(path, packages)
		}, visit(root))
		if err != nil {
			return nil, err
		}
	}
	return u, nil
}

// covers reports whether a walk through the app's folder comes to path.
func (p *swiftProject) covers(path, packages string) bool {
	if path == p.dir || !swiftWithin(p.dir, path) {
		return false
	}
	for ; path != p.dir && path != filepath.Dir(path); path = filepath.Dir(path) {
		if swiftForeign(path, packages) {
			return false
		}
	}
	return true
}

func (u *swiftUses) addAliases(text []byte) {
	for _, m := range swiftAliases.FindAllSubmatch(text, -1) {
		for _, pair := range swiftAlias.FindAllSubmatch(m[1], -1) {
			u.aliases[string(pair[2])] = string(pair[1])
		}
	}
}

// swiftScan joins the packages with what the app uses.
type swiftScan struct {
	p        *swiftProject
	uses     *swiftUses
	contents map[*swiftPackage]*swiftContent
}

// next returns the targets that a target needs.
func (s *swiftScan) next(t *swiftTarget) []*swiftTarget {
	c := s.contents[t.owner]
	var out []*swiftTarget
	if c.computed {
		out = append(out, c.visible...)
	}
	for name := range t.needs {
		if own := c.targets[name]; own != nil {
			out = append(out, own)
		}
	}
	for _, own := range c.targets {
		if t.whole && own.kind != "testTarget" {
			out = append(out, own)
		}
	}
	for _, q := range t.owner.needs {
		other := s.contents[q]
		if t.whole {
			out = append(out, other.visible...)
		}
		for name := range t.needs {
			for target := range other.products[name] {
				if r := other.targets[target]; r != nil {
					out = append(out, r)
				}
			}
		}
	}
	return out
}

func (s *swiftScan) reach(start []*swiftTarget) map[*swiftTarget]bool {
	seen := map[*swiftTarget]bool{}
	for queue := append([]*swiftTarget{}, start...); len(queue) > 0; queue = queue[1:] {
		if t := queue[0]; !seen[t] {
			seen[t] = true
			queue = append(queue, s.next(t)...)
		}
	}
	return seen
}

// elsewhere reports whether it is clear which targets of q need r. Those are then not in use,
// or r would have been reached.
func (s *swiftScan) elsewhere(q, r *swiftPackage) bool {
	c := s.contents[q]
	if c.computed || s.contents[r].computed {
		return false
	}
	for _, t := range c.targets {
		if t.whole {
			return false
		}
	}
	for _, t := range c.targets {
		for name := range t.needs {
			if s.contents[r].products[name] != nil {
				return true
			}
		}
	}
	return false
}

// inUse returns the targets that start leads to. A package that one in use needs is in use as a
// whole when the manifests do not show for what. The exception is one that the app names too:
// it can be in Package.resolved for the app alone.
func (s *swiftScan) inUse(start []*swiftTarget) (targets map[*swiftTarget]bool, packages map[*swiftPackage]bool) {
	for {
		targets, packages = s.reach(start), map[*swiftPackage]bool{}
		for t := range targets {
			packages[t.owner] = true
		}
		more := false
		for _, q := range s.p.packages {
			for _, r := range q.needs {
				if packages[q] && !packages[r] && len(s.contents[r].visible) > 0 && !(r.named && s.elsewhere(q, r)) {
					packages[r], more = true, true
					start = append(start, s.contents[r].visible...)
				}
			}
		}
		if !more {
			return targets, packages
		}
	}
}

// unseen reports whether the app can use a package that it names without an import of it.
func (s *swiftScan) unseen(q *swiftPackage) (bool, error) {
	c := s.contents[q]
	names := 0
	for _, t := range c.visible {
		if t.importable() {
			names += len(t.modules)
		}
		if t.command {
			return true, nil
		}
	}
	// Programs and plugins are started by hand, and names that were not found cannot be compared.
	if c.unnamed || c.tool || names == 0 {
		return true, nil
	}
	// Objective-C can start code of its own when the app starts, and a library without source
	// can have such code. A text can name a class.
	for t := range s.reach(c.visible) {
		if t.kind == "binaryTarget" {
			return true, nil
		}
		for _, file := range t.files.sorted() {
			if !swiftSourceFile.MatchString(file) {
				continue
			}
			src, err := readApple(file)
			if err != nil {
				return false, err
			}
			if isObjC(file) && objcStarts.Match(blankObjC(src, true)) {
				return true, nil
			}
			if t.owner != q || len(s.uses.classes) == 0 {
				continue
			}
			for _, m := range objcClass.FindAllSubmatch(src, -1) {
				if s.uses.classes[string(m[1])+string(m[2])+string(m[3])] != nil {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// start returns the targets that the app's own files lead to, those that not only tests lead to,
// and per package the modules and symbols that the app names.
func (s *swiftScan) start() (all, shipped []*swiftTarget, modules, symbols map[*swiftPackage]set, err error) {
	modules, symbols = map[*swiftPackage]set{}, map[*swiftPackage]set{}
	for _, q := range s.p.packages {
		modules[q], symbols[q] = set{}, set{}
		c, found := s.contents[q], false
		take := func(t *swiftTarget, use *swiftUse, module string) {
			if use == nil {
				return
			}
			found = true
			all = append(all, t)
			if use.shipped {
				shipped = append(shipped, t)
			}
			if module != "" {
				modules[q].add(module)
				symbols[q].add(use.symbols.sorted()...)
				if len(use.symbols) == 0 {
					symbols[q].add(module + ".*")
				}
			}
		}
		for _, t := range c.visible {
			if t.kind == "plugin" && s.uses.plugins[t.name] {
				take(t, &swiftUse{shipped: true}, "")
			}
			if !t.importable() {
				continue
			}
			for _, name := range t.modules.sorted() {
				take(t, s.uses.modules[name], name)
				take(t, s.uses.folded[strings.ToLower(name)], name)
				for _, alias := range sortedKeys(s.uses.aliases) {
					if s.uses.aliases[alias] == name {
						take(t, s.uses.modules[alias], name)
					}
				}
			}
			label := ""
			if names := t.modules.sorted(); len(names) > 0 {
				label = names[0]
			}
			for header := range t.headers {
				take(t, s.uses.headers[header], label)
				if folder, _, ok := strings.Cut(header, "/"); ok {
					take(t, s.uses.folded[folder], label)
				}
			}
		}
		// A product has the name of a module at times, when the target has another one.
		for name, targets := range c.products {
			if use := s.uses.modules[swiftModuleName(name)]; use != nil {
				for target := range targets {
					if t := c.targets[target]; t != nil && t.importable() {
						take(t, use, swiftModuleName(name))
					}
				}
			}
		}
		for name := range c.products {
			if s.uses.plugins[name] {
				for target := range c.products[name] {
					if t := c.targets[target]; t != nil && t.kind == "plugin" {
						take(t, &swiftUse{shipped: true}, "")
					}
				}
			}
		}
		if found {
			continue
		}
		// It is not clear what one is there for that nobody names and nobody needs.
		unseen := !q.named && slices.Contains(s.p.roots, q)
		if q.named && !unseen {
			if unseen, err = s.unseen(q); err != nil {
				return nil, nil, nil, nil, err
			}
		}
		if unseen {
			all, shipped = append(all, c.visible...), append(shipped, c.visible...)
		}
	}
	return all, shipped, modules, symbols, nil
}

// swiftLicense reads the license files of a checkout, but not through a link that leads out.
func swiftLicense(dir string) (License, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return License{}, err
	}
	for _, e := range entries {
		if e.IsDir() || !swiftLegal.MatchString(e.Name()) {
			continue
		}
		full := swiftFolderIn(dir, e.Name())
		if info, err := os.Stat(full); err != nil || !info.Mode().IsRegular() || info.Size() > maxZipEntry {
			return License{Files: []string{}, NoticeFiles: []string{}, SPDX: "unknown", Category: licenseCategory("unknown"), HeaderSPDX: []string{}}, nil
		}
	}
	return findLicense(dir)
}

var swiftLegal = regexp.MustCompile(`(?i)^(?:LICEN[SC]E|COPYING|UNLICENSE|NOTICE)`)

// measure fills in the size, the flags and the license of d. reached are the targets in use.
func (s *swiftScan) measure(d *Dependency, q *swiftPackage, reached map[*swiftTarget]bool) (err error) {
	total, inUse, flagged, headers, names := set{}, set{}, set{}, set{}, set{}
	flags := set{}
	c := s.contents[q]
	for _, name := range sortedKeys(c.targets) {
		t := c.targets[name]
		if t.kind == "testTarget" {
			continue
		}
		total.add(t.files.sorted()...)
		if reached[t] {
			inUse.add(t.files.sorted()...)
			if name != "" {
				names.add(swiftModuleName(name))
			}
		}
		if reached[t] || !d.Used {
			flagged.add(t.files.sorted()...)
			flags.add(t.flags.sorted()...)
			if t.missing {
				flags.add("not_restored")
			}
			if t.whole {
				flags.add("computed_manifest")
			}
		}
	}
	if c.computed {
		flags.add("computed_manifest")
	}
	for _, file := range total.sorted() {
		if !swiftSourceFile.MatchString(file) {
			continue
		}
		src, err := readApple(file)
		if err != nil {
			return err
		}
		n := countLines(src)
		d.LinesTotal += n
		if inUse[file] {
			d.LinesImported += n
			if id := headerSPDX(src); id != "" {
				headers.add(id)
			}
		}
	}
	reachable := d.LinesImported
	d.LinesReachable = &reachable
	flags.add(appleFlags(flagged.sorted()).sorted()...)
	if d.License, err = swiftLicense(q.dir); err != nil {
		return err
	}
	names.add(d.Packages...)
	d.PackagesInBuild = names.sorted()
	d.Flags, d.License.HeaderSPDX = flags.sorted(), headers.sorted()
	return nil
}

// appName returns the name of the app.
func (p *swiftProject) appName() (string, error) {
	if !p.xcode {
		_, texts, err := swiftNeeds(p.dir)
		if err != nil {
			return "", err
		}
		for _, text := range texts {
			if m := swiftAppName.FindSubmatch(text); m != nil {
				return string(m[1]), nil
			}
		}
	}
	projects, workspaces := xcodeFolders(p.dir)
	for _, folder := range append(workspaces, projects...) {
		name := filepath.Base(folder)
		return strings.TrimSuffix(name, filepath.Ext(name)), nil
	}
	full, err := filepath.Abs(p.dir)
	return filepath.Base(full), err
}

func scanSwift(dir, packages string) (*ScanResult, error) {
	p, err := loadSwift(dir, packages)
	if err != nil {
		return nil, err
	}
	s := &swiftScan{p: p, contents: map[*swiftPackage]*swiftContent{}}
	if s.uses, err = p.uses(packages); err != nil {
		return nil, err
	}
	if packages == "" {
		packages = filepath.Join(p.dir, ".build")
	}
	for _, q := range p.packages {
		for _, text := range q.texts {
			s.uses.addAliases(text)
		}
		if s.contents[q], err = readSwiftTargets(q, q.texts, packages); err != nil {
			return nil, err
		}
	}
	all, shippedStart, modules, symbols, err := s.start()
	if err != nil {
		return nil, err
	}
	targets, used := s.inUse(all)
	_, shipped := s.inUse(shippedStart)
	res := &ScanResult{Reachability: "files", NotCovered: s.uses.byHand.sorted(), Dependencies: []*Dependency{}}
	if res.AppModule, err = p.appName(); err != nil {
		return nil, err
	}
	names := func(packages map[*swiftPackage]bool) set {
		out := set{}
		for q := range packages {
			out.add(q.name)
		}
		return out
	}
	reached := names(reachSwift(p.roots, func(*swiftPackage) bool { return false }))
	for _, q := range p.packages { // sorted by name
		d := &Dependency{
			Module: q.name, Version: q.version, Dir: q.dir, Direct: q.named, Used: used[q], TestOnly: used[q] && !shipped[q],
			Packages: modules[q].sorted(), Symbols: symbols[q].sorted(),
		}
		without, only := names(reachSwift(p.roots, func(r *swiftPackage) bool { return r == q })), set{}
		for name := range reached {
			if name != q.name && !without[name] {
				only.add(name)
			}
		}
		d.OnlyNeededByThis = only.sorted()
		if err := s.measure(d, q, targets); err != nil {
			return nil, err
		}
		res.Dependencies = append(res.Dependencies, d)
	}
	return res, nil
}
