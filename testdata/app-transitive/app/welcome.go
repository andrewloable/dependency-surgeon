package main

import "example.com/toplib"

// Welcome returns the greeting shown to name.
func Welcome(name string) string { return toplib.Greet(name) }
