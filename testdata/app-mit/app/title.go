package main

import "example.com/minilib"

// Title turns free text into a short slug.
func Title(s string) string { return minilib.Truncate(minilib.Slugify(s), 20) }
