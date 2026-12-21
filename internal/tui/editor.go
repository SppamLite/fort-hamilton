package tui

import (
	"errors"
	"strconv"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type openedMsg struct {
	session *app.Editor
	err     error
}

type savedMsg struct {
	merge   bool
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
	m.valueFocus, m.reveal, m.button = false, false, noAction
	m.valueRejected = false
}

func (m *model) updateInput(msg tea.Msg) tea.Cmd {
	if m.button != noAction {
		return nil
	}
	switch m.screen {
	case keyName, keyPath:
		return m.updateSetup(msg)
	case searchForm:
	case rowForm:
		if m.valueFocus {
			if m.valueRejected {
				return nil
			}
			if paste, ok := msg.(tea.PasteMsg); ok && !secrets.ValidValue(paste.Content) {
				return m.rejectValue()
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

	return cmd
}

// Raw pastes arrive one key at a time. Never allow Done to commit a
// partial value after rejecting a key, even if more text follows.
func (m *model) rejectValue() tea.Cmd {
	m.valueRejected = true
	m.setNotice("Printable ASCII only. Cancel this edit and try again.", true)
	return nil
}

func (m *model) focusField(value bool) tea.Cmd {
	m.valueFocus, m.button = value, noAction
	if value {
		m.input.Blur()
		return m.value.Focus()
	}
	m.value.Blur()
	return m.input.Focus()
}

func (m *model) inputKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.screen == rowForm {
		// Without paste markers CR, LF and Tab arrive as key presses. None
		// of them can leave the value or activate an editor command.
		if m.valueFocus && msg.Text != "" {
			if !secrets.ValidValue(msg.Text) {
				return m.rejectValue()
			}
			return m.updateInput(msg)
		}
		switch msg.String() {
		case "down":
			m.input.Blur()
			m.value.Blur()
			m.button = doneRow
			return nil
		case "shift+tab":
			return m.focusField(false)
		case "tab", "enter", "ctrl+j":
			if !m.valueFocus {
				return m.focusField(true)
			}
			return m.rejectValue()
		case "ctrl+space", "ctrl+@":
			if m.valueFocus {
				return m.rejectValue()
			}
		}
	}
	switch msg.String() {
	case "esc":
		m.screen = editor
		m.resetForm()
		m.setNotice("", false)
	case "enter":
		m.query, m.selected = m.input.Value(), 0
		m.screen = editor
		m.resetForm()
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

func (m *model) open(key *identity.PrivateKey) tea.Cmd {
	m.resetForm()
	m.screen, m.busyLabel = busy, "Unlocking environment…"
	m.setNotice("", false)
	path, store, ctx := m.config.Project.Encrypted.Path, m.store, m.ctx
	return func() tea.Msg {
		session, err := app.OpenEditor(store, path, key)
		if ctx.Err() != nil && session != nil {
			_ = session.Close(true)
			return nil
		}
		return openedMsg{session: session, err: err}
	}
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
	case "tab":
		m.button = addRow
	case "shift+tab":
		m.button = saveRows
	case "up", "k":
		m.selected = max(0, m.selected-1)
		m.reveal = false
	case "down", "j":
		m.selected = min(max(0, len(rows)-1), m.selected+1)
		m.reveal = false
	case "n":
		return m.editRow(-1)
	case "enter":
		if len(rows) > 0 {
			return m.editRow(rows[m.selected])
		}
	case "/":
		cmd := m.beginInput(searchForm, "Search by key", false)
		m.input.SetValue(m.query)
		return cmd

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
	m.value.SetValue(entry.Value)
	m.sizeInputs()
	return cmd
}

// The one-line input can scroll past the only difference between two names.
func (m *model) needsRowReview() bool {
	name := m.input.Value()
	if m.valueRejected || (secrets.Document{{Key: name}}).Validate() != nil {
		return false
	}
	old, _ := m.session.Key(m.rowIndex)
	return len(name) >= m.input.Width() || len(old) >= m.input.Width()
}

func (m *model) rowReview() []string {
	name, w := m.input.Value(), m.innerWidth()
	old, _ := m.session.Key(m.rowIndex)
	if old != "" && old != name {
		rows := append([]string{"Rename"}, reviewLines(old, w)...)
		return append(append(rows, "To"), reviewLines(name, w)...)
	}
	return reviewLines(name, w)
}

func (m *model) applyRow() {
	if m.valueRejected {
		return
	}
	entry := secrets.Entry{Key: m.input.Value(), Value: m.value.Value()}
	var err error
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
	if !m.session.NeedsSave() {
		m.setNotice("No changes to save.", false)
		return nil
	}
	// The command owns the session while writing. Neither View nor Update will
	// touch it until it is handed back in savedMsg.
	session, ctx, work := m.session, m.ctx, &m.runtimeWork
	m.session, m.screen, m.busyLabel = nil, busy, "Saving encrypted document…"
	m.reveal = false
	m.setNotice("", false)
	return func() tea.Msg {
		work.Lock()
		defer work.Unlock()
		if ctx.Err() != nil {
			_ = session.Close(true)
			return nil
		}
		err := session.Save()
		merge := errors.Is(err, secrets.ErrConflict)
		if merge && ctx.Err() == nil {
			err = session.BeginMerge()
		}
		if ctx.Err() != nil {
			_ = session.Close(true)
			return nil
		}
		return savedMsg{session: session, err: err, merge: merge}
	}
}

func (m *model) finishSave(msg savedMsg) tea.Cmd {
	m.session, m.screen = msg.session, editor
	if msg.merge {
		return m.showMerge(msg.err)
	}
	var durability *secrets.DurabilityError
	if errors.As(msg.err, &durability) {
		m.setNotice("The file is visible but may not survive a crash.", true)
	} else if msg.err != nil {
		m.setNotice(msg.err.Error(), true)
	} else {
		m.setNotice("Encrypted document saved.", false)
	}
	return nil
}

func (m *model) showMerge(err error) tea.Cmd {
	m.screen, m.reveal, m.button = editor, false, noAction
	if err != nil {
		m.setNotice("Could not merge. Draft kept. "+err.Error(), true)
	} else if _, ok := m.session.Conflict(); ok {
		m.screen = resolveConflict
		m.setNotice("", false)
	} else {
		m.query, m.selected = "", 0
		if m.session.Dirty() {
			m.setNotice("Merged in memory. Review changes and save again.", true)
		} else {
			m.setNotice("Your draft matches the latest file.", false)
		}
	}
	return nil
}

func (m *model) conflictKey(key string) tea.Cmd {
	switch key {
	case "esc", "ctrl+c":
		m.session.CancelMerge()
		m.screen = editor
		m.setNotice("Merge canceled. Original draft kept.", true)
	case "l", "d":
		return m.showMerge(m.session.ResolveConflict(key == "l"))
	}
	return nil
}

func (m *model) closeEditor(quit bool) tea.Cmd {
	m.button = noAction
	if err := m.session.Close(false); errors.Is(err, app.ErrDiscardRequired) {
		m.resetForm()
		m.discardQuit, m.screen, m.button = quit, confirmDiscard, cancelRow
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
		m.screen, m.button = editor, noAction
	case "y":
		m.button = noAction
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
