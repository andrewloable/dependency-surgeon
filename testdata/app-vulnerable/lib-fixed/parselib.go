// Copyright (c) 2022 The Parselib Authors.
// SPDX-License-Identifier: MIT

// Package parselib parses short size and duration texts.
package parselib

import (
	"errors"
	"strconv"
)

// ErrEmpty is returned for empty input.
var ErrEmpty = errors.New("parselib: empty input")

// ParseSize parses a number of bytes with an optional k or m suffix.
func ParseSize(s string) (int, error) {
	if s == "" {
		return 0, ErrEmpty
	}
	factor := 1
	switch s[len(s)-1] {
	case 'k':
		factor = 1 << 10
	case 'm':
		factor = 1 << 20
	}
	if factor > 1 {
		s = s[:len(s)-1]
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	return n * factor, nil
}

// ParseDuration parses a duration with an s or m suffix and returns seconds.
func ParseDuration(s string) (int, error) {
	if s == "" {
		return 0, ErrEmpty
	}
	factor := 1
	switch s[len(s)-1] {
	case 's':
		s = s[:len(s)-1]
	case 'm':
		s = s[:len(s)-1]
		factor = 60
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	return n * factor, nil
}

// FormatSize writes n with the largest suffix that divides it evenly.
func FormatSize(n int) string {
	switch {
	case n != 0 && n%(1<<20) == 0:
		return strconv.Itoa(n>>20) + "m"
	case n != 0 && n%(1<<10) == 0:
		return strconv.Itoa(n>>10) + "k"
	}
	return strconv.Itoa(n)
}
