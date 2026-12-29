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
	eco := fs.String("ecosystem", "", "go, npm, nuget, cargo, pub, gradle, swiftpm or cocoapods (default: found from the project file)")
	manifest := fs.String("manifest", "", "manifest file (default: where the skill puts it in the app)")
	dir := fs.String("dir", "", "root folder of the app (default: the nearest folder above the manifest with a project file)")
	packages := fs.String("packages-dir", "", packagesDirHelp)
	osvDir := fs.String("osv-dir", "", "read advisories from saved files in this folder, not from the network")
	offline := fs.Bool("offline", false, "do not look up advisories, only run the dependency guard")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if *offline && *osvDir != "" {
		return fail(stderr, errors.New("--offline and --osv-dir exclude each other"))
	}
	if *dir == "" {
		*dir = "."
		if *manifest != "" {
			var err error
			if *dir, err = appRoot(*manifest, *eco); err != nil {
				return fail(stderr, err)
			}
		}
	}
	e, err := findEcosystem(*eco, *dir)
	if err == nil {
		err = e.supports(e.guard != nil && e.origin != nil)
	}
	if err == nil {
		err = e.checkPackagesDir(*packages)
	}
	if err != nil {
		return fail(stderr, err)
	}
	if !e.isRootNamed(*dir, *eco) {
		return fail(stderr, fmt.Errorf("%s is not the root folder of a %s app, name it with --dir", *dir, e.name))
	}
	if *manifest == "" {
		*manifest = filepath.Join(*dir, filepath.FromSlash(e.manifest))
	}
	m, err := loadManifest(*manifest)
	if err != nil {
		return fail(stderr, err)
	}
	originOf, err := e.origin(*dir, *packages)
	if err != nil {
		return fail(stderr, err)
	}
	for _, entry := range m.Entries {
		if entry.Ecosystem != e.name || entry.Path == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(*dir, filepath.FromSlash(entry.Path))); errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(stderr, "surgeon: warning: %s: the manifest says its code is in %s, but nothing is there\n", entry.Module, entry.Path)
		}
	}
	res, err := checkEntries(m, e, originOf, *osvDir, *offline, stderr)
	if err != nil {
		return fail(stderr, err)
	}
	var kept []Kept
	for _, k := range m.Kept {
		if k.Ecosystem == e.name {
			kept = append(kept, k)
		}
	}
	if res.Unlisted, res.KeptUnused, err = e.guard(*dir, *packages, kept); err != nil {
		return fail(stderr, err)
	}
	if code := writeJSON(stdout, stderr, res); code != 0 {
		return code
	}
	if res.Affected > 0 || len(res.Unlisted) > 0 {
		return 1
	}
	for _, e := range res.Entries {
		if e.Skipped == originMissing {
			return 2 // not looked up, and nobody asked for that
		}
	}
	return 0
}

const originMissing = "origin not recorded"

func checkEntries(m *Manifest, eco *ecosystem, originOf func(module string) origin, osvDir string, offline bool, stderr io.Writer) (*CheckResult, error) {
	res := &CheckResult{Entries: []CheckEntry{}}
	for _, e := range m.Entries {
		out := CheckEntry{Module: e.Module, Version: e.Version, Mode: e.Mode}
		from := e.Origin
		if from != private && e.Ecosystem == eco.name {
			// What the project says now wins over a record that the module is public.
			if now := originOf(e.Module); now != unknownOrigin {
				from = now
			}
		}
		switch {
		case e.Ecosystem != eco.name:
			out.Skipped = "other ecosystem"
		case eco.osvName == "":
			out.Skipped = "no advisory database"
		case from == private:
			out.Skipped = "private module"
		case offline:
			out.Skipped = "offline"
		case from == unknownOrigin && osvDir == "":
			out.Skipped = originMissing
			fmt.Fprintf(stderr, "surgeon: warning: %s was not looked up: its manifest entry needs \"origin\": \"public\" or \"private\"\n", e.Module)
		default:
			advisories, err := lookupAdvisories(eco.osvName, osvDir, e.Module, e.Version)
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
