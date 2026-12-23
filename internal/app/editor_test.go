package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type memoryStore struct {
	rows     secrets.Document
	identity *identity.PrivateKey
	writes   int
	nextErr  error
}

func (s *memoryStore) Inspect(string) (identity.KeyInfo, secrets.Revision, error) {
	return identity.KeyInfo{}, secrets.Revision{}, s.nextErr
}

func (s *memoryStore) Create(_ string, rows secrets.Document, _ string, key *identity.PrivateKey) (secrets.Revision, error) {
	return s.Save(secrets.Revision{}, rows, key)
}

func (s *memoryStore) Open(string, *identity.PrivateKey) (secrets.Document, secrets.Revision, error) {
	return slices.Clone(s.rows), secrets.Revision{}, s.nextErr
}

func (s *memoryStore) Save(_ secrets.Revision, rows secrets.Document, id *identity.PrivateKey) (secrets.Revision, error) {
	var installed *secrets.DurabilityError
	if s.nextErr == nil || errors.As(s.nextErr, &installed) {
		s.rows, s.identity = slices.Clone(rows), id
		s.writes++
	}
	return secrets.Revision{}, s.nextErr
}

func TestInitializationFailure(t *testing.T) {
	dir := t.TempDir()
	path, keyPath := filepath.Join(dir, ".fort.json"), filepath.Join(t.TempDir(), "demo.private")
	store := &memoryStore{nextErr: secrets.ErrBusy}
	if _, err := Initialize(store, path, keyPath, "demo", secrets.Document{{Key: "invalid-name"}}); err == nil {
		t.Fatal("allowed invalid initial rows")
	}
	if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid initial rows wrote a private key")
	}
	if _, err := Initialize(store, path, path, "demo", nil); err == nil {
		t.Fatal("allowed shared path")
	}
	if _, err := Initialize(store, path, keyPath, "demo", nil); !errors.Is(err, secrets.ErrBusy) || !strings.Contains(err.Error(), "private key saved") {
		t.Fatal("missing partial initialization guidance")
	}
	if info, err := os.Lstat(keyPath); err != nil || info.Mode() != 0o600 {
		t.Fatal("failed setup did not preserve the owner-only private key file")
	}
	if _, err := Initialize(secrets.FileStore{}, path, keyPath, "demo", nil); !errors.Is(err, os.ErrExist) {
		t.Fatal("key collision not refused")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("orphan document")
	}
}

func TestEditValidateSearchAndSave(t *testing.T) {
	first := secrets.Entry{Key: "APP_MODE", Value: "test"}
	second := secrets.Entry{Key: "DATABASE", Value: "dummy-value"}
	store := &memoryStore{rows: secrets.Document{first, second}}
	id := generateIdentity(t)
	editor, err := OpenEditor(store, ".fort.json", id)
	if err != nil {
		t.Fatal(err)
	}
	if editor.Dirty() || !slices.Equal(editor.Find("mode"), []int{0}) || len(editor.Find("dummy-value")) != 0 {
		t.Fatal("opened rows should be clean and searchable by key only")
	}
	if key, err := editor.Key(1); key != second.Key || err != nil {
		t.Fatal("could not read only the key label")
	}
	if err := editor.Update(0, second); err == nil || editor.Dirty() {
		t.Fatal("a duplicate rename must not mutate the editable rows")
	}
	if err := editor.Add(secrets.Entry{Key: "INVALID-KEY"}); err == nil || editor.Dirty() {
		t.Fatal("an invalid variable name must be rejected")
	}
	renamed := secrets.Entry{Key: "MODE", Value: ""}
	if err := editor.Update(0, renamed); err != nil || !editor.Dirty() {
		t.Fatalf("valid rename should make the editor dirty: %v", err)
	}
	if err := editor.Update(0, first); err != nil || editor.Dirty() {
		t.Fatalf("restoring the saved row should make the editor clean: %v", err)
	}
	if err := editor.Update(0, renamed); err != nil {
		t.Fatal(err)
	}
	if err := editor.Remove(1); err != nil {
		t.Fatal(err)
	}
	if err := editor.Remove(1); !errors.Is(err, ErrRowNotFound) {
		t.Fatalf("stale row index: got %v, want ErrRowNotFound", err)
	}
	store.nextErr = secrets.ErrConflict
	if err := editor.Save(); !errors.Is(err, secrets.ErrConflict) || !editor.Dirty() || store.writes != 0 {
		t.Fatalf("save conflicts should preserve staged edits: %v", err)
	}
	store.nextErr = nil
	if err := editor.Save(); err != nil || editor.Dirty() || !slices.Equal(store.rows, []secrets.Entry{renamed}) || store.identity != id {
		t.Fatalf("save did not install edits using the unlocked identity: %v", err)
	}
	if err := editor.Save(); err != nil || store.writes != 1 {
		t.Fatalf("clean saves should not rewrite the file: %v", err)
	}
	if err := editor.Update(0, first); err != nil {
		t.Fatal(err)
	}
	if err := editor.Close(false); !errors.Is(err, ErrDiscardRequired) || editor.Locked() {
		t.Fatal("closing a dirty session must require confirmation")
	}
	if err := editor.Close(true); err != nil || !editor.Locked() || editor.key != nil || editor.rows != nil || editor.saved != nil {
		t.Fatal("confirmed discard must drop the unlocked document and identity")
	}
	if row, err := editor.Entry(0); !errors.Is(err, ErrLocked) || row != (secrets.Entry{}) {
		t.Fatal("a locked session must not expose a plaintext row")
	}
}

func TestInitializePendingSyncAndLaterEdits(t *testing.T) {
	store := &memoryStore{nextErr: &secrets.DurabilityError{Err: errors.New("sync failed")}}
	path := filepath.Join(t.TempDir(), ".fort.json")
	keyPath := filepath.Join(t.TempDir(), "demo.private")
	editor, err := Initialize(store, path, keyPath, "demo", nil)
	if err != nil || !editor.SyncPending() || editor.Dirty() || !editor.NeedsSave() {
		t.Fatalf("installed document should allow a sync retry: %v", err)
	}
	if err := editor.Close(false); !errors.Is(err, ErrDiscardRequired) {
		t.Fatal("closed without confirming the outstanding sync")
	}
	if err := editor.Add(secrets.Entry{Key: "DEMO"}); err != nil {
		t.Fatal(err)
	}
	store.nextErr = secrets.ErrBusy
	if err := editor.Save(); !errors.Is(err, secrets.ErrBusy) || !editor.SyncPending() || !editor.Dirty() {
		t.Fatal("a failed later save lost the draft or cleared the warning")
	}
	store.nextErr = nil
	if err := editor.Save(); err != nil || editor.NeedsSave() || len(store.rows) != 1 {
		t.Fatal("successful write did not resolve both edits and sync")
	}
}

func generateIdentity(t *testing.T) *identity.PrivateKey {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id
}
