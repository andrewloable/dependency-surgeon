package main

import "testing"

func TestWelcome(t *testing.T) {
	want := "Hello, Ada Lovelace!"
	if got := Welcome("  Ada   Lovelace "); got != want {
		t.Errorf("Welcome() = %q, want %q", got, want)
	}
}
