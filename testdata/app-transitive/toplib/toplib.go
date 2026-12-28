// Copyright (c) 2021 The Toplib Authors.
// SPDX-License-Identifier: MIT

// Package toplib builds greetings.
package toplib

import "example.com/baselib"

// Greet returns a greeting for name.
func Greet(name string) string { return "Hello, " + baselib.Clean(name) + "!" }

// Loud returns name in upper case.
func Loud(name string) string { return baselib.Shout(name) }
