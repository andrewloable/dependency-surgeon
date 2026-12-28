package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// Manifest records the code that was derived from third-party modules and the modules that
// stay. The skill writes it; this program only reads it.
type Manifest struct {
	Version      int     `json:"version"`
	SkillVersion string  `json:"skill_version"`
	Kept         []Kept  `json:"kept"`
	Entries      []Entry `json:"entries"`
}

// Kept is a third-party module that stays as a dependency.
type Kept struct {
	Ecosystem string `json:"ecosystem"`
	Module    string `json:"module"`
	Reason    string `json:"reason"`
	Date      string `json:"date"`
}

// Entry is one module whose code was copied or reimplemented.
type Entry struct {
	Ecosystem        string       `json:"ecosystem"`
	Module           string       `json:"module"`
	Version          string       `json:"version"`
	Origin           origin       `json:"origin"` // public, private or not recorded
	Mode             string       `json:"mode"`
	License          string       `json:"license"`
	Date             string       `json:"date"`
	Path             string       `json:"path"`
	Packages         []Package    `json:"packages"`
	SecurityFindings []Finding    `json:"security_findings"`
	AppliedFixes     []AppliedFix `json:"applied_fixes"`
}

// Package names the functions and methods that were kept of one package.
type Package struct {
	Path    string   `json:"path"`
	Symbols []string `json:"symbols"`
}

// Finding is one result of the security check and how it was settled.
type Finding struct {
	Severity   string `json:"severity"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Summary    string `json:"summary"`
	Resolution string `json:"resolution"`
}

// AppliedFix is an upstream fix that was ported to the copied code.
type AppliedFix struct {
	Advisory    string `json:"advisory"`
	FromVersion string `json:"from_version"`
	Date        string `json:"date"`
}

// loadManifest reads and validates a manifest.
func loadManifest(file string) (*Manifest, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	m := new(Manifest)
	if err := json.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return m, nil
}

func (m *Manifest) validate() error {
	if m.Version != 1 {
		return fmt.Errorf("version is %d, want 1", m.Version)
	}
	for i, k := range m.Kept {
		if field := firstEmpty("ecosystem", k.Ecosystem, "module", k.Module, "reason", k.Reason); field != "" {
			return fmt.Errorf("kept item %d: %s is empty", i, field)
		}
	}
	seen := set{}
	for i, e := range m.Entries {
		if field := firstEmpty("ecosystem", e.Ecosystem, "module", e.Module, "version", e.Version, "path", e.Path); field != "" {
			return fmt.Errorf("entry %d: %s is empty", i, field)
		}
		if e.Mode != "vendored" && e.Mode != "reimplemented" {
			return fmt.Errorf("entry %d: mode is %q, want vendored or reimplemented", i, e.Mode)
		}
		if e.Origin != public && e.Origin != private && e.Origin != unknownOrigin {
			return fmt.Errorf("entry %d: origin is %q, want public or private", i, e.Origin)
		}
		if e.Mode == "vendored" && len(e.Packages) == 0 {
			return fmt.Errorf("entry %d: packages is empty", i)
		}
		for j, p := range e.Packages {
			if p.Path == "" {
				return fmt.Errorf("entry %d: packages item %d: path is empty", i, j)
			}
		}
		key := e.Ecosystem + " " + e.Module + " " + e.Version
		if seen[key] {
			return fmt.Errorf("entry %d: duplicate of an earlier entry (%s)", i, key)
		}
		seen.add(key)
	}
	return nil
}

// firstEmpty takes names and values in turn and returns the name of the first empty value.
func firstEmpty(pairs ...string) string {
	for i := 0; i < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			return pairs[i]
		}
	}
	return ""
}
