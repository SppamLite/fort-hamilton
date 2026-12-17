package main

import (
	"bytes"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestInteractiveCommandsRequireTerminal(t *testing.T) {
	for _, args := range [][]string{nil, {"init"}, {"up"}, {"up", "-d"}, {"rotate"}, {"rotate", "--new-key"}, {"rename-key", "sandbox"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "interactive terminal") {
			t.Errorf("%v should require an interactive terminal, got status %d", args, code)
		}
	}
}

func TestHelpAndInvalidArguments(t *testing.T) {
	for _, command := range []string{"init", "key", "up", "rotate", "rename-key"} {
		var stdout, stderr bytes.Buffer
		if run([]string{command, "--help"}, &stdout, &stderr) != 0 || !strings.Contains(stdout.String(), "fort "+command) {
			t.Fatalf("no redirected help for %s", command)
		}
	}
	for _, term := range []string{"--compose", "fort down", "recipient", "--save-key", "age ", "X25519", "ML-KEM", "quantum"} {
		if strings.Contains(usage, term) {
			t.Errorf("unexpected help text: %q", term)
		}
	}
	key, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	private := key.ExportPrivate()
	for i, args := range [][]string{
		{"up", "--key-file", private},
		{"up", "--compose", "other.yaml"},
		{"--file", "other.json"},
		{"init", "--save-key", private},
		{"init", "--recipient", private},
		{"key", private},
		{"rotate", "--new-key", private},
		{"rename-key"},
		{"rename-key", "../foo"},
		{"rename-key", private},
		{private},
	} {
		var stdout, stderr bytes.Buffer
		if run(args, &stdout, &stderr) != 2 || strings.Contains(stdout.String()+stderr.String(), private[:20]) {
			t.Errorf("invalid arguments case %d was not rejected safely", i)
		}
	}
}

func TestKeyPrintsCompletePublicDetailsOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	if run([]string{"key"}, &stdout, &stderr) != 1 || stdout.Len() != 0 {
		t.Fatal("key should fail when .fort.json is missing")
	}
	key, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (secrets.FileStore{}).Create(".fort.json", nil, "sandbox", key); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if run([]string{"key"}, &stdout, &stderr) != 0 || stderr.Len() != 0 {
		t.Fatal("key inspection failed")
	}
	for _, part := range []string{"not verified", "Key name: sandbox", "Fingerprint: " + identity.Fingerprint(key.PublicKey()), "Public key: " + key.PublicKey()} {
		if !strings.Contains(stdout.String(), part) {
			t.Fatal("key inspection omitted public details")
		}
	}
	if strings.Contains(stdout.String(), key.ExportPrivate()[:20]) {
		t.Fatal("key inspection printed private data")
	}
}
