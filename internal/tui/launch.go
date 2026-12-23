package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type launchPreview struct {
	hint        identity.KeyInfo
	revision    secrets.Revision
	compose     string
	name        string
	secretCount int
	linger      project.LingerStatus
	services    []project.ServiceReview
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

func prepareProjectLaunch(ctx context.Context, local project.Project) (launchPreview, error) {
	plan, err := project.PrepareLaunch(ctx, local)
	if err != nil {
		return launchPreview{}, err
	}
	hint, rev := plan.Document()
	return launchPreview{
		hint: hint, revision: rev, compose: plan.ComposePath(), name: plan.Name(),
		secretCount: plan.SecretCount(), services: plan.Review(), run: plan.Run,
		linger: project.ProbeLinger(ctx),
	}, nil
}

func (m *model) reviewLaunch() tea.Cmd {
	p, prepare := m.config.Project, m.prepareLaunch
	m.launchSelection = p
	return m.launchCommand("Preparing launch…", func(ctx context.Context) tea.Msg {
		if err := ctx.Err(); err != nil {
			return launchCheckedMsg{err: err}
		}
		plan, err := prepare(ctx, p)
		return launchCheckedMsg{plan: plan, err: err}
	})
}

func (m *model) launchReviewRows() []string {
	plan, w := m.launchPlan, m.innerWidth()
	rows := reviewLines("Project: "+plan.name, w)
	add := func(line string) { rows = append(rows, reviewLines(line, w)...) }
	add("Compose file")
	add(plan.compose)
	add("Environment")
	add(m.launchSelection.Encrypted.Path)
	add("Key name: " + plan.hint.Name)
	add(fmt.Sprintf("Selected secrets: %d", plan.secretCount))
	for _, service := range plan.services {
		add("Service: " + service.Name)
		add("Image: " + service.Image)
		add("ID: sha256:" + service.ImageID)
		add("Digest: sha256:" + service.Digest)
		for _, secret := range service.Secrets {
			add("Variable: " + secret.Key)
			add("Alias: " + secret.Alias)
			if secret.Type == "env" {
				add("Env: " + secret.Target)
			} else {
				add("File: /run/secrets/" + secret.Target)
			}
		}
	}
	if plan.linger == project.LingerDisabled {
		for _, line := range wrap("User lingering is disabled. Containers may stop when you log out.", w) {
			rows = append(rows, warn.Render(line))
		}
		add("To enable: loginctl enable-linger")
	}
	for _, line := range wrap("Only launch trusted Compose files. Services may access the host or be recreated.", w) {
		rows = append(rows, warn.Render(line))
	}
	return rows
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
	m.launchStarted = false
}

func (m *model) finishLaunchCheck(msg launchCheckedMsg) tea.Cmd {
	canceled := m.launchCancel == nil
	m.cancelLaunchWork()
	switch {
	case canceled || errors.Is(msg.err, context.Canceled):
		return m.showLaunchResult(false, "Launch canceled. No services were started.", true)
	case msg.err != nil:
		return m.showLaunchResult(false, msg.err.Error(), true)
	default:
		m.launchPlan = msg.plan
		m.launchSelection.Compose.Path = msg.plan.compose
		m.keyInfo = msg.plan.hint
		m.startReview(confirmLaunch)
	}
	return nil
}

func (m *model) startLaunch(id *identity.PrivateKey) tea.Cmd {
	approved := m.launchPlan.revision
	path, run, store := m.launchSelection.Encrypted.Path, m.launchPlan.run, m.store
	return m.launchCommand("Unlocking and launching…", func(ctx context.Context) tea.Msg {
		if err := ctx.Err(); err != nil {
			return launchFinishedMsg{err: err}
		}
		doc, rev, err := store.Open(path, id)
		id = nil // The launch command may outlive the unlock by several minutes.
		defer clear(doc)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return launchFinishedMsg{err: ctxErr}
		}
		if err != nil {
			return launchFinishedMsg{err: err, retry: errors.Is(err, secrets.ErrWrongKey)}
		}
		if !approved.Matches(rev) {
			return launchFinishedMsg{err: project.ErrLaunchChanged}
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
		return m.showLaunchResult(true, note, msg.err != nil)
	case msg.retry && !canceled:
		m.retryUnlock(msg.err)
	case msg.retry || errors.Is(msg.err, context.Canceled) && !errors.Is(msg.err, project.ErrLaunchPartial) && !errors.Is(msg.err, project.ErrLaunchCleanup):
		return m.showLaunchResult(false, "Launch canceled. No services were started.", true)
	case msg.err != nil:
		return m.showLaunchResult(false, msg.err.Error(), true)
	default:
		return m.showLaunchResult(false, "Launch did not finish.", true)
	}
	return nil
}

func (m *model) showLaunchResult(started bool, message string, warning bool) tea.Cmd {
	m.clearLaunch()
	if m.config.Command == Up {
		if started {
			m.result = message
		} else {
			m.commandErr = errors.New(message)
		}
		return tea.Quit
	}
	m.launchStarted = started
	m.screen = launchResult
	m.setNotice(message, warning)
	return nil
}
