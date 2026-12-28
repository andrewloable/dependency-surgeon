package main

import "testing"

func TestLabel(t *testing.T) {
	want := "Lovelace, Ada"
	if got := Label("Ada", "Lovelace"); got != want {
		t.Errorf("Label() = %q, want %q", got, want)
	}
}
