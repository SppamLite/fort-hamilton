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

func TestSetupDefaultsAndConfirmation(t *testing.T) {
	for _, command := range []Command{Home, Initialize} {
		config := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", config)
		m := fixture(t, project.FileMissing)
		m.config.Command = command
		m.Init()
		if command == Home {
			press(m, tea.KeyEnter, 0)
		}
		name := filepath.Base(m.config.Project.Dir)
		if m.screen != keyName || !strings.Contains(rendered(t, m), name) {
			t.Fatal("setup did not suggest the project directory name")
		}
		press(m, tea.KeyEnter, 0)
		path := filepath.Join(config, "fort", "keys", name+".private")
		if m.screen != keyPath || m.input.Placeholder != path || !strings.Contains(rendered(t, m), "Save private key to") {
			t.Fatal("setup did not suggest a private key destination")
		}
		press(m, tea.KeyEnter, 0)
		if m.screen != confirmSetup || m.setup.path != path || !strings.Contains(rendered(t, m), "y Confirm") {
			t.Fatal("no destination review")
		}
		for _, output := range []string{path, m.config.Project.Encrypted.Path} {
			if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("setup wrote a file before confirmation")
			}
		}
		complete(t, m, press(m, 'y', 0))
		if !strings.Contains(m.result, "Private key saved") || !strings.Contains(m.result, ".fort.json created") || m.session != nil {
			t.Fatal("setup did not confirm both writes or started an editor")
		}
		key, err := identity.ReadPrivate(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, _, err := m.store.Open(m.config.Project.Encrypted.Path, key)
		if err != nil || len(doc) != 0 || strings.Contains(m.result, key.ExportPrivate()) {
			t.Fatal("generated private key did not unlock an empty environment safely")
		}
		if command == Home {
			if m.screen != setupResult || !strings.Contains(rendered(t, m), "somewhere safe") {
				t.Fatal("home did not explain private key backup")
			}
			press(m, tea.KeyEnter, 0)
			press(m, tea.KeyEnter, 0)
			if m.screen != unlock || len(m.private.data) != 0 {
				t.Fatal("editing after setup requires a new unlock")
			}
		}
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

func TestSetupCannotConfirmClippedDestination(t *testing.T) {
	m := fixture(t, project.FileMissing)
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: filepath.Join(t.TempDir(), strings.Repeat("nested/", 100), "key.private")})
	press(m, tea.KeyEnter, 0)
	if !strings.Contains(rendered(t, m), "Enlarge") || press(m, 'y', 0) != nil || m.screen != confirmSetup {
		t.Fatal("setup allowed confirmation of a clipped destination")
	}
}

type rotationFailure struct{ Store }

func (rotationFailure) Rotate(secrets.Revision, *identity.PrivateKey, *identity.PrivateKey, string) error {
	return errors.New("replacement failed")
}

func TestRotationFailurePreservesBothKeys(t *testing.T) {
	m, key := existing(t)
	m.store = rotationFailure{m.store}
	m.config.Command = ReplaceKey
	m.Init()
	path := filepath.Join(t.TempDir(), "new.private")
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: path})
	press(m, tea.KeyEnter, 0)
	press(m, 'y', 0)
	m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.result != "" || m.commandErr == nil || !strings.Contains(m.commandErr.Error(), "keep both private keys") {
		t.Fatal("missing recovery instructions after only one write succeeded")
	}
	if _, err := identity.ReadPrivate(path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.store.Open(m.config.Project.Encrypted.Path, key); err != nil {
		t.Fatal("old private key no longer works")
	}
}

func TestAuthenticatedKeyChanges(t *testing.T) {
	for _, command := range []Command{Rotate, ReplaceKey, RenameKey} {
		m, key := existing(t)
		file := m.config.Project.Encrypted.Path
		path := filepath.Join(t.TempDir(), "new.private")
		before := readFile(t, file)
		m.config.Command = command
		m.config.NewName = "renamed"
		m.Init()
		if command == ReplaceKey {
			m.Update(tea.PasteMsg{Content: "replacement"})
			press(m, tea.KeyEnter, 0)
			m.Update(tea.PasteMsg{Content: path})
			press(m, tea.KeyEnter, 0)
			press(m, 'y', 0)
		}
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
		if m.commandErr != nil || m.result == "" || bytes.Equal(readFile(t, file), before) {
			t.Fatalf("key change failed: %v", m.commandErr)
		}
		name := "sandbox"
		switch command {
		case ReplaceKey:
			name = "replacement"
			if _, _, err := m.store.Open(file, key); !errors.Is(err, secrets.ErrWrongKey) {
				t.Fatal("old private key still works")
			}
			var err error
			key, err = identity.ReadPrivate(path)
			if err != nil {
				t.Fatal(err)
			}
		case RenameKey:
			name = "renamed"
		}
		info, err := m.store.Inspect(file)
		if err != nil || info.Name != name || info.PublicKey != key.PublicKey() {
			t.Fatal("key details were not updated correctly")
		}
		doc, _, err := m.store.Open(file, key)
		if err != nil || !slices.Equal(doc, testEnvironment()) {
			t.Fatal("key change did not preserve the entire environment")
		}
	}
}
