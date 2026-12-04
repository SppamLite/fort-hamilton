package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectionArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"status", "--help"}, 0, "fort status\n"},
		{[]string{"logs", "-h"}, 0, "fort logs [--follow]"},
		{[]string{"status", "--follow"}, 2, "invalid arguments"},
		{[]string{"logs", "--private-input"}, 2, "invalid arguments"},
		{[]string{"logs"}, 1, "interactive terminal"},
		{[]string{"logs", "--follow"}, 1, "interactive terminal"},
	} {
		var out, stderr bytes.Buffer
		code := run(tc.args, &out, &stderr)
		text := out.String() + stderr.String()
		if code != tc.code || !strings.Contains(text, tc.want) || strings.Contains(text, "--private-input") {
			t.Errorf("%v: exit %d, output %q; want exit %d and %q", tc.args, code, text, tc.code, tc.want)
		}
	}
}

func TestInspectServicesWithoutSecrets(t *testing.T) {
	t.Chdir(t.TempDir())
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile("compose.yaml", []byte("invalid: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	const stub = `#!/bin/sh
set -eu
[ "$1" = --remote=false ]
case "$2" in
info) echo true;;
ps)
  [ "$3" = --all ]
  scope=${5#label=io.podman.compose.project=}
  printf '[{"Id":"%s","Names":["api"],"State":"exited","Labels":{"io.podman.compose.project":"%s"}}]\n' 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' "$scope";;
logs)
  [ "$3 $4" = '--tail 100' ]
  [ "$5" = '--follow' ]
  [ "$6" = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' ]
  echo 'selected log output';;
*) exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte(stub), 0o700); err != nil { //nolint:gosec // The test owns the executable stub.
		t.Fatal(err)
	}

	var out, stderr bytes.Buffer
	if code := run([]string{"status"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"api"  [exited]`) {
		t.Fatalf("status exit %d, output %q, error %q", code, &out, &stderr)
	}

	out.Reset()
	err := displayServices(t.Context(), true, true, strings.NewReader("99\n1\n"), &out)
	if err != nil || !strings.Contains(out.String(), "1. \"api\"  [exited]") ||
		!strings.Contains(out.String(), "Enter a number from 1 to 1.") || !strings.Contains(out.String(), "selected log output") {
		t.Fatalf("logs output %q, error %v", &out, err)
	}

	out.Reset()
	err = displayServices(t.Context(), true, false, strings.NewReader("\n"), &out)
	if err != nil || !strings.Contains(out.String(), "Enter to cancel") || strings.Contains(out.String(), "selected log output") {
		t.Fatalf("canceled logs output %q, error %v", &out, err)
	}
}
