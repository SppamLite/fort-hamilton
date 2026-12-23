package project

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestProbeLinger(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if got := ProbeLinger(t.Context()); got != LingerUnavailable {
		t.Fatalf("missing loginctl: got %v", got)
	}
	const prefix = `#!/bin/sh
[ "$PWD" = / ] || exit 2
[ "$*" = "show-user `
	script := prefix + strconv.Itoa(os.Getuid()) + ` --property=Linger --value" ] || exit 2
`
	for _, tc := range []struct {
		command string
		want    LingerStatus
	}{
		{"echo yes", LingerEnabled},
		{"echo no", LingerDisabled},
		{"echo no; exit 1", LingerUnknown},
		{"echo unexpected", LingerUnknown},
		{"exec /bin/sleep 5", LingerUnknown},
	} {
		if err := os.WriteFile(filepath.Join(bin, "loginctl"), []byte(script+tc.command), 0o700); err != nil { //nolint:gosec // Executable test stub in a private directory.
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		got := ProbeLinger(ctx)
		err := ctx.Err()
		cancel()
		if got != tc.want || err != nil {
			t.Fatalf("%s: got %v, want %v, parent context: %v", tc.command, got, tc.want, err)
		}
	}
}
