package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestConcurrentInitializeDifferentFilenames(t *testing.T) {
	dir, keys := t.TempDir(), t.TempDir()
	store := secrets.FileStore{}
	type result struct {
		path, keyPath string
		err           error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for _, name := range []string{"alpha", "beta"} {
		go func() {
			path := filepath.Join(dir, name+secrets.EncryptedSuffix)
			keyPath := filepath.Join(keys, name+".private")
			<-start
			editor, err := app.Initialize(store, path, keyPath, name, nil)
			if editor != nil {
				_ = editor.Close(true)
			}
			results <- result{path, keyPath, err}
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil || (!errors.Is(loser.err, secrets.ErrBusy) && !errors.Is(loser.err, os.ErrExist)) {
		t.Fatalf("expected one successful setup and one conflict, got %v and %v", winner.err, loser.err)
	}
	if !strings.Contains(loser.err.Error(), "private key saved") || !strings.Contains(loser.err.Error(), loser.keyPath) {
		t.Fatalf("missing key recovery guidance: %v", loser.err)
	}
	_ = parseSavedKey(t, loser.keyPath)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(winner.path) {
		t.Fatalf("expected only %q, discovered %v: %v", winner.path, entries, err)
	}
	key := parseSavedKey(t, winner.keyPath)
	if _, _, err := store.Open(winner.path, key); err != nil {
		t.Fatal(err)
	}
}

func parseSavedKey(t *testing.T, path string) *identity.PrivateKey {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(data)
	lines := strings.SplitN(string(data), "\n", 4)
	if len(lines) != 4 {
		t.Fatal("generated key file is missing the key line")
	}
	key, err := identity.Parse(lines[3])
	if err != nil {
		t.Fatal(err)
	}
	return key
}
