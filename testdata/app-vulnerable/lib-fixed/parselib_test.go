// Copyright (c) 2022 The Parselib Authors.
// SPDX-License-Identifier: MIT

package parselib

import (
	"errors"
	"testing"
)

func TestParseSizeEmpty(t *testing.T) {
	if _, err := ParseSize(""); !errors.Is(err, ErrEmpty) {
		t.Errorf("ParseSize(\"\") error = %v, want ErrEmpty", err)
	}
}

func TestParseDurationEmpty(t *testing.T) {
	if _, err := ParseDuration(""); !errors.Is(err, ErrEmpty) {
		t.Errorf("ParseDuration(\"\") error = %v, want ErrEmpty", err)
	}
}
