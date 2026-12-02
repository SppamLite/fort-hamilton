package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type launchRunner func(context.Context, secrets.Document) error

type launchCheckedMsg struct {
	run launchRunner
	err error
}

type launchFinishedMsg struct {
	keyPath string
	retry   bool
	err     error
}

func (m *model) reviewLaunch() {
	p := m.config.Project
	switch {
	case m.prepareLaunch == nil:
		m.setNotice("Encrypted Launch is disabled.", true)
	case m.probing:
		m.setNotice("Wait for the provider check.", true)
	case p.Encrypted.Status != project.FileRegular:
		m.setNotice("Launch needs an encrypted file.", true)
	case p.Compose.Status != project.FileRegular:
		m.setNotice("Launch needs a regular Compose file.", true)
	case p.Podman == "":
		m.setNotice("Install Podman, then press r.", true)
	default:
		m.launchSelection, m.screen = p, confirmLaunch
		m.setNotice("", false)
	}
}

func (m *model) launchReviewRows() []string {
	p, w := m.launchSelection, m.innerWidth()
	var rows []string
	for _, field := range [][2]string{{"Project", p.Dir}, {"Encrypted file", p.Encrypted.Path}, {"Compose file", p.Compose.Path}} {
		rows = append(rows, muted.Render(field[0]))
		rows = append(rows, strings.Split(ansi.Hardwrap(escaped(field[1]), w, true), "\n")...)
	}
	rows = append(rows, "")
	for _, line := range wrap("Only launch trusted Compose files. Services may access the host.", w) {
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
		if m.prepareLaunch == nil || !m.launchReviewFits(m.launchReviewRows()) {
			return nil
		}
		p, prepare := m.launchSelection, m.prepareLaunch
		return m.launchCommand("Checking Compose provider…", func(ctx context.Context) tea.Msg {
			run, err := prepare(ctx, p)
			return launchCheckedMsg{run: run, err: err}
		})
	}
	return nil
}

func (m *model) launchCommand(label string, run func(context.Context) tea.Msg) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.launchCancel = cancel
	m.resetForm()
	m.setNotice("", false)
	m.screen, m.busyLabel = launchBusy, label
	work := &m.launchWork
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
	m.launchRun = nil
}

func (m *model) finishLaunchCheck(msg launchCheckedMsg) tea.Cmd {
	canceled := m.launchCancel == nil
	m.cancelLaunchWork()
	switch {
	case canceled || errors.Is(msg.err, context.Canceled):
		m.showLaunchResult("Launch canceled. No services were started.", true)
	case errors.Is(msg.err, context.DeadlineExceeded):
		m.showLaunchResult("The Compose provider check timed out. No services were started.", true)
	case msg.err != nil || msg.run == nil:
		m.showLaunchResult("Could not verify a safe Compose launcher. No services were started.", true)
	default:
		m.launchRun = msg.run
		return m.beginInput(unlock, "Paste a private age identity", true)
	}
	return nil
}

func (m *model) startLaunch(id *identity.Identity, keyPath string) tea.Cmd {
	path, run, store := m.launchSelection.Encrypted.Path, m.launchRun, m.store
	if run == nil {
		m.resetForm()
		m.showLaunchResult("Encrypted Launch is disabled. No services were started.", true)
		return nil
	}
	return m.launchCommand("Unlocking and launching…", func(ctx context.Context) tea.Msg {
		if err := ctx.Err(); err != nil {
			id = nil
			return launchFinishedMsg{err: err}
		}
		doc, err := readLaunchDocument(store, path, id, keyPath)
		id = nil
		if ctxErr := ctx.Err(); ctxErr != nil {
			return launchFinishedMsg{err: ctxErr}
		}
		if err != nil {
			return launchFinishedMsg{err: err, keyPath: keyPath, retry: true}
		}
		return launchFinishedMsg{err: run(ctx, doc)}
	})
}

func readLaunchDocument(store app.Store, path string, id *identity.Identity, keyPath string) (secrets.Document, error) {
	if keyPath != "" {
		var err error
		id, err = identity.ReadRecovery(keyPath)
		if err != nil {
			return nil, err // Recovery errors don't include paths or key material.
		}
	}
	doc, _, err := store.Open(path, id)
	if err != nil {
		return nil, errors.New("could not authenticate the encrypted file; check the key and file")
	}
	return doc, nil
}

func (m *model) finishLaunch(msg launchFinishedMsg) tea.Cmd {
	canceled := m.launchCancel == nil
	m.cancelLaunchWork()
	switch {
	case msg.err == nil:
		m.showLaunchResult("Compose finished successfully. Application health was not checked.", false)
	case errors.Is(msg.err, context.Canceled), errors.Is(msg.err, context.DeadlineExceeded), canceled && msg.retry:
		m.showLaunchResult("Launch canceled. Containers already started may still be running.", true)
	case msg.retry:
		return m.failedOpen(msg.err, msg.keyPath)
	default:
		m.showLaunchResult("Compose could not finish launching. Some resources may have started.", true)
	}
	return nil
}

func (m *model) showLaunchResult(message string, warning bool) {
	m.clearLaunch()
	m.screen = launchResult
	m.setNotice(message, warning)
}
