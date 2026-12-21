package smoke

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

// TestLaunchFixtures runs standalone or hands off to fort-up.py, which owns
// the temporary directory until the PTY and container checks have finished.
func TestLaunchFixtures(t *testing.T) {
	root := os.Getenv("FORT_SMOKE_DIR")
	if root == "" {
		root = t.TempDir()
	}
	dir := filepath.Join(root, "fixtures")
	if err := os.Mkdir(dir, 0o700); err != nil { //nolint:gosec // G703: the smoke runner explicitly selects the test root; creation is exclusive.
		t.Fatal(err)
	}

	const name = "fort-smoke"
	generate := func(filename string) *identity.PrivateKey {
		t.Helper()
		key, err := identity.Generate()
		if err != nil {
			t.Fatal(err)
		}
		if err := key.WritePrivate(filepath.Join(dir, filename), name); err != nil {
			t.Fatal(err)
		}
		return key
	}
	key := generate("launch.private")
	generate("wrong.private") // Same descriptive name, different key pair.

	store := secrets.FileStore{}
	for _, fixture := range []struct{ file, token string }{
		{"initial.json", "private-sample-env"},
		{"rotated.json", "private-sample-rotated"},
	} {
		path := filepath.Join(dir, fixture.file)
		doc := secrets.Document{
			{Key: "API_TOKEN", Value: fixture.token},
			{Key: "APP_ENV", Value: ` private-sample-first 'one' "two" \next `},
			{Key: "OPTIONAL_VALUE", Value: ""},
		}
		if _, err := store.Create(path, doc, name, key); err != nil {
			t.Fatal(err)
		}
		got, _, err := store.Open(path, key)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, doc) {
			t.Fatal("unexpected smoke environment after unlock")
		}
	}
}
