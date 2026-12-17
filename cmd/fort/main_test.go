package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestInteractiveCommandsRequireTerminal(t *testing.T) {
	for _, args := range [][]string{nil, {"up"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "interactive terminal") {
			t.Errorf("%v should require an interactive terminal, got status %d", args, code)
		}
	}
}

func TestHelpAndVersionWithoutTerminal(t *testing.T) {
	for flag, want := range map[string]string{"--help": "  fort up\n", "--version": "fort (" + version + ")\n"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{flag}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), want) || stderr.Len() != 0 {
			t.Errorf("expected redirected output for %s, got status %d", flag, code)
		}
	}
}

func TestRejectsUnsupportedArgumentsWithoutEchoingThem(t *testing.T) {
	const private = "AGE-SECRET-KEY-TEST-DATA"
	for i, args := range [][]string{
		{"init"},
		{"key"},
		{"rotate"},
		{"rotate", "--new-key"},
		{"rename-key", "sandbox"},
		{"status"},
		{"logs"},
		{"logs", "--follow"},
		{"up", "-d"},
		{"up", "--help"},
		{"-h"},
		{"--help", "up"},
		{"--version", "up"},
		{"up", private},
		{private},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.String() != "fort: unsupported arguments; see fort --help\n" {
			t.Errorf("argument case %d was not rejected safely (status %d)", i, code)
		}
	}
}
