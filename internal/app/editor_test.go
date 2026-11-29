package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type memoryStore struct {
	rows       secrets.Document
	path       string
	recipients []string
	identity   *identity.Identity
	writes     int
	nextErr    error
}

func (s *memoryStore) Create(path string, rows secrets.Document, recipients []string) (secrets.Revision, error) {
	s.path = path
	s.recipients = slices.Clone(recipients)
	return s.Save(secrets.Revision{}, rows, nil)
}

func (s *memoryStore) Open(string, *identity.Identity) (secrets.Document, secrets.Revision, error) {
	return slices.Clone(s.rows), secrets.Revision{}, s.nextErr
}

func (s *memoryStore) Save(_ secrets.Revision, rows secrets.Document, id *identity.Identity) (secrets.Revision, error) {
	var installed *secrets.DurabilityError
	if s.nextErr == nil || errors.As(s.nextErr, &installed) {
		s.rows, s.identity = slices.Clone(rows), id
		s.writes++
	}
	return secrets.Revision{}, s.nextErr
}

func TestNewEditorSavesDraftAndLocks(t *testing.T) {
	store, id := &memoryStore{}, generateIdentity(t)
	path := filepath.Join(t.TempDir(), "sops.json")
	editor, err := NewEditor(store, path, []string{" " + id.Recipient() + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	if !editor.Dirty() || editor.Locked() || store.writes != 0 {
		t.Fatal("new draft should be editable without creating a file")
	}
	if err := editor.Close(false); !errors.Is(err, ErrDiscardRequired) {
		t.Fatalf("close without confirmation: got %v, want ErrDiscardRequired", err)
	}
	row := secrets.Entry{Key: "NEW_VALUE", Value: " spaces and\nnewlines "}
	if err := editor.Add(row); err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); err != nil {
		t.Fatal(err)
	}
	if !editor.Locked() || editor.Dirty() || len(editor.Find("")) != 0 {
		t.Fatal("saving a new file should lock and clear the session")
	}
	if store.writes != 1 || !slices.Equal(store.rows, []secrets.Entry{row}) || store.path != path || !slices.Equal(store.recipients, []string{id.Recipient()}) || store.identity != nil {
		t.Fatal("draft was not saved to the selected path with public recipients only")
	}
	if err := editor.Save(); !errors.Is(err, ErrLocked) {
		t.Fatalf("save after lock: got %v, want ErrLocked", err)
	}
}

func TestRecoveryMustNotShareEncryptedDestination(t *testing.T) {
	dir := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{}
	path := filepath.Join(dir, "sops.json")
	for _, candidate := range []string{path, filepath.Join(alias, "sops.json")} {
		if _, err := NewEditorWithRecovery(store, path, candidate); err == nil {
			t.Fatal("a private key must not be written to the encrypted file path")
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("refused generation changed the encrypted destination: %v", err)
	}
}

func TestEditValidateSearchAndSave(t *testing.T) {
	first := secrets.Entry{Key: "APP_MODE", Value: "test"}
	second := secrets.Entry{Key: "DATABASE", Value: "dummy-value"}
	store := &memoryStore{rows: secrets.Document{first, second}}
	id := generateIdentity(t)
	editor, err := OpenEditor(store, "sops.json", id)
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
	if err := editor.Add(secrets.Entry{Key: "KEY_unencrypted"}); err == nil || editor.Dirty() {
		t.Fatal("a key that SOPS would leave unencrypted must be rejected")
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
	if err := editor.Close(true); err != nil || !editor.Locked() || editor.identity != nil || editor.rows != nil || editor.saved != nil {
		t.Fatal("confirmed discard must drop the unlocked document and identity")
	}
	if row, err := editor.Entry(0); !errors.Is(err, ErrLocked) || row != (secrets.Entry{}) {
		t.Fatal("a locked session must not expose a plaintext row")
	}
}

func TestDurabilityWarningDoesNotLeaveCreatedDraftDirty(t *testing.T) {
	id := generateIdentity(t)
	warning := &secrets.DurabilityError{Err: errors.New("test directory sync failure")}
	store := &memoryStore{nextErr: warning}
	editor, err := NewEditor(store, "sops.json", []string{id.Recipient()})
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); !errors.Is(err, warning) || !editor.Locked() || store.writes != 1 {
		t.Fatal("a directory sync failure must report a warning without retrying creation")
	}
}

func generateIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id
}
