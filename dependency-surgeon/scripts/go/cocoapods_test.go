package main

import (
	"bytes"
	"crypto/sha1"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// podDir makes an app with an empty Podfile and the given Podfile.lock.
func podDir(t *testing.T, lock string) string {
	t.Helper()
	dir := projectDir(t, "Podfile")
	write(t, lock, dir, "Podfile.lock")
	return dir
}

func podsOf(t *testing.T, lock string) *podProject {
	t.Helper()
	p, err := loadPods(podDir(t, lock))
	if err != nil {
		t.Fatalf("%v in\n%s", err, lock)
	}
	return p
}

// podLines returns a line per pod: name, version, subspecs in brackets, and the needs.
func podLines(p *podProject) []string {
	lines := []string{}
	for _, name := range sortedKeys(p.pods) {
		n := p.pods[name]
		line := name + " " + n.version
		if len(n.subspecs) > 0 {
			line += " [" + strings.Join(n.subspecs, " ") + "]"
		}
		for _, q := range n.needs {
			line += " > " + q.name
		}
		lines = append(lines, line)
	}
	return lines
}

func podRoots(p *podProject) []string {
	names := set{}
	for _, n := range p.roots {
		names.add(n.name)
	}
	return names.sorted()
}

func podError(t *testing.T, dir string, wants ...string) {
	t.Helper()
	stdout, stderr := surgeon(t, 2, "check", "--ecosystem", "cocoapods", "--offline", "--dir", dir,
		"--manifest", manifestFile(t, `{"version": 1, "kept": [], "entries": []}`))
	equal(t, "output", stdout, "")
	for _, w := range wants {
		contains(t, stderr, w)
	}
}

func TestPodEcosystem(t *testing.T) {
	for _, file := range []string{"Podfile", "Podfile.rb", "CocoaPods.podfile", "CocoaPods.podfile.yaml"} {
		e, err := findEcosystem("", projectDir(t, file))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, file, e.name, "cocoapods")
	}
}

const podForms = `PODS:
  - Alamofire (5.12.2)
  - Kit/Color (2.0.0):
    - Kit/Text
    - "UIImage+Blur"
  - Kit/Text (2.0.0):
    - Alamofire (< 6, >= 5.0)
  - Moya (15.0.0):
    - Moya/Core (= 15.0.0)
  - Moya/Core (15.0.0):
    - Alamofire (~> 5.0)
    - Alamofire (~> 5.1)
    - 'Off'
  - "NSObject+Rx (4.2.0)":
    - Moya
  - Off (1.0.0)
  - 'UIImage+Blur (0.0.4)'

DEPENDENCIES:
  - Kit/Color
  - Moya (< 16, >= 14.0)
  - "NSObject+Rx (from ` + "`https://example.com/a (b).git`, branch `main`" + `)"

SPEC REPOS:
  trunk:
    - Alamofire
    - "UIImage+Blur"

SPEC CHECKSUMS:
  Kit: c5f37d8f438dc1d7fd3ff767f2f80fd01ca381d7
  'Off': c5f37d8f438dc1d7fd3ff767f2f80fd01ca381d7
  "UIImage+Blur": ad2f7195c6947ea3117c7d202f75a51958d5061a

COCOAPODS: 1.17.0
`

func TestPodLockForms(t *testing.T) {
	want := []string{
		"Alamofire 5.12.2",
		"Kit 2.0.0 [Kit/Color Kit/Text] > UIImage+Blur > Alamofire",
		"Moya 15.0.0 [Moya/Core] > Alamofire > Off",
		"NSObject+Rx 4.2.0 > Moya",
		"Off 1.0.0",
		"UIImage+Blur 0.0.4",
	}
	for name, lock := range map[string]string{
		"as written": podForms,
		"Windows":    "\ufeff" + strings.ReplaceAll(podForms, "\n", "\r\n"),
		// CocoaPods 0.16 did not indent the list of pods.
		"not indented": strings.ReplaceAll(strings.ReplaceAll(podForms, "\n  - ", "\n- "), "\n    - ", "\n  - "),
		"remark":       "---\n# a remark\n" + podForms,
	} {
		p := podsOf(t, lock)
		equal(t, name, podLines(p), want)
		equal(t, name+": roots", podRoots(p), []string{"Kit", "Moya", "NSObject+Rx"})
		equal(t, name+": direct", []bool{p.pods["Kit"].direct, p.pods["Alamofire"].direct}, []bool{true, false})
	}
}

// Old versions broke long lines, and wrote names with a "+" without quotes.
func TestPodOldForms(t *testing.T) {
	p := podsOf(t, "PODS:\n  - Artsy+Fonts (HEAD based on 1.0.0):\n    - B (= HEAD based on 2.0)\n  - B (HEAD based on 2.0)\n  - C (1.5pre)\n\nDEPENDENCIES:\n"+
		"  - Artsy+Fonts (HEAD)\n  - C (from `https://example.com/c.git`, commit\n    `8ff182c2`)\n\nEXTERNAL SOURCES:\n  C:\n    :commit: 8ff182c2\n    :git: https://example.com/c.git\n\nCOCOAPODS: 0.33.1\n")
	equal(t, "pods", podLines(p), []string{"Artsy+Fonts HEAD based on 1.0.0 > B", "B HEAD based on 2.0", "C 1.5pre"})
	equal(t, "roots", podRoots(p), []string{"Artsy+Fonts", "C"})
	equal(t, "origin", p.pods["B"].origin, unknownOrigin)
}

// The form of the file counts, not the version in it, and new sections are not in the way.
func TestPodFutureVersion(t *testing.T) {
	for _, last := range []string{"COCOAPODS: 99.0.0.beta.1\n", "COCOAPODS: next\n", ""} {
		lock := strings.Replace(podForms, "COCOAPODS: 1.17.0\n", "NEW SECTION:\n    - {a: [b]}\n  c:\n  - d\n- e\n\nNEW KEY: \"x\"\n\n"+last, 1)
		equal(t, last, podLines(podsOf(t, lock)), podLines(podsOf(t, podForms)))
	}
	equal(t, "no pods", podLines(podsOf(t, "COCOAPODS: 99.0.0\n")), []string{})
	equal(t, "empty list", podLines(podsOf(t, "PODS: []\n\nDEPENDENCIES: []\n")), []string{})
}

func TestPodUnknownForms(t *testing.T) {
	for lock, want := range map[string]string{
		"":                                                  "none of the sections",
		"NEW: 1\n":                                          "none of the sections",
		"  - A (1.0)\n":                                     "line 1:",
		"PODS:\n<<<<<<< HEAD\n  - A (1.0)\n":                "line 2:",
		"PODS:\n  A (1.0)\n":                                "line 2:",
		"PODS:\nA (1.0):\n":                                 "line 2:",
		"PODS:\n\tB:\n":                                     "line 2:",
		"PODS:\n  - A\n":                                    "line 2:",
		"PODS:\n  - A (1.0) # x\n":                          "line 2:",
		"PODS:\n  - {A (1.0): [B]}\n":                       "line 2:",
		"PODS:\n  - A (1.0): [B]\n":                         "line 2:",
		"PODS:\n  - A (1.0): (B)\n":                         "line 2:",
		"PODS:\n  - \"A (1.0)\n":                            "line 2:",
		"PODS:\n  - \"A (1.0)\" x\n":                        "line 2:",
		"PODS:\n  - A (1.0\n":                               "line 2:",
		"PODS:\n  - A (1.0):\n":                             "line 2:",
		"PODS:\n  - A (1.0):\n\nCOCOAPODS: 1.0\n":           "line 2:",
		"PODS:\n  - A (1.0):\n  - B (1.0)\n":                "line 3:",
		"PODS:\n  - A (1.0)\n    - B\n  - B (1.0)\n":        "line 3:",
		"PODS:\n  - A (1.0)\n  - A (1.0)\n":                 "line 3:",
		"PODS:\n  - A/X (1.0)\n  - A/Y (1.1)\n":             "line 3: A has the versions 1.0 and 1.1",
		"PODS:\n  - A (1.0):\n    - B:\n":                   "line 3:",
		"PODS:\n  - A (1.0):\n    - B\n      - C\n":         "line 4:",
		"PODS:\n  - A (1.0):\n    - B\n   - C\n":            "line 4:",
		"PODS:\n    - A (1.0)\n  - B (1.0)\n":               "line 3:",
		"PODS:\n  - A (1.0)\nPODS:\n  - B (1.0)\n":          "line 3:",
		"PODS: {A: 1}\n":                                    "line 1:",
		"DEPENDENCIES:\n  A\n":                              "line 2:",
		"PODS:\n  - A (1.0)\nDEPENDENCIES:\n  - A:\n":       "line 4:",
		"PODS:\n  - A (1.0) (2.0)\n":                        "line 2:",
		"PODS:\n  - A (1.0):\n    - B # x\n":                "line 3:",
		"PODS:\n  - A (1.0):\n    - *b\n":                   "line 3:",
		"PODS:\n  - A (1.0):\n    - [B]\n":                  "line 3:",
		"PODS:\n  - A (1.0):\n    - B: C\n":                 "line 3:",
		"DEPENDENCIES:\n  - A (\n":                          "line 2:",
		"DEPENDENCIES:\n  - A\n    - B\n":                   "line 3:",
		"DEPENDENCIES:\n  - A\n":                            "line 2: A is not in PODS",
		"PODS:\n  - A (1.0)\nDEPENDENCIES:\n  - A/X\n":      "line 4: A/X is not in PODS",
		"PODS:\n  - A (1.0)\nSPEC CHECKSUMS:\n  B: 12\n":    "line 4: B is not in PODS",
		"PODS:\n  - A (1.0)\nSPEC REPOS:\n  x:\n    - B\n":  "line 5: B is not in PODS",
		"PODS:\n  - A (1.0)\nEXTERNAL SOURCES:\n  B:\n":     "line 4: B is not in PODS",
		"SPEC REPOS:\n  - A\n":                              "line 2:",
		"SPEC REPOS:\n  trunk: A\n":                         "line 2:",
		"EXTERNAL SOURCES:\n  A: {path: x}\n":               "line 2:",
		"EXTERNAL SOURCES:\n  A:\n    path\n":               "line 3:",
		"EXTERNAL SOURCES:\n  A:\n    :tag: 1\n   :path: x": "line 4:",
		"SPEC CHECKSUMS:\n  A\n":                            "line 2:",
	} {
		if _, err := loadPods(podDir(t, lock)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v does not mention %q", lock, err, want)
		}
	}
}

// Names become the names of folders.
func TestPodUnsafeNames(t *testing.T) {
	for _, name := range []string{
		"/etc", "//etc", "..", "../A", "A/..", "A/../B", "A//B", "A/", ".", "./A", ".git", `..\A`, `A\B`, `\\host\A`, `C:\A`, "C:A", "C:/A", "A/ B", "A\tB", "A\x01B",
	} {
		quoted := func(rest string) string { return "'" + name + rest + "'" }
		for lock, line := range map[string]string{
			"PODS:\n  - " + quoted(" (1.0)") + "\n":                                       "line 2:",
			"PODS:\n  - A (1.0):\n    - " + quoted("") + "\n":                             "line 3:",
			"PODS:\n  - A (1.0)\n\nDEPENDENCIES:\n  - " + quoted(" (from `../A`)") + "\n": "line 5:",
		} {
			if _, err := loadPods(podDir(t, lock)); err == nil || !strings.Contains(err.Error(), line) {
				t.Errorf("%q: error %v does not mention %q", lock, err, line)
			}
		}
	}
	equal(t, "subspec of a subspec", podLines(podsOf(t, "PODS:\n  - A-b_c.d+e/F/G (1.0)\n")), []string{"A-b_c.d+e 1.0 [A-b_c.d+e/F/G]"})
}

// CocoaPods lists the needs of a pod for all platforms, also those it did not install.
func TestPodNeedOfOtherPlatform(t *testing.T) {
	lock := "PODS:\n  - A (1.0):\n    - A/UIKit (= 1.0)\n    - B\n    - C/Sub (~> 1.0)\n  - B (1.0)\n\nDEPENDENCIES:\n  - A\n\nSPEC CHECKSUMS:\n  A: 12\n  B: 34\n"
	p := podsOf(t, lock)
	equal(t, "pods", podLines(p), []string{"A 1.0 > B", "B 1.0"})
	equal(t, "absent", p.absent, []string{"A -> A/UIKit", "A -> C/Sub"})
	// Another section says that it is installed: a line was lost.
	podError(t, podDir(t, lock+"  C: 56\n"), "line 14: C is not in PODS", "pod install")
}

// A pod that nothing explains is still found.
func TestPodUnexplained(t *testing.T) {
	dir := podDir(t, "PODS:\n  - A (1.0)\n  - B (1.0)\n  - C (1.0):\n    - D\n  - D (1.0):\n    - C\n\nDEPENDENCIES:\n  - A\n")
	equal(t, "nothing kept", guardOf(t, 1, "cocoapods", dir).Unlisted, []string{"A", "B", "C", "D"})
	equal(t, "roots", podRoots(podsOf(t, "PODS:\n  - A (1.0)\n  - B (1.0)\n  - C (1.0):\n    - B\n\nDEPENDENCIES:\n  - A\n")), []string{"A", "C"})
	equal(t, "A kept", guardOf(t, 1, "cocoapods", dir, "A").Unlisted, []string{"B", "C", "D"})
}

func TestPodPathIsOurs(t *testing.T) {
	lock := "PODS:\n  - Flutter (1.0.0)\n  - Local (0.1.0)\n\nDEPENDENCIES:\n  - Flutter (from `Flutter`)\n  - Local/Sub (from `../`)\n\nEXTERNAL SOURCES:\n  Flutter:\n    :path: Flutter\n  Local:\n    :path: \"../\"\n"
	lock = strings.Replace(lock, "- Local (0.1.0)", "- Local/Sub (0.1.0)", 1)
	equal(t, "only folders", guardOf(t, 0, "cocoapods", podDir(t, lock)).Unlisted, []string{})

	lock = strings.Replace(lock, "Local/Sub (0.1.0)\n", "Local/Sub (0.1.0):\n    - Far\n  - Far (1.0):\n    - Deep\n  - Deep (1.0)\n", 1)
	dir := podDir(t, lock)
	equal(t, "needs of ours", guardOf(t, 1, "cocoapods", dir).Unlisted, []string{"Deep", "Far"})
	equal(t, "ours cannot be kept", guardOf(t, 1, "cocoapods", dir, "Local").Unlisted, []string{"Deep", "Far"})
	equal(t, "Far kept", guardOf(t, 0, "cocoapods", dir, "Far").Unlisted, []string{})
	p := podsOf(t, lock)
	equal(t, "direct", []bool{p.pods["Far"].direct, p.pods["Deep"].direct}, []bool{true, false})
}

func TestPodGuard(t *testing.T) {
	dir := fixture(t, "cocoapods/app-transitive/app")
	equal(t, "nothing kept", guardOf(t, 1, "cocoapods", dir).Unlisted, []string{"ExampleBaseLib", "ExampleTopLib"})
	equal(t, "ExampleTopLib kept", guardOf(t, 0, "cocoapods", dir, "ExampleTopLib").Unlisted, []string{})
	equal(t, "ExampleBaseLib kept", guardOf(t, 1, "cocoapods", dir, "ExampleBaseLib").Unlisted, []string{"ExampleTopLib"})
	equal(t, "Ghost kept", guardOf(t, 1, "cocoapods", dir, "Ghost").KeptUnused, []string{"Ghost"})
	equal(t, "subspecs", guardOf(t, 1, "cocoapods", fixture(t, "cocoapods/app-subspec/app")).Unlisted, []string{"Example-Kit"})
}

func TestPodFixtures(t *testing.T) {
	locks, err := filepath.Glob(fixture(t, "cocoapods/*/app/Podfile.lock"))
	if err != nil || len(locks) < 9 {
		t.Fatalf("found %d lock files: %v", len(locks), err)
	}
	for _, lock := range locks {
		if _, err := loadPods(filepath.Dir(lock)); err != nil {
			t.Errorf("%s: %v", lock, err)
		}
	}
}

func TestPodOrigin(t *testing.T) {
	lock := "PODS:\n"
	for _, name := range []string{"Both", "Cdn", "Corp", "Git", "Local", "New", "Old", "Plain", "Spec", "Trick", "Trunk"} {
		lock += "  - " + name + " (1.0)\n"
	}
	lock += `
SPEC REPOS:
  "https://cdn.cocoapods.org/":
    - Cdn
  https://github.com/cocoapods/specs.git:
    - Old
  https://github.com/CocoaPods/Specs:
    - New
  https://github.com/CocoaPods/Specs.git.corp.example:
    - Trick
  https://github.com/corp/Specs.git:
    - Both
    - Corp/Sub
    - Corp
  trunk:
    - Both
    - Trunk

EXTERNAL SOURCES:
  Git:
    :git: https://github.com/CocoaPods/Specs.git
    :tag: 1.0
  Local:
    :path: Local/Local.podspec
  Spec:
    :podspec: https://example.com/Spec.podspec
`
	lock = strings.Replace(lock, "    - Corp/Sub\n", "", 1)
	originOf, err := originPods(podDir(t, lock), "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]origin{
		"Cdn": public, "Old": public, "New": public, "Trunk": public, "Trick": private, "Corp": private, "Both": private,
		"Local": private, "Git": unknownOrigin, "Spec": unknownOrigin, "Plain": unknownOrigin, "Gone": unknownOrigin,
	} {
		equal(t, name, originOf(name), want)
	}
}

func TestPodStaleManifest(t *testing.T) {
	lock := "PODS:\n  - A (1.0)\n"
	dir := podDir(t, lock)
	write(t, strings.ReplaceAll(lock, "\n", "\r\n"), dir, "Pods", "Manifest.lock")
	equal(t, "same but for line ends", guardOf(t, 1, "cocoapods", dir).Unlisted, []string{"A"})
	write(t, "PODS:\n  - A (1.1)\n", dir, "Pods", "Manifest.lock")
	podError(t, dir, "Manifest.lock", "pod install")
}

func TestPodStalePodfile(t *testing.T) {
	podfile := "pod 'A' # \u00e9\n"
	dir := podDir(t, fmt.Sprintf("PODFILE CHECKSUM: %x\n", sha1.Sum([]byte(podfile))))
	for _, same := range []string{podfile, strings.ReplaceAll(podfile, "\n", "\r\n")} {
		write(t, same, dir, "Podfile")
		guardOf(t, 0, "cocoapods", dir)
	}
	write(t, podfile+"\n", dir, "Podfile")
	podError(t, dir, "Podfile was changed", "pod install")
	// CocoaPods prefers this name, so the other file does not count.
	write(t, podfile, dir, "CocoaPods.podfile")
	guardOf(t, 0, "cocoapods", dir)

	remove(t, dir, "CocoaPods.podfile")
	write(t, "PODS:\n  - A (1.0)\n", dir, "Podfile.lock")
	guardOf(t, 1, "cocoapods", dir) // an old file, without a checksum

	windows := "pod 'A'\r\n"
	write(t, windows, dir, "Podfile")
	write(t, fmt.Sprintf("PODFILE CHECKSUM: '%X'\n", sha1.Sum([]byte(windows))), dir, "Podfile.lock")
	guardOf(t, 0, "cocoapods", dir)
}

func TestPodNoLock(t *testing.T) {
	podError(t, projectDir(t, "Podfile"), "no Podfile.lock", "pod install")
}

func TestPodNoAdvisoryDatabase(t *testing.T) {
	seen := osvServer(t)
	manifest := filepath.Join(fixture(t, "cocoapods/app-fixed/app"), "ThirdParty", "manifest.json")
	if _, err := os.Stat(manifest); err != nil {
		t.Fatal(err)
	}
	res, _ := check(t, 0, "--ecosystem", "cocoapods", "--manifest", manifest)
	equal(t, "entries", len(res.Entries), 1)
	equal(t, "skipped", res.Entries[0].Skipped, "no advisory database")
	equal(t, "requests", len(*seen), 0)
}

// After the last pod the developer can delete the Podfile and what belongs to it. Without a sign
// of an app, or with something left of CocoaPods, that is still an error.
func TestPodCheckWithoutPodfile(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		want  int
	}{
		"all gone":          {[]string{"App.xcodeproj/project.pbxproj"}, 0},
		"workspace":         {[]string{"App.xcworkspace/contents.xcworkspacedata"}, 0},
		"no Xcode project":  {nil, 2},
		"Pods is left":      {[]string{"App.xcodeproj/project.pbxproj", "Pods/A/a.m"}, 2},
		"Podfile is left":   {[]string{"App.xcodeproj/project.pbxproj", "Podfile"}, 2},
		"lock file is left": {[]string{"App.xcodeproj/project.pbxproj", "Podfile.lock"}, 2},
	} {
		dir := t.TempDir()
		write(t, `{"version": 1, "kept": [], "entries": []}`, dir, "ThirdParty", "manifest.json")
		for _, file := range c.files {
			text := ""
			if file == "Podfile.lock" {
				text = "PODFILE CHECKSUM: da39a3ee5e6b4b0d3255bfef95601890afd80709\n\nCOCOAPODS: 1.17.0\n"
			}
			write(t, text, dir, file)
		}
		var out, errs bytes.Buffer
		if got := run([]string{"check", "--offline", "--ecosystem", "cocoapods", "--dir", dir}, &out, &errs); got != c.want {
			t.Errorf("%s: exit %d, want %d: %s", name, got, c.want, &errs)
		}
	}
}
