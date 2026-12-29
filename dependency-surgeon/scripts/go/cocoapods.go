package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// pod is one pod of Podfile.lock together with its subspecs.
type pod struct {
	name, version string
	subspecs      []string // the listed ones, with the name of the pod in front
	needs         []*pod
	direct        bool   // the Podfile names it, or a pod of the project itself needs it
	own           bool   // the Podfile refers to it by folder
	path          string // that folder or the .podspec file in it, as the Podfile has it
	origin        origin
}

// podProject is what Podfile.lock says about an app.
type podProject struct {
	pods  map[string]*pod // by name, without subspec
	roots []*pod          // see findRoots
	// absent has the needs that CocoaPods lists but did not install, because they are for
	// another platform: "Name -> Need", with subspecs.
	absent []string
}

const (
	runPodInstall = `run "pod install" first`
	yamlSpecial   = "-?:,[]{}#&*!|>'\"%@`" // a YAML text without quotes cannot start with these
)

// podfileNames has the names that CocoaPods looks for, in its order.
var podfileNames = []string{"CocoaPods.podfile.yaml", "CocoaPods.podfile", "Podfile", "Podfile.rb"}

var (
	isPodRoot  = hasFile(podfileNames...)
	podSection = regexp.MustCompile(`^\w[\w -]*$`)
	podItem    = regexp.MustCompile(`^([^\s()]+(?: [^\s()]+)*)(?: \(([^()]+)\))?$`) // name, version or requirements
	podDirect  = regexp.MustCompile(`^([^\s()]+(?: [^\s()]+)*)(?: \(.+\))?$`)       // the brackets can hold an address
)

// podText splits a line of YAML after its first text, which can be in quotes. rest is empty or
// starts with the colon that makes the text a key.
func podText(s string) (text, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	if quote := s[0]; quote == '"' || quote == '\'' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			next := byte(0)
			if i+1 < len(s) {
				next = s[i+1]
			}
			switch {
			case quote == '"' && s[i] == '\\' && next != 0 && strings.IndexByte(`"\#`, next) >= 0, quote == '\'' && s[i] == quote && next == quote:
				i++
			case s[i] == quote:
				rest = s[i+1:]
				return b.String(), rest, rest == "" || rest[0] == ':'
			}
			b.WriteByte(s[i])
		}
		return "", "", false
	}
	if strings.IndexByte(yamlSpecial, s[0]) >= 0 || strings.Contains(s, " #") {
		return "", "", false
	}
	if i := strings.Index(s, ": "); i >= 0 {
		return s[:i], s[i:], true
	}
	if text, found := strings.CutSuffix(s, ":"); found {
		return text, ":", true
	}
	return s, "", true
}

// podNameOK reports whether each part of a name can safely be the name of a folder.
func podNameOK(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == "" || part[0] == '.' || strings.TrimSpace(part) != part || strings.ContainsAny(part, `\:`) ||
			strings.ContainsFunc(part, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return false
		}
	}
	return true
}

func podRootName(name string) string {
	name, _, _ = strings.Cut(name, "/")
	return name
}

// publicPods reports whether a key of SPEC REPOS means the public repository.
func publicPods(repo string) bool {
	switch strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(repo), "/"), ".git") {
	case "trunk", "https://cdn.cocoapods.org", "https://github.com/cocoapods/specs":
		return true
	}
	return false
}

// unixLines returns data as it is without Windows line ends, which Git can add to a file.
func unixLines(data []byte) []byte { return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")) }

// loadPods reads Podfile.lock. CocoaPods writes it in one form. In the lists of pods anything
// else is an error, because a pod that is overlooked would look like one that is gone.
func loadPods(dir string) (*podProject, error) {
	data, err := os.ReadFile(filepath.Join(dir, "Podfile.lock"))
	if errors.Is(err, os.ErrNotExist) {
		// Nothing of CocoaPods is left in an Xcode app: the last pod is gone.
		if projects, workspaces := xcodeFolders(dir); len(projects)+len(workspaces) > 0 && !isPodRoot(dir) && !isDir(filepath.Join(dir, "Pods")) {
			return &podProject{pods: map[string]*pod{}}, nil
		}
		return nil, fmt.Errorf("no Podfile.lock in %s: %s", dir, runPodInstall)
	}
	if err != nil {
		return nil, err
	}
	installed, err := os.ReadFile(filepath.Join(dir, "Pods", "Manifest.lock"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil && !bytes.Equal(unixLines(withoutBOM(installed)), unixLines(withoutBOM(data))) {
		return nil, fmt.Errorf("Pods/Manifest.lock differs from Podfile.lock: %s", runPodInstall)
	}
	p := &podProject{pods: map[string]*pod{}}
	checksum, err := p.parse(string(withoutBOM(data)))
	if err != nil {
		return nil, err
	}
	if err := checkPodfile(dir, checksum); err != nil {
		return nil, err
	}
	p.findRoots()
	return p, nil
}

// checkPodfile compares the Podfile with the checksum that CocoaPods stored for it, the SHA-1 of
// its bytes. Old versions stored none.
func checkPodfile(dir, checksum string) error {
	if checksum == "" {
		return nil
	}
	for _, name := range podfileNames {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, form := range [][]byte{data, unixLines(data)} {
			if sum := sha1.Sum(form); strings.EqualFold(hex.EncodeToString(sum[:]), checksum) {
				return nil
			}
		}
		return fmt.Errorf("%s was changed after Podfile.lock was written: %s", name, runPodInstall)
	}
	return errors.New("Podfile.lock is there, but its Podfile is not: restore the Podfile, or, when CocoaPods has left the app, delete Podfile.lock and Pods too")
}

// parse reads the text of Podfile.lock and returns the checksum of the Podfile.
func (p *podProject) parse(text string) (checksum string, err error) {
	type need struct {
		from *pod
		item string // the pod or subspec that has the need
		name string
		line int
	}
	var (
		needs    []need
		direct   []need
		sections = set{}
		listed   = set{}            // pods and subspecs
		others   = map[string]int{} // pods that another section names, and the line
		repos    = map[string][]string{}
		external = map[string]string{} // pods with a folder

		section, item, key string
		current            *pod
		depth              = -1 // of the first line in the section
		needDepth          = -1
		open               bool // the pod above ends with a colon
		itemLine           int
	)
	lines := strings.Split(text, "\n")
	bad := func(i int) error {
		return fmt.Errorf("Podfile.lock line %d: not in the form that CocoaPods writes", i+1)
	}
	for i := 0; i < len(lines); i++ {
		at := i
		line := strings.TrimRight(lines[i], "\r ")
		text := strings.TrimLeft(line, " ")
		if text == "" || text[0] == '#' || line == "---" && section == "" {
			continue
		}
		indent := len(line) - len(text)
		body, isItem := strings.CutPrefix(text, "- ")
		if indent == 0 && !isItem {
			if open && needDepth < 0 { // a colon without needs
				return "", bad(itemLine)
			}
			name, rest, ok := podText(text)
			if !ok || rest == "" || !podSection.MatchString(name) || sections[name] {
				return "", bad(i)
			}
			value := strings.TrimSpace(rest[1:])
			switch name {
			case "PODS", "DEPENDENCIES", "SPEC REPOS", "EXTERNAL SOURCES", "SPEC CHECKSUMS":
				if value != "" && value != "[]" && value != "{}" {
					return "", bad(i)
				}
			case "PODFILE CHECKSUM":
				if checksum, _, ok = podText(value); !ok {
					return "", bad(i)
				}
			}
			sections.add(name)
			section, key, current, depth, needDepth, open = name, "", nil, -1, -1, false
			continue
		}
		switch section {
		case "":
			return "", bad(i)
		case "PODS", "DEPENDENCIES", "SPEC REPOS", "EXTERNAL SOURCES", "SPEC CHECKSUMS":
		default:
			continue
		}
		if depth < 0 {
			depth = indent
		}
		if indent < depth {
			return "", bad(i)
		}
		switch section {
		case "PODS", "DEPENDENCIES":
			if !isItem {
				return "", bad(i)
			}
			// Old versions broke long lines.
			for strings.Count(body, "(") > strings.Count(body, ")") && i+1 < len(lines) {
				next := strings.TrimRight(lines[i+1], "\r ")
				more := strings.TrimLeft(next, " ")
				if len(next)-len(more) <= indent || strings.HasPrefix(more, "- ") {
					break
				}
				body += " " + more
				i++
			}
			full, rest, ok := podText(strings.TrimLeft(body, " "))
			if !ok || rest != "" && rest != ":" {
				return "", bad(at)
			}
			if section == "DEPENDENCIES" {
				m := podDirect.FindStringSubmatch(full)
				if m == nil || rest != "" || indent != depth {
					return "", bad(at)
				}
				direct = append(direct, need{name: m[1], line: at})
				continue
			}
			m := podItem.FindStringSubmatch(full)
			if m == nil || !podNameOK(m[1]) {
				return "", bad(at)
			}
			if indent > depth {
				if needDepth < 0 {
					needDepth = indent
				}
				if !open || rest != "" || indent != needDepth {
					return "", bad(at)
				}
				needs = append(needs, need{current, item, m[1], at})
				continue
			}
			if m[2] == "" || listed[m[1]] || open && needDepth < 0 {
				return "", bad(at)
			}
			item, itemLine, open, needDepth = m[1], at, rest == ":", -1
			listed.add(item)
			name := podRootName(item)
			if current = p.pods[name]; current == nil {
				current = &pod{name: name, version: m[2]}
				p.pods[name] = current
			}
			if current.version != m[2] {
				return "", fmt.Errorf("Podfile.lock line %d: %s has the versions %s and %s: %s", at+1, name, current.version, m[2], runPodInstall)
			}
			if item != name {
				current.subspecs = append(current.subspecs, item)
			}
		case "SPEC REPOS":
			name, rest, ok := podText(text)
			if isItem {
				name, rest, ok = podText(strings.TrimLeft(body, " "))
				if !ok || rest != "" || key == "" {
					return "", bad(i)
				}
				repos[name] = append(repos[name], key)
				others[name] = i
				continue
			}
			if !ok || rest != ":" || indent != depth {
				return "", bad(i)
			}
			key = name
		case "EXTERNAL SOURCES":
			if indent == depth {
				name, rest, ok := podText(text)
				if !ok || rest != ":" {
					return "", bad(i)
				}
				key, needDepth = name, -1
				others[name] = i
				continue
			}
			if needDepth < 0 {
				needDepth = indent
			}
			if indent > needDepth {
				continue // belongs to the line above
			}
			option, rest, ok := podText(strings.TrimPrefix(text, ":"))
			if !ok || rest == "" || indent < needDepth {
				return "", bad(i)
			}
			if option == "path" {
				external[key], _, _ = podText(strings.TrimSpace(rest[1:]))
			}
		case "SPEC CHECKSUMS":
			name, rest, ok := podText(text)
			if !ok || rest == "" || indent != depth {
				return "", bad(i)
			}
			others[name] = i
		}
	}
	if open && needDepth < 0 {
		return "", bad(itemLine)
	}
	// Without a pod there is no PODS, but then nothing else may name one.
	if !sections["PODS"] && !sections["DEPENDENCIES"] && !sections["PODFILE CHECKSUM"] && !sections["COCOAPODS"] {
		return "", errors.New("Podfile.lock has none of the sections that CocoaPods writes: " + runPodInstall)
	}
	missing := func(name string, line int) error {
		return fmt.Errorf("Podfile.lock line %d: %s is not in PODS: %s", line+1, name, runPodInstall)
	}
	for _, name := range sortedKeys(others) {
		if p.pods[name] == nil {
			return "", missing(name, others[name])
		}
	}
	for _, d := range direct {
		if !listed[d.name] {
			return "", missing(d.name, d.line)
		}
		p.pods[podRootName(d.name)].direct = true
	}
	for name, n := range p.pods {
		n.path, n.own = external[name]
		n.origin = podOrigin(repos[name], n.own)
	}
	for _, d := range needs {
		// CocoaPods lists the needs for all platforms, but installs those for the platform of the
		// app. What is installed is in the other sections too, which are checked above.
		if !listed[d.name] {
			p.absent = append(p.absent, d.item+" -> "+d.name)
			continue
		}
		q := p.pods[podRootName(d.name)]
		if q == d.from {
			continue
		}
		q.direct = q.direct || d.from.own
		if !slices.Contains(d.from.needs, q) {
			d.from.needs = append(d.from.needs, q)
		}
	}
	return checksum, nil
}

// podOrigin says where a pod comes from, given the spec repositories that have it. A pod from an
// address of its own is in none.
func podOrigin(repos []string, own bool) origin {
	if own {
		return private
	}
	if len(repos) == 0 {
		return unknownOrigin
	}
	for _, r := range repos {
		if !publicPods(r) {
			return private
		}
	}
	return public
}

// findRoots sets the pods that the app asks for: those that the Podfile names, and those that
// nothing else explains, so that a need that is missing in the file cannot hide a pod.
func (p *podProject) findRoots() {
	needed := map[*pod]bool{}
	for _, n := range p.pods {
		for _, q := range n.needs {
			needed[q] = true
		}
	}
	for _, name := range sortedKeys(p.pods) {
		if n := p.pods[name]; n.direct || !needed[n] {
			p.roots = append(p.roots, n)
		}
	}
	for _, name := range sortedKeys(p.pods) { // left over are circles
		if n := p.pods[name]; !reachPods(p.roots, func(*pod) bool { return false })[n] {
			p.roots = append(p.roots, n)
		}
	}
}

// reachPods returns everything that start leads to. It does not enter pods for which closed is
// true.
func reachPods(start []*pod, closed func(*pod) bool) map[*pod]bool {
	seen := map[*pod]bool{}
	for queue := slices.Clone(start); len(queue) > 0; queue = queue[1:] {
		if n := queue[0]; !seen[n] && !closed(n) {
			seen[n] = true
			queue = append(queue, n.needs...)
		}
	}
	return seen
}

// guardPods is the dependency guard for CocoaPods.
func guardPods(dir, _ string, kept []Kept) (unlisted, keptUnused []string, err error) {
	p, err := loadPods(dir)
	if err != nil {
		return nil, nil, err
	}
	allowed, unused, reached := set{}, set{}, set{}
	for _, k := range kept {
		allowed.add(k.Module)
		if p.pods[k.Module] == nil {
			unused.add(k.Module)
		}
	}
	for n := range reachPods(p.roots, func(n *pod) bool { return allowed[n.name] }) {
		if !n.own {
			reached.add(n.name)
		}
	}
	return reached.sorted(), unused.sorted(), nil
}

// originPods goes by Podfile.lock.
func originPods(dir, _ string) (func(module string) origin, error) {
	p, err := loadPods(dir)
	if err != nil {
		return nil, err
	}
	return func(module string) origin {
		if n := p.pods[module]; n != nil {
			return n.origin
		}
		return unknownOrigin
	}, nil
}
