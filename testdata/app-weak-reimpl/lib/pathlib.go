// Copyright (c) 2021 The Pathlib Authors.
// SPDX-License-Identifier: MIT

// Package pathlib has helpers for file paths.
package pathlib

import (
	"errors"
	"path/filepath"
	"strings"
)

// ErrUnsafePath is returned by SafeJoin for a name that could leave the base folder.
var ErrUnsafePath = errors.New("pathlib: unsafe path")

// SafeJoin joins base and name and makes sure the result stays inside base.
func SafeJoin(base, name string) (string, error) {
	if name == "" || filepath.IsAbs(name) || name[0] == '/' || name[0] == '\\' {
		return "", ErrUnsafePath
	}
	for _, el := range strings.FieldsFunc(name, isSlash) {
		if el == ".." {
			return "", ErrUnsafePath
		}
	}
	p := filepath.Join(base, name)
	rel, err := filepath.Rel(base, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrUnsafePath
	}
	return p, nil
}

func isSlash(r rune) bool { return r == '/' || r == '\\' }

// Ext returns the file extension of name, with its dot.
func Ext(name string) string { return filepath.Ext(name) }

// Base returns the last element of name.
func Base(name string) string { return filepath.Base(name) }

// HasPrefix reports whether the first elements of name are those of prefix.
func HasPrefix(name, prefix string) bool {
	n := strings.FieldsFunc(name, isSlash)
	p := strings.FieldsFunc(prefix, isSlash)
	if len(p) > len(n) {
		return false
	}
	for i := range p {
		if n[i] != p[i] {
			return false
		}
	}
	return true
}
