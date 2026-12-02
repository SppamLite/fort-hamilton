package sops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestExample(t *testing.T) {
	ciphertext, id, want := readExample(t)
	wantDocument(t, ciphertext, id, want)
}

func readExample(t *testing.T) ([]byte, *identity.Identity, secrets.Document) {
	t.Helper()
	const dir = "../../../examples/secrets"
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	id, err := identity.ReadRecovery(filepath.Join(dir, "demo.agekey"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(read("demo-recipient.txt"))); got != id.Recipient() {
		t.Fatal("demo recipient does not match the recovery key")
	}

	// The committed fixture uses literal NAME=value lines, not general dotenv syntax.
	var want secrets.Document
	for line := range strings.SplitSeq(string(read(".env.example")), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatal("expected NAME=value in .env.example")
		}
		want = append(want, secrets.Entry{Key: key, Value: value})
	}
	if len(want) == 0 {
		t.Fatal(".env.example is missing demo variables")
	}
	if err := want.Validate(); err != nil {
		t.Fatalf("invalid .env.example: %v", err)
	}
	return read("sops.json"), id, want
}
