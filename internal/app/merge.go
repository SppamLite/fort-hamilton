package app

import (
	"errors"
	"slices"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

// Conflict describes the next choice without exposing either value.
type Conflict struct {
	Name                      string
	LocalDeleted, DiskDeleted bool
	Number, Total             int
}

type choice struct {
	index       int
	local, disk secrets.Entry
}

type merge struct {
	disk, draft secrets.Document
	revision    secrets.Revision
	choices     []choice
	next        int
}

func byName(rows secrets.Document) map[string]secrets.Entry {
	entries := make(map[string]secrets.Entry, len(rows))
	for _, row := range rows {
		entries[row.Key] = row
	}
	return entries
}

// BeginMerge authenticates the latest file with the session key. Keep the
// original draft intact until all decisions and document limits are checked.
func (e *Editor) BeginMerge() error {
	if err := e.checkEditable(); err != nil {
		return err
	}
	disk, revision, err := e.store.Open(e.path, e.key)
	if err != nil {
		return err
	}
	m := &merge{disk: disk, revision: revision}
	base, local, latest := byName(e.saved), byName(e.rows), byName(disk)
	// A missing map entry has an empty key, distinct from an empty value.
	// Preserve disk order, then append local-only names in draft order.
	add := func(name string) {
		before, ours, theirs := base[name], local[name], latest[name]
		switch {
		case ours == before || ours == theirs:
			m.draft = append(m.draft, theirs)
		case theirs == before:
			m.draft = append(m.draft, ours)
		default:
			m.choices = append(m.choices, choice{len(m.draft), ours, theirs})
			m.draft = append(m.draft, secrets.Entry{})
		}
	}
	for _, row := range disk {
		add(row.Key)
	}
	for _, row := range e.rows {
		if _, exists := latest[row.Key]; !exists {
			add(row.Key)
		}
	}
	e.merge = m
	return e.finishMerge()
}

func (e *Editor) Conflict() (Conflict, bool) {
	m := e.merge
	if m == nil {
		return Conflict{}, false
	}
	c := m.choices[m.next]
	name := c.local.Key
	if name == "" {
		name = c.disk.Key
	}
	return Conflict{
		Name: name, LocalDeleted: c.local.Key == "", DiskDeleted: c.disk.Key == "",
		Number: m.next + 1, Total: len(m.choices),
	}, true
}

func (e *Editor) ResolveConflict(keepLocal bool) error {
	m := e.merge
	if m == nil {
		return errors.New("no edit conflict to resolve")
	}
	c := m.choices[m.next]
	m.draft[c.index] = c.disk
	if keepLocal {
		m.draft[c.index] = c.local
	}
	m.next++
	return e.finishMerge()
}

func (e *Editor) CancelMerge() { e.merge = nil }

func (e *Editor) finishMerge() error {
	m := e.merge
	if m.next < len(m.choices) {
		return nil
	}
	e.merge = nil
	rows := slices.DeleteFunc(m.draft, func(row secrets.Entry) bool { return row.Key == "" })
	if err := rows.Validate(); err != nil {
		return err
	}
	e.saved, e.rows, e.revision = m.disk, rows, m.revision
	e.syncPending = false
	return nil
}
