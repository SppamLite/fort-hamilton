package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type keyChange uint8

const (
	noKeyChange keyChange = iota
	renameKey
	rotateKey
	replaceKey
)

const backupReminder = "Private key saved. Back it up somewhere safe."

type keySetup struct {
	name, path string
	blocked    bool
	source     string
	rows       secrets.Document
	gitWarning string
}

func (m *model) beginSetup(setup keySetup) tea.Cmd {
	m.resetSetup()
	setup.name = identity.DefaultName(m.config.Project.Dir)
	m.setup = setup
	return m.beginInput(keyName, setup.name, false)
}

func (m *model) resetSetup() {
	clear(m.setup.rows)
	m.setup = keySetup{}
}

func (m *model) backToKeyDetails() {
	m.resetForm()
	m.resetSetup()
	m.keyChange = noKeyChange
	m.screen = keyDetails
	m.setNotice("", false)
}

func (m *model) keyDetailsKey(key string) tea.Cmd {
	if m.screen == publicKey {
		switch key {
		case "esc":
			m.backToKeyDetails()
		case "up", "pgup":
			m.publicPage = max(0, m.currentPublicPage()-1)
		case "down", "pgdown":
			m.publicPage = min(m.publicPages()-1, m.currentPublicPage()+1)
		}
		return nil
	}
	switch key {
	case "esc":
		m.keyInfo = identity.KeyInfo{}
		m.screen = home
	case "p":
		m.screen, m.publicPage = publicKey, 0
	case "n":
		m.keyChange = renameKey
		return m.beginInput(keyName, "New key name", false)
	case "r":
		m.keyChange = rotateKey
		return m.inspect(unlock)
	case "k":
		m.keyChange = replaceKey
		return m.beginSetup(keySetup{})
	}
	return nil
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
		if m.keyChange != noKeyChange {
			m.backToKeyDetails()
			return nil
		}
		m.resetForm()
		m.resetSetup()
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
			if m.keyChange == renameKey {
				m.resetForm()
				return m.inspect(unlock)
			}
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
			if m.keyChange == replaceKey {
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
	if m.keyChange == replaceKey {
		return append(rows, wrap("Replace the key pair for this document. Keep your old private key for backups.", w)...)
	}
	rows = append(rows, muted.Render("Create encrypted document"))
	rows = append(rows, strings.Split(ansi.Hardwrap(m.setup.name+project.EncryptedSuffix, w, true), "\n")...)
	if m.setup.source != "" {
		rows = append(rows, muted.Render(fmt.Sprintf("Import %s from", variableCount(len(m.setup.rows)))))
		rows = append(rows, strings.Split(ansi.Hardwrap(escaped(m.setup.source), w, true), "\n")...)
		rows = append(rows, wrap("The plaintext file stays unchanged.", w)...)
		if m.setup.gitWarning != "" {
			for _, row := range wrap(m.setup.gitWarning, w) {
				rows = append(rows, warn.Render(row))
			}
		}
	}
	return rows
}

func (m *model) setupBody() (string, string, []string, []string) {
	title, w := "Create secrets", m.innerWidth()
	subtitle := "Use the same name for both files"
	if m.action == importSecrets {
		title = "Import secrets"
	}
	switch m.keyChange {
	case renameKey:
		title, subtitle = "Rename key", "Only the label changes"
	case replaceKey:
		title, subtitle = "Replace key pair", m.displayPath(m.config.Project.Encrypted.Path)
	}
	switch m.screen {
	case confirmSetup:
		rows := m.setupReview()
		if !m.reviewFits(rows) {
			return title, "Confirm key pair", wrap("Enlarge the terminal to read the full review.", w), []string{"Esc Cancel"}
		}
		return title, "Confirm key pair", rows, []string{"y Confirm · n Edit · Esc Cancel"}
	case setupResult:
		style, status := good, "Ready"
		if m.warning {
			style, status = warn, "Check the files"
		}
		if m.action == inspectKey {
			title = "Key update"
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
	if m.keyChange == renameKey {
		label, hint = "New key name", "The key pair and filenames will stay the same."
	}
	if m.screen == keyPath {
		label, hint = "Save private key to", "Choose a new file outside the project."
		if m.keyChange == noKeyChange {
			subtitle = m.setup.name + project.EncryptedSuffix
		}
	}
	rows := append(wrap(hint, w), "", primary.Render(label), m.input.View())
	return title, subtitle, rows, []string{"Enter Continue · Esc Cancel"}
}

type keyChangedMsg struct {
	created *app.Editor
	path    string
	err     error
	retry   bool
}

func (m *model) changeKey(key *identity.PrivateKey) tea.Cmd {
	m.screen, m.busyLabel = busy, "Updating encrypted document…"
	m.setNotice("", false)
	ctx, local, setup, store, change := m.ctx, m.config.Project, m.setup, m.store, m.keyChange
	prompt := m.keyInfo
	work := &m.runtimeWork
	return func() tea.Msg {
		work.Lock()
		defer work.Unlock()
		if err := ctx.Err(); err != nil {
			return keyChangedMsg{err: err}
		}
		path := local.Encrypted.Path
		if change == noKeyChange {
			current, err := project.Discover(local.Dir)
			if err != nil {
				return keyChangedMsg{err: err}
			}
			if current.Encrypted.Status != project.FileMissing {
				return keyChangedMsg{err: errors.New("an encrypted document already exists; no files changed")}
			}
			path = filepath.Join(local.Dir, setup.name+project.EncryptedSuffix)
			session, err := app.Initialize(store, path, setup.path, setup.name, setup.rows)
			if ctx.Err() != nil && session != nil {
				_ = session.Close(true)
				return nil
			}
			return keyChangedMsg{created: session, path: path, err: err}
		}
		doc, rev, err := store.Open(path, key)
		clear(doc)
		if err != nil {
			return keyChangedMsg{err: err, retry: errors.Is(err, secrets.ErrWrongKey)}
		}
		if err := ctx.Err(); err != nil {
			return keyChangedMsg{err: err}
		}
		switch change {
		case renameKey:
			err = store.Rename(rev, key, setup.name)
		case rotateKey:
			// Don't accidentally rename a file that changed during unlock.
			// Rotate checks the revision again before replacing the file.
			info, err := store.Inspect(path)
			if err != nil {
				return keyChangedMsg{err: err}
			}
			if info != prompt || info.PublicKey != key.PublicKey() {
				return keyChangedMsg{err: errors.New("key details changed; check the encrypted document and retry")}
			}
			return keyChangedMsg{err: store.Rotate(rev, key, key, info.Name)}
		case replaceKey:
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
		return fmt.Errorf("new private key saved to %q; keep both private keys and check the encrypted document before retrying: %w", s.path, err)
	}
	return nil
}

func (m *model) finishChange(msg keyChangedMsg) tea.Cmd {
	switch {
	case msg.retry:
		m.retryUnlock(msg.err)
		return nil
	case msg.err != nil:
		m.screen, m.result, m.warning = setupResult, escaped(msg.err.Error()), true
	case msg.created != nil:
		m.config.Project.Encrypted = project.File{Path: msg.path, Status: project.FileRegular}
		m.config.Project.Dotenv = nil
		m.action = editSecrets
		m.session = msg.created
		m.screen, m.query, m.selected = editor, "", 0
		notice := backupReminder
		if m.setup.source != "" {
			notice = "Imported " + variableCount(len(m.setup.rows)) + ". " + notice
		}
		m.setNotice(notice, false)
	default:
		m.screen = setupResult
		switch m.keyChange {
		case renameKey:
			m.result = "✓ Key name changed to " + m.setup.name + ". The filenames are unchanged."
		case rotateKey:
			m.result = "✓ Document rotated. Keep using the same private key."
		case replaceKey:
			m.result = "✓ Document rotated with the new key pair.\n\n" + backupReminder + " Keep your old private key for backups."
		}
	}
	m.resetSetup()
	m.keyChange = noKeyChange
	return nil
}
