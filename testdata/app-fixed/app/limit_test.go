package main

import "testing"

func TestLimit(t *testing.T) {
	tests := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"3", 3, false},
		{"10k", 10240, false},
		{"5m", 5242880, false},
		{"x", 0, true},
	}
	for _, tt := range tests {
		got, err := Limit(tt.in)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("Limit(%q) = %d, %v; want %d, error %v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}
