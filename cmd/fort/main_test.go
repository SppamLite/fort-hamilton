package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/secrets/sops"
)

func TestHomeRequiresTerminal(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "interactive terminal") {
		t.Fatal("bare fort should explain why a redirected session cannot open the project home")
	}
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "fort up\n") || strings.Contains(stdout.String(), "--compose") {
		t.Fatal("help should remain available when stdout is redirected")
	}
}

func TestUpKeepsInteractiveConfirmationWithoutOptions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"up", "--help"}, 0, "fort up\n"},
		{[]string{"up"}, 1, "interactive terminal"},
		{[]string{"up", "-d"}, 1, "interactive terminal"},
		{[]string{"up", "--key-file", "AGE-SECRET-KEY-dummy"}, 2, "run fort up from the project directory"},
		{[]string{"up", "--compose", "other.yaml"}, 2, "run fort up from the project directory"},
		{[]string{"--file", "other.json"}, 2, "unsupported arguments"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(tc.args, &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != tc.code || !strings.Contains(output, tc.want) || strings.Contains(output, "AGE-SECRET-KEY-") {
			t.Errorf("fort up exit = %d, want %d and a sanitized message containing %q", code, tc.code, tc.want)
		}
	}
}

func TestInitCreatesEncryptedFile(t *testing.T) {
	t.Chdir(t.TempDir())
	first, second, wrong := newIdentity(t), newIdentity(t), newIdentity(t)
	args := []string{"init", "--recipient", first.Recipient(), "--recipient", second.Recipient()}
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("fort init exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `Created "sops.json"`) {
		t.Fatal("fort init did not confirm the created path")
	}
	store := secrets.NewFileStore(sops.Codec{})
	for _, id := range []*identity.Identity{first, second} {
		doc, _, err := store.Open("sops.json", id)
		if err != nil || len(doc) != 0 {
			t.Fatalf("authorized identity did not open an empty document: %v", err)
		}
	}
	if _, _, err := store.Open("sops.json", wrong); !errors.Is(err, sops.ErrUnlock) {
		t.Fatalf("unauthorized identity: got %v, want ErrUnlock", err)
	}
	file, err := os.ReadFile("sops.json")
	if err != nil {
		t.Fatal(err)
	}
	if code := run(args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "already exists") {
		t.Fatal("fort init did not refuse to overwrite the existing file")
	}
	if after, err := os.ReadFile("sops.json"); err != nil || !bytes.Equal(file, after) {
		t.Fatalf("fort init changed the existing file: %v", err)
	}
}

func TestInitDoesNotCreateDefaultBesideNamedSOPSFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("sandbox.sops.json", []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"init", "--save-key", "new.agekey"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "already exists") {
		t.Fatalf("init did not protect the existing project: exit %d, %q", code, stderr.String())
	}
	for _, path := range []string{"sops.json", "new.agekey"} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected output at %q: %v", path, err)
		}
	}
}

func TestInitGeneratesRecoveryKey(t *testing.T) {
	dir := t.TempDir()
	keyPath, path := filepath.Join(dir, "recovery.agekey"), filepath.Join(dir, "sops.json")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"init", "--save-key", keyPath, "--file", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("fort init with a generated key exited %d: %s", code, stderr.String())
	}
	id, err := identity.ReadRecovery(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if output := stdout.String() + stderr.String(); strings.Contains(output, id.Recipient()) || strings.Contains(output, id.ExportPrivate()) {
		t.Fatal("fort init displayed part of the generated key pair")
	}
	if doc, _, err := secrets.NewFileStore(sops.Codec{}).Open(path, id); err != nil || len(doc) != 0 {
		t.Fatalf("the recovery file could not unlock the empty encrypted document: %v", err)
	}
	unused := filepath.Join(dir, "unused.agekey")
	if code := run([]string{"init", "--save-key", unused, "--file", path}, &stdout, &stderr); code != 1 {
		t.Fatal("fort init did not reject the existing encrypted file")
	}
	if _, err := os.Stat(unused); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an existing encrypted file should not trigger key generation: %v", err)
	}
}

func TestInitRejectsPrivateKeyWithoutEcho(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	id := newIdentity(t)
	private := id.ExportPrivate()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"init", "--file", path, "--recipient", private}, &stdout, &stderr); code != 2 {
		t.Fatal("fort init did not reject a private key")
	}
	if strings.Contains(stdout.String()+stderr.String(), private) {
		t.Fatal("fort init echoed the private key")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("validation failure should not create a file: %v", err)
	}
	if code := run([]string{"init", "--file", path, "--recipient", id.Recipient()}, &stdout, &stderr); code != 0 {
		t.Fatalf("fort init with a custom path exited %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("custom file was not created: %v", err)
	}
}

func newIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id
}
