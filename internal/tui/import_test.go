package tui

import (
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

func importFixture(t *testing.T, files map[string]string) *model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PATH", "")
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := project.Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(t.Context(), Config{Project: p}, secrets.FileStore{})
	t.Cleanup(m.clear)
	return m
}

func TestDotenvImportSavesSelectedFileDirectly(t *testing.T) {
	const value = "dummy-do-not-show\ufffd"
	const source = "Z_TOKEN='" + value + "'\nEMPTY=\nA_CERT=\"first\nsecond\"\n"
	m := importFixture(t, map[string]string{
		".env":         "not a valid assignment\n",
		".env.staging": source,
		"prod.env":     "OTHER=not-imported\n",
	})
	if view := rendered(t, m); !strings.Contains(view, "› Import env file…") || !strings.Contains(view, "Create secrets") {
		t.Fatal("home did not offer import first alongside manual creation")
	}
	press(m, tea.KeyEnter, 0)
	if m.screen != importPick || !strings.Contains(rendered(t, m), "› .env") {
		t.Fatal("expected a picker before reading any file")
	}
	press(m, tea.KeyDown, 0)
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != keyName {
		t.Fatal("selected staging file did not start setup")
	}
	m.Update(tea.PasteMsg{Content: "staging"})
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0)
	private := m.setup.path
	encrypted := filepath.Join(m.config.Project.Dir, "staging.fort.json")
	view := rendered(t, m)
	for _, label := range []string{".env.staging", "3 variables", "staging.fort.json", "plaintext file stays unchanged", "could not determine whether Git"} {
		if !strings.Contains(view, label) {
			t.Fatalf("import review is missing %q", label)
		}
	}
	if strings.Contains(view, value) || strings.Contains(view, "Z_TOKEN") {
		t.Fatal("import review revealed a secret entry")
	}
	for _, path := range []string{private, encrypted} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("import wrote an output before confirmation")
		}
	}

	complete(t, m, press(m, 'y', 0))
	if m.screen != editor || m.session == nil || m.session.Dirty() || m.config.Project.Encrypted.Path != encrypted {
		t.Fatal("import did not open the saved document")
	}
	if view := rendered(t, m); strings.Contains(view, value) || !strings.Contains(view, "Imported 3 variables") {
		t.Fatal("import did not keep the saved value masked")
	}
	key, err := identity.ReadPrivate(private)
	if err != nil {
		t.Fatal(err)
	}
	want := secrets.Document{{Key: "Z_TOKEN", Value: value}, {Key: "EMPTY"}, {Key: "A_CERT", Value: "first\nsecond"}}
	for i, row := range want {
		if got, err := m.session.Entry(i); err != nil || got != row {
			t.Fatal("import did not preserve the assignment order in the editor")
		}
	}
	got, _, err := m.store.Open(encrypted, key)
	if err != nil || !slices.Equal(got, secrets.Document{want[2], want[1], want[0]}) {
		t.Fatal("reopening the encrypted document did not recover the selected assignments")
	}
	if strings.Contains(string(readFile(t, encrypted)), value) || string(readFile(t, filepath.Join(m.config.Project.Dir, ".env.staging"))) != source {
		t.Fatal("import left plaintext in the output or changed the source")
	}
	press(m, tea.KeyEscape, 0)
	if view := rendered(t, m); !strings.Contains(view, "› Edit secrets") ||
		strings.Contains(view, "Import env file…") || strings.Contains(view, "Import .env") {
		t.Fatal("home still offered import after creating an encrypted document")
	}
}

func TestDotenvImportRequiresFreshReview(t *testing.T) {
	const original = "TOKEN=private-original\n# old\n"
	for _, change := range []string{"edit", "comment", "replace", "identical replacement", "delete", "symlink"} {
		t.Run(change, func(t *testing.T) {
			m := importFixture(t, map[string]string{".env": original})
			complete(t, m, press(m, tea.KeyEnter, 0))
			m.Update(tea.PasteMsg{Content: "sandbox"})
			press(m, tea.KeyEnter, 0)
			press(m, tea.KeyEnter, 0)
			if m.screen != confirmSetup {
				t.Fatal("missing import review")
			}
			dir, private, pending := m.config.Project.Dir, m.setup.path, m.setup.rows
			source := filepath.Join(dir, ".env")
			info, err := os.Stat(source)
			if err != nil {
				t.Fatal(err)
			}
			updated := strings.Replace(original, "original", "modified", 1)
			switch change {
			case "edit":
				err = os.WriteFile(source, []byte(updated), 0o600)
			case "comment":
				err = os.WriteFile(source, []byte(strings.Replace(original, "old", "new", 1)), 0o600)
			case "replace", "identical replacement":
				if change == "identical replacement" {
					updated = original
				}
				if err := os.WriteFile(source+".tmp", []byte(updated), 0o600); err != nil {
					t.Fatal(err)
				}
				err = os.Rename(source+".tmp", source)
			case "delete":
				err = os.Remove(source)
			case "symlink":
				if err := os.Rename(source, source+".old"); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(source+".old", source)
			}
			if err != nil {
				t.Fatal(err)
			}
			if change != "delete" && change != "symlink" {
				if err := os.Chtimes(source, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}
			complete(t, m, press(m, 'y', 0))
			if m.screen != setupResult || !m.warning || !strings.Contains(m.result, "import again") || strings.Contains(m.result, "private-") {
				t.Fatal("stale import did not show a redacted retry instruction")
			}
			if m.session != nil || m.setup.source != "" || pending[0] != (secrets.Entry{}) {
				t.Fatal("stale import retained the reviewed rows")
			}
			for _, path := range []string{private, filepath.Join(dir, "sandbox.fort.json")} {
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("stale import wrote an output")
				}
			}
		})
	}
}

func TestDotenvImportRetryUsesFreshRows(t *testing.T) {
	m := importFixture(t, map[string]string{".env": "TOKEN=old\n"})
	review := func() {
		t.Helper()
		complete(t, m, press(m, tea.KeyEnter, 0))
		press(m, tea.KeyEnter, 0)
		press(m, tea.KeyEnter, 0)
		if m.screen != confirmSetup {
			t.Fatal("missing import review")
		}
	}
	review()
	if err := os.WriteFile(filepath.Join(m.config.Project.Dir, ".env"), []byte("TOKEN=new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	complete(t, m, press(m, 'y', 0))
	complete(t, m, press(m, tea.KeyEnter, 0))
	review()
	complete(t, m, press(m, 'y', 0))
	if m.screen != editor || m.session == nil {
		t.Fatal("fresh approval did not open the editor")
	}
	if row, err := m.session.Entry(0); err != nil || row.Value != "new" {
		t.Fatal("retry did not import the updated value")
	}
}

func TestDotenvImportCanCancelOrCreateManually(t *testing.T) {
	m := importFixture(t, map[string]string{".env": "FIRST=literal\n"})
	if !strings.Contains(rendered(t, m), "› Import .env") {
		t.Fatal("home did not name the single import candidate")
	}
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != keyName || m.setup.source != ".env" {
		t.Fatal("single-file import did not skip the picker")
	}
	rows := m.setup.rows
	press(m, tea.KeyEscape, 0)
	if m.screen != home || m.setup.source != "" || len(rows) != 1 || rows[0] != (secrets.Entry{}) {
		t.Fatal("cancel did not clear the pending import")
	}
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyEnter, 0)
	if m.screen != keyName || m.setup.source != "" || len(m.setup.rows) != 0 {
		t.Fatal("manual creation inherited the canceled import")
	}
}

func TestDotenvImportErrorIsActionableAndRedacted(t *testing.T) {
	const secretText = "dummy-confidential-value"
	m := importFixture(t, map[string]string{".env": "GOOD=one\nBAD=" + secretText + " extra\n"})
	complete(t, m, press(m, tea.KeyEnter, 0))
	view := rendered(t, m)
	if m.screen != setupResult || !strings.Contains(view, "line 2") || strings.Contains(view, secretText) {
		t.Fatal("import error omitted the source line or exposed plaintext")
	}
	files, err := os.ReadDir(m.config.Project.Dir)
	if err != nil || len(files) != 1 || files[0].Name() != ".env" {
		t.Fatal("invalid import wrote files")
	}
}
