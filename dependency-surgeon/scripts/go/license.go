package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// License says under which license a module seems to be. It is a guess.
type License struct {
	Files       []string `json:"files"`
	NoticeFiles []string `json:"notice_files"`
	SPDX        string   `json:"spdx"`
	Category    string   `json:"category"`
	HeaderSPDX  []string `json:"header_spdx"`
}

var spdxLine = regexp.MustCompile(`(?im)SPDX-License-Identifier:[ \t]*([^\r\n]+)`)

// spdxID returns the identifier of the first SPDX line in text, or "".
func spdxID(text string) string {
	m := spdxLine.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "*/"))
}

// licensePhrases is tested in order: the MPL names the AGPL, LGPL and GPL, and the
// AGPL and LGPL name the GPL.
var licensePhrases = []struct {
	spdx    string
	phrases []string
}{
	// Added restrictions make a license that otherwise reads as MIT or BSD something else.
	{"unknown", []string{"commons clause"}},
	{"unknown", []string{"shall be used for good, not evil"}},
	{"unknown", []string{"all advertising materials"}},
	{"MPL-2.0", []string{"mozilla public license", "2.0"}},
	{"AGPL-3.0", []string{"gnu affero general public license"}},
	{"LGPL-3.0", []string{"gnu lesser general public license", "version 3"}},
	{"LGPL-2.1", []string{"gnu lesser general public license", "version 2.1"}},
	{"GPL-3.0", []string{"gnu general public license", "version 3"}},
	{"GPL-2.0", []string{"gnu general public license", "version 2"}},
	{"multiple", []string{"permission is hereby granted, free of charge", "apache license", "version 2.0"}},
	{"Apache-2.0", []string{"apache license", "version 2.0"}},
	{"MIT", []string{"permission is hereby granted, free of charge"}},
	{"BSD-3-Clause", []string{"redistribution and use in source and binary forms", "neither the name"}},
	{"BSD-3-Clause", []string{"redistribution and use in source and binary forms", "endorse or promote products"}},
	{"BSD-2-Clause", []string{"redistribution and use in source and binary forms"}},
	{"ISC", []string{"permission to use, copy, modify, and/or distribute", "provided that the above copyright notice"}},
	{"0BSD", []string{"permission to use, copy, modify, and/or distribute"}},
	{"Unlicense", []string{"this is free and unencumbered software released into the public domain"}},
}

// guessSPDX guesses the license from well-known phrases, "unknown" when none fits.
func guessSPDX(text string) string {
	if id := spdxID(text); id != "" {
		return id
	}
	text = strings.Join(strings.Fields(strings.ToLower(text)), " ")
next:
	for _, l := range licensePhrases {
		for _, p := range l.phrases {
			if !strings.Contains(text, p) {
				continue next
			}
		}
		return l.spdx
	}
	return "unknown"
}

// licenseCategory says whether code under this license may be copied without asking. It
// understands a list of identifiers joined by OR or by AND; anything more complex is "ask".
func licenseCategory(spdx string) string {
	if s, ok := strings.CutPrefix(spdx, "("); ok {
		if s, ok = strings.CutSuffix(s, ")"); ok {
			spdx = s
		}
	}
	anyOf, allOf := strings.Split(spdx, " OR "), strings.Split(spdx, " AND ")
	switch {
	case strings.ContainsAny(spdx, "()") || len(anyOf) > 1 && len(allOf) > 1:
		return "ask"
	case len(anyOf) > 1:
		for _, id := range anyOf {
			if licenseCategory(strings.TrimSpace(id)) == "permissive" {
				return "permissive"
			}
		}
		return "ask"
	case len(allOf) > 1:
		for _, id := range allOf {
			if licenseCategory(strings.TrimSpace(id)) != "permissive" {
				return "ask"
			}
		}
		return "permissive"
	}
	switch spdx {
	case "MIT", "BSD-2-Clause", "BSD-3-Clause", "ISC", "0BSD", "Unlicense", "Apache-2.0":
		return "permissive"
	}
	return "ask"
}

// findLicense looks for license files in the root folder of a module.
func findLicense(dir string) (License, error) {
	l, _, err := readLicenses(dir)
	return l, err
}

// readLicenses also returns the different guesses for the license files.
func readLicenses(dir string) (License, []string, error) {
	l := License{Files: []string{}, NoticeFiles: []string{}, SPDX: "none", Category: "ask", HeaderSPDX: []string{}}
	if dir == "" { // never downloaded, so there is nothing to look at
		l.SPDX = "unknown"
		return l, nil, nil
	}
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return l, nil, err
	}
	guesses := set{}
	for _, e := range entries {
		name := strings.ToUpper(e.Name())
		if e.IsDir() || strings.HasSuffix(name, ".GO") {
			continue
		}
		if strings.HasPrefix(name, "NOTICE") {
			l.NoticeFiles = append(l.NoticeFiles, e.Name())
			continue
		}
		for _, prefix := range []string{"LICENSE", "LICENCE", "COPYING", "UNLICENSE"} {
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return l, nil, err
			}
			l.Files = append(l.Files, e.Name())
			guesses.add(guessSPDX(string(data)))
			break
		}
	}
	switch g := guesses.sorted(); len(g) {
	case 0:
	case 1:
		l.SPDX = g[0]
	default:
		l.SPDX = "multiple"
	}
	l.Category = licenseCategory(l.SPDX)
	return l, guesses.sorted(), nil
}

var licenseWord = regexp.MustCompile(`[A-Za-z0-9.+-]+`)

// withLicenseField adds the license that the package's own description names to what its files
// say. Files that contradict the field make it "multiple"; a file that was not recognised makes
// the category "ask".
func withLicenseField(l License, guesses []string, field string) License {
	if field == "" {
		return l
	}
	named := set{}
	for _, id := range licenseWord.FindAllString(field, -1) {
		id = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(id, "+"), "-only"), "-or-later")
		named.add(id)
	}
	l.SPDX = field
	unknown := false
	for _, g := range guesses {
		switch {
		case g == "unknown":
			unknown = true
		case g == "multiple": // one file with the texts of these two
			if !named["MIT"] || !named["Apache-2.0"] {
				l.SPDX = "multiple"
			}
		case !named[strings.TrimSuffix(strings.TrimSuffix(g, "-only"), "-or-later")]:
			l.SPDX = "multiple"
		}
	}
	l.Category = licenseCategory(l.SPDX)
	if unknown {
		l.Category = "ask"
	}
	return l
}

// headerSPDX returns the license identifier in the first 30 lines of a source file, or "".
func headerSPDX(src []byte) string {
	lines := strings.SplitN(string(src), "\n", 31)
	return spdxID(strings.Join(lines[:min(len(lines), 30)], "\n"))
}
