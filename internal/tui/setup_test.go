package tui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func parseSavedKey(t *testing.T, path string) *identity.PrivateKey {
	t.Helper()
	data := readFile(t, path)
	defer clear(data)
	lines := bytes.SplitN(data, []byte{'\n'}, 4)
	if len(lines) != 4 {
		t.Fatal("generated key file is missing the key line")
	}
	key, err := identity.Parse(string(lines[3]))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestSetupNamesBothFilesAndOpensEditor(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	m := fixture(t, project.FileMissing)
	press(m, tea.KeyEnter, 0)
	if m.screen != keyName || m.input.Placeholder != filepath.Base(m.config.Project.Dir) {
		t.Fatal("setup did not suggest the project directory name")
	}
	const name = "bath-beach-sandbox"
	m.Update(tea.PasteMsg{Content: name})
	press(m, tea.KeyEnter, 0)
	private := filepath.Join(config, "fort", "keys", name+".private")
	encrypted := filepath.Join(m.config.Project.Dir, name+".fort.json")
	if m.screen != keyPath || m.input.Placeholder != private {
		t.Fatal("setup did not suggest the private key filename")
	}
	press(m, tea.KeyEnter, 0)
	if m.screen != confirmSetup || m.setup.path != private || !strings.Contains(readReview(t, m), encrypted) {
		t.Fatal("setup did not review both destinations")
	}
	for _, output := range []string{private, encrypted} {
		if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("setup wrote a file before confirmation")
		}
	}
	complete(t, m, press(m, 'y', 0))
	if m.screen != editor || m.session == nil || m.config.Project.Encrypted.Path != encrypted || !strings.Contains(rendered(t, m), "Back it up") {
		t.Fatal("setup did not open the new document in the editor and show backup instructions")
	}
	key := parseSavedKey(t, private)
	doc := secrets.Document{{Key: "APP_TOKEN", Value: "dummy"}}
	if err := m.session.Add(doc[0]); err != nil {
		t.Fatal(err)
	}
	press(m, tea.KeyTab, tea.ModShift)
	complete(t, m, press(m, tea.KeyEnter, 0))
	opened, _, err := m.store.Open(encrypted, key)
	if err != nil || !slices.Equal(opened, doc) {
		t.Fatal("saved document did not open with the generated private key")
	}
	if _, err := os.Stat(filepath.Join(m.config.Project.Dir, ".fort.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("setup also wrote a legacy file")
	}
	press(m, tea.KeyEscape, 0)
	press(m, tea.KeyEnter, 0)
	if m.screen != unlock || len(m.private.data) != 0 {
		t.Fatal("reopening the editor should require an unlock")
	}
}

func TestSetupRejectsPrivateKeyInPublicFields(t *testing.T) {
	m := fixture(t, project.FileMissing)
	key := testKey(t).ExportPrivate()
	press(m, tea.KeyEnter, 0)
	for _, screen := range []screen{keyName, keyPath} {
		for _, input := range []string{key, "bad\x1b[31mname"} {
			m.Update(tea.PasteMsg{Content: input})
			press(m, tea.KeyEnter, 0)
			if !m.warning || m.screen != screen || strings.Contains(rendered(t, m), key[:20]) {
				t.Fatal("unsafe paste was echoed or silently used a default")
			}
			press(m, 'u', tea.ModCtrl)
		}
		for _, r := range key {
			m.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
		}
		if !m.warning || m.input.Value() != "" || strings.Contains(rendered(t, m), key[len(key)-16:]) {
			t.Fatal("private input was retained in a public field")
		}
		press(m, 'u', tea.ModCtrl)
		press(m, tea.KeyEnter, 0)
	}
}

func TestCustomSetupCancellationAndCollision(t *testing.T) {
	m := fixture(t, project.FileMissing)
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: "../bad"})
	press(m, tea.KeyEnter, 0)
	if m.screen != keyName || !m.warning {
		t.Fatal("invalid key name succeeded")
	}
	m.input.Reset()
	m.Update(tea.PasteMsg{Content: "custom"})
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: "~/my.private"})
	press(m, tea.KeyEnter, 0)
	path := filepath.Join(homeDir, "my.private")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if m.setup.path != path || !strings.Contains(strings.ReplaceAll(rendered(t, m), "\n", ""), path) {
		t.Fatal("setup did not display the resolved path")
	}
	press(m, tea.KeyEscape, 0)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) || m.screen != home {
		t.Fatal("cancel did not preserve the destination")
	}
	original := testKey(t)
	if err := original.WritePrivate(path, "original"); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, path)
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: path})
	press(m, tea.KeyEnter, 0)
	complete(t, m, press(m, 'y', 0))
	if !m.warning || !bytes.Equal(before, readFile(t, path)) {
		t.Fatal("setup overwrote an existing private key or did not report collision")
	}
	if _, err := os.Stat(m.config.Project.Encrypted.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("collision created an environment")
	}
}

func TestSetupStopsIfAnotherDocumentAppearsBeforeConfirmation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := fixture(t, project.FileMissing)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: "new"})
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0)
	private := m.setup.path
	existing := filepath.Join(m.config.Project.Dir, "existing.fort.json")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	complete(t, m, press(m, 'y', 0))
	if m.screen != setupResult || !m.warning || !strings.Contains(m.result, "already exists") {
		t.Fatal("setup did not report the existing document")
	}
	for _, path := range []string{private, filepath.Join(m.config.Project.Dir, "new.fort.json")} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("setup wrote a file despite an existing document")
		}
	}
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.config.Project.Encrypted.Path != existing || string(readFile(t, existing)) != "keep" {
		t.Fatal("setup did not preserve and rediscover the existing document")
	}
}

func TestKeyDestinationWarningFollowsEdits(t *testing.T) {
	for _, action := range []string{"create", "replace"} {
		t.Run(action, func(t *testing.T) {
			repo := t.TempDir()
			if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(repo, "config"))
			var m *model
			if action == "replace" {
				m, _ = existing(t)
				openKeyDetails(m)
				press(m, 'k', 0)
			} else {
				m = fixture(t, project.FileMissing)
				press(m, tea.KeyEnter, 0)
			}
			press(m, tea.KeyEnter, 0)
			press(m, tea.KeyEnter, 0)
			if m.screen != confirmSetup || !strings.Contains(rendered(t, m), "Git worktree") {
				t.Fatal("review did not warn about the suggested key path")
			}
			press(m, 'n', 0)
			m.Update(tea.PasteMsg{Content: filepath.Join(t.TempDir(), "new.private")})
			press(m, tea.KeyEnter, 0)
			if m.screen != confirmSetup || strings.Contains(rendered(t, m), "Git worktree") {
				t.Fatal("review kept the warning after editing the destination")
			}
		})
	}
}

func TestSetupCannotConfirmClippedDestination(t *testing.T) {
	m := fixture(t, project.FileMissing)
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: filepath.Join(t.TempDir(), strings.Repeat("nested/", 100), "key.private")})
	press(m, tea.KeyEnter, 0)
	if !strings.Contains(rendered(t, m), "↓ Next") || press(m, 'y', 0) != nil || m.screen != confirmSetup {
		t.Fatal("setup allowed confirmation of a clipped destination")
	}
}

type rotationFailure struct{ Store }

func (rotationFailure) Rotate(_ secrets.Revision, _, _ *identity.PrivateKey, _ string, saveKey func() error) error {
	if err := saveKey(); err != nil {
		return err
	}
	return errors.New("replacement failed")
}

func TestRotationFailurePreservesBothKeys(t *testing.T) {
	m, key := existing(t)
	m.store = rotationFailure{m.store}
	openKeyDetails(m)
	press(m, 'k', 0)
	path := filepath.Join(t.TempDir(), "new.private")
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: path})
	press(m, tea.KeyEnter, 0)
	press(m, 'y', 0)
	m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != setupResult || !m.warning || !strings.Contains(m.result, "keep both private keys") {
		t.Fatal("missing recovery instructions after only one write succeeded")
	}
	_ = parseSavedKey(t, path)
	if _, _, err := m.store.Open(m.config.Project.Encrypted.Path, key); err != nil {
		t.Fatal("old private key no longer works")
	}
}

func openKeyDetails(m *model) {
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyEnter, 0)
}

func TestAuthenticatedKeyChanges(t *testing.T) {
	for action, command := range map[rune]keyChange{'r': rotateKey, 'k': replaceKey, 'n': renameKey} {
		m, key := existing(t)
		file := m.config.Project.Encrypted.Path
		path := filepath.Join(t.TempDir(), "new.private")
		before := readFile(t, file)
		openKeyDetails(m)
		press(m, action, 0)
		if command == renameKey {
			m.Update(tea.PasteMsg{Content: "renamed"})
			press(m, tea.KeyEnter, 0)
		}
		if command == replaceKey {
			m.Update(tea.PasteMsg{Content: "replacement"})
			press(m, tea.KeyEnter, 0)
			m.Update(tea.PasteMsg{Content: path})
			press(m, tea.KeyEnter, 0)
		}
		press(m, 'y', 0)
		if m.screen != unlock || !strings.Contains(rendered(t, m), "sandbox") {
			t.Fatal("key change did not prompt for the current private key")
		}
		m.Update(tea.PasteMsg{Content: testKey(t).ExportPrivate()})
		complete(t, m, press(m, tea.KeyEnter, 0))
		if m.screen != unlock || !m.warning || !bytes.Equal(readFile(t, file), before) {
			t.Fatal("wrong private key did not leave the document untouched")
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("wrote replacement key before authenticating")
		}
		m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
		complete(t, m, press(m, tea.KeyEnter, 0))
		if m.screen != setupResult || m.warning || m.result == "" || bytes.Equal(readFile(t, file), before) {
			t.Fatalf("key change failed: %s", m.result)
		}
		press(m, tea.KeyEnter, 0)
		if m.screen != keyDetails {
			t.Fatal("key change did not return to key details")
		}
		name := "sandbox"
		switch command {
		case replaceKey:
			name = "replacement"
			if _, _, err := m.store.Open(file, key); !errors.Is(err, secrets.ErrWrongKey) {
				t.Fatal("old private key still works")
			}
			key = parseSavedKey(t, path)
		case renameKey:
			name = "renamed"
		}
		info, _, err := m.store.Inspect(file)
		if err != nil || info.Name != name || info.PublicKey != key.PublicKey() {
			t.Fatal("key details were not updated correctly")
		}
		doc, _, err := m.store.Open(file, key)
		if err != nil || !slices.Equal(doc, testEnvironment()) {
			t.Fatal("key change did not preserve the entire environment")
		}
	}
}

func updateWithSameKey(t *testing.T, m *model, key *identity.PrivateKey) []byte {
	t.Helper()
	path := m.config.Project.Encrypted.Path
	doc, rev, err := m.store.Open(path, key)
	if err != nil {
		t.Fatal(err)
	}
	doc[0].Value += "-updated"
	if _, err := m.store.Save(rev, doc, key); err != nil {
		t.Fatal(err)
	}
	return readFile(t, path)
}

func TestKeyChangesRejectSameKeyUpdate(t *testing.T) {
	for _, action := range []rune{'n', 'r', 'k'} {
		t.Run(string(action), func(t *testing.T) {
			m, key := existing(t)
			openKeyDetails(m)
			press(m, action, 0)
			path := filepath.Join(t.TempDir(), "new.private")
			if action != 'r' {
				m.Update(tea.PasteMsg{Content: "replacement"})
				press(m, tea.KeyEnter, 0)
			}
			if action == 'k' {
				m.Update(tea.PasteMsg{Content: path})
				press(m, tea.KeyEnter, 0)
			}
			updated := updateWithSameKey(t, m, key)
			press(m, 'y', 0)
			if m.screen != unlock {
				t.Fatal("missing unlock prompt")
			}
			m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
			complete(t, m, press(m, tea.KeyEnter, 0))
			if m.screen != setupResult || !m.warning || !strings.Contains(m.result, "changed") || !bytes.Equal(updated, readFile(t, m.config.Project.Encrypted.Path)) {
				t.Fatal("stale approval did not preserve the new revision")
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("stale approval exported a key")
			}
		})
	}
}
