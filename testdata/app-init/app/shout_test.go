package main

import "testing"

func TestShout(t *testing.T) {
	got, err := Shout("abc")
	if err != nil || got != "ABC" {
		t.Errorf("Shout(abc) = %q, %v; want ABC, nil", got, err)
	}
}
