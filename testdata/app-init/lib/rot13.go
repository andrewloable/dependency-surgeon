// Copyright (c) 2021 The Codeclib Authors.
// SPDX-License-Identifier: MIT

package codeclib

import "strings"

func init() { Register("rot13", rot13) }

func rot13(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return 'a' + (r-'a'+13)%26
		case r >= 'A' && r <= 'Z':
			return 'A' + (r-'A'+13)%26
		}
		return r
	}, s)
}
