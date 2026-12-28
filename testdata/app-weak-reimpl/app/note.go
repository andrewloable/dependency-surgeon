package main

import (
	"os"

	"example.com/pathlib"
)

// ReadNote returns the content of the note called name in dir.
func ReadNote(dir, name string) ([]byte, error) {
	p, err := pathlib.SafeJoin(dir, name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}
