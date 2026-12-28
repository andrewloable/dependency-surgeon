package main

import (
	"strings"
	"testing"
)

func TestGuessSPDX(t *testing.T) {
	tests := []struct{ text, want string }{
		{"GNU Affero General\nPublic License", "AGPL-3.0"},
		{"GNU Lesser General\n  Public License\nVersion 3", "LGPL-3.0"},
		{"GNU Lesser General Public\nLicense Version\n2.1", "LGPL-2.1"},
		{"GNU General\nPublic License Version\t3", "GPL-3.0"},
		{"GNU General Public\n\nLicense Version\n2", "GPL-2.0"},
		{"Mozilla Public\nLicense Version 2.0", "MPL-2.0"},
		{"Apache\n License\n Version\n 2.0", "Apache-2.0"},
		{"Permission is hereby\ngranted, free of\r\ncharge, to any person", "MIT"},
		{"Redistribution and use in source\nand binary forms ... Neither the\nname of", "BSD-3-Clause"},
		{"Redistribution and use\nin source and binary forms", "BSD-2-Clause"},
		{"Permission to use, copy, modify, and/or\ndistribute ... provided that the above\ncopyright notice", "ISC"},
		{"Permission to use, copy,\nmodify, and/or distribute", "0BSD"},
		{"This is free and unencumbered\nsoftware released into the public domain", "Unlicense"},
		{"All rights reserved.", "unknown"},
		{"", "unknown"},
		{"// SPDX-License-Identifier: MPL-2.0", "MPL-2.0"},
		{"/* SPDX-License-Identifier: MIT */\r\n", "MIT"},
		{"Commons Clause ... Permission is hereby granted, free of charge", "unknown"},
		{"Permission is hereby granted, free of charge ... shall be used for Good, not Evil", "unknown"},
		{"Redistribution and use in source and binary forms ... All advertising materials", "unknown"},
	}
	for _, tt := range tests {
		equal(t, tt.text, guessSPDX(tt.text), tt.want)
	}
}

func TestGuessSPDXOrder(t *testing.T) {
	const text = "GNU AFFERO GENERAL PUBLIC LICENSE Version 3 ... the GNU General Public License ..."
	equal(t, "affero", guessSPDX(text), "AGPL-3.0")
	equal(t, "lesser", guessSPDX(strings.Replace(text, "AFFERO", "LESSER", 1)), "LGPL-3.0")
}

func scanLicense(t *testing.T, name string) License {
	t.Helper()
	res, _ := scanDir(t, fixture(t, name))
	return one(t, res).License
}

func TestLicenseAppMIT(t *testing.T) {
	equal(t, "license", scanLicense(t, "app-mit/app"),
		License{[]string{"LICENSE"}, []string{}, "MIT", "permissive", []string{"MIT"}})
}

func TestLicenseAppGPL(t *testing.T) {
	equal(t, "license", scanLicense(t, "app-gpl/app"),
		License{[]string{"LICENSE"}, []string{}, "GPL-3.0", "ask", []string{"GPL-3.0-or-later"}})
}

func TestLicenseNone(t *testing.T) {
	equal(t, "license", scanLicense(t, "app-nolicense/app"),
		License{[]string{}, []string{}, "none", "ask", []string{}})
}

func TestLicenseMultiple(t *testing.T) {
	tmp := t.TempDir()
	write(t, "Permission is hereby granted, free of charge", tmp, "LICENSE")
	write(t, "GNU General Public License Version 2", tmp, "COPYING")
	got, err := findLicense(tmp)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "license", got, License{[]string{"COPYING", "LICENSE"}, []string{}, "multiple", "ask", []string{}})
}

func TestLicenseNotice(t *testing.T) {
	tmp := t.TempDir()
	write(t, "Apache License Version 2.0", tmp, "LICENSE")
	write(t, "Copyright", tmp, "NOTICE")
	got, err := findLicense(tmp)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "license", got, License{[]string{"LICENSE"}, []string{"NOTICE"}, "Apache-2.0", "permissive", []string{}})
}

func TestLicenseCategoryNeverPermissiveByDefault(t *testing.T) {
	for _, id := range []string{"unknown", "none", "multiple", "Foo-1.0", "", "GPL-2.0 OR Foo-1.0"} {
		equal(t, id, licenseCategory(id), "ask")
	}
}

// Shortened from the published texts: what matters is that they name or repeat other licenses.
func TestGuessSPDXRealTexts(t *testing.T) {
	tests := []struct{ want, text string }{
		{"MPL-2.0", `Mozilla Public License, version 2.0
			"Secondary License" means either the GNU General Public License, Version 2.0, the GNU Lesser
			General Public License, Version 2.1, the GNU Affero General Public License, Version 3.0`},
		{"multiple", `Some files are under their original license:
			Permission is hereby granted, free of charge, to any person obtaining a copy
			All other files: Licensed under the Apache License, Version 2.0`},
		{"BSD-3-Clause", `Redistribution and use in source and binary forms, with or without modification
			The names of its contributors may not be used to endorse or promote products derived from this software`},
	}
	for _, tt := range tests {
		if got := guessSPDX(tt.text); got != tt.want {
			t.Errorf("guessSPDX(%.30q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestLicenseCategoryExpressions(t *testing.T) {
	for spdx, want := range map[string]string{
		"MIT OR GPL-3.0-only":                       "permissive",
		"(MIT OR Apache-2.0)":                       "permissive",
		"MIT AND GPL-3.0-only":                      "ask",
		"MIT AND BSD-3-Clause":                      "permissive",
		"MIT AND ISC OR 0BSD":                       "ask",
		"(MIT OR ISC) AND 0BSD":                     "ask",
		"GPL-2.0-only WITH Classpath-exception-2.0": "ask",
		"UNLICENSED":                                "ask",
		"Unlicense":                                 "permissive",
		"SEE LICENSE IN LICENSE.txt":                "ask",
	} {
		equal(t, spdx, licenseCategory(spdx), want)
	}
}

func TestWithLicenseField(t *testing.T) {
	for _, tt := range []struct {
		field, guesses, spdx, category string
	}{
		{"MIT", "MIT", "MIT", "permissive"},
		{"MIT", "", "MIT", "permissive"},
		{"MIT", "GPL-3.0", "multiple", "ask"},
		{"GPL-3.0-or-later", "GPL-3.0", "GPL-3.0-or-later", "ask"},
		{"MIT OR Apache-2.0", "Apache-2.0,MIT", "MIT OR Apache-2.0", "permissive"},
		{"MIT OR Apache-2.0", "multiple", "MIT OR Apache-2.0", "permissive"},
		{"MIT", "multiple", "multiple", "ask"},
		// A text that was not recognised may hold a restriction.
		{"MIT", "unknown", "MIT", "ask"},
	} {
		guesses := strings.FieldsFunc(tt.guesses, func(r rune) bool { return r == ',' })
		l := withLicenseField(License{}, guesses, tt.field)
		equal(t, tt.field+" with "+tt.guesses, []string{l.SPDX, l.Category}, []string{tt.spdx, tt.category})
	}
}
