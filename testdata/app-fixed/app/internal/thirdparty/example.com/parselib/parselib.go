// Copyright (c) 2022 The Parselib Authors.
// SPDX-License-Identifier: MIT

// Package parselib parses short size and duration texts.
package parselib

import "strconv"

// ParseSize parses a number of bytes with an optional k or m suffix.
func ParseSize(s string) (int, error) {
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
