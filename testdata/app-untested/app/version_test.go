package main

import "testing"

func TestVersion(t *testing.T) {
	if got := Version(); got != "1.0.0" {
		t.Errorf("Version() = %q, want %q", got, "1.0.0")
	}
}
