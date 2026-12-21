package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type dotenvLoadedMsg struct {
	source, gitWarning string
	rows               secrets.Document
	revision           project.DotenvRevision
	err                error
}

func (m *model) beginImport() tea.Cmd {
	m.setNotice("", false)
	names := m.config.Project.Dotenv
	if len(names) == 1 {
		return m.loadDotenv(names[0])
	}
	m.screen, m.importIndex = importPick, 0
	return nil
}

func (m *model) importPickKey(key string) tea.Cmd {
	names := m.config.Project.Dotenv
	if key == "esc" || len(names) == 0 {
		m.screen = home
		return nil
	}
	last := len(names) - 1
	m.importIndex = min(m.importIndex, last)
	switch key {
	case "up", "k":
		m.importIndex = max(0, m.importIndex-1)
	case "down", "j":
		m.importIndex = min(last, m.importIndex+1)
	case "enter":
		return m.loadDotenv(names[m.importIndex])
	}
	return nil
}

func (m *model) importPickBody() (string, string, []string, []string) {
	const title = "Import env file"
	names := m.config.Project.Dotenv
	if len(names) == 0 {
		return title, "No import files found", nil, []string{"Esc Back"}
	}
	selected := min(m.importIndex, len(names)-1)
	size := m.height - 3 // Header, subtitle, and keys.
	if m.framed() {
		size -= 4
	}
	size = max(1, size)
	start := selected / size * size
	end := min(len(names), start+size)
	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		name := escaped(names[i])
		if i == selected {
			rows = append(rows, focus.Render("› "+name))
		} else {
			rows = append(rows, text.Render("  "+name))
		}
	}
	return title, fmt.Sprintf("Choose one file · %d/%d", selected+1, len(names)), rows, []string{"↑↓ Move · Enter Pick · Esc Back"}
}

func (m *model) loadDotenv(name string) tea.Cmd {
	m.screen, m.busyLabel = busy, "Reading env file…"
	ctx, dir, work := m.ctx, m.config.Project.Dir, &m.runtimeWork
	return func() tea.Msg {
		work.Lock()
		defer work.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		rows, revision, err := project.ReadDotenv(dir, name)
		if err != nil {
			return dotenvLoadedMsg{err: err}
		}
		warning := project.DotenvGitWarning(ctx, dir, name)
		if ctx.Err() != nil {
			clear(rows)
			return nil
		}
		return dotenvLoadedMsg{source: name, rows: rows, revision: revision, gitWarning: warning}
	}
}

func (m *model) finishImport(msg dotenvLoadedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finishChange(keyChangedMsg{err: msg.err})
	}
	return m.beginSetup(keySetup{source: msg.source, rows: msg.rows, revision: msg.revision, gitWarning: msg.gitWarning})
}

func variableCount(n int) string {
	if n == 1 {
		return "1 variable"
	}
	return fmt.Sprintf("%d variables", n)
}
