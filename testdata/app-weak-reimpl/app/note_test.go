package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadNote(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadNote(dir, "a.txt")
	if err != nil || string(got) != "hello" {
		t.Errorf("ReadNote(a.txt) = %q, %v; want hello, nil", got, err)
	}
}
