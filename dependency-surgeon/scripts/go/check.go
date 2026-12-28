package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// CheckResult is the output of "surgeon check".
type CheckResult struct {
	Affected    int          `json:"affected"`
	CheckByHand int          `json:"check_by_hand"`
	Unlisted    []string     `json:"unlisted"`
	KeptUnused  []string     `json:"kept_unused"`
	Entries     []CheckEntry `json:"entries"`
}

// CheckEntry is the result for one manifest entry: either Skipped or Advisories is set.
type CheckEntry struct {
	Module     string      `json:"module"`
	Version    string      `json:"version"`
	Mode       string      `json:"mode"`
	Skipped    string      `json:"skipped,omitempty"`
	Advisories *[]Advisory `json:"advisories,omitempty"` // a pointer, so that an empty list shows
}

// runCheck returns 0 when nothing was found, 1 when something was, and 2 when the check
// could not be done: a check that did not run must not look like a clean result.
func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	manifest := fs.String("manifest", filepath.Join("internal", "thirdparty", "manifest.json"), "manifest file")
	dir := fs.String("dir", "", "root folder of the app (default: two folders above the manifest)")
	osvDir := fs.String("osv-dir", "", "read advisories from saved files in this folder, not from the network")
	offline := fs.Bool("offline", false, "do not look up advisories, only run the dependency guard")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if *offline && *osvDir != "" {
		return fail(stderr, errors.New("--offline and --osv-dir exclude each other"))
	}
	m, err := loadManifest(*manifest)
	if err != nil {
		return fail(stderr, err)
	}
	if *dir == "" {
		*dir = filepath.Join(filepath.Dir(*manifest), "..", "..")
	}
	if _, err := os.Stat(filepath.Join(*dir, "go.mod")); err != nil {
		return fail(stderr, fmt.Errorf("%s is not the root folder of the app, name it with --dir: %w", *dir, err))
	}
	private, err := goPrivate(*dir)
	if err != nil {
		return fail(stderr, err)
	}
	res, err := checkEntries(m, private, *osvDir, *offline)
	if err != nil {
		return fail(stderr, err)
	}
	if res.Unlisted, res.KeptUnused, err = unlistedModules(*dir, m.Kept); err != nil {
		return fail(stderr, err)
	}
	if code := writeJSON(stdout, stderr, res); code != 0 {
		return code
	}
	if res.Affected > 0 || len(res.Unlisted) > 0 {
		return 1
	}
	return 0
}

func checkEntries(m *Manifest, private, osvDir string, offline bool) (*CheckResult, error) {
	res := &CheckResult{Entries: []CheckEntry{}}
	for _, e := range m.Entries {
		out := CheckEntry{Module: e.Module, Version: e.Version, Mode: e.Mode}
		switch {
		case e.Ecosystem != "go":
			out.Skipped = "unsupported ecosystem"
		case isPrivate(e.Module, private):
			out.Skipped = "private module"
		case offline:
			out.Skipped = "offline"
		default:
			advisories, err := lookupAdvisories(osvDir, e.Module, e.Version)
			if err != nil {
				return nil, fmt.Errorf("advisories for %s: %w", e.Module, err)
			}
			for i := range advisories {
				status := checkStatus(advisories[i], e)
				advisories[i].Status = status
				switch status {
				case "affected":
					res.Affected++
				case "check_by_hand":
					res.CheckByHand++
				}
			}
			out.Advisories = &advisories
		}
		res.Entries = append(res.Entries, out)
	}
	return res, nil
}

// checkStatus says whether the advisory is about code that was kept.
func checkStatus(a Advisory, e Entry) string {
	ids := set{a.ID: true}
	ids.add(a.Aliases...)
	for _, fix := range e.AppliedFixes {
		if ids[fix.Advisory] {
			return "fixed_locally"
		}
	}
	if e.Mode == "reimplemented" || len(a.Imports) == 0 {
		return "check_by_hand"
	}
	for _, imp := range a.Imports {
		for _, p := range e.Packages {
			if p.Path != imp.Path {
				continue
			}
			if len(imp.Symbols) == 0 {
				return "affected"
			}
			kept := set{}
			kept.add(p.Symbols...)
			for _, name := range imp.Symbols {
				if kept[name] {
					return "affected"
				}
			}
		}
	}
	return "not_affected"
}
