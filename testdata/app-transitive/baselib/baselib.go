// Copyright (c) 2021 The Baselib Authors.
// SPDX-License-Identifier: MIT

// Package baselib has basic text helpers.
package baselib

import "strings"

// Clean trims s and turns every run of white space into one space.
func Clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// Shout returns s in upper case.
func Shout(s string) string { return strings.ToUpper(s) }

// Whisper returns s in lower case.
func Whisper(s string) string { return strings.ToLower(s) }

// Words splits s into its words.
func Words(s string) []string { return strings.Fields(s) }

// Initial returns the first letter of s, or "" when s is empty.
func Initial(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}
