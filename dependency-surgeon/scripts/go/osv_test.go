package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// osvServer makes osvBaseURL point at a local server that answers with the given bodies in
// turn (the last one again after that), or with status 500 when there are none. It returns
// the requests seen.
func osvServer(t *testing.T, answers ...string) *[]map[string]any {
	t.Helper()
	seen := &[]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/query" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Error(err)
		}
		*seen = append(*seen, body)
		if len(answers) == 0 {
			http.Error(w, "broken", http.StatusInternalServerError)
			return
		}
		io.WriteString(w, answers[min(len(*seen), len(answers))-1])
	}))
	old := osvBaseURL
	osvBaseURL = srv.URL
	t.Cleanup(func() { osvBaseURL = old; srv.Close() })
	return seen
}

func advisoryFile(t *testing.T, fix string) string {
	t.Helper()
	data, err := os.ReadFile(fixture(t, fix+"/osv/example.com_parselib@v1.0.0.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func vulnCount(t *testing.T, data []byte) int {
	t.Helper()
	var v struct{ Vulns []json.RawMessage }
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return len(v.Vulns)
}

// minilibAdvisory saves an advisory on example.com/minilib and returns its folder. imports is
// the JSON of ecosystem_specific.imports, "" for none.
func minilibAdvisory(t *testing.T, imports string) string {
	t.Helper()
	specific := ""
	if imports != "" {
		specific = `, "ecosystem_specific": {"imports": ` + imports + `}`
	}
	dir := t.TempDir()
	write(t, `{"vulns": [{"id": "GO-9999-0003", "affected": [
		{"package": {"name": "example.com/minilib", "ecosystem": "Go"}`+specific+`}]}]}`,
		dir, "example.com_minilib@v1.0.0.json")
	return dir
}

func wantStatus(t *testing.T, app, osvDir, want string) {
	t.Helper()
	res, _ := scanWith(t, fixture(t, app), "--osv-dir", osvDir)
	d := one(t, res)
	if len(d.Advisories) != 1 {
		t.Fatalf("got %d advisories, want 1", len(d.Advisories))
	}
	equal(t, "status", d.Advisories[0].Status, want)
}

func TestQueryOSV(t *testing.T) {
	seen := osvServer(t, advisoryFile(t, "app-vulnerable"))
	data, err := queryOSV(osvBaseURL, "Go", "example.com/parselib", "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "items", vulnCount(t, data), 1)
	equal(t, "requests", *seen, []map[string]any{{
		"package": map[string]any{"name": "example.com/parselib", "ecosystem": "Go"},
		"version": "v1.0.0",
	}})
}

func TestOSVUsesEcosystemName(t *testing.T) {
	seen := osvServer(t, "{}")
	if _, err := queryOSV(osvBaseURL, "npm", "left", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	equal(t, "package", (*seen)[0]["package"], any(map[string]any{"name": "left", "ecosystem": "npm"}))
}

func TestQueryOSVPages(t *testing.T) {
	seen := osvServer(t, `{"vulns": [{"id": "GO-9999-0001"}], "next_page_token": "t2"}`, `{"vulns": [{"id": "GO-9999-0002"}]}`)
	data, err := queryOSV(osvBaseURL, "Go", "example.com/parselib", "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "items", vulnCount(t, data), 2)
	if len(*seen) != 2 {
		t.Fatalf("saw %d requests, want 2", len(*seen))
	}
	equal(t, "first page_token", (*seen)[0]["page_token"], nil)
	equal(t, "second page_token", (*seen)[1]["page_token"], "t2")
}

func TestQueryOSVError(t *testing.T) {
	osvServer(t)
	_, err := queryOSV(osvBaseURL, "Go", "example.com/parselib", "v1.0.0")
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("error = %v, want one that contains 500", err)
	}
}

func TestReadOSVDir(t *testing.T) {
	dir := fixture(t, "app-vulnerable/osv")
	data, err := readOSVDir(dir, "example.com/parselib", "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "items", vulnCount(t, data), 1)
	data, err = readOSVDir(dir, "example.com/other", "v1.0.0")
	equal(t, "unknown module", string(data), "{}")
	equal(t, "unknown module error", err, nil)
	if _, err := readOSVDir(dir+"-missing", "example.com/parselib", "v1.0.0"); err == nil {
		t.Error("no error for a missing folder")
	}
}

// Windows allows no colon in the name of a file.
func TestReadOSVDirColon(t *testing.T) {
	dir := t.TempDir()
	write(t, `{"vulns": [{"id": "GHSA-0000-0000-0001"}]}`, dir, "com.example_minilib@1.0.0.json")
	data, err := readOSVDir(dir, "com.example:minilib", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "items", vulnCount(t, data), 1)
}

func TestParseAdvisoriesGroupsAliases(t *testing.T) {
	got, err := parseAdvisories([]byte(advisoryFile(t, "app-fixed")), "example.com/parselib")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "advisories", got, []Advisory{
		{
			ID: "GO-9999-0001", Aliases: []string{"GHSA-0000-0000-0001"},
			Summary: "Panic on empty input in ParseSize", Fixed: "1.0.1",
			Imports: []Import{{"example.com/parselib", []string{"ParseSize"}}},
		},
		{
			ID: "GO-9999-0002", Aliases: []string{},
			Summary: "Panic on empty input in ParseDuration", Fixed: "1.0.1",
			Imports: []Import{{"example.com/parselib", []string{"ParseDuration"}}},
		},
	})
}

// Two items with nothing in common are one problem when a third names both.
func TestParseAdvisoriesGroupsChains(t *testing.T) {
	got, err := parseAdvisories([]byte(`{"vulns": [{"id": "GHSA-b"}, {"id": "GHSA-a"},
		{"id": "GO-1", "aliases": ["GHSA-a", "GHSA-b"]}]}`), "example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "advisories", got, []Advisory{{ID: "GO-1", Aliases: []string{"GHSA-a", "GHSA-b"}, Imports: []Import{}}})
}

// An import without symbols covers the whole package, whatever another item lists.
func TestParseAdvisoriesWholePackageWins(t *testing.T) {
	item := func(id, symbols string) string {
		return `{"id": "` + id + `", "aliases": ["X"], "affected": [{"package": {"name": "example.com/x"},
			"ecosystem_specific": {"imports": [{"path": "example.com/x"` + symbols + `}]}}]}`
	}
	got, err := parseAdvisories([]byte(`{"vulns": [`+item("A", "")+`,`+item("B", `, "symbols": ["F"]`)+`]}`), "example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "imports", got[0].Imports, []Import{{"example.com/x", []string{}}})
}

func TestIsPrivate(t *testing.T) {
	tests := []struct {
		module, goprivate string
		want              bool
	}{
		{"corp.example.com/team/lib", "corp.example.com", true},
		{"git.corp.example.com/x", "*.corp.example.com", true},
		{"example.com/public", "corp.example.com,other.example.org/x", false},
		{"example.com/a", "", false},
		{"example.com/a/b", "x.example.org, example.com/a/", true},
		{"example.com", "example.com/a", false},
	}
	for _, tt := range tests {
		equal(t, tt.module+" "+tt.goprivate, isPrivate(tt.module, tt.goprivate), tt.want)
	}
}

func TestScanAdvisoryAffected(t *testing.T) {
	fakeDeadcode(t, "", exec.ErrNotFound)
	res, _ := scanWith(t, fixture(t, "app-vulnerable/app"), "--osv-dir", fixture(t, "app-vulnerable/osv"))
	d := one(t, res)
	if len(d.Advisories) != 1 {
		t.Fatalf("got %d advisories, want 1", len(d.Advisories))
	}
	a := d.Advisories[0]
	equal(t, "id", a.ID, "GO-9999-0001")
	equal(t, "fixed", a.Fixed, "1.0.1")
	equal(t, "status", a.Status, "affected")
}

func TestScanAdvisoryDeadSymbol(t *testing.T) {
	osvDir := minilibAdvisory(t, `[{"path": "example.com/minilib", "symbols": ["Reverse"]}]`)
	reportDead(t, "Reverse")
	wantStatus(t, "app-mit/app", osvDir, "not_affected")
	fakeDeadcode(t, "", exec.ErrNotFound)
	wantStatus(t, "app-mit/app", osvDir, "affected")
}

func TestScanAdvisoryOtherPackage(t *testing.T) {
	fakeDeadcode(t, "", exec.ErrNotFound)
	osvDir := minilibAdvisory(t, `[{"path": "example.com/minilib/other", "symbols": ["Slugify"]}]`)
	wantStatus(t, "app-mit/app", osvDir, "not_affected")
}

func TestScanAdvisoryNoSymbols(t *testing.T) {
	fakeDeadcode(t, "", exec.ErrNotFound)
	wantStatus(t, "app-mit/app", minilibAdvisory(t, ""), "check_by_hand")
}

func TestScanOffline(t *testing.T) {
	seen := osvServer(t, "{}")
	_, text := scanWith(t, fixture(t, "app-mit/app"), "--offline")
	contains(t, text, `"advisories": null`)
	equal(t, "requests", len(*seen), 0)
}

func TestPrivateModuleNotQueried(t *testing.T) {
	t.Setenv("GOPRIVATE", "example.com/minilib")
	seen := osvServer(t, "{}")
	_, text := scanWith(t, fixture(t, "app-mit/app"))
	contains(t, text, `"advisories": null`)
	equal(t, "requests", len(*seen), 0)
}

func TestScanNetworkFailure(t *testing.T) {
	t.Setenv("GOPRIVATE", "")
	osvServer(t)
	out, errOut := surgeon(t, 0, "scan", "--dir", fixture(t, "app-mit/app"))
	contains(t, out, `"advisories": null`)
	contains(t, errOut, "example.com/minilib")
}

func TestScanNoAdvisories(t *testing.T) {
	_, text := scanWith(t, fixture(t, "app-mit/app"), "--osv-dir", t.TempDir())
	contains(t, text, `"advisories": []`)
}

func TestScanOsvDirAndOfflineConflict(t *testing.T) {
	surgeon(t, 2, "scan", "--dir", fixture(t, "app-mit/app"), "--offline", "--osv-dir", t.TempDir())
}

func TestParseAdvisoriesRustFunctions(t *testing.T) {
	a, err := parseAdvisories([]byte(readFile(t, fixture(t, "cargo/app-fixed/osv/parselib@1.0.0.json"))), "parselib")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "number", len(a), 2)
	equal(t, "first", []any{a[0].ID, a[0].Aliases, a[0].Fixed, a[0].Imports}, []any{"RUSTSEC-9999-0001", []string{"GHSA-0000-0000-0001"}, "1.0.1",
		[]Import{{"parselib", []string{"parselib::parse_size"}}}})
	equal(t, "second", []any{a[1].ID, a[1].Imports}, []any{"RUSTSEC-9999-0002", []Import{{"parselib", []string{"parselib::parse_duration"}}}})
}

func TestRustStatus(t *testing.T) {
	for _, tt := range []struct {
		symbol, function string
		used             bool
		want             string
	}{
		{"parselib::parse_size", "parselib::parse_size", true, "affected"},
		{"time::*", "time::at", true, "affected"},
		{"time::OffsetDateTime", "time::OffsetDateTime::now_local", true, "affected"},
		{"time::at::x", "time::at", true, "affected"},
		{"time::a", "time::at", true, "check_by_hand"},
		{"parselib::format_size", "parselib::parse_size", true, "check_by_hand"},
		{"parselib::parse_size", "parselib::parse_size", false, "not_affected"},
	} {
		crate, _, _ := strings.Cut(tt.function, "::")
		got := rustStatus(Advisory{Imports: []Import{{crate, []string{tt.function}}}}, &Dependency{Used: tt.used, Symbols: []string{tt.symbol}})
		equal(t, tt.symbol+" "+tt.function, got, tt.want)
	}
}

func TestGoAdvisoriesUnchanged(t *testing.T) {
	a, err := parseAdvisories([]byte(readFile(t, fixture(t, "app-fixed/osv/example.com_parselib@v1.0.0.json"))), "example.com/parselib")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "ids", []string{a[0].ID, a[1].ID}, []string{"GO-9999-0001", "GO-9999-0002"})
	equal(t, "symbols", []any{a[0].Imports, a[1].Imports}, []any{[]Import{{"example.com/parselib", []string{"ParseSize"}}},
		[]Import{{"example.com/parselib", []string{"ParseDuration"}}}})
}
