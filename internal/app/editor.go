// Package app owns Fort's editor workflow independently of the terminal UI.
package app

import (
	"errors"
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
	Create(string, secrets.Document, []string) (secrets.Revision, error)
	Open(string, *identity.Identity) (secrets.Document, secrets.Revision, error)
	Save(secrets.Revision, secrets.Document, *identity.Identity) (secrets.Revision, error)
}

type editorState uint8

const (
	locked editorState = iota
	drafting
	unlocked
)

// Editor holds one in-memory editing session. The caller serializes its use.
type Editor struct {
	store      Store
	state      editorState
	path       string
	identity   *identity.Identity
	recipients []string
	revision   secrets.Revision
	rows       secrets.Document
	saved      secrets.Document
}

// NewEditor starts a draft. No file is written until the first Save.
func NewEditor(store Store, path string, recipients []string) (*Editor, error) {
	if path == "" {
		return nil, errors.New("an encrypted file path is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	canonical, err := identity.ParseRecipients(recipients)
	if err != nil {
		return nil, err
	}
	return &Editor{store: store, state: drafting, path: abs, recipients: canonical}, nil
}

// OpenEditor authenticates the file before exposing any editable rows.
func OpenEditor(store Store, path string, id *identity.Identity) (*Editor, error) {
	doc, revision, err := store.Open(path, id)
	if err != nil {
		return nil, err
	}
	return &Editor{
		store: store, state: unlocked, identity: id, revision: revision,
		rows: doc, saved: slices.Clone(doc),
	}, nil
}

func (e *Editor) Locked() bool { return e.state == locked }

func (e *Editor) Dirty() bool {
	return e.state == drafting || (e.state == unlocked && !slices.Equal(e.rows, e.saved))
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

func (e *Editor) Add(row secrets.Entry) error {
	if e.Locked() {
		return ErrLocked
	}
	e.rows = append(e.rows, row)
	if err := e.rows.Validate(); err != nil {
		e.rows = slices.Delete(e.rows, len(e.rows)-1, len(e.rows))
		return err
	}
	return nil
}

func (e *Editor) Update(index int, row secrets.Entry) error {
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
	if err := e.checkIndex(index); err != nil {
		return err
	}
	e.rows = slices.Delete(e.rows, index, index+1)
	return nil
}

func (e *Editor) Save() error {
	if e.Locked() {
		return ErrLocked
	}
	if !e.Dirty() {
		return nil
	}
	var rev secrets.Revision
	var err error
	if e.state == drafting {
		_, err = e.store.Create(e.path, e.rows, e.recipients)
	} else {
		rev, err = e.store.Save(e.revision, e.rows, e.identity)
	}
	var installed *secrets.DurabilityError
	if err != nil && !errors.As(err, &installed) {
		return err
	}
	if e.state == drafting {
		// Creation needs only recipients. Further edits require a private
		// identity and a fresh authenticated open.
		e.lock()
	} else {
		e.revision = rev
		clear(e.saved)
		e.saved = slices.Clone(e.rows)
	}
	return err
}

// Close drops unlocked state. Pass discard only after user confirmation.
func (e *Editor) Close(discard bool) error {
	if !discard && e.Dirty() {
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
