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
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "fort [--file PATH] [--compose PATH]") {
		t.Fatal("help should remain available when stdout is redirected")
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
