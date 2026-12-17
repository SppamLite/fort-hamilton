package tui

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type keySetup struct {
	name, path string
	blocked    bool
}

func (m *model) beginSetup() tea.Cmd {
	m.setup = keySetup{name: identity.DefaultName(m.config.Project.Dir)}
	return m.beginInput(keyName, m.setup.name, false)
}

func (m *model) updateSetup(msg tea.Msg) tea.Cmd {
	if m.setup.blocked {
		return nil
	}
	if paste, ok := msg.(tea.PasteMsg); ok && (strings.IndexFunc(paste.Content, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 || strings.Contains(paste.Content, "AGE-SECRET-KEY-")) {
		m.setup.blocked = true
		m.setNotice("Use a single line, not a private key. Ctrl+U to clear.", true)
		return nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if strings.Contains(m.input.Value(), "AGE-SECRET-KEY-") {
		// Discard the rest of an unbracketed paste, not just the prefix.
		m.input.Reset()
		m.setup.blocked = true
		m.setNotice("Do not enter a private key here. Ctrl+U to clear.", true)
	}
	return cmd
}

func (m *model) setupKey(key tea.KeyPressMsg) tea.Cmd {
	if m.setup.blocked && key.String() != "esc" {
		if key.String() == "ctrl+u" {
			m.setup.blocked = false
			m.input.Reset()
			m.setNotice("", false)
		}
		return nil
	}
	switch key.String() {
	case "esc":
		m.resetForm()
		m.setup = keySetup{}
		if m.config.Command != Home {
			return tea.Quit
		}
		m.screen = home
		m.setNotice("", false)
	case "enter":
		switch m.screen {
		case keyName:
			name := m.input.Value()
			if name == "" {
				name = m.setup.name
			}
			if err := identity.ValidateName(name); err != nil {
				m.setNotice(err.Error(), true)
				return nil
			}
			m.setup.name = name
			m.setup.path = identity.DefaultPath(m.config.Project.Dir, name)
			if strings.Contains(m.setup.path, "AGE-SECRET-KEY-") {
				m.setup.path = ""
			}
			return m.beginInput(keyPath, m.setup.path, false)
		case keyPath:
			path := m.input.Value()
			if path == "" {
				path = m.setup.path
			}
			resolved, err := identity.ResolvePath(m.config.Project.Dir, path)
			if err != nil {
				m.setNotice(err.Error(), true)
				return nil
			}
			if strings.Contains(resolved, "AGE-SECRET-KEY-") {
				m.setNotice("Choose a different private key path.", true)
				return nil
			}
			m.setup.path = resolved
			m.resetForm()
			m.setNotice("", false)
			m.screen = confirmSetup
		}
	default:
		if m.screen != confirmSetup {
			return m.updateInput(key)
		}
		switch key.String() {
		case "n":
			return m.beginInput(keyPath, m.setup.path, false)
		case "y":
			if !m.reviewFits(m.setupReview()) {
				return nil
			}
			if m.config.Command == ReplaceKey {
				return m.inspect(unlock)
			}
			return m.changeKey(nil)
		}
	}
	return nil
}

func (m *model) setupReview() []string {
	w := m.innerWidth()
	rows := wrap("Key name: "+m.setup.name, w)
	rows = append(rows, muted.Render("Save private key to"))
	rows = append(rows, strings.Split(ansi.Hardwrap(escaped(m.setup.path), w, true), "\n")...)
	if m.config.Command == ReplaceKey {
		return append(rows, wrap("Use the new key pair for .fort.json. Keep your old private key for backups.", w)...)
	}
	return append(rows, "Create .fort.json")
}

func (m *model) setupBody() (string, string, []string, []string) {
	title, w := "Create secrets", m.innerWidth()
	if m.config.Command == ReplaceKey {
		title = "Replace key pair"
	}
	switch m.screen {
	case confirmSetup:
		rows := m.setupReview()
		if !m.reviewFits(rows) {
			return title, "Confirm key pair", wrap("Enlarge the terminal to review the full destination.", w), []string{"Esc Cancel"}
		}
		return title, "Confirm key pair", rows, []string{"y Confirm · n Edit · Esc Cancel"}
	case setupResult:
		style, status := good, "Ready"
		if m.warning {
			style, status = warn, "Check the files"
		}
		var rows []string
		for line := range strings.SplitSeq(m.result, "\n") {
			for _, row := range wrap(line, w) {
				rows = append(rows, style.Render(row))
			}
		}
		return title, status, rows, []string{"Enter or Esc Back"}
	}
	label, hint := "Key name", "Fort will generate a key pair."
	if m.screen == keyPath {
		label, hint = "Save private key to", "Choose a new file outside the project."
	}
	rows := append(wrap(hint, w), "", primary.Render(label), m.input.View())
	return title, ".fort.json", rows, []string{"Enter Continue · Esc Cancel"}
}

type keyChangedMsg struct {
	err   error
	retry bool
}

func (m *model) changeKey(key *identity.PrivateKey) tea.Cmd {
	m.screen, m.busyLabel = busy, "Updating .fort.json…"
	m.setNotice("", false)
	ctx, config, setup, store := m.ctx, m.config, m.setup, m.store
	prompt := m.keyInfo
	work := &m.runtimeWork
	return func() tea.Msg {
		work.Lock()
		defer work.Unlock()
		if err := ctx.Err(); err != nil {
			return keyChangedMsg{err: err}
		}
		path := config.Project.Encrypted.Path
		if config.Command == Home || config.Command == Initialize {
			return keyChangedMsg{err: app.Initialize(store, path, setup.path, setup.name)}
		}
		doc, rev, err := store.Open(path, key)
		clear(doc)
		if err != nil {
			return keyChangedMsg{err: err, retry: errors.Is(err, secrets.ErrWrongKey)}
		}
		if err := ctx.Err(); err != nil {
			return keyChangedMsg{err: err}
		}
		switch config.Command {
		case RenameKey:
			err = store.Rename(rev, key, config.NewName)
		case Rotate:
			// Don't accidentally rename a file that changed during unlock.
			// Rotate checks the revision again before replacing the file.
			info, err := store.Inspect(path)
			if err != nil {
				return keyChangedMsg{err: err}
			}
			if info != prompt || info.PublicKey != key.PublicKey() {
				return keyChangedMsg{err: errors.New("key details changed; check .fort.json and retry")}
			}
			return keyChangedMsg{err: store.Rotate(rev, key, key, info.Name)}
		case ReplaceKey:
			err = setup.replace(store, rev, key)
		}
		return keyChangedMsg{err: err}
	}
}

func (s keySetup) replace(store Store, rev secrets.Revision, old *identity.PrivateKey) error {
	key, err := identity.Generate()
	if err != nil {
		return err
	}
	if err := key.WritePrivate(s.path, s.name); err != nil {
		return err
	}
	if err := store.Rotate(rev, old, key, s.name); err != nil {
		return fmt.Errorf("new private key saved to %q; keep both private keys and check .fort.json before retrying: %w", s.path, err)
	}
	return nil
}

func (m *model) finishChange(msg keyChangedMsg) tea.Cmd {
	if msg.err != nil && m.config.Command != Home {
		if msg.retry {
			m.retryUnlock(msg.err)
			return nil
		}
		return m.failAction(msg.err)
	}
	const backup = "Keep your private key somewhere safe. You’ll need it to unlock this environment."
	switch m.config.Command {
	case RenameKey:
		m.result = "✓ Key name changed to " + m.config.NewName + " in .fort.json. Private key file unchanged."
	case Rotate:
		m.result = "✓ .fort.json rotated. Keep using the same private key."
	case ReplaceKey:
		m.result = "✓ Private key saved\n✓ .fort.json rotated with the new key pair\n\n" + backup
	default:
		m.result = "✓ Private key saved\n✓ .fort.json created\n\n" + backup
	}
	if m.config.Command != Home {
		return tea.Quit
	}
	m.screen = setupResult
	if msg.err != nil {
		m.result, m.warning = escaped(msg.err.Error()), true
	} else {
		m.config.Project.Encrypted.Status = project.FileRegular
	}
	return m.refresh(false)
}
