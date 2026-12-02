package tui

import (
	"context"
	"io"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// PromptLaunchUnlock reads one unlock input in the alternate screen so an
// explicitly revealed key does not become part of the normal scrollback.
func PromptLaunchUnlock(ctx context.Context, in io.Reader, out io.Writer) (string, bool) {
	m := &launchUnlockPrompt{input: newInput("", true), width: 80}
	defer func() { m.input.Reset() }()
	if _, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithoutSignalHandler()).Run(); err != nil || ctx.Err() != nil {
		return "", false
	}
	return m.result, m.result != ""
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

func (m *launchUnlockPrompt) Init() tea.Cmd {
	m.input.SetWidth(m.width - 3)
	return m.input.Focus()
}

func (m *launchUnlockPrompt) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(1, msg.Width)
		m.input.SetWidth(max(1, m.width-3))
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter":
			if strings.TrimSpace(m.input.Value()) == "" {
				return m, nil
			}
			m.result = m.input.Value()
			return m.finish()
		case "esc", "ctrl+c", "ctrl+d":
			return m.finish()
		case "ctrl+r":
			m.echo = unlockHide
			if m.input.EchoMode == textinput.EchoPassword {
				m.echo = unlockShow
			}
			m.updateEcho()
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.updateEcho()
	return m, cmd
}

func (m *launchUnlockPrompt) updateEcho() {
	value := m.input.Value()
	path := strings.HasPrefix(value, "@") && !strings.Contains(value, "AGE-SECRET-KEY-")
	m.input.EchoMode = textinput.EchoPassword
	if m.echo == unlockShow || (m.echo == unlockAuto && path) {
		m.input.EchoMode = textinput.EchoNormal
	}
}

func (m *launchUnlockPrompt) finish() (tea.Model, tea.Cmd) {
	m.done = true
	m.input.Reset()
	return m, tea.Quit
}

func (m *launchUnlockPrompt) View() tea.View {
	if m.done {
		return altView("")
	}
	help := "Ctrl+R Reveal · Enter Unlock · Esc Cancel"
	if m.input.EchoMode == textinput.EchoNormal {
		help = "Ctrl+R Hide · Enter Unlock · Esc Cancel"
	}
	lines := []string{primary.Render("Age key or @recovery-file"), m.input.View()}
	for _, line := range wrap(help, m.width) {
		lines = append(lines, muted.Render(line))
	}
	return altView(fitLines(lines, m.width))
}
