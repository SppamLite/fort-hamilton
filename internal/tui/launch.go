package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type launchPreview struct {
	name        string
	secretCount int
	run         func(context.Context, secrets.Document) (bool, error)
}

type launchCheckedMsg struct {
	plan launchPreview
	err  error
}

type launchFinishedMsg struct {
	launched bool
	retry    bool
	err      error
}

func prepareProjectLaunch(local project.Project) (launchPreview, error) {
	plan, err := project.PrepareLaunch(local)
	if err != nil {
		return launchPreview{}, err
	}
	return launchPreview{name: plan.Name(), secretCount: plan.SecretCount(), run: plan.Run}, nil
}

func (m *model) reviewLaunch() tea.Cmd {
	p, prepare := m.config.Project, m.prepareLaunch
	m.launchSelection = p
	return m.launchCommand("Preparing launch…", func(ctx context.Context) tea.Msg {
		if err := ctx.Err(); err != nil {
			return launchCheckedMsg{err: err}
		}
		plan, err := prepare(p)
		return launchCheckedMsg{plan: plan, err: err}
	})
}

func (m *model) launchReviewRows() []string {
	p, w := m.launchSelection, m.innerWidth()
	rows := wrap("Project: "+m.launchPlan.name, w)
	for _, field := range [][2]string{{"Compose file", p.Compose.Path}, {"Encrypted file", p.Encrypted.Path}} {
		rows = append(rows, muted.Render(field[0]))
		rows = append(rows, strings.Split(ansi.Hardwrap(escaped(field[1]), w, true), "\n")...)
	}
	rows = append(rows, fmt.Sprintf("Selected secrets: %d", m.launchPlan.secretCount))
	for _, line := range wrap("Only launch trusted Compose files. Services may access the host or be recreated.", w) {
		rows = append(rows, warn.Render(line))
	}
	return rows
}

func (m *model) launchReviewFits(rows []string) bool {
	height := m.height - 3 // Heading, subtitle, and keys.
	if m.framed() {
		height -= 4 // Frame and its two blank lines.
	}
	return len(rows) <= height
}

func (m *model) confirmLaunchKey(key string) tea.Cmd {
	switch key {
	case "esc", "n":
		m.clearLaunch()
		m.screen = home
	case "y":
		if m.launchPlan.run != nil && m.launchReviewFits(m.launchReviewRows()) {
			return m.beginLaunchUnlock()
		}
	}
	return nil
}

func (m *model) beginLaunchUnlock() tea.Cmd {
	m.launchPrompt = *newLaunchUnlockPrompt(m.innerWidth())
	m.screen = launchUnlock
	m.setNotice("", false)
	return m.launchPrompt.Init()
}

func (m *model) updateLaunchUnlock(msg tea.Msg) tea.Cmd {
	if m.tooSmall() {
		key, ok := msg.(tea.KeyPressMsg)
		if !ok || (key.String() != "esc" && key.String() != "ctrl+c") {
			return nil
		}
	}
	cmd := m.launchPrompt.update(msg)
	if !m.launchPrompt.done {
		return cmd
	}
	input := m.launchPrompt.result
	m.launchPrompt = launchUnlockPrompt{}
	if input == "" {
		m.screen = confirmLaunch
		m.setNotice("", false)
		return nil
	}
	return m.startLaunch(input)
}

func (m *model) launchCommand(label string, run func(context.Context) tea.Msg) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.launchCancel = cancel
	m.setNotice("", false)
	m.screen, m.busyLabel = launchBusy, label
	work := &m.runtimeWork
	return func() tea.Msg {
		work.Lock()
		defer work.Unlock()
		return run(ctx)
	}
}

func (m *model) cancelLaunchWork() {
	if m.launchCancel != nil {
		m.launchCancel()
		m.launchCancel = nil
	}
}

func (m *model) clearLaunch() {
	m.cancelLaunchWork()
	m.launchSelection = project.Project{}
	m.launchPlan = launchPreview{}
	m.launchPrompt = launchUnlockPrompt{}
	m.launchStarted = false
}

func (m *model) finishLaunchCheck(msg launchCheckedMsg) tea.Cmd {
	canceled := m.launchCancel == nil
	m.cancelLaunchWork()
	switch {
	case canceled || errors.Is(msg.err, context.Canceled):
		m.showLaunchResult(false, "Launch canceled. No services were started.", true)
	case msg.err != nil:
		m.showLaunchResult(false, msg.err.Error(), true)
	default:
		m.launchPlan = msg.plan
		m.screen = confirmLaunch
	}
	return nil
}

func (m *model) startLaunch(input string) tea.Cmd {
	path, run, store := m.launchSelection.Encrypted.Path, m.launchPlan.run, m.store
	return m.launchCommand("Unlocking and launching…", func(ctx context.Context) tea.Msg {
		if err := ctx.Err(); err != nil {
			return launchFinishedMsg{err: err}
		}
		id, err := ReadLaunchIdentity(input)
		input = ""
		if err != nil {
			return launchFinishedMsg{err: err, retry: true}
		}
		doc, _, err := store.Open(path, id)
		defer clear(doc)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return launchFinishedMsg{err: ctxErr}
		}
		if err != nil {
			return launchFinishedMsg{err: errors.New("could not authenticate the encrypted file; check the key and file"), retry: true}
		}
		launched, err := run(ctx, doc)
		return launchFinishedMsg{launched: launched, err: err}
	})
}

func (m *model) finishLaunch(msg launchFinishedMsg) tea.Cmd {
	canceled := m.launchCancel == nil
	m.cancelLaunchWork()
	switch {
	case msg.launched:
		note := "Compose project " + m.launchPlan.name + " started.\nApplication health was not checked."
		if msg.err != nil {
			note += "\nWarning: " + msg.err.Error() + "."
		}
		m.showLaunchResult(true, note, msg.err != nil)
	case msg.retry && !canceled:
		cmd := m.beginLaunchUnlock()
		m.setNotice(msg.err.Error(), true)
		return cmd
	case msg.retry || errors.Is(msg.err, context.Canceled) && !errors.Is(msg.err, project.ErrLaunchPartial) && !errors.Is(msg.err, project.ErrLaunchCleanup):
		m.showLaunchResult(false, "Launch canceled. No services were started.", true)
	case msg.err != nil:
		m.showLaunchResult(false, msg.err.Error(), true)
	default:
		m.showLaunchResult(false, "Launch did not finish.", true)
	}
	return nil
}

func (m *model) showLaunchResult(started bool, message string, warning bool) {
	m.clearLaunch()
	m.launchStarted = started
	m.screen = launchResult
	m.setNotice(message, warning)
}
