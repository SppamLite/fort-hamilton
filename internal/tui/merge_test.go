package tui

import (
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestResolveConcurrentEdits(t *testing.T) {
	m, key := existing(t)
	complete(t, m, m.open(key))
	path := m.config.Project.Encrypted.Path
	local := secrets.Entry{Key: "DEMO", Value: "private-local"}
	if err := m.session.Update(0, local); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Remove(1); err != nil {
		t.Fatal(err)
	}
	_, rev, err := m.store.Open(path, key)
	if err != nil {
		t.Fatal(err)
	}
	disk := secrets.Document{{Key: "DEMO", Value: "private-other"}, {Key: "EMPTY", Value: "private-changed"}}
	rev, err = m.store.Save(rev, disk, key)
	if err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		press(m, tea.KeyTab, tea.ModShift)
		complete(t, m, press(m, tea.KeyEnter, 0))
	}
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	save()
	press(m, tea.KeyEnter, 0)
	if view := rendered(t, m); m.screen != resolveConflict || !strings.Contains(view, "DEMO") || strings.Contains(view, "private-") {
		t.Fatal("expected a masked conflict with no default choice")
	}
	press(m, 'd', 0)
	if view := rendered(t, m); !strings.Contains(view, "EMPTY") || !strings.Contains(view, "Delete") || strings.Contains(view, "private-") {
		t.Fatal("missing deletion choice or unmasked conflict")
	}
	press(m, tea.KeyEscape, 0)
	if row, err := m.session.Entry(0); err != nil || row != local || m.screen != editor || len(m.session.Find("")) != 1 {
		t.Fatal("cancel did not restore the original draft")
	}
	save()
	press(m, 'l', 0)
	press(m, 'd', 0)
	if m.screen != editor || !m.session.Dirty() || !strings.Contains(m.notice, "save again") {
		t.Fatal("expected an unsaved merge for review")
	}
	if err := rev.Check(); err != nil {
		t.Fatal("merge overwrote the file before Save")
	}
	// A third change after review must trigger another merge, not a force save.
	disk = append(disk, secrets.Entry{Key: "THIRD", Value: "private-third"})
	rev, err = m.store.Save(rev, disk, key)
	if err != nil {
		t.Fatal(err)
	}
	save()
	if m.screen != editor || !m.session.Dirty() || rev.Check() != nil || len(m.session.Find("THIRD")) != 1 {
		t.Fatal("missed a change after review")
	}
	save()
	got, _, err := m.store.Open(path, key)
	if err != nil || !slices.Equal(got, secrets.Document{local, disk[1], disk[2]}) || m.session.Dirty() {
		t.Fatal("saved document does not match the reviewed choices")
	}
	files, err := os.ReadDir(m.config.Project.Dir)
	if err != nil || len(files) != 1 || files[0].Name() != ".fort.json" {
		t.Fatal("unexpected file after reconciliation")
	}
}

func TestConflictAfterKeyReplacementKeepsDraft(t *testing.T) {
	m, key := existing(t)
	complete(t, m, m.open(key))
	path := m.config.Project.Encrypted.Path
	_, rev, err := m.store.Open(path, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.store.Rotate(rev, key, testKey(t), "replacement", nil); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Add(secrets.Entry{Key: "LOCAL", Value: "private-draft"}); err != nil {
		t.Fatal(err)
	}
	complete(t, m, m.save())
	if m.screen != editor || !m.warning || !m.session.Dirty() || len(m.session.Find("LOCAL")) != 1 || strings.Contains(rendered(t, m), "private-draft") {
		t.Fatal("failed authentication must preserve the masked draft")
	}
}
