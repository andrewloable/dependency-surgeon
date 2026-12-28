package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// measure fills in the size, the flags and the license of d. byImport says that only the
// project's own imports lead to the package.
func (n *pubNode) measure(d *Dependency, byImport bool) (err error) {
	if !isDir(n.dir) {
		d.Flags = []string{"not_restored"}
		d.License, err = findLicense("")
		return err
	}
	files := map[string][]byte{} // by the path behind "package:name/"
	if lib := filepath.Join(n.dir, "lib"); isDir(lib) {
		err := walkDart(lib, func(rel string, src []byte) { files[rel] = src })
		if err != nil {
			return err
		}
	}
	for _, src := range files {
		d.LinesTotal += countLines(src)
	}
	var reached map[string][]byte
	if d.Used {
		reached = files
		if byImport {
			reached = n.reachable(files, d.Packages)
		}
	}
	flags, err := n.flags()
	if err != nil {
		return err
	}
	flags.add(dartFlags(reached)...)
	headers := set{}
	for _, src := range reached {
		d.LinesImported += countLines(src)
		if id := headerSPDX(src); id != "" {
			headers.add(id)
		}
	}
	if d.License, err = findLicense(n.dir); err != nil {
		return err
	}
	d.Flags, d.License.HeaderSPDX = flags.sorted(), headers.sorted()
	return nil
}

// reachable returns the files that the given addresses lead to, and all of them when it cannot
// follow one.
func (n *pubNode) reachable(files map[string][]byte, uris []string) map[string][]byte {
	var queue []string
	for _, uri := range uris {
		_, file := dartPackageOf(uri)
		queue = append(queue, path.Clean(file))
	}
	reached := map[string][]byte{}
	for ; len(queue) > 0; queue = queue[1:] {
		file := queue[0]
		src, ok := files[file]
		if !ok {
			return files
		}
		if _, done := reached[file]; done {
			continue
		}
		reached[file] = src
		for _, imp := range dartImports(src) {
			name, inPackage := dartPackageOf(imp.uri)
			switch {
			case name == n.name:
				queue = append(queue, path.Clean(inPackage))
			case name == "" && !strings.HasPrefix(imp.uri, "dart:"):
				queue = append(queue, path.Join(path.Dir(file), imp.uri))
			}
		}
	}
	return reached
}

var (
	pubFlutter = regexp.MustCompile(`(?m)^flutter:[ \t]*(?:#.*)?\n((?:[ \t]+.*\n|[ \t]*\n|#.*\n)*)`)
	pubPlugin  = regexp.MustCompile(`(?m)^[ \t]+plugin:`)
	pubAssets  = regexp.MustCompile(`(?m)^[ \t]+(?:assets|fonts):`)
	nativeFile = regexp.MustCompile(`(?i)\.(?:c|cc|cpp|cxx|h|hpp|m|mm|java|kt|kts|swift|rs|go|so|a|dll|dylib|lib|jar|aar)$`)
)

// flags returns the risk flags that do not depend on the Dart source.
func (n *pubNode) flags() (set, error) {
	flags := set{}
	spec, err := os.ReadFile(filepath.Join(n.dir, "pubspec.yaml"))
	if err != nil {
		return nil, err
	}
	spec = append(bytes.ReplaceAll(withoutBOM(spec), []byte("\r\n"), []byte("\n")), '\n')
	if m := pubFlutter.FindSubmatch(spec); m != nil {
		if pubPlugin.Match(m[1]) {
			flags.add("plugin")
		}
		if pubAssets.Match(m[1]) {
			flags.add("assets")
		}
	}
	if _, err := os.Stat(filepath.Join(n.dir, "build.yaml")); err == nil {
		flags.add("builder")
	}
	for _, folder := range []string{"hook", "android", "ios", "macos", "darwin", "linux", "windows", "src"} {
		err := filepath.WalkDir(filepath.Join(n.dir, folder), func(file string, e fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case e.IsDir():
			case folder == "hook" && strings.HasSuffix(file, ".dart"):
				flags.add("build_hook")
			case folder != "hook" && nativeFile.MatchString(file):
				flags.add("native")
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return flags, nil
}

var (
	dartIOFlags = map[string]*regexp.Regexp{
		"net":  regexp.MustCompile(`\b(?:HttpClient|HttpServer|(?:Raw)?(?:Secure)?(?:Server)?Socket|WebSocket|RawDatagramSocket|InternetAddress)\b`),
		"exec": regexp.MustCompile(`\bProcess\b`),
		"fs":   regexp.MustCompile(`\b(?:File|Directory|Link|RandomAccessFile|FileSystemEntity)\b`),
		"env":  regexp.MustCompile(`\bPlatform\s*\.\s*environment\b`),
	}
	dartSpawn       = regexp.MustCompile(`\bIsolate\s*\.\s*spawnUri\b`)
	dartConditional = regexp.MustCompile(`(?m)(?:^|;)\s*(?:import|export)\s*r?['"][^;]*\bif\s*\(`)
)

// dartFlags returns the risk flags of source files that belong together. A part file uses the
// imports of another file, so what one of them imports counts for all.
func dartFlags(files map[string][]byte) []string {
	flags := set{}
	io := false
	for name, src := range files {
		if dartGenerated.MatchString(name) {
			flags.add("generated")
		}
		for _, imp := range dartImports(src) {
			switch imp.uri {
			case "dart:io":
				io = true
			case "dart:ffi":
				flags.add("ffi")
			case "dart:mirrors":
				flags.add("mirrors")
			}
		}
	}
	for _, src := range files {
		text := blankDart(src, true)
		for flag, re := range dartIOFlags {
			if io && re.Match(text) {
				flags.add(flag)
			}
		}
		if dartSpawn.Match(text) {
			flags.add("exec")
		}
		if dartConditional.Match(text) {
			flags.add("conditional_import")
		}
	}
	return flags.sorted()
}
