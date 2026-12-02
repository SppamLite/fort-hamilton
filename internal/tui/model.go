// Package tui presents Fort's project home, secrets editor and launcher with Bubble Tea.
package tui

import (
	"context"
	"io"
	"sync"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/project"
)

type Config struct {
	Project         project.Project
	FileOverride    string
	ComposeOverride string
}

func Run(ctx context.Context, config Config, store app.Store, input io.Reader, output io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	m := newModel(ctx, config, store)
	defer func() {
		cancel()
		// Bubble Tea doesn't wait for commands. Wait for any active launch
		// to cancel its subprocess group before the main process exits.
		m.launchWork.Lock()
		defer m.launchWork.Unlock()
		m.clear()
	}()
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(input), tea.WithOutput(output)).Run()
	return err
}

type screen uint8

const (
	home screen = iota
	unlock
	unlockFile
	newSecrets
	identityInput
	identityResult
	editor
	rowForm
	searchForm
	confirmRemove
	confirmDiscard
	busy
	confirmLaunch
	launchBusy
	launchResult
)

type homeAction uint8

const (
	editSecrets homeAction = iota
	manageIdentities
	launchContainers
	containerStatus
	stopContainers
)

var actionTitles = [...]string{"Edit secrets", "Manage identities", "Launch containers", "Container status", "Stop containers"}

type model struct {
	ctx          context.Context //nolint:containedctx // Bubble Tea commands inherit the lifetime of this terminal session.
	config       Config
	store        app.Store
	screen       screen
	width        int
	height       int
	action       homeAction
	provider     project.ProviderStatus
	probing      bool
	notice       string
	warning      bool
	busyLabel    string
	publicKey    string
	recoveryPath string

	// Intentionally unset in production until a provider passes the launch policy.
	prepareLaunch   func(context.Context, project.Project) (launchRunner, error)
	launchSelection project.Project
	launchRun       launchRunner
	launchCancel    context.CancelFunc
	launchWork      sync.Mutex

	input       textinput.Model
	value       textinput.Model
	valueFocus  bool
	query       string
	selected    int
	reveal      bool
	session     *app.Editor
	rowIndex    int // -1 for a new row
	discardQuit bool
}

type refreshedMsg struct {
	project project.Project
	probe   bool
	err     error
}

type providerMsg struct {
	podman string
	status project.ProviderStatus
}

func newModel(ctx context.Context, config Config, store app.Store) *model {
	return &model{ctx: ctx, config: config, store: store, width: 80, height: 24}
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.sizeInputs()
	case refreshedMsg:
		if msg.err != nil {
			if msg.probe {
				m.probing = false
			}
			if m.screen == home {
				m.setNotice("Could not refresh the project. Check that the directory still exists.", true)
			}
			break
		}
		if m.config.Project.Podman != msg.project.Podman {
			m.provider = project.ProviderUnchecked
		}
		m.config.Project = msg.project
		if msg.probe {
			return m, m.checkProvider(msg.project.Podman)
		}
	case providerMsg:
		m.probing = false
		if msg.podman == m.config.Project.Podman {
			m.provider = msg.status
		}
	case draftWithRecoveryMsg:
		return m, m.finishDraft(msg)
	case openedMsg:
		if msg.err != nil {
			return m, m.failedOpen(msg.err, msg.keyPath)
		}
		m.session = msg.session
		m.screen, m.query, m.selected = editor, "", 0
	case savedMsg:
		return m, m.finishSave(msg)
	case launchCheckedMsg:
		return m, m.finishLaunchCheck(msg)
	case launchFinishedMsg:
		return m, m.finishLaunch(msg)
	case tea.KeyPressMsg:
		return m, m.key(msg)
	default:
		return m, m.updateInput(msg)
	}
	return m, nil
}

func (m *model) key(key tea.KeyPressMsg) tea.Cmd {
	k := key.String()
	if m.screen == launchBusy {
		if k == "esc" || k == "ctrl+c" {
			m.cancelLaunchWork()
			m.busyLabel = "Canceling launch…"
		}
		return nil
	}
	if m.screen == busy {
		return nil
	}
	if k == "ctrl+c" {
		if m.session != nil {
			return m.closeEditor(true)
		}
		m.clear()
		return tea.Quit
	}
	canQuitHome := m.screen == home && k == "q"
	if m.tooSmall() && k != "esc" && !canQuitHome && m.screen != confirmDiscard && m.screen != launchResult {
		return nil
	}
	//exhaustive:enforce
	switch m.screen {
	case home:
		return m.homeKey(k)
	case editor:
		return m.editorKey(k)
	case confirmDiscard, confirmRemove:
		return m.confirmKey(k)
	case identityResult:
		if k == "enter" || k == "esc" {
			m.resetForm()
			m.publicKey = ""
			m.screen = home
		}
	case unlock, unlockFile, newSecrets, identityInput, rowForm, searchForm:
		return m.inputKey(key)
	case confirmLaunch:
		return m.confirmLaunchKey(k)
	case launchResult:
		if k == "enter" || k == "esc" {
			m.screen = home
			m.setNotice("", false)
		}
	case busy, launchBusy:
		// Key presses are ignored while an operation is in flight.
	}
	return nil
}

func (m *model) homeKey(key string) tea.Cmd {
	switch key {
	case "esc", "q":
		return tea.Quit
	case "up", "k", "shift+tab":
		m.action = (m.action + homeAction(len(actionTitles)) - 1) % homeAction(len(actionTitles))
		m.setNotice("", false)
	case "down", "j", "tab":
		m.action = (m.action + 1) % homeAction(len(actionTitles))
		m.setNotice("", false)
	case "r":
		if !m.probing {
			m.probing = true
			m.setNotice("", false)
			return m.refresh(true)
		}
	case "enter":
		//exhaustive:enforce
		switch m.action {
		case editSecrets:
			//exhaustive:enforce
			switch m.config.Project.Encrypted.Status {
			case project.FileRegular:
				return m.beginInput(unlock, "Paste a private age identity", true)
			case project.FileMissing:
				return m.beginRecovery(newSecrets, m.defaultRecoveryPath())
			case project.FileUnusable:
				m.setNotice("Use --file with a regular file.", true)
			}
		case manageIdentities:
			return m.beginInput(identityInput, "Paste a private age identity", true)
		case launchContainers:
			m.reviewLaunch()
		case containerStatus, stopContainers:
			m.setNotice("Container actions not available.", true)
		}
	}
	return nil
}

func (m *model) refresh(checkProvider bool) tea.Cmd {
	config := m.config
	return func() tea.Msg {
		p, err := project.Discover(config.Project.Dir, config.FileOverride, config.ComposeOverride)
		return refreshedMsg{project: p, probe: checkProvider, err: err}
	}
}

func (m *model) checkProvider(podman string) tea.Cmd {
	ctx := m.ctx
	return func() tea.Msg {
		return providerMsg{podman: podman, status: project.ProbeProvider(ctx, podman)}
	}
}

func (m *model) setNotice(text string, warning bool) { m.notice, m.warning = text, warning }

func (m *model) clear() {
	m.clearLaunch()
	m.resetForm()
	m.publicKey = ""
	if m.session != nil {
		_ = m.session.Close(true)
		m.session = nil
	}
}
