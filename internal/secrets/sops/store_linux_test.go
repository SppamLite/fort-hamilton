package sops_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/secrets/sops"
)

func TestFileStoreWithSOPS(t *testing.T) {
	first, second, wrong := newIdentity(t), newIdentity(t), newIdentity(t)
	path := filepath.Join(t.TempDir(), "sops.json")
	store := secrets.NewFileStore(codec)
	original := secrets.Document{{Key: "DEMO", Value: "dummy value for the file store"}}
	if _, err := store.Create(path, original, []string{first.Recipient(), second.Recipient()}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, []byte(original[0].Value)) {
		t.Fatal("the original file contains plaintext")
	}
	opened, rev, err := store.Open(path, first)
	if err != nil || !reflect.DeepEqual(opened, original) {
		t.Fatalf("Open failed or returned a different document: %v", err)
	}

	updated := secrets.Document{{Key: "DEMO_RENAMED", Value: "a new dummy value for the file store"}}
	if _, err := store.Save(rev, updated, wrong); !errors.Is(err, sops.ErrUnlock) {
		t.Fatalf("Save with an unauthorized identity: got %v, want ErrUnlock", err)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, unchanged) {
		t.Fatalf("failed Save changed the original file: %v", err)
	}
	if _, err := store.Save(rev, updated, first); err != nil {
		t.Fatal(err)
	}
	opened, _, err = store.Open(path, second)
	if err != nil || !reflect.DeepEqual(opened, updated) {
		t.Fatalf("original second recipient could not open the edited file: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(updated[0].Value)) {
		t.Fatal("the edited file contains plaintext")
	}
}
