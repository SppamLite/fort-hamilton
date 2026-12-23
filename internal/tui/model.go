// Package tui presents Fort's project home, secrets editor and launcher with Bubble Tea.
package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

type Command uint8

const (
	Home Command = iota
	Up
)

type Config struct {
	Project project.Project
	Command Command
}

type Store interface {
	app.Store
	Rotate(secrets.Revision, *identity.PrivateKey, *identity.PrivateKey, string, func() error) error
	Rename(secrets.Revision, *identity.PrivateKey, string) error
}

func Run(ctx context.Context, config Config, store Store, input io.Reader, output io.Writer) error {
	// Bubble Tea sends raw terminal input to its trace file, before masking.
	if os.Getenv("TEA_TRACE") != "" {
		return errors.New("disable TEA_TRACE before opening a private session")
	}
	if debug, _ := strconv.ParseBool(os.Getenv("TEA_DEBUG")); debug {
		return errors.New("disable TEA_DEBUG before opening a private session")
	}
	ctx, cancel := context.WithCancel(ctx)
	m := newModel(ctx, config, store)
	defer func() {
		cancel()
		// Bubble Tea does not wait for commands. Let active writes finish
		// and subprocess groups stop before clearing the session.
		m.runtimeWork.Lock()
		defer m.runtimeWork.Unlock()
		m.clear()
	}()
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(terminalInput(input)), tea.WithOutput(output)).Run()
	if err != nil {
		return errors.New("terminal session interrupted")
	}
	if config.Command == Home {
		return nil
	}
	if m.commandErr != nil {
		return m.commandErr
	}
	if m.result == "" {
		return errors.New("canceled")
	}
	_, _ = fmt.Fprintln(output, m.result)
	return nil
}

type screen uint8

const (
	home screen = iota
	importPick
	unlock
	keyName
	keyPath
	confirmSetup
	setupResult
	keyDetails
	publicKey
	editor
	rowForm
	searchForm
	confirmRow
	confirmRemove
	confirmDiscard
	resolveConflict
	busy
	confirmLaunch
	launchBusy
	launchResult
	logsPick
	logsView
)

type homeAction int

const (
	importSecrets homeAction = iota
	editSecrets
	inspectKey
	launchContainers
	viewLogs
)

var actionTitles = [...]string{"Import env file…", "Edit secrets", "Key details", "Up", "Logs"}

type model struct {
	ctx         context.Context //nolint:containedctx // Bubble Tea commands inherit the lifetime of this terminal session.
	config      Config
	store       Store
	screen      screen
	width       int
	height      int
	action      homeAction
	provider    project.ProviderStatus
	linger      project.LingerStatus
	probing     bool
	notice      string
	warning     bool
	busyLabel   string
	keyInfo     identity.KeyInfo
	reviewed    secrets.Revision
	keyChange   keyChange
	publicPage  int
	reviewPage  int
	reviewRows  []string
	private     privateInput
	setup       keySetup
	importIndex int
	result      string
	commandErr  error

	prepareLaunch   func(context.Context, project.Project) (launchPreview, error)
	launchSelection project.Project
	launchPlan      launchPreview
	launchStarted   bool
	launchCancel    context.CancelFunc
	logs            logsState
	runtimeWork     sync.Mutex

	input         textinput.Model
	value         textinput.Model
	valueFocus    bool
	valueRejected bool
	button        editorAction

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
	linger project.LingerStatus
}

func newModel(ctx context.Context, config Config, store Store) *model {
	m := &model{ctx: ctx, config: config, store: store, width: 80, height: 24, prepareLaunch: prepareProjectLaunch}
	m.action = m.firstHomeAction()
	return m
}

func (m *model) Init() tea.Cmd {
	//exhaustive:enforce
	switch m.config.Command {
	case Home:
		if m.config.Project.Podman == "" {
			return nil
		}
		ctx := m.ctx
		return func() tea.Msg { return project.ProbeLinger(ctx) }
	case Up:
		m.action = launchContainers
		return m.reviewLaunch()
	}
	return tea.Quit
}

func (m *model) failAction(err error) tea.Cmd {
	if m.config.Command != Home {
		m.commandErr = err
		return tea.Quit
	}
	if m.action == launchContainers {
		return m.showLaunchResult(false, err.Error(), true)
	}
	m.resetSetup()
	m.keyChange = noKeyChange
	m.screen = home
	m.setNotice(err.Error(), true)
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if m.width != msg.Width || m.height != msg.Height {
			m.width, m.height = msg.Width, msg.Height
			m.sizeInputs()
			switch m.screen {
			case confirmLaunch, confirmSetup, confirmRow:
				m.startReview(m.screen)
			}
		}
	case refreshedMsg:
		if msg.err != nil {
			if msg.probe {
				m.probing = false
			}
			if m.screen == home {
				if errors.Is(msg.err, project.ErrMultipleEncrypted) {
					m.config.Project.Encrypted = project.File{Status: project.FileUnusable}
					m.action = max(m.action, m.firstHomeAction())
					m.setNotice(msg.err.Error(), true)
				} else {
					m.setNotice("Could not refresh the project. Check that the directory still exists.", true)
				}
			}
			break
		}
		if m.config.Project.Podman != msg.project.Podman {
			m.provider = project.ProviderUnchecked
		}
		m.config.Project = msg.project
		m.action = max(m.action, m.firstHomeAction())
		if msg.probe {
			return m, m.checkProvider(msg.project.Podman)
		}
	case project.LingerStatus:
		// A refresh can finish before the initial home screen probe.
		if m.linger == project.LingerUnchecked {
			m.linger = msg
		}
	case providerMsg:
		m.probing = false
		m.linger = msg.linger
		if msg.podman == m.config.Project.Podman {
			m.provider = msg.status
		}
	case dotenvLoadedMsg:
		return m, m.finishImport(msg)
	case keyChangedMsg:
		return m, m.finishChange(msg)
	case openedMsg:
		if msg.err != nil {
			m.retryUnlock(msg.err)
			return m, nil
		}
		m.session = msg.session
		m.screen, m.query, m.selected = editor, "", 0
	case savedMsg:
		return m, m.finishSave(msg)
	case launchCheckedMsg:
		return m, m.finishLaunchCheck(msg)
	case launchFinishedMsg:
		return m, m.finishLaunch(msg)
	case logsMsg:
		return m, m.updateLogs(msg)
	case tea.MouseClickMsg:
		return m, m.editorClick(msg)
	case tea.MouseWheelMsg:
		if m.screen == editor && !m.tooSmall() && m.button == noAction {
			switch msg.Button {
			case tea.MouseWheelUp:
				return m, m.editorKey("up")
			case tea.MouseWheelDown:
				return m, m.editorKey("down")
			}
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.PasteMsg:
		if msg.Content == rejectedPaste {
			if m.screen == unlock {
				m.private.reset()
			}
			if m.screen == rowForm {
				m.valueRejected = true
			}
			m.setNotice("Fort rejected the paste. Paste the text again.", true)
			return m, nil
		}
		if m.screen == unlock {
			m.private.visible = false
			m.private.append(msg.Content, false)
			return m, nil
		}
		return m, m.updateInput(msg)
	default:
		return m, m.updateInput(msg)
	}
	return m, nil
}

func (m *model) key(key tea.KeyPressMsg) tea.Cmd {
	k := key.String()
	if m.screen == logsPick || m.screen == logsView {
		return m.logsKey(k)
	}
	if m.screen == unlock {
		return m.unlockKey(key)
	}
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
		if m.screen == resolveConflict {
			return m.conflictKey(k)
		}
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
	if m.button != noAction && !m.tooSmall() {
		return m.buttonKey(k)
	}
	//exhaustive:enforce
	switch m.screen {
	case home:
		return m.homeKey(k)
	case importPick:
		return m.importPickKey(k)
	case editor:
		return m.editorKey(k)
	case confirmDiscard, confirmRemove:
		return m.confirmKey(k)
	case resolveConflict:
		return m.conflictKey(k)
	case keyDetails, publicKey:
		return m.keyDetailsKey(k)
	case setupResult:
		if k == "enter" || k == "esc" {
			m.result = ""
			if m.action == inspectKey {
				return m.inspect(keyDetails)
			}
			m.screen = home
			m.setNotice("", false)
			return m.refresh(false)
		}
	case keyName, keyPath:
		return m.setupKey(key)
	case rowForm, searchForm:
		return m.inputKey(key)
	case confirmLaunch, confirmSetup, confirmRow:
		cmd := m.reviewKey(k)
		if m.screen != confirmLaunch && m.screen != confirmRow && m.screen != confirmSetup {
			m.reviewRows = nil
		}
		return cmd
	case launchResult:
		if k == "enter" || k == "esc" {
			m.screen = home
			m.setNotice("", false)
		}
	case busy, launchBusy, unlock, logsPick, logsView:
		// Handled above.
	}
	return nil
}

func (m *model) firstHomeAction() homeAction {
	p := m.config.Project
	if p.Encrypted.Status == project.FileMissing && len(p.Dotenv) != 0 {
		return importSecrets
	}
	return editSecrets
}

func (m *model) homeKey(key string) tea.Cmd {
	first := m.firstHomeAction()
	m.action = max(m.action, first)
	n := homeAction(len(actionTitles)) - first
	switch key {
	case "esc", "q":
		return tea.Quit
	case "up", "k", "shift+tab":
		m.action = first + (m.action-first+n-1)%n
		m.setNotice("", false)
	case "down", "j", "tab":
		m.action = first + (m.action-first+1)%n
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
		case importSecrets:
			return m.beginImport()
		case editSecrets:
			//exhaustive:enforce
			switch m.config.Project.Encrypted.Status {
			case project.FileRegular:
				return m.inspect(unlock)
			case project.FileMissing:
				return m.beginSetup(keySetup{})
			case project.FileUnusable:
				m.setNotice("Keep one regular <name>.fort.json or .fort.json file.", true)
			}
		case inspectKey:
			return m.inspect(keyDetails)
		case launchContainers:
			return m.reviewLaunch()
		case viewLogs:
			return m.startLogs()
		}
	}
	return nil
}

func (m *model) refresh(checkProvider bool) tea.Cmd {
	dir := m.config.Project.Dir
	return func() tea.Msg {
		p, err := project.Discover(dir)
		return refreshedMsg{project: p, probe: checkProvider, err: err}
	}
}

func (m *model) checkProvider(podman string) tea.Cmd {
	ctx := m.ctx
	return func() tea.Msg {
		msg := providerMsg{podman: podman, status: project.ProbeProvider(ctx, podman)}
		if podman != "" {
			msg.linger = project.ProbeLinger(ctx)
		}
		return msg
	}
}

func (m *model) setNotice(text string, warning bool) { m.notice, m.warning = text, warning }

func (m *model) clear() {
	m.clearLaunch()
	m.clearLogs()
	m.resetForm()
	m.private.reset()
	m.keyInfo = identity.KeyInfo{}
	m.resetSetup()
	m.keyChange = noKeyChange
	m.result = ""
	if m.session != nil {
		_ = m.session.Close(true)
		m.session = nil
	}
}
