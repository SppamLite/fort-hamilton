package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"other", "site"},
		{"stage-homepage"},
		{"stage-homepage", ""},
		{"stage-homepage", "site", "extra"},
		{"check-packages", ""},
		{"check-packages", "v1.2.3", "extra"},
		{"verify-apt", ""},
		{"verify-apt", "one", "two"},
		{"promote-apt", "--confirm"},
		{"promote-apt", "--publish", "v1.2.3"},
		{"promote-apt", "--confirm", "v1.2.3", "extra"},
	} {
		var stderr bytes.Buffer
		if code := run(t.Context(), args, &stderr); code != 2 || !strings.Contains(stderr.String(), "Usage:") {
			t.Errorf("run(%q) = %d, %q", args, code, stderr.String())
		}
	}
}
