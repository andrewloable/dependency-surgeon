// Copyright (c) 2020 The Minilib Authors.
// SPDX-License-Identifier: GPL-3.0-or-later

package minilib

import (
	"strings"
	"unicode"
)

// DefaultSep is the separator Slugify puts between words.
var DefaultSep = "-"

// MaxWidth is the line width used by Wrap and Center.
const MaxWidth = 80

// Options controls Indent.
type Options struct{ Width int }

// Counter adds up numbers.
type Counter struct{ n int }

// Add adds i to the counter.
func (c *Counter) Add(i int) { c.n += i }

// Value returns the current sum.
func (c Counter) Value() int { return c.n }

func isAlnum(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
}

// Slugify lower-cases s and joins its runs of a-z and 0-9 with DefaultSep.
func Slugify(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(s) {
		if !isAlnum(r) {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteString(DefaultSep)
		}
		gap = false
		b.WriteRune(r)
	}
	return b.String()
}

// Truncate returns at most the first n bytes of s.
func Truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Reverse returns s with its characters in reverse order.
func Reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// IsPalindrome reports whether s reads the same in both directions.
func IsPalindrome(s string) bool { return s == Reverse(s) }

// CountWords returns the number of words in s.
func CountWords(s string) int { return len(strings.Fields(s)) }

// Capitalize upper-cases the first character of s.
func Capitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// Repeat returns n copies of s, or "" when n is not positive.
func Repeat(s string, n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(s, n)
}

// PadLeft adds spaces before s until it is n bytes long.
func PadLeft(s string, n int) string { return Repeat(" ", n-len(s)) + s }

// PadRight adds spaces after s until it is n bytes long.
func PadRight(s string, n int) string { return s + Repeat(" ", n-len(s)) }

// CamelToSnake turns "someName" into "some_name".
func CamelToSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) && i > 0 {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// SnakeToCamel turns "some_name" into "someName".
func SnakeToCamel(s string) string {
	parts := strings.Split(s, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = Capitalize(parts[i])
	}
	return strings.Join(parts, "")
}

// Dedupe returns the items without repeats, keeping the first of each.
func Dedupe(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, it := range items {
		if !seen[it] {
			seen[it] = true
			out = append(out, it)
		}
	}
	return out
}

// Wrap breaks s between words into lines of at most MaxWidth bytes.
func Wrap(s string) string {
	var b strings.Builder
	width := 0
	for _, w := range strings.Fields(s) {
		switch {
		case width == 0:
		case width+1+len(w) > MaxWidth:
			b.WriteByte('\n')
			width = 0
		default:
			b.WriteByte(' ')
			width++
		}
		b.WriteString(w)
		width += len(w)
	}
	return b.String()
}

// Indent puts o.Width spaces before every line of s.
func Indent(s string, o Options) string {
	pad := Repeat(" ", o.Width)
	return pad + strings.ReplaceAll(s, "\n", "\n"+pad)
}

// StripTags removes everything between < and >.
func StripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Initials returns the upper-cased first letter of every word.
func Initials(s string) string {
	var b strings.Builder
	for _, w := range strings.Fields(s) {
		b.WriteRune(unicode.ToUpper([]rune(w)[0]))
	}
	return b.String()
}

// IsBlank reports whether s holds only white space.
func IsBlank(s string) bool { return strings.TrimSpace(s) == "" }

// Center puts spaces before s so that it is centered in MaxWidth columns.
func Center(s string) string { return Repeat(" ", (MaxWidth-len(s))/2) + s }

// Rot13 moves every letter a-z and A-Z by 13 places.
func Rot13(s string) string {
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

// Chunk splits s into pieces of n bytes; the last may be shorter.
func Chunk(s string, n int) []string {
	if n <= 0 {
		return nil
	}
	var out []string
	for len(s) > n {
		out = append(out, s[:n])
		s = s[n:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}
