package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type memoryStore struct {
	principal  string
	rows       secrets.Document
	writes     int
	recipients []string
}

func (s *memoryStore) Create(_ string, rows secrets.Document, recipients []string) (secrets.Revision, error) {
	s.recipients = slices.Clone(recipients)
	return s.Save(secrets.Revision{}, rows, nil)
}

func (s *memoryStore) Open(_ string, id *identity.Identity) (secrets.Document, secrets.Revision, error) {
	if id.Recipient() != s.principal {
		return nil, secrets.Revision{}, errors.New("could not unlock the document")
	}
	return slices.Clone(s.rows), secrets.Revision{}, nil
}

func (s *memoryStore) Save(_ secrets.Revision, rows secrets.Document, _ *identity.Identity) (secrets.Revision, error) {
	s.rows = slices.Clone(rows)
	s.writes++
	return secrets.Revision{}, nil
}

func fixture(t *testing.T, status project.FileStatus, store *memoryStore) *model {
	t.Helper()
	dir := t.TempDir()
	p := project.Project{
		Dir:       dir,
		Encrypted: project.File{Path: filepath.Join(dir, "sops.json"), Status: status},
		Compose:   project.File{Path: filepath.Join(dir, "compose.yaml"), Status: project.FileRegular},
	}
	return newModel(context.Background(), Config{Project: p}, store)
}

func TestHomeShowsOnlyAvailableActions(t *testing.T) {
	m := fixture(t, project.FileMissing, nil)
	view := m.View()
	if !view.AltScreen {
		t.Fatal("the project home must use the alternate screen")
	}
	for _, label := range []string{"FORT HAMILTON", "sops.json", "compose.yaml", "Not on PATH", "Needs Podman", "Create secrets", "Manage identities"} {
		if !strings.Contains(ansi.Strip(view.Content), label) {
			t.Fatalf("home is missing %q", label)
		}
	}
	for _, title := range []string{"Launch containers", "Container status", "Stop containers"} {
		if strings.Contains(ansi.Strip(view.Content), title) {
			t.Fatalf("home shows an unavailable action: %s", title)
		}
	}
	press(m, tea.KeyUp, 0)
	if m.action != manageIdentities {
		t.Fatal("expected the menu to wrap to Manage identities")
	}
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyEnter, 0)
	if m.screen != newSecrets {
		t.Fatal("secrets creation should be available without Podman")
	}
}

func TestHomeDoesNotOfferUnlockOrCreateForAmbiguousFiles(t *testing.T) {
	m := fixture(t, project.FileAmbiguous, nil)
	if !strings.Contains(ansi.Strip(m.View().Content), "Multiple SOPS files") {
		t.Fatal("home did not explain the ambiguous file state")
	}
	if cmd := press(m, tea.KeyEnter, 0); cmd != nil || m.screen != home || !strings.Contains(m.notice, "Keep just one") {
		t.Fatal("a project with multiple SOPS files must not select or create one")
	}
}

func TestHomeFitsTerminal(t *testing.T) {
	m := fixture(t, project.FileRegular, nil)
	m.action = manageIdentities
	m.setNotice("Example warning.", true)
	for _, size := range []tea.WindowSizeMsg{
		{Width: 80, Height: 24}, {Width: 46, Height: 23}, {Width: 38, Height: 16}, {Width: 32, Height: 15}, {Width: 24, Height: 8},
	} {
		m.Update(size)
		content := m.View().Content
		if !m.tooSmall() && !strings.Contains(ansi.Strip(content), "› Manage identities") {
			t.Fatalf("selection disappeared at %d×%d", size.Width, size.Height)
		}
		lines := strings.Split(content, "\n")
		if len(lines) > size.Height {
			t.Fatalf("view exceeds terminal height at %d×%d", size.Width, size.Height)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > size.Width {
				t.Fatalf("view exceeds terminal width at %d×%d", size.Width, size.Height)
			}
		}
	}
}

func TestRecoveryPathUsesHomeShortcut(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	m := fixture(t, project.FileMissing, nil)
	press(m, tea.KeyEnter, 0)
	if !strings.HasPrefix(m.input.Value(), "~/") || !strings.HasSuffix(m.input.Value(), ".agekey") {
		t.Fatal("the recovery form should suggest a short, readable path in the home directory")
	}
	if path, err := m.keyFilePath(); err != nil || filepath.Dir(path) != home {
		t.Fatalf("the suggested path did not resolve to the home directory: %v", err)
	}
}

func TestNewSecretsPasteSaveAndReturnHome(t *testing.T) {
	store := &memoryStore{}
	m := fixture(t, project.FileMissing, store)
	keyPath := filepath.Join(t.TempDir(), "recovery.agekey")
	press(m, tea.KeyEnter, 0)
	m.input.SetValue(keyPath)
	if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("before confirming, no recovery key should be written")
	}
	if strings.Contains(m.View().Content, "age1") {
		t.Fatal("creation should not ask for a public age recipient")
	}
	cmd := press(m, tea.KeyEnter, 0)
	if m.screen != busy || cmd == nil {
		t.Fatal("key generation and export must run as a confirmed command")
	}
	m.Update(cmd())
	id, err := identity.ReadRecovery(keyPath)
	if err != nil || m.screen != editor {
		t.Fatalf("a saved recovery key should open the unsaved editor: %v", err)
	}
	if view := m.View().Content; strings.Contains(view, id.Recipient()) || strings.Contains(view, id.ExportPrivate()) {
		t.Fatal("the creation workflow must not render either half of the key pair")
	}
	press(m, 'n', tea.ModCtrl)
	m.Update(tea.PasteMsg{Content: "DEMO"})
	press(m, tea.KeyTab, 0)
	value := " dummy\r\n\ttext \" and \\ \x1b[31m "
	m.Update(tea.PasteMsg{Content: value})
	if strings.Contains(ansi.Strip(m.View().Content), "dummy") {
		t.Fatal("the value was rendered while masked")
	}
	press(m, tea.KeyEnter, 0)
	row, err := m.session.Entry(0)
	if err != nil || row != (secrets.Entry{Key: "DEMO", Value: value}) {
		t.Fatalf("pasting changed exact whitespace or escapes: %v", err)
	}
	cmd = press(m, 's', tea.ModCtrl)
	if m.screen != busy || m.session != nil || cmd == nil {
		t.Fatal("the save command must own the session while writing")
	}
	m.Update(cmd())
	if m.screen != home || m.session != nil || m.config.Project.Encrypted.Status != project.FileRegular || store.writes != 1 || !slices.Equal(store.recipients, []string{id.Recipient()}) {
		t.Fatal("creating an encrypted file should lock and return to the project home")
	}
	store.principal = id.Recipient()
	press(m, tea.KeyEnter, 0)
	press(m, 'o', tea.ModCtrl)
	if m.screen != unlockFile || m.input.Value() != keyPath {
		t.Fatal("the recovery file picker should remember the path just saved")
	}
	m.Update(press(m, tea.KeyEnter, 0)())
	if m.screen != editor || strings.Contains(m.View().Content, id.ExportPrivate()) {
		t.Fatal("the recovery file should unlock without rendering its private key")
	}
}

func TestExistingRecoveryFileDoesNotOpenDraft(t *testing.T) {
	store, id := &memoryStore{}, testIdentity(t)
	m := fixture(t, project.FileMissing, store)
	keyPath := filepath.Join(t.TempDir(), "recovery.agekey")
	if err := id.WriteRecovery(keyPath); err != nil {
		t.Fatal(err)
	}
	press(m, tea.KeyEnter, 0)
	m.input.SetValue(keyPath)
	m.Update(press(m, tea.KeyEnter, 0)())
	if m.screen != newSecrets || m.session != nil || !m.warning || !strings.Contains(m.notice, "already exists") || store.writes != 0 {
		t.Fatal("an existing key must be preserved and the user asked for another path")
	}
	got, err := identity.ReadRecovery(keyPath)
	if err != nil || got.Recipient() != id.Recipient() {
		t.Fatalf("existing recovery key was changed: %v", err)
	}
}

func TestUnlockRevealAndDiscard(t *testing.T) {
	id := testIdentity(t)
	store := &memoryStore{
		principal: id.Recipient(),
		rows:      secrets.Document{{Key: "DEMO", Value: "dummy\npassword"}},
	}
	m := fixture(t, project.FileRegular, store)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: id.ExportPrivate()})
	if strings.Contains(m.View().Content, id.ExportPrivate()) {
		t.Fatal("the private identity was rendered")
	}
	m.Update(press(m, tea.KeyEnter, 0)())
	if m.screen != editor || strings.Contains(m.View().Content, "dummy") {
		t.Fatal("opening should show the editor with masked values")
	}
	press(m, 'r', tea.ModCtrl)
	if !strings.Contains(ansi.Strip(m.View().Content), `dummy\npassword`) {
		t.Fatal("explicit reveal should show an escaped value")
	}
	press(m, 'd', 0)
	if m.screen != confirmRemove || strings.Contains(m.View().Content, "dummy") {
		t.Fatal("removal should hide the value and require confirmation")
	}
	press(m, 'y', 0)
	press(m, tea.KeyEscape, 0)
	if m.screen != confirmDiscard {
		t.Fatal("unsaved editor changes must not be discarded without confirmation")
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != editor || !m.session.Dirty() {
		t.Fatal("canceling discard should keep staged edits")
	}
	press(m, tea.KeyEscape, 0)
	press(m, 'y', 0)
	if m.screen != home || m.session != nil || store.writes != 0 {
		t.Fatal("confirmed discard must clear the editor without saving")
	}
}

func TestPrivateKeyVisibility(t *testing.T) {
	id := testIdentity(t)
	private := id.ExportPrivate()
	for _, action := range []homeAction{editSecrets, manageIdentities} {
		t.Run(actionTitles[action], func(t *testing.T) {
			m := fixture(t, project.FileRegular, &memoryStore{principal: id.Recipient()})
			m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
			m.action = action
			press(m, tea.KeyEnter, 0)
			prompt := m.screen
			contents := func() string { return ansi.Strip(m.View().Content) }
			typo := "X" + private
			m.Update(tea.PasteMsg{Content: typo})
			press(m, tea.KeyHome, 0)
			if view := contents(); !strings.Contains(view, "Ctrl+R Show private key") || !strings.Contains(view, "••••") || strings.Contains(view, "AGE-SECRET-KEY-") {
				t.Fatal("the key should start hidden with a visible show shortcut")
			}
			press(m, 'r', tea.ModCtrl)
			if view := contents(); !strings.Contains(view, "XAGE-SECRET-KEY-") || !strings.Contains(view, "Ctrl+R Hide private key") || !strings.Contains(view, "Home/End See start/end of key") || !m.View().AltScreen {
				t.Fatal("explicit reveal should show the key with navigation hints in the alternate screen")
			}
			press(m, tea.KeyEnd, 0)
			if !strings.Contains(contents(), private[len(private)-10:]) {
				t.Fatal("End should make the tail of the long key visible")
			}
			press(m, 'r', tea.ModCtrl)
			if strings.Contains(contents(), private[len(private)-10:]) || m.input.Value() != typo || m.input.Position() != len(typo) {
				t.Fatal("hiding should preserve the input and cursor without displaying the key")
			}
			press(m, 'r', tea.ModCtrl)
			if cmd := press(m, tea.KeyEnter, 0); cmd != nil || m.screen != prompt || !m.warning || m.input.Value() != typo || strings.Contains(contents(), private[len(private)-10:]) {
				t.Fatal("invalid input should remain editable but be hidden after submission")
			}
			press(m, 'r', tea.ModCtrl)
			press(m, tea.KeyHome, 0)
			press(m, tea.KeyDelete, 0)
			cmd := press(m, tea.KeyEnter, 0)
			if action == editSecrets && cmd != nil {
				m.Update(cmd())
			}
			if action == editSecrets && m.screen != editor || action == manageIdentities && (m.screen != identityResult || m.publicKey != id.Recipient()) {
				t.Fatal("the corrected key should unlock the file or show its public recipient")
			}
			if m.input.Value() != "" || strings.Contains(contents(), "AGE-SECRET-KEY-") {
				t.Fatal("valid submission should clear the private input")
			}

			press(m, tea.KeyEscape, 0)
			press(m, tea.KeyEnter, 0)
			m.Update(tea.PasteMsg{Content: private})
			press(m, 'r', tea.ModCtrl)
			press(m, tea.KeyEscape, 0)
			if m.screen != home || m.input.Value() != "" {
				t.Fatal("leaving a revealed prompt should clear the private input")
			}
			press(m, tea.KeyEnter, 0)
			if m.screen != prompt || !strings.Contains(contents(), "Ctrl+R Show private key") {
				t.Fatal("reopening the prompt should start hidden")
			}
		})
	}
}

func press(m *model, code rune, mod tea.KeyMod) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: code, Mod: mod}))
	return cmd
}

func testIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id
}
