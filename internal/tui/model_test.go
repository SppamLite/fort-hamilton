package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/testpty"
)

func fixture(t *testing.T, status project.FileStatus) *model {
	t.Helper()
	dir := t.TempDir()
	p := project.Project{
		Dir:       dir,
		Encrypted: project.File{Path: filepath.Join(dir, ".fort.json"), Status: status},
		Compose:   project.File{Path: filepath.Join(dir, "compose.yaml"), Status: project.FileRegular},
	}
	return newModel(t.Context(), Config{Project: p}, secrets.FileStore{})
}

func testKey(t *testing.T) *identity.PrivateKey {
	t.Helper()
	key, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func testEnvironment() secrets.Document {
	return secrets.Document{{Key: "DEMO", Value: "dummy\\npassword '$=\"!"}, {Key: "EMPTY", Value: ""}}
}

func existing(t *testing.T) (*model, *identity.PrivateKey) {
	t.Helper()
	m, key := fixture(t, project.FileRegular), testKey(t)
	if _, err := m.store.Create(m.config.Project.Encrypted.Path, testEnvironment(), "sandbox", key); err != nil {
		t.Fatal(err)
	}
	return m, key
}

func press(m *model, code rune, mod tea.KeyMod) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: code, Mod: mod}))
	return cmd
}

func complete(t *testing.T, m *model, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatalf("missing command at screen %d", m.screen)
	}
	m.Update(cmd())
}

const keyPrefixError = "start with AGE-SECRET-KEY-PQ-1"

var keyPrefixNotice = regexp.MustCompile(keyPrefixError + `\b`)

func rendered(t *testing.T, m *model) string {
	t.Helper()
	view := m.View()
	if !view.AltScreen {
		t.Fatal("expected an alternate screen")
	}
	plain := ansi.Strip(view.Content)
	checked := plain
	if m.screen == unlock && m.warning && m.notice == keyPrefixError {
		checked = keyPrefixNotice.ReplaceAllString(plain, "")
	}
	for _, term := range []string{"post-quantum", "x25519", "ml-kem", "age key", "encryption", "aes-", "sha-256", "age-secret-key-"} {
		if strings.Contains(strings.ToLower(checked), term) {
			t.Fatalf("screen %d contains %q", m.screen, term)
		}
	}
	return plain
}

func TestHomeShowsActionsWithoutPodman(t *testing.T) {
	m := fixture(t, project.FileMissing)
	m.config.Project.Encrypted = project.File{}
	view := rendered(t, m)
	for _, label := range []string{"FORT HAMILTON", "Not created yet", "compose.yaml", "Not on PATH", "Needs Podman", "Create secrets", "Key details", "Up", "Logs"} {
		if !strings.Contains(view, label) {
			t.Fatalf("home is missing %q", label)
		}
	}
	for _, title := range []string{"Container status", "Stop containers"} {
		if strings.Contains(view, title) {
			t.Fatalf("home shows an unavailable action: %s", title)
		}
	}
	press(m, tea.KeyUp, 0)
	if m.action != viewLogs {
		t.Fatal("expected the menu to wrap to Logs")
	}
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyEnter, 0)
	if m.screen != keyName {
		t.Fatal("secrets creation should be available without Podman")
	}
}

func TestHomeLingerRefresh(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	m := fixture(t, project.FileMissing)
	if m.Init() != nil {
		t.Fatal("offline home should not start a probe without Podman")
	}
	m.config.Project.Podman = filepath.Join(bin, "podman")
	if err := os.Symlink("/bin/false", m.config.Project.Podman); err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct{ output, label string }{
		{"no", "Disabled"}, {"yes", "Enabled"}, {"invalid", "Unknown"}, {"", "Unavailable"},
	} {
		path := filepath.Join(bin, "loginctl")
		if tc.output == "" {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, []byte("#!/bin/sh\necho "+tc.output), 0o700); err != nil { //nolint:gosec // Executable test stub in a private directory.
			t.Fatal(err)
		}
		if i == 0 {
			complete(t, m, m.Init())
		} else {
			_, probe := m.Update(press(m, 'r', 0)())
			complete(t, m, probe)
		}
		view := rendered(t, m)
		if !strings.Contains(view, "User lingering") || !strings.Contains(view, tc.label) || strings.Contains(view, "loginctl enable-linger") != (tc.output == "no") {
			t.Fatalf("expected %s on home screen:\n%s", tc.label, view)
		}
	}
}

func TestHomeFitsTerminal(t *testing.T) {
	m := fixture(t, project.FileMissing)
	m.config.Project.Podman = "/usr/bin/podman"
	m.config.Project.Dotenv = []string{".env"}
	m.linger = project.LingerDisabled
	m.action = viewLogs
	m.setNotice("Example warning.", true)
	for _, size := range []tea.WindowSizeMsg{
		{Width: 80, Height: 24}, {Width: 132, Height: 24}, {Width: 46, Height: 23}, {Width: 38, Height: 16}, {Width: 32, Height: 15}, {Width: 24, Height: 8},
	} {
		m.Update(size)
		content := rendered(t, m)
		if strings.Contains(content, "loginctl") && !strings.Contains(content, "loginctl enable-linger") {
			t.Fatal("home truncated the lingering command")
		}
		if !m.tooSmall() && !strings.Contains(content, "› Logs") {
			t.Fatalf("selection disappeared at %d×%d", size.Width, size.Height)
		}
		lines := strings.Split(content, "\n")
		if len(lines) > size.Height {
			t.Fatalf("view exceeds terminal height at %d×%d", size.Width, size.Height)
		}
		for _, line := range lines {
			width := ansi.StringWidth(line)
			if width > size.Width || (m.framed() && width != size.Width) {
				t.Fatalf("line is %d columns at %d×%d (framed: %t)", width, size.Width, size.Height, m.framed())
			}
		}
	}
}

func TestHomeKeyDetails(t *testing.T) {
	m, key := existing(t)
	m.action = inspectKey
	press(m, tea.KeyEnter, 0)
	view := rendered(t, m)
	for _, label := range []string{"sandbox", "Not verified", identity.Fingerprint(key.PublicKey()), "View full public key", "Rename key", "Rotate document", "Replace key pair"} {
		if !strings.Contains(view, label) {
			t.Fatalf("missing key details: %s", label)
		}
	}
	press(m, 'p', 0)
	if m.screen != publicKey || m.publicPages() < 2 {
		t.Fatal("expected a paginated public key view")
	}
	var full strings.Builder
	for i := 0; i < m.publicPages(); i++ {
		_, _, rows, _ := m.detailBody()
		full.WriteString(strings.Join(rows, ""))
		press(m, tea.KeyDown, 0)
	}
	if full.String() != key.PublicKey() {
		t.Fatal("public key view did not show the entire public key")
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != keyDetails {
		t.Fatal("public key view did not return to key details")
	}
}

func TestEditorPasteSaveAndReturnHome(t *testing.T) {
	m, key := existing(t)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
	complete(t, m, press(m, tea.KeyEnter, 0))
	press(m, 'n', 0)
	m.Update(tea.PasteMsg{Content: "MORE"})
	press(m, tea.KeyTab, 0)
	value := " dummy text \" and \\ $ = ! "
	m.Update(tea.PasteMsg{Content: value})
	if strings.Contains(rendered(t, m), "dummy") {
		t.Fatal("the value was rendered while masked")
	}
	if !strings.Contains(rendered(t, m), "[Reveal]") {
		t.Fatal("the form should show the reveal shortcut")
	}
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	if view := rendered(t, m); !strings.Contains(view, "dummy") || !strings.Contains(view, "VALUE · Visible") {
		t.Fatal("the reveal action should show the value in the form")
	}
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	if strings.Contains(rendered(t, m), "dummy") {
		t.Fatal("the reveal action should hide the value again")
	}
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyTab, tea.ModShift)
	cmd := press(m, tea.KeyEnter, 0)
	if m.screen != busy || m.session != nil || cmd == nil {
		t.Fatal("the save command must own the session while writing")
	}
	complete(t, m, cmd)
	if m.screen != editor || m.session.Dirty() {
		t.Fatal("saving did not return to the clean editor")
	}
	press(m, tea.KeyEscape, 0)
	if m.session != nil || m.screen != home {
		t.Fatal("closing an editor must release the private key")
	}
	doc, _, err := m.store.Open(m.config.Project.Encrypted.Path, key)
	if err != nil || !slices.Equal(doc, append(testEnvironment(), secrets.Entry{Key: "MORE", Value: value})) {
		t.Fatal("pasting and saving changed the environment")
	}
}

type saveStore struct {
	Store
	save func(secrets.Revision, secrets.Document, *identity.PrivateKey) (secrets.Revision, error)
}

func (s saveStore) Save(rev secrets.Revision, doc secrets.Document, key *identity.PrivateKey) (secrets.Revision, error) {
	return s.save(rev, doc, key)
}

func TestSaveWarningSurvivesNavigationAndRetry(t *testing.T) {
	m, key := existing(t)
	base, calls := m.store, 0
	m.store = saveStore{base, func(rev secrets.Revision, doc secrets.Document, key *identity.PrivateKey) (secrets.Revision, error) {
		calls++
		if calls == 2 {
			return secrets.Revision{}, secrets.ErrBusy
		}
		installed, err := base.Save(rev, doc, key)
		if calls == 1 && err == nil {
			err = &secrets.DurabilityError{Err: errors.New("sync failed")}
		}
		return installed, err
	}}
	complete(t, m, m.open(key))
	if err := m.session.Add(secrets.Entry{Key: "EXTRA"}); err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		press(m, tea.KeyTab, tea.ModShift)
		complete(t, m, press(m, tea.KeyEnter, 0))
	}
	save()
	if m.session.Dirty() || !m.session.SyncPending() || strings.Contains(rendered(t, m), "Saved ·") {
		t.Fatal("installed but unsynced file reported as saved or dirty")
	}
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	press(m, '/', 0)
	press(m, tea.KeyEscape, 0)
	press(m, tea.KeyEscape, 0)
	if m.screen != confirmDiscard || !strings.Contains(rendered(t, m), "Directory sync failed") || !strings.Contains(rendered(t, m), "Leave") {
		t.Fatal("missing warning before leaving the editor")
	}
	press(m, tea.KeyEscape, 0)
	save()
	if !strings.Contains(rendered(t, m), "Directory sync failed") || !m.session.NeedsSave() {
		t.Fatal("failed retry cleared the warning")
	}
	save()
	if calls != 3 || m.session.NeedsSave() || strings.Contains(rendered(t, m), "Directory sync failed") {
		t.Fatal("successful retry did not clear the warning")
	}
}

func TestTerminalDisconnectWaitsForSave(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	t.Setenv("TEA_DEBUG", "")
	m, key := existing(t)
	started, release := make(chan struct{}), make(chan struct{})
	store := saveStore{m.store, func(rev secrets.Revision, doc secrets.Document, key *identity.PrivateKey) (secrets.Revision, error) {
		close(started)
		<-release
		return m.store.Save(rev, doc, key)
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	master, terminal := testpty.Open(t, 24, 80)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, m.config, store, terminal, terminal) }()
	go func() {
		buf := make([]byte, 4096)
		var output strings.Builder
		for _, step := range []struct{ prompt, keys string }{
			{"Edit secrets", "\r"},
			{"Enter the private key", "\x1b[200~" + key.ExportPrivate() + "\x1b[201~\r"},
			{"DEMO", "nEXTRA\x1b[B\r\x1b[Z\r"},
		} {
			output.Reset()
			for !strings.Contains(output.String(), step.prompt) {
				n, err := master.Read(buf)
				if err != nil {
					return
				}
				output.Write(buf[:n])
			}
			if _, err := io.WriteString(master, step.keys); err != nil {
				return
			}
		}
	}()
	select {
	case <-started:
	case err := <-done:
		close(release)
		t.Fatalf("terminal exited before save: %v", err)
	case <-ctx.Done():
		close(release)
		t.Fatal("terminal did not start save")
	}
	cancel() // The CLI cancels this context on SIGHUP.
	_ = master.Close()
	select {
	case err := <-done:
		close(release)
		t.Fatalf("terminal exited during the active write: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("disconnect was not reported")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not stop after the write finished")
	}
	rows, _, err := m.store.Open(m.config.Project.Encrypted.Path, key)
	if err != nil || !slices.Contains(rows, secrets.Entry{Key: "EXTRA"}) {
		t.Fatal("disconnect lost the active save")
	}
}

func TestEditorResizesContent(t *testing.T) {
	m, key := existing(t)
	complete(t, m, m.open(key))
	const name = "LONG_VALUE"
	value := strings.Repeat("XY", 31) + "_end"
	if err := m.session.Add(secrets.Entry{Key: name, Value: value}); err != nil {
		t.Fatal(err)
	}
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyTab, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)

	for _, size := range []struct {
		width int
		fits  bool
	}{{80, false}, {132, true}, {40, false}, {132, true}} {
		m.Update(tea.WindowSizeMsg{Width: size.width, Height: 24})
		view := rendered(t, m)
		if !strings.Contains(view, "› "+name) || !strings.Contains(view, "XYXY") || strings.Contains(view, value) != size.fits {
			t.Fatalf("unexpected selected row at terminal width %d", size.width)
		}
	}

	press(m, tea.KeyEnter, 0)
	if m.screen != rowForm {
		t.Fatal("expected the selected row to open for editing")
	}
	for _, size := range []struct {
		terminal, name, value int
	}{{132, 25, 93}, {40, 17, 13}, {80, 25, 41}} {
		m.Update(tea.WindowSizeMsg{Width: size.terminal, Height: 24})
		if m.input.Width() != size.name || m.value.Width() != size.value {
			t.Fatalf("inputs have widths %d and %d at terminal width %d", m.input.Width(), m.value.Width(), size.terminal)
		}
	}
}

func TestUnlockRevealAndDiscard(t *testing.T) {
	m, key := existing(t)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != editor || strings.Contains(rendered(t, m), "dummy") {
		t.Fatal("opening should show the editor with masked values")
	}
	press(m, tea.KeyTab, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	if !strings.Contains(rendered(t, m), `dummy\npassword`) {
		t.Fatal("explicit reveal should show the literal value")
	}
	press(m, tea.KeyTab, tea.ModShift)
	press(m, tea.KeyLeft, 0)
	press(m, tea.KeyEnter, 0)
	if m.screen != confirmRemove || strings.Contains(rendered(t, m), "dummy") {
		t.Fatal("removal should hide the value and require confirmation")
	}
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEscape, 0)
	if m.screen != confirmDiscard {
		t.Fatal("unsaved editor changes must not be discarded without confirmation")
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != editor || !m.session.Dirty() {
		t.Fatal("canceling discard should keep staged edits")
	}
	press(m, tea.KeyEscape, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	doc, _, err := m.store.Open(m.config.Project.Encrypted.Path, key)
	if m.screen != home || m.session != nil || err != nil || !slices.Equal(doc, testEnvironment()) {
		t.Fatal("confirmed discard must clear the editor without saving")
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
