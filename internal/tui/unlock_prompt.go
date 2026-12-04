package tui

import (
	"context"
	"io"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

// PromptLaunchUnlock reads one unlock input in the alternate screen so an
// explicitly revealed key does not become part of the normal scrollback.
func PromptLaunchUnlock(ctx context.Context, in io.Reader, out io.Writer) (string, bool) {
	m := newLaunchUnlockPrompt(80)
	defer func() { m.input.Reset() }()
	if _, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithoutSignalHandler()).Run(); err != nil || ctx.Err() != nil {
		return "", false
	}
	return m.result, m.result != ""
}

// ReadLaunchIdentity handles input from the command and menu launch prompts.
func ReadLaunchIdentity(input string) (*identity.Identity, error) {
	if path, ok := strings.CutPrefix(input, "@"); ok {
		return identity.ReadRecovery(path)
	}
	return identity.Parse(input)
}

type unlockEcho uint8

const (
	unlockAuto unlockEcho = iota
	unlockShow
	unlockHide
)

type launchUnlockPrompt struct {
	input  textinput.Model
	width  int
	echo   unlockEcho
	result string
	done   bool
}

func newLaunchUnlockPrompt(width int) *launchUnlockPrompt {
	return &launchUnlockPrompt{input: newInput("", true), width: width}
}

func (m *launchUnlockPrompt) Init() tea.Cmd {
	m.resize(m.width)
	return m.input.Focus()
}

func (m *launchUnlockPrompt) resize(width int) {
	m.width = max(1, width)
	m.input.SetWidth(max(1, m.width-3))
}

func (m *launchUnlockPrompt) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	if m.done {
		return m, tea.Quit
	}
	return m, cmd
}

func (m *launchUnlockPrompt) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width)
		return nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter":
			if strings.TrimSpace(m.input.Value()) == "" {
				return nil
			}
			m.result = m.input.Value()
			m.finish()
			return nil
		case "esc", "ctrl+c", "ctrl+d":
			m.finish()
			return nil
		case "ctrl+r":
			m.echo = unlockHide
			if m.input.EchoMode == textinput.EchoPassword {
				m.echo = unlockShow
			}
			m.updateEcho()
			return nil
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.updateEcho()
	return cmd
}

func (m *launchUnlockPrompt) updateEcho() {
	value := m.input.Value()
	path := strings.HasPrefix(value, "@") && !strings.Contains(value, "AGE-SECRET-KEY-")
	m.input.EchoMode = textinput.EchoPassword
	if m.echo == unlockShow || (m.echo == unlockAuto && path) {
		m.input.EchoMode = textinput.EchoNormal
	}
}

func (m *launchUnlockPrompt) finish() {
	m.done = true
	m.input.Reset()
}

func (m *launchUnlockPrompt) help() string {
	if m.input.EchoMode == textinput.EchoNormal {
		return "Ctrl+R Hide · Enter Unlock · Esc Cancel"
	}
	return "Ctrl+R Reveal · Enter Unlock · Esc Cancel"
}

func (m *launchUnlockPrompt) View() tea.View {
	if m.done {
		return altView("")
	}
	lines := []string{primary.Render("Age key or @recovery-file"), m.input.View()}
	for _, line := range wrap(m.help(), m.width) {
		lines = append(lines, muted.Render(line))
	}
	return altView(fitLines(lines, m.width))
}
