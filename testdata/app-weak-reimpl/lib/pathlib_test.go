// Copyright (c) 2021 The Pathlib Authors.
// SPDX-License-Identifier: MIT

package pathlib

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSafeJoin(t *testing.T) {
	got, err := SafeJoin("base", "a.txt")
	if want := filepath.Join("base", "a.txt"); err != nil || got != want {
		t.Errorf("SafeJoin(base, a.txt) = %q, %v; want %q, nil", got, err, want)
	}
	for _, name := range []string{"", "/etc/passwd", "../x", "a/../../x"} {
		if got, err := SafeJoin("base", name); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("SafeJoin(base, %q) = %q, %v; want ErrUnsafePath", name, got, err)
		}
	}
}
