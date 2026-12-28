package main

import "example.com/codeclib"

// Shout returns s in upper case.
func Shout(s string) (string, error) { return codeclib.Encode("upper", s) }
