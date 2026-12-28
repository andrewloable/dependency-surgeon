package main

import "testing"

func TestTitle(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"short", "Hello, World!", "hello-world"},
		{"symbols", "  --A  B--  ", "a-b"},
		{"long", "The quick brown fox jumps over", "the-quick-brown-fox-"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Title(tt.in); got != tt.want {
				t.Errorf("Title(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
