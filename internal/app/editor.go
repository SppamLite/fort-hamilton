// Package app owns Fort's editor workflow independently of the terminal UI.
package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

var (
	ErrLocked          = errors.New("editor is locked; open the encrypted file to continue")
	ErrDiscardRequired = errors.New("there are unsaved changes; confirm discard or save first")
	ErrRowNotFound     = errors.New("secret row no longer exists")
)

type Store interface {
	Inspect(string) (identity.KeyInfo, secrets.Revision, error)
	Create(string, secrets.Document, string, *identity.PrivateKey) (secrets.Revision, error)
	Open(string, *identity.PrivateKey) (secrets.Document, secrets.Revision, error)
	Save(secrets.Revision, secrets.Document, *identity.PrivateKey) (secrets.Revision, error)
}

// Initialize persists the private key first and returns an editor for the new
// document. Never undo a successful key export: the document may already be
// visible after a directory sync error.
func Initialize(store Store, path, keyPath, name string, initial secrets.Document) (*Editor, error) {
	if err := initial.Validate(); err != nil {
		return nil, err
	}
	if err := identity.ValidateName(name); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errors.New("an encrypted file path is required")
	}
	if _, err := os.Lstat(path); err == nil {
		return nil, os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("could not check the encrypted file path")
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, errors.New("project directory is unavailable")
	}
	resolved, err := identity.ResolvePath(dir, keyPath)
	if err != nil {
		return nil, err
	}
	key, err := identity.Generate()
	if err != nil {
		return nil, err
	}
	if err := key.WritePrivate(resolved, name); err != nil {
		return nil, err
	}
	rev, err := store.Create(path, initial, name, key)
	var installed *secrets.DurabilityError
	if err != nil && !errors.As(err, &installed) {
		return nil, fmt.Errorf("private key saved to %q; keep it and check the encrypted document before retrying with a new destination: %w", resolved, err)
	}
	return &Editor{store: store, path: path, key: key, revision: rev, rows: slices.Clone(initial), saved: slices.Clone(initial), syncPending: installed != nil}, nil
}

// Editor holds one authenticated session. The caller serializes its use.
type Editor struct {
	store       Store
	path        string
	merge       *merge
	key         *identity.PrivateKey
	revision    secrets.Revision
	rows, saved secrets.Document
	syncPending bool
}

// OpenEditor authenticates the file before exposing any editable rows.
func OpenEditor(store Store, path string, id *identity.PrivateKey) (*Editor, error) {
	doc, revision, err := store.Open(path, id)
	if err != nil {
		return nil, err
	}
	return &Editor{
		store: store, path: path, key: id, revision: revision,
		rows: doc, saved: slices.Clone(doc),
	}, nil
}

func (e *Editor) Locked() bool { return e.key == nil }

// SyncPending means the installed revision may not survive a crash.
func (e *Editor) SyncPending() bool { return e.syncPending }

func (e *Editor) NeedsSave() bool { return e.syncPending || e.Dirty() }

func (e *Editor) Dirty() bool {
	return !e.Locked() && !slices.Equal(e.rows, e.saved)
}

// Find returns row indices for a case-insensitive key search. It never
// examines values. An empty query lists every row.
func (e *Editor) Find(query string) []int {
	query = strings.ToLower(query)
	var indices []int
	for i, row := range e.rows {
		if strings.Contains(strings.ToLower(row.Key), query) {
			indices = append(indices, i)
		}
	}
	return indices
}

// Key returns a row label without returning its value.
func (e *Editor) Key(index int) (string, error) {
	if err := e.checkIndex(index); err != nil {
		return "", err
	}
	return e.rows[index].Key, nil
}

// Entry returns a plaintext row for an explicit edit or reveal action.
func (e *Editor) Entry(index int) (secrets.Entry, error) {
	if err := e.checkIndex(index); err != nil {
		return secrets.Entry{}, err
	}
	return e.rows[index], nil
}

func (e *Editor) checkEditable() error {
	if e.Locked() {
		return ErrLocked
	}
	if e.merge != nil {
		return errors.New("finish or cancel the merge first")
	}
	return nil
}

func (e *Editor) Add(row secrets.Entry) error {
	if err := e.checkEditable(); err != nil {
		return err
	}
	e.rows = append(e.rows, row)
	if err := e.rows.Validate(); err != nil {
		e.rows = slices.Delete(e.rows, len(e.rows)-1, len(e.rows))
		return err
	}
	return nil
}

func (e *Editor) Update(index int, row secrets.Entry) error {
	if err := e.checkEditable(); err != nil {
		return err
	}
	if err := e.checkIndex(index); err != nil {
		return err
	}
	previous := e.rows[index]
	e.rows[index] = row
	if err := e.rows.Validate(); err != nil {
		e.rows[index] = previous
		return err
	}
	return nil
}

func (e *Editor) Remove(index int) error {
	if err := e.checkEditable(); err != nil {
		return err
	}
	if err := e.checkIndex(index); err != nil {
		return err
	}
	e.rows = slices.Delete(e.rows, index, index+1)
	return nil
}

func (e *Editor) Save() error {
	if err := e.checkEditable(); err != nil {
		return err
	}
	if !e.NeedsSave() {
		return nil
	}
	rev, err := e.store.Save(e.revision, e.rows, e.key)
	var installed *secrets.DurabilityError
	if err == nil || errors.As(err, &installed) {
		e.revision = rev
		e.syncPending = installed != nil
		clear(e.saved)
		e.saved = slices.Clone(e.rows)
	}
	return err
}

// Close drops unlocked state. Pass discard only after user confirmation.
func (e *Editor) Close(discard bool) error {
	if !discard && e.NeedsSave() {
		return ErrDiscardRequired
	}
	e.lock()
	return nil
}

func (e *Editor) checkIndex(index int) error {
	if e.Locked() {
		return ErrLocked
	}
	if index < 0 || index >= len(e.rows) {
		return ErrRowNotFound
	}
	return nil
}

func (e *Editor) lock() {
	clear(e.rows)
	clear(e.saved)
	*e = Editor{}
}

func (*Editor) String() string     { return "[Fort editor session]" }
func (e *Editor) GoString() string { return e.String() }
