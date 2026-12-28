package main

import "example.com/fmtlib"

// Label returns the name as printed on a label.
func Label(first, last string) string { return fmtlib.FormatName(first, last) }
