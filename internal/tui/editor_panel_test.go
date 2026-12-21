package tui

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type slowInput struct{ *strings.Reader }

func (r slowInput) Read(p []byte) (int, error) {
	time.Sleep(15 * time.Millisecond)
	return r.Reader.Read(p[:min(len(p), 1)])
}

func TestValueTerminalPaste(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	var printable strings.Builder
	for c := byte(0x20); c <= 0x7e; c++ {
		printable.WriteByte(c)
	}
	for _, tc := range []struct{ name, data string }{
		{"CR", "first\rsecond"},
		{"LF", "first\nrdsnq"},
		{"CRLF", "first\r\nsecond"},
		{"tab", "first\trsdnq\t\r"},
		{"unicode", "a☃界b"},
		{"replacement", "a\ufffdb"},
		{"invalid", "a\xffb"},
		{"comma", "a，b"},
		{"NUL", "a\x00b"},
		{"printable", printable.String() + " \\n\"\\end "},
	} {
		for _, mode := range []string{"raw", "bracketed"} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				m, key := existing(t)
				complete(t, m, m.open(key))
				press(m, tea.KeyDown, 0) // Empty value.
				press(m, tea.KeyEnter, 0)
				press(m, tea.KeyTab, 0)
				stream := tc.data
				if mode == "bracketed" {
					stream = "\x1b[200~" + stream + "\x1b[201~"
				}
				// Stop at a sentinel after the terminal decoder processes the paste.
				var input io.Reader = strings.NewReader(stream + "\x1d")
				if tc.name == "CR" || tc.name == "replacement" {
					input = slowInput{strings.NewReader(stream + "\x1d")}
				}
				finished, unsafe := false, false
				watch := tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
					if m.screen != rowForm || !m.valueFocus || m.button != noAction || m.reveal || m.session.Dirty() {
						unsafe = true
						return tea.Quit()
					}
					if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "ctrl+]" {
						finished = true
						return tea.Quit()
					}
					return msg
				})
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithWindowSize(80, 24), tea.WithInput(terminalInput(input)), tea.WithOutput(io.Discard), watch)
				if _, err := p.Run(); err != nil {
					t.Fatal(err)
				}
				doc, _, err := m.store.Open(m.config.Project.Encrypted.Path, key)
				if err != nil || !slices.Equal(doc, testEnvironment()) || unsafe || !finished {
					t.Fatal("paste changed the document, left masked input, or did not finish")
				}
				press(m, tea.KeyDown, 0)
				press(m, tea.KeyEnter, 0)
				if tc.name != "printable" {
					if m.screen != rowForm || !m.warning || !strings.Contains(m.notice, "ASCII") || m.session.Dirty() {
						t.Fatal("unsupported input was not explicitly refused")
					}
					if mode == "bracketed" && m.value.Value() != "" {
						t.Fatal("partially inserted rejected paste")
					}
					return
				}
				press(m, tea.KeyTab, tea.ModShift)
				complete(t, m, press(m, tea.KeyEnter, 0))
				want := testEnvironment()
				want[1].Value = tc.data
				doc, _, err = m.store.Open(m.config.Project.Encrypted.Path, key)
				if err != nil || !slices.Equal(doc, want) {
					t.Fatal("saved value differs from the input bytes")
				}
			})
		}
	}
}

func clickText(t *testing.T, m *model, target string) tea.Cmd {
	t.Helper()
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatal("mouse reporting disabled")
	}
	for y, line := range strings.Split(rendered(t, m), "\n") {
		if before, _, ok := strings.Cut(line, target); ok {
			_, cmd := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: ansi.StringWidth(before), Y: y})
			return cmd
		}
	}
	t.Fatalf("missing click target %q", target)
	return nil
}

func TestEditorMouse(t *testing.T) {
	m, key := existing(t)
	complete(t, m, m.open(key))
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.selected != 1 {
		t.Fatal("wheel did not move selection")
	}
	clickText(t, m, "••••••")
	if m.screen != rowForm || !m.valueFocus {
		t.Fatal("click did not edit the value")
	}
	clickText(t, m, "[Cancel]")
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	clickText(t, m, "[+ Add]")
	m.Update(tea.PasteMsg{Content: "NEW"})
	clickText(t, m, "Empty")
	m.Update(tea.PasteMsg{Content: "a!b"})
	clickText(t, m, "[Reveal]")
	if !m.reveal {
		t.Fatal("failed to reveal draft")
	}
	clickText(t, m, "[Done]")
	if m.reveal || m.screen != editor || !m.session.Dirty() {
		t.Fatal("failed to stage masked draft")
	}
	complete(t, m, clickText(t, m, "[Save]"))
	clickText(t, m, "NEW")
	m.input.SetValue("RENAMED")
	clickText(t, m, "[Done]")
	complete(t, m, clickText(t, m, "[Save]"))
	doc, _, err := m.store.Open(m.config.Project.Encrypted.Path, key)
	if err != nil || len(doc) != 3 || doc[2].Key != "RENAMED" || doc[2].Value != "a!b" {
		t.Fatal("name-only edit changed value bytes")
	}
	clickText(t, m, "[Delete]")
	press(m, tea.KeyEnter, 0)
	if m.screen != editor || m.session.Dirty() {
		t.Fatal("delete must default to cancel")
	}
}
