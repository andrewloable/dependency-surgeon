package main

import "example.com/app/internal/thirdparty/example.com/parselib"

// Limit parses a size limit such as "10k".
func Limit(s string) (int, error) { return parselib.ParseSize(s) }
