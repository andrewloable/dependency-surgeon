// Copyright (c) 2021 The Codeclib Authors.
// SPDX-License-Identifier: MIT

// Package codeclib encodes text with named codecs.
package codeclib

import (
	"fmt"
	"sort"
)

var codecs = map[string]func(string) string{}

// Register makes f available to Encode under name.
func Register(name string, f func(string) string) { codecs[name] = f }

// Encode runs s through the codec registered under name.
func Encode(name, s string) (string, error) {
	f, ok := codecs[name]
	if !ok {
		return "", fmt.Errorf("codeclib: unknown codec %q", name)
	}
	return f(s), nil
}

// Names returns the names of the registered codecs, sorted.
func Names() []string {
	names := make([]string, 0, len(codecs))
	for name := range codecs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
