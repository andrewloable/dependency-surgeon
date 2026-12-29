package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// check runs "surgeon check", expects the exit code and returns the result and JSON text.
func check(t *testing.T, wantCode int, args ...string) (*CheckResult, string) {
	t.Helper()
	text, _ := surgeon(t, wantCode, append([]string{"check"}, args...)...)
	res := new(CheckResult)
	if err := json.Unmarshal([]byte(text), res); err != nil {
		t.Fatal(err)
	}
	return res, text
}

// parselibManifest returns the manifest of app-fixed with one replacement made in it.
func parselibManifest(t *testing.T, old, new string) string {
	t.Helper()
	data, err := os.ReadFile(fixture(t, "app-fixed/app/internal/thirdparty/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("the manifest does not contain %q", old)
	}
	return manifestFile(t, strings.Replace(string(data), old, new, 1))
}

// statuses returns the status of each advisory of the only entry, by advisory id.
func statuses(t *testing.T, res *CheckResult) map[string]string {
	t.Helper()
	if len(res.Entries) != 1 || res.Entries[0].Advisories == nil {
		t.Fatalf("want one entry with advisories, got %+v", res.Entries)
	}
	got := map[string]string{}
	for _, a := range *res.Entries[0].Advisories {
		got[a.ID] = a.Status
	}
	return got
}

func TestCheckAppFixed(t *testing.T) {
	res, _ := check(t, 1, "--manifest", fixture(t, "app-fixed/app/internal/thirdparty/manifest.json"),
		"--osv-dir", fixture(t, "app-fixed/osv"))
	equal(t, "affected", res.Affected, 1)
	equal(t, "statuses", statuses(t, res), map[string]string{"GO-9999-0001": "affected", "GO-9999-0002": "not_affected"})
}

func TestCheckFixedLocally(t *testing.T) { checkFixedLocally(t, "GO-9999-0001") }

func TestCheckFixedLocallyByAlias(t *testing.T) { checkFixedLocally(t, "GHSA-0000-0000-0001") }

func checkFixedLocally(t *testing.T, id string) {
	t.Helper()
	manifest := parselibManifest(t, `"applied_fixes": []`,
		`"applied_fixes": [{"advisory": "`+id+`", "from_version": "v1.0.1", "date": "2026-12-28"}]`)
	res, _ := check(t, 0, "--manifest", manifest, "--dir", fixture(t, "app-fixed/app"), "--osv-dir", fixture(t, "app-fixed/osv"))
	equal(t, "affected", res.Affected, 0)
	equal(t, "statuses", statuses(t, res), map[string]string{"GO-9999-0001": "fixed_locally", "GO-9999-0002": "not_affected"})
}

func TestCheckReimplemented(t *testing.T) {
	manifest := manifestFile(t, `{"version": 1, "entries": [{"ecosystem": "go", "module": "example.com/parselib",
		"version": "v1.0.0", "mode": "reimplemented", "path": "size.go", "packages": []}]}`)
	res, _ := check(t, 0, "--manifest", manifest, "--dir", fixture(t, "app-fixed/app"), "--osv-dir", fixture(t, "app-fixed/osv"))
	equal(t, "check_by_hand", res.CheckByHand, 2)
	equal(t, "statuses", statuses(t, res), map[string]string{"GO-9999-0001": "check_by_hand", "GO-9999-0002": "check_by_hand"})
}

func TestCheckWholePackageAdvisory(t *testing.T) {
	osvDir := t.TempDir()
	write(t, `{"vulns": [{"id": "GO-9999-0004", "affected": [{"package": {"name": "example.com/parselib"},
		"ecosystem_specific": {"imports": [{"path": "example.com/parselib"}]}}]}]}`,
		osvDir, "example.com_parselib@v1.0.0.json")
	res, _ := check(t, 1, "--manifest", parselibManifest(t, "", ""), "--dir", fixture(t, "app-fixed/app"), "--osv-dir", osvDir)
	equal(t, "statuses", statuses(t, res), map[string]string{"GO-9999-0004": "affected"})
}

func TestCheckNoAdvisories(t *testing.T) {
	_, text := check(t, 0, "--manifest", parselibManifest(t, "", ""), "--dir", fixture(t, "app-fixed/app"), "--osv-dir", t.TempDir())
	contains(t, text, `"advisories": []`)
}

func TestCheckOtherEcosystemSkipped(t *testing.T) {
	manifest := parselibManifest(t, `"entries": [`, `"entries": [{"ecosystem": "npm", "module": "left",
		"version": "1.0.0", "mode": "reimplemented", "path": "left.js"},`)
	res, _ := check(t, 1, "--manifest", manifest, "--dir", fixture(t, "app-fixed/app"), "--osv-dir", fixture(t, "app-fixed/osv"))
	equal(t, "skipped", res.Entries[0].Skipped, "other ecosystem")
	equal(t, "has advisories", res.Entries[0].Advisories == nil, true)
	res.Entries = res.Entries[1:]
	equal(t, "statuses", statuses(t, res), map[string]string{"GO-9999-0001": "affected", "GO-9999-0002": "not_affected"})
}

func TestNoAdvisoryDatabase(t *testing.T) {
	seen := osvServer(t, "{}")
	eco := &ecosystem{name: "none", origin: func(_, _ string) (func(string) origin, error) {
		return func(string) origin { return public }, nil
	}}
	m := &Manifest{Entries: []Entry{{Ecosystem: "none", Module: "a", Version: "1", Mode: "reimplemented", Origin: public}}}
	originOf, _ := eco.origin("", "")
	var errOut bytes.Buffer
	res, err := checkEntries(m, eco, originOf, "", false, &errOut)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "skipped", res.Entries[0].Skipped, "no advisory database")
	equal(t, "has advisories", res.Entries[0].Advisories != nil, false)

	d := &Dependency{Module: "a", Version: "1", Used: true}
	equal(t, "scan error", addAdvisories(eco, "", "", "", &ScanResult{Dependencies: []*Dependency{d}}, &errOut), nil)
	equal(t, "advisories were looked up", d.Advisories != nil, false)
	equal(t, "requests", len(*seen), 0)
	equal(t, "warnings", errOut.String(), "")
}

func TestCheckDefaultManifest(t *testing.T) {
	res, _ := check(t, 1, "--dir", fixture(t, "app-fixed/app"), "--osv-dir", fixture(t, "app-fixed/osv"))
	equal(t, "affected", res.Affected, 1)
}

func TestCheckPrivateModule(t *testing.T) {
	t.Setenv("GOPRIVATE", "example.com/parselib")
	seen := osvServer(t, "{}")
	res, _ := check(t, 0, "--manifest", parselibManifest(t, "", ""), "--dir", fixture(t, "app-fixed/app"))
	equal(t, "skipped", res.Entries[0].Skipped, "private module")
	equal(t, "requests", len(*seen), 0)
}

func TestCheckMissingManifest(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nothing.json")
	_, errOut := surgeon(t, 2, "check", "--manifest", file)
	contains(t, errOut, "nothing.json")
}

func TestCheckNetworkFailure(t *testing.T) {
	t.Setenv("GOPRIVATE", "")
	osvServer(t)
	surgeon(t, 2, "check", "--manifest", parselibManifest(t, "", ""), "--dir", fixture(t, "app-fixed/app"))
}

func TestCheckOffline(t *testing.T) {
	// A lookup would fail: the proxy does not exist.
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	args := []string{"--manifest", parselibManifest(t, "", ""), "--dir", fixture(t, "app-fixed/app"), "--offline"}
	res, text := check(t, 0, args...)
	equal(t, "skipped", res.Entries[0].Skipped, "offline")
	equal(t, "has advisories", strings.Contains(text, `"advisories"`), false)
	surgeon(t, 2, append([]string{"check", "--osv-dir", t.TempDir()}, args...)...)
}

func TestCheckOriginNotRecorded(t *testing.T) {
	seen := osvServer(t, "{}")
	for recorded, skipped := range map[string]string{"": "origin not recorded", "private": "private module", "public": ""} {
		*seen = nil
		manifest := manifestFile(t, `{"version": 1, "entries": [{"ecosystem": "npm", "module": "gone", "version": "1.0.0", "origin": "`+recorded+`",
			"mode": "reimplemented", "path": "package-lock.json"}]}`)
		var out, errOut bytes.Buffer
		equal(t, "exit code", run([]string{"check", "--manifest", manifest, "--dir", npmProjectDir(t, `"": {}`)}, &out, &errOut), map[bool]int{true: 2}[recorded == ""])
		equal(t, "skipped", strings.Contains(out.String(), `"skipped"`), skipped != "")
		contains(t, out.String(), skipped)
		equal(t, "requests for "+recorded, len(*seen), map[bool]int{true: 1}[recorded == "public"])
		equal(t, "warning for "+recorded, errOut.Len() > 0, recorded == "")
	}
	surgeon(t, 2, "check", "--dir", npmProjectDir(t, `"": {}`), "--manifest", manifestFile(t,
		`{"version": 1, "entries": [{"ecosystem": "npm", "module": "a", "version": "1", "origin": "Public", "mode": "reimplemented", "path": "x"}]}`))
}

func TestCheckMissingPath(t *testing.T) {
	const warning = "but nothing is there"
	for path, want := range map[string]bool{"internal/thirdparty/example.com/parselib": false, "internal/thirdparty/moved": true} {
		manifest := parselibManifest(t, `"path": "internal/thirdparty/example.com/parselib"`, `"path": "`+path+`"`)
		var stdout, stderr bytes.Buffer
		code := runCheck([]string{"--manifest", manifest, "--dir", fixture(t, "app-fixed/app"), "--offline"}, &stdout, &stderr)
		if code != 0 || strings.Contains(stderr.String(), warning) != want {
			t.Errorf("%s: exit code %d, stderr %q", path, code, stderr.String())
		}
	}
}
