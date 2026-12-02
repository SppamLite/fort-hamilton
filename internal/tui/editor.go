package tui

import (
	"errors"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type openedMsg struct {
	session *app.Editor
	keyPath string
	err     error
}

type savedMsg struct {
	session *app.Editor
	err     error
}

func (m *model) beginInput(next screen, placeholder string, masked bool) tea.Cmd {
	m.resetForm()
	m.screen = next
	m.input = newInput(placeholder, masked)
	m.sizeInputs()
	m.setNotice("", false)
	return m.input.Focus()
}

func newInput(placeholder string, masked bool) textinput.Model {
	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = placeholder
	styles := textinput.DefaultDarkStyles()
	styles.Focused.Text, styles.Blurred.Text = text, text
	styles.Focused.Placeholder, styles.Blurred.Placeholder = muted, muted
	styles.Focused.Prompt, styles.Blurred.Prompt = primary, muted
	input.SetStyles(styles)
	input.KeyMap.Paste.SetEnabled(false) // Use terminal bracketed paste, not a clipboard subprocess.
	if masked {
		input.EchoMode = textinput.EchoPassword
		input.EchoCharacter = '•'
	}
	return input
}

func (m *model) resetForm() {
	m.input, m.value = textinput.Model{}, textinput.Model{}
	m.valueFocus, m.reveal = false, false
}

func (m *model) updateInput(msg tea.Msg) tea.Cmd {
	switch m.screen {
	case unlock, unlockFile, identityInput, searchForm, newSecrets:
	case rowForm:
		if m.valueFocus {
			if paste, ok := msg.(tea.PasteMsg); ok {
				// The field uses reversible single-line escapes. Convert a paste
				// before the widget can normalize whitespace or strip newlines.
				insertEscaped(&m.value, paste.Content)
				return nil
			}
			var cmd tea.Cmd
			m.value, cmd = m.value.Update(msg)
			return cmd
		}
	default:
		return nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if (m.screen == newSecrets || m.screen == unlockFile) && strings.Contains(m.input.Value(), "AGE-SECRET-KEY-") {
		m.input.Reset()
		m.setNotice("Enter a file path, not the contents of a private key.", true)
	}
	return cmd
}

func insertEscaped(input *textinput.Model, text string) {
	current := []rune(input.Value())
	pos := input.Position()
	insert := escaped(text)
	input.SetValue(string(current[:pos]) + insert + string(current[pos:]))
	input.SetCursor(pos + len([]rune(insert)))
}

func (m *model) inputKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		if m.screen == unlockFile {
			return m.beginInput(unlock, "Paste a private age identity", true)
		}
		if m.screen == rowForm || m.screen == searchForm {
			m.screen = editor
		} else if m.screen == unlock && m.launchSelection.Dir != "" {
			m.launchPlan = project.LaunchPlan{}
			m.screen = confirmLaunch
		} else {
			m.screen = home
		}
		m.resetForm()
		m.setNotice("", false)
	case "enter":
		switch m.screen {
		case unlock, unlockFile:
			return m.open()
		case newSecrets:
			return m.startDraft()
		case identityInput:
			m.inspectIdentity()
		case rowForm:
			m.applyRow()
		case searchForm:
			m.query, m.selected = m.input.Value(), 0
			m.screen = editor
			m.resetForm()
		}
	case "ctrl+o":
		switch m.screen {
		case unlock:
			path := m.recoveryPath
			if path == "" {
				path = m.defaultRecoveryPath()
			}
			return m.beginRecovery(unlockFile, path)
		case unlockFile:
			return m.beginInput(unlock, "Paste a private age identity", true)
		}
	case "tab", "shift+tab":
		if m.screen == rowForm {
			m.valueFocus = !m.valueFocus
			if m.valueFocus {
				m.input.Blur()
				return m.value.Focus()
			}
			m.value.Blur()
			return m.input.Focus()
		}
		return m.updateInput(msg)
	case "ctrl+r":
		switch m.screen {
		case unlock, identityInput:
			toggleVisibility(&m.input)
		case rowForm:
			toggleVisibility(&m.value)
			m.reveal = m.value.EchoMode == textinput.EchoNormal
		}
	default:
		return m.updateInput(msg)
	}
	return nil
}

func toggleVisibility(input *textinput.Model) {
	if input.EchoMode == textinput.EchoPassword {
		input.EchoMode = textinput.EchoNormal
	} else {
		input.EchoMode = textinput.EchoPassword
	}
}

func (m *model) parsePastedIdentity() *identity.Identity {
	m.input.EchoMode = textinput.EchoPassword
	id, err := identity.Parse(m.input.Value())
	if err != nil {
		m.setNotice("Use a native age X25519 key. Ctrl+R to check your paste.", true)
		return nil
	}
	return id
}

func (m *model) open() tea.Cmd {
	var id *identity.Identity
	var keyPath string
	if m.screen == unlockFile {
		var err error
		keyPath, err = m.keyFilePath()
		if err != nil {
			m.setNotice(err.Error(), true)
			return nil
		}
	} else {
		id = m.parsePastedIdentity()
		if id == nil {
			return nil
		}
	}
	if m.launchSelection.Dir != "" {
		return m.startLaunch(id, keyPath)
	}
	m.resetForm()
	m.screen, m.busyLabel = busy, "Unlocking encrypted file…"
	m.setNotice("", false)
	path, store, ctx := m.config.Project.Encrypted.Path, m.store, m.ctx
	return func() tea.Msg {
		key := id
		if keyPath != "" {
			var err error
			key, err = identity.ReadRecovery(keyPath)
			if err != nil {
				return openedMsg{err: err, keyPath: keyPath}
			}
		}
		session, err := app.OpenEditor(store, path, key)
		if ctx.Err() != nil && session != nil {
			_ = session.Close(true)
			return nil
		}
		return openedMsg{session: session, keyPath: keyPath, err: err}
	}
}

func (m *model) failedOpen(err error, keyPath string) tea.Cmd {
	var cmd tea.Cmd
	if keyPath == "" {
		cmd = m.beginInput(unlock, "Paste a private age identity", true)
	} else {
		cmd = m.beginRecovery(unlockFile, keyPath)
	}
	m.setNotice(err.Error(), true)
	return cmd
}

func (m *model) inspectIdentity() {
	id := m.parsePastedIdentity()
	if id == nil {
		return
	}
	m.publicKey = id.Recipient()
	m.screen = identityResult
	m.resetForm()
	m.setNotice("", false)
}

func (m *model) editorKey(key string) tea.Cmd {
	rows := m.session.Find(m.query)
	m.selected = min(m.selected, max(0, len(rows)-1))
	if m.tooSmall() && key != "esc" {
		return nil
	}
	switch key {
	case "esc", "q":
		return m.closeEditor(false)
	case "up", "k", "shift+tab":
		m.selected = max(0, m.selected-1)
		m.reveal = false
	case "down", "j", "tab":
		m.selected = min(max(0, len(rows)-1), m.selected+1)
		m.reveal = false
	case "ctrl+n":
		return m.editRow(-1)
	case "enter":
		if len(rows) > 0 {
			return m.editRow(rows[m.selected])
		}
	case "delete", "d":
		if len(rows) > 0 {
			m.rowIndex, m.screen, m.reveal = rows[m.selected], confirmRemove, false
			m.setNotice("", false)
		}
	case "ctrl+r":
		m.reveal = len(rows) > 0 && !m.reveal
	case "/", "ctrl+f":
		cmd := m.beginInput(searchForm, "Search by key", false)
		m.input.SetValue(m.query)
		return cmd
	case "ctrl+s":
		return m.save()
	}
	return nil
}

func (m *model) editRow(index int) tea.Cmd {
	var entry secrets.Entry
	if index >= 0 {
		var err error
		entry, err = m.session.Entry(index)
		if err != nil {
			m.setNotice(err.Error(), true)
			return nil
		}
	}
	cmd := m.beginInput(rowForm, "VARIABLE_NAME", false)
	m.rowIndex = index
	m.input.SetValue(entry.Key)
	m.value = newInput("Empty value", true)
	m.value.SetValue(escaped(entry.Value))
	m.sizeInputs()
	return cmd
}

func (m *model) applyRow() {
	val, err := strconv.Unquote(`"` + m.value.Value() + `"`)
	if err != nil {
		m.setNotice("Invalid value escape. Use Ctrl+R to inspect the value, or paste literal text.", true)
		return
	}
	entry := secrets.Entry{Key: m.input.Value(), Value: val}
	if m.rowIndex < 0 {
		err = m.session.Add(entry)
	} else {
		err = m.session.Update(m.rowIndex, entry)
	}
	if err != nil {
		m.setNotice(err.Error(), true)
		return
	}
	if m.rowIndex < 0 {
		m.query, m.selected = "", len(m.session.Find(""))-1
	}
	m.resetForm()
	m.screen = editor
	m.setNotice("", false)
}

func (m *model) save() tea.Cmd {
	if !m.session.Dirty() {
		m.setNotice("No changes to save.", false)
		return nil
	}
	// The command owns the session while writing. Neither View nor Update will
	// touch it until it is handed back in savedMsg.
	session, ctx := m.session, m.ctx
	m.session, m.screen, m.busyLabel = nil, busy, "Saving encrypted file…"
	m.reveal = false
	m.setNotice("", false)
	return func() tea.Msg {
		err := session.Save()
		if ctx.Err() != nil {
			_ = session.Close(true)
			return nil
		}
		return savedMsg{session: session, err: err}
	}
}

func (m *model) finishSave(msg savedMsg) tea.Cmd {
	var durability *secrets.DurabilityError
	if errors.As(msg.err, &durability) {
		m.setNotice("File installed, but its directory could not be synced.", true)
	} else if msg.err != nil {
		m.setNotice(msg.err.Error(), true)
	} else {
		m.setNotice("Encrypted file saved.", false)
	}
	if msg.session.Locked() {
		m.screen = home
		// Do not briefly offer to create the same file while refreshing.
		m.config.Project.Encrypted.Status = project.FileRegular
		return m.refresh(false)
	}
	m.session, m.screen = msg.session, editor
	return nil
}

func (m *model) closeEditor(quit bool) tea.Cmd {
	if err := m.session.Close(false); errors.Is(err, app.ErrDiscardRequired) {
		m.resetForm()
		m.discardQuit, m.screen = quit, confirmDiscard
		m.setNotice("", false)
		return nil
	}
	return m.exitEditor(quit)
}

func (m *model) exitEditor(quit bool) tea.Cmd {
	m.clear()
	m.screen = home
	m.setNotice("", false)
	if quit {
		return tea.Quit
	}
	return m.refresh(false)
}

func (m *model) confirmKey(key string) tea.Cmd {
	switch key {
	case "esc", "n":
		m.screen = editor
	case "y":
		if m.screen == confirmDiscard {
			return m.exitEditor(m.discardQuit)
		}
		if err := m.session.Remove(m.rowIndex); err != nil {
			m.setNotice(err.Error(), true)
		}
		m.screen = editor
	}
	return nil
}

func escaped(value string) string {
	quoted := strconv.Quote(value)
	return quoted[1 : len(quoted)-1]
}
