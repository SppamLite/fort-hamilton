package tui

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestUnlockLongMultilinePasteAndRetry(t *testing.T) {
	m, key := existing(t)
	press(m, tea.KeyEnter, 0)
	if !strings.Contains(rendered(t, m), "Enter the private key for sandbox:") {
		t.Fatal("missing contextual key name")
	}
	for _, tc := range []struct{ input, want string }{
		{"secret-marker", "invalid"},
		{"AGE-SECRET-KEY-1secret-marker", "unsupported"},
		{key.ExportPrivate() + "\n" + key.ExportPrivate(), "exactly one"},
		{"@" + filepath.Join(t.TempDir(), "secret-marker"), "private key"},
		{key.ExportPrivate() + "\n#" + strings.Repeat("a", maxUnlockBytes), "too long"},
	} {
		m.Update(tea.PasteMsg{Content: tc.input})
		press(m, 'r', tea.ModCtrl)
		if strings.Contains(rendered(t, m), "secret-marker") {
			t.Fatal("private input was revealed")
		}
		if cmd := press(m, tea.KeyEnter, 0); cmd != nil || m.screen != unlock || !m.warning || len(m.private.data) > 0 || !strings.Contains(m.notice, tc.want) || strings.Contains(rendered(t, m), "secret-marker") {
			t.Fatalf("expected a safe retry for %s", tc.want)
		}
	}
	m.Update(tea.PasteMsg{Content: testKey(t).ExportPrivate()})
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != unlock || !m.warning || !strings.Contains(m.notice, "sandbox") || m.session != nil {
		t.Fatal("expected to retry after wrong key")
	}
	path := filepath.Join(t.TempDir(), "dummy.private")
	if err := key.WritePrivate(path, "unrelated-name"); err != nil {
		t.Fatal(err)
	}
	file := "# secret-marker" + strings.Repeat("x", 32000) + "\r\n" + strings.ReplaceAll(string(readFile(t, path)), "\n", "\r")
	m.Update(tea.PasteStartMsg{})
	for _, chunk := range []string{file[:64], file[64:30000], file[30000:]} {
		m.Update(tea.PasteMsg{Content: chunk})
		if m.screen != unlock || !strings.Contains(rendered(t, m), "••••") || strings.Contains(rendered(t, m), "secret-marker") {
			t.Fatal("paste was submitted early or unmasked")
		}
	}
	m.Update(tea.PasteEndMsg{})
	data := m.private.data
	if string(data) != file {
		t.Fatal("paste was changed or truncated")
	}
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != editor || len(m.private.data) != 0 || !bytes.Equal(data, make([]byte, len(data))) || strings.Contains(rendered(t, m), "secret-marker") {
		t.Fatal("complete private file did not unlock safely")
	}
}

func TestUnlockPastePreview(t *testing.T) {
	m, key := existing(t)
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	press(m, tea.KeyEnter, 0)
	press(m, 'o', tea.ModCtrl)
	if view := rendered(t, m); !strings.Contains(view, "Paste the private key") || strings.Contains(view, "@path") || strings.Contains(view, "Ctrl+]") || len(m.private.data) != 0 {
		t.Fatal("the empty prompt should lead with paste instructions")
	}
	const input = "marker\x1b[2J\nnext"
	m.Update(tea.PasteMsg{Content: input})
	view := rendered(t, m)
	for _, hint := range []string{"↓ Show input", "Enter Unlock", "Esc Cancel"} {
		if !strings.Contains(view, hint) {
			t.Fatalf("unlock prompt is missing %q", hint)
		}
	}
	if strings.Contains(view, "marker") || strings.Contains(view, "Ctrl+]") {
		t.Fatal("a bracketed paste should stay hidden and show only the direct shortcuts")
	}
	press(m, tea.KeyDown, 0)
	if content := m.View().Content; strings.Contains(content, "\x1b[2J") || !strings.Contains(ansi.Strip(content), `marker\x1b[2J\nnext`) || !strings.Contains(content, "↓ Hide input") || string(m.private.data) != input {
		t.Fatal("Down should show escaped input without changing it")
	}
	press(m, tea.KeyDown, 0)
	if strings.Contains(rendered(t, m), "marker") {
		t.Fatal("pressing Down again should hide the input")
	}
	press(m, 'u', tea.ModCtrl)
	m.Update(tea.PasteMsg{Content: strings.Repeat("界", 20) + "tail-marker"})
	press(m, tea.KeyDown, 0)
	if view := rendered(t, m); !strings.Contains(view, "› …") || !strings.Contains(view, "tail-marker") {
		t.Fatal("the preview must keep the end of long input visible")
	}
	m.Update(tea.PasteMsg{Content: input})
	if strings.Contains(rendered(t, m), "marker") {
		t.Fatal("pasting new input must re-mask the preview")
	}
	press(m, tea.KeyDown, 0)
	if cmd := press(m, tea.KeyEnter, 0); cmd != nil || m.screen != unlock || !m.warning || len(m.private.data) != 0 || m.private.visible || strings.Contains(rendered(t, m), "marker") {
		t.Fatal("failed unlock must return to an empty, masked prompt")
	}
	m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
	press(m, tea.KeyDown, 0)
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != editor || len(m.private.data) != 0 || m.private.visible {
		t.Fatal("Enter should unlock after previewing a paste and clear the preview")
	}
}

func TestUnbracketedInputNeverSubmitsOnLineBreak(t *testing.T) {
	m, key, c := launchModel(t, Home)
	press(m, 'y', 0)
	typeLine := func(line string) {
		t.Helper()
		for _, r := range line {
			m.Update(tea.KeyPressMsg(tea.Key{Text: string(r), Code: r}))
		}
		if press(m, tea.KeyEnter, 0) != nil || m.screen != unlock || c.calls != 0 || !strings.Contains(rendered(t, m), "Ctrl+] Unlock") {
			t.Fatal("a raw carriage return submitted private input")
		}
	}
	typeLine("# dummy comment")
	press(m, 'j', tea.ModCtrl)
	press(m, tea.KeyTab, 0)
	typeLine(key.ExportPrivate())
	if m.private.visible || !bytes.Contains(m.private.data, []byte("\n\t")) {
		t.Fatal("a tab in raw input must be preserved, not reveal the key")
	}
	typeLine(testKey(t).ExportPrivate())
	if press(m, 'g', tea.ModCtrl) != nil || !m.warning || !strings.Contains(m.notice, "exactly one") || c.calls != 0 {
		t.Fatal("multiple raw keys were not rejected together")
	}
	typeLine("# another comment")
	typeLine(key.ExportPrivate())
	complete(t, m, press(m, 'g', tea.ModCtrl))
	if c.calls != 1 || !m.launchStarted {
		t.Fatal("explicit submission failed")
	}
}

type unsafeHint struct{ Store }

func (unsafeHint) Inspect(string) (identity.KeyInfo, secrets.Revision, error) {
	return identity.KeyInfo{Name: "not-a-hint\x1b[31m"}, secrets.Revision{}, nil
}

func TestRejectUnsafeKeyNameBeforeDisplay(t *testing.T) {
	for _, action := range []homeAction{inspectKey, editSecrets} {
		m := fixture(t, project.FileRegular)
		m.action, m.store = action, unsafeHint{m.store}
		press(m, tea.KeyEnter, 0)
		if m.screen != home || !m.warning || strings.Contains(rendered(t, m), "not-a-hint") {
			t.Fatal("untrusted key name escaped into UI")
		}
	}
}

func TestCanceledUnlockClearsInput(t *testing.T) {
	m, key := existing(t)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
	data := m.private.data
	press(m, tea.KeyEscape, 0)
	if m.screen != home || m.session != nil || len(m.private.data) != 0 || !bytes.Equal(data, make([]byte, len(data))) {
		t.Fatal("cancel did not discard private input")
	}
}

func TestTerminalPaste(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	for _, mode := range []string{"bracketed", "raw"} {
		t.Run(mode, func(t *testing.T) {
			m, key := existing(t)
			openKeyDetails(m)
			press(m, 'n', 0)
			m.Update(tea.PasteMsg{Content: "updated"})
			press(m, tea.KeyEnter, 0)
			press(m, 'y', 0)
			comment := "# private-marker"
			if mode == "bracketed" {
				comment += strings.Repeat("z", 5000)
			}
			file := comment + "\r\n# public key: " + key.PublicKey() + "\r\n" + key.ExportPrivate() + "\r\n"
			stream := "\x1b[200~" + file + "\x1b[201~\r"
			if mode == "raw" {
				stream = file + "\x1d" // Ctrl+]
			}
			var out bytes.Buffer
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			closeOnResult := tea.WithFilter(func(model tea.Model, msg tea.Msg) tea.Msg {
				if _, ok := msg.(keyChangedMsg); ok {
					model.Update(msg)
					return tea.Quit()
				}
				return msg
			})
			p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithWindowSize(80, 24), tea.WithInput(strings.NewReader(stream)), tea.WithOutput(&out), closeOnResult)
			if _, err := p.Run(); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "private-marker") || strings.Contains(out.String(), key.ExportPrivate()[:20]) || !strings.Contains(m.result, "Key name changed") {
				t.Fatal("terminal exposed private input or failed to complete the operation")
			}
		})
	}
}

func TestNoTraceDuringPrivateSession(t *testing.T) {
	for _, variable := range []string{"TEA_TRACE", "TEA_DEBUG"} {
		t.Setenv("TEA_TRACE", "")
		t.Setenv(variable, "1")
		m, _ := existing(t)
		if err := Run(t.Context(), m.config, m.store, strings.NewReader(""), io.Discard); err == nil || !strings.Contains(err.Error(), variable) {
			t.Fatal("tracing and panic files must be rejected before terminal input")
		}
	}
}
