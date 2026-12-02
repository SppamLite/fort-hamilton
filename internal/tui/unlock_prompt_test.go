package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLaunchUnlockVisibility(t *testing.T) {
	const private = "AGE-SECRET-KEY-test-input"
	for _, tc := range []struct {
		input   string
		visible bool
	}{
		{private, false},
		{"@demo.agekey", true},
		{"@" + private, false},
	} {
		m := &launchUnlockPrompt{input: newInput("", true), width: 80}
		m.Init()
		m.Update(tea.PasteMsg{Content: tc.input})
		check := func(visible bool) {
			t.Helper()
			view := m.View()
			if !view.AltScreen || strings.Contains(ansi.Strip(view.Content), tc.input) != visible {
				t.Error("unexpected unlock input visibility")
			}
		}
		check(tc.visible)
		m.Update(tea.KeyPressMsg(tea.Key{Code: 'r', Mod: tea.ModCtrl}))
		check(!tc.visible)
		m.Update(tea.KeyPressMsg(tea.Key{Code: 'r', Mod: tea.ModCtrl}))
		check(tc.visible)
	}
}

func TestLaunchUnlockClearsInputOnSubmitOrCancel(t *testing.T) {
	const path = "@demo.agekey"
	for _, key := range []rune{tea.KeyEnter, tea.KeyEscape} {
		m := &launchUnlockPrompt{input: newInput("", true), width: 80}
		m.Init()
		m.Update(tea.PasteMsg{Content: path})
		_, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: key}))
		if cmd == nil || !m.done || m.input.Value() != "" || m.View().Content != "" {
			t.Fatal("the unlock prompt did not clear the view and quit")
		}
		if got, want := m.result == path, key == tea.KeyEnter; got != want {
			t.Error("only Enter should submit the unlock input")
		}
	}
}
