package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/app"
)

type draftWithRecoveryMsg struct {
	session *app.Editor
	keyPath string
	err     error
}

func (m *model) beginRecovery(next screen, path string) tea.Cmd {
	cmd := m.beginInput(next, "Path to a private recovery key file", false)
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) && filepath.IsAbs(path) {
		if rel, err := filepath.Rel(home, path); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, "../") {
			path = "~/" + rel
		}
	}
	m.input.SetValue(path)
	return cmd
}

func (m *model) defaultRecoveryPath() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	if rel, err := filepath.Rel(m.config.Project.Dir, home); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		return "" // Do not suggest saving a private key inside the project.
	}
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			return r
		}
		return '-'
	}, filepath.Base(m.config.Project.Dir))
	return filepath.Join(home, "fort-"+name+".agekey")
}

func (m *model) keyFilePath() (string, error) {
	path := m.input.Value()
	if strings.TrimSpace(path) == "" {
		return "", errors.New("choose a recovery key file path")
	}
	if after, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("use a full path; your home directory is unavailable")
		}
		return filepath.Join(home, after), nil
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Join(m.config.Project.Dir, path), nil
}

func (m *model) startDraft() tea.Cmd {
	keyPath, err := m.keyFilePath()
	if err != nil {
		m.setNotice(err.Error(), true)
		return nil
	}
	m.resetForm()
	m.setNotice("", false)
	m.screen, m.busyLabel = busy, "Generating and saving recovery key…"
	path, store, ctx := m.config.Project.Encrypted.Path, m.store, m.ctx
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		session, err := app.NewEditorWithRecovery(store, path, keyPath)
		if ctx.Err() != nil && session != nil {
			_ = session.Close(true)
			return nil
		}
		return draftWithRecoveryMsg{session: session, keyPath: keyPath, err: err}
	}
}

func (m *model) finishDraft(msg draftWithRecoveryMsg) tea.Cmd {
	if msg.err != nil {
		cmd := m.beginRecovery(newSecrets, msg.keyPath)
		if errors.Is(msg.err, os.ErrExist) {
			m.setNotice("The encrypted file already exists. Go back and press r to refresh.", true)
		} else {
			m.setNotice(msg.err.Error(), true)
		}
		return cmd
	}
	m.recoveryPath = msg.keyPath
	m.session, m.screen, m.query, m.selected = msg.session, editor, "", 0
	m.setNotice("Recovery key saved. Keep a separate backup.", false)
	return nil
}
