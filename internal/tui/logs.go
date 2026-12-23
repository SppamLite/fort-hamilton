package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/project"
)

const (
	logsByteLimit    = 64 << 10
	logsPollInterval = 150 * time.Millisecond
	logsTailTimeout  = 30 * time.Second
	logsAtTail       = -1
	logsScrollStep   = 8
)

type logsState struct {
	token      uint64
	cancel     context.CancelFunc
	inspection *project.Inspection
	containers []project.Container
	selected   int
	pickTop    int
	err        error
	output     logsOutput
}

type logsOutput struct {
	capture  *logsCapture
	lines    []string // Terminal-safe text, one entry per log line.
	maxWidth int
	top      int
	left     int
	omitted  bool
	follow   bool
	stopped  bool
}

type logsMsg struct {
	token      uint64
	poll       bool
	inspection *project.Inspection
	containers []project.Container
	err        error
}

func (m *model) startLogs() tea.Cmd {
	m.clearLogs()
	m.setNotice("", false)
	m.screen = logsPick
	local := m.config.Project
	return m.logsCommand(func(ctx context.Context) logsMsg {
		inspection, err := project.PrepareInspection(local)
		if err != nil {
			return logsMsg{err: err}
		}
		containers, err := inspection.Containers(ctx)
		return logsMsg{inspection: inspection, containers: containers, err: err}
	})
}

func (m *model) readLogs(follow bool) tea.Cmd {
	inspection, selected := m.logs.inspection, m.logs.containers[m.logs.selected]
	capture := new(logsCapture)
	m.logs.output = logsOutput{capture: capture, top: logsAtTail, follow: follow}
	m.logs.err = nil
	m.screen = logsView
	cmd := m.logsCommand(func(ctx context.Context) logsMsg {
		if !follow {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, logsTailTimeout)
			defer cancel()
		}
		return logsMsg{err: inspection.Logs(ctx, selected, follow, capture)}
	})
	if follow {
		return tea.Batch(cmd, pollLogs(m.logs.token))
	}
	return cmd
}

func (m *model) logsCommand(run func(context.Context) logsMsg) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.logs.token++
	m.logs.cancel = cancel
	token, work := m.logs.token, &m.runtimeWork
	return func() tea.Msg {
		work.Lock()
		defer work.Unlock()
		// Bubble Tea can schedule a command after the screen or session closes.
		if err := ctx.Err(); err != nil {
			return logsMsg{token: token, err: err}
		}
		msg := run(ctx)
		msg.token = token
		return msg
	}
}

func pollLogs(token uint64) tea.Cmd {
	return tea.Tick(logsPollInterval, func(time.Time) tea.Msg { return logsMsg{token: token, poll: true} })
}

func (m *model) updateLogs(msg logsMsg) tea.Cmd {
	if msg.token != m.logs.token || m.logs.cancel == nil || (m.screen != logsPick && m.screen != logsView) {
		return nil
	}
	if msg.poll {
		m.logs.output.snapshot()
		return pollLogs(msg.token)
	}
	m.cancelLogsWork()
	m.logs.err = msg.err
	if m.screen == logsPick {
		m.logs.inspection, m.logs.containers = msg.inspection, msg.containers
	} else {
		m.logs.output.snapshot()
		m.logs.output.capture = nil
	}
	return nil
}

func (m *model) cancelLogsWork() {
	if m.logs.cancel != nil {
		m.logs.cancel()
		m.logs.cancel = nil
	}
}

func (m *model) clearLogs() {
	m.cancelLogsWork()
	m.logs = logsState{token: m.logs.token + 1}
}

func (m *model) logsKey(k string) tea.Cmd {
	if k == "esc" || k == "ctrl+c" {
		if m.screen == logsPick {
			m.clearLogs()
			m.screen = home
		} else {
			active := m.logs.cancel != nil
			m.cancelLogsWork()
			if k == "ctrl+c" && active {
				m.logs.output.snapshot()
				m.logs.output.capture = nil
				m.logs.output.stopped = true
			} else {
				m.logs.output = logsOutput{}
				m.logs.err = nil
				m.screen = logsPick
			}
		}
		return nil
	}
	if m.tooSmall() {
		return nil
	}
	if m.screen == logsPick {
		return m.logsPickKey(k)
	}
	if k == "f" && m.logs.cancel == nil {
		return m.readLogs(true)
	}
	if k == "left" || k == "right" {
		out := &m.logs.output
		limit := out.rightLimit(m.innerWidth())
		left := min(out.left, limit)
		if k == "left" {
			out.left = max(0, left-logsScrollStep)
		} else {
			out.left = min(limit, left+logsScrollStep)
		}
		return nil
	}
	_, _, visible := m.logsViewLayout()
	last := max(0, len(m.logs.output.lines)-visible)
	top := m.logs.output.start(visible)
	if next := logsMove(k, top, visible, last); next != top || k == "end" {
		if next == last {
			next = logsAtTail // Stay at the newest line as follow output arrives.
		}
		m.logs.output.top = next
	}
	return nil
}

func (m *model) logsPickKey(k string) tea.Cmd {
	if m.logs.cancel != nil || m.logs.err != nil || len(m.logs.containers) == 0 {
		return nil
	}
	if k == "enter" || k == "f" {
		return m.readLogs(k == "f")
	}
	visible := m.logsPickVisible()
	m.logs.selected = logsMove(k, m.logs.selected, visible, len(m.logs.containers)-1)
	m.logs.pickTop = m.logsPickStart(visible)
	return nil
}

func logsMove(k string, pos, page, last int) int {
	switch k {
	case "up", "k", "shift+tab":
		return max(0, pos-1)
	case "down", "j", "tab":
		return min(last, pos+1)
	case "pgup":
		return max(0, pos-page)
	case "pgdown":
		return min(last, pos+page)
	case "home":
		return 0
	case "end":
		return last
	default:
		return pos
	}
}

var logsPickKeys = []string{"↑↓ Move · PgUp/PgDn · Home/End", "Enter Read · f Follow · Esc Back"}

func (m *model) logsBody() (title, subtitle string, rows, keys []string) {
	if m.screen == logsPick {
		return m.logsPickBody()
	}
	title = "Recent logs"
	if m.logs.output.follow {
		title = "Container logs"
		if m.logs.cancel != nil {
			title = "Following logs"
		}
	}
	w := m.innerWidth()
	subtitle = logsContainerLabel(m.logs.containers[m.logs.selected], w)
	rows, keys, visible := m.logsViewLayout()
	out := &m.logs.output
	lines := out.lines
	start := out.start(visible)
	end := min(start+visible, len(lines))
	left := min(out.left, out.rightLimit(w))
	for _, line := range lines[start:end] {
		rows = append(rows, text.Render(logsLineWindow(line, left, w)))
	}
	if len(lines) > visible {
		rows = append(rows, logsRange("Lines", start, end, len(lines)))
	}
	return title, subtitle, rows, keys
}

func (m *model) logsPickBody() (title, subtitle string, rows, keys []string) {
	title, subtitle = "Container logs", "Project containers"
	if m.logs.inspection != nil {
		subtitle = "Fort scope: " + escaped(m.logs.inspection.Name())
	}
	keys = []string{"Esc Back"}
	switch {
	case m.logs.cancel != nil:
		rows = []string{muted.Render("Loading containers…")}
	case m.logs.err != nil:
		rows = m.logsErrorRows()
	case len(m.logs.containers) == 0:
		rows = wrap("No containers found. Choose Up from the home menu to start this project.", m.innerWidth())
	default:
		keys = logsPickKeys
		visible := m.logsPickVisible()
		start := m.logsPickStart(visible)
		end := min(start+visible, len(m.logs.containers))
		for i := start; i < end; i++ {
			label := logsContainerLabel(m.logs.containers[i], m.innerWidth()-2)
			if i == m.logs.selected {
				rows = append(rows, focus.Render("› "+label))
			} else {
				rows = append(rows, text.Render("  "+label))
			}
		}
		if len(m.logs.containers) > visible {
			rows = append(rows, logsRange("Containers", start, end, len(m.logs.containers)))
		}
	}
	return title, subtitle, rows, keys
}

func (m *model) logsViewLayout() (rows, keys []string, visible int) {
	out := m.logs.output
	keys = []string{"↑↓ Lines · ←→ Scroll · PgUp/PgDn", "f Follow · Esc Back"}
	if full := keys[0] + " · Home/End"; ansi.StringWidth(full) <= m.innerWidth() {
		keys[0] = full
	}
	if m.logs.cancel != nil {
		keys[1] = "Ctrl+C Stop · Esc Back"
	}
	switch {
	case m.logs.err != nil:
		rows = m.logsErrorRows()
	case m.logs.cancel != nil && !out.follow:
		rows = append(rows, muted.Render("Loading logs…"))
	case m.logs.cancel != nil && len(out.lines) == 0:
		rows = append(rows, muted.Render("Waiting for log output…"))
	case out.stopped:
		rows = append(rows, muted.Render("Log read stopped."))
	case out.follow && m.logs.cancel == nil:
		rows = append(rows, muted.Render("Follow ended."))
	}
	if len(out.lines) == 0 && m.logs.cancel == nil && m.logs.err == nil && !out.stopped {
		rows = append(rows, muted.Render("No logs yet."))
	}
	if out.omitted {
		rows = append(rows, warn.Render("Earlier log text was omitted."))
	}
	available := m.logsBodyHeight(len(keys)) - len(rows)
	return rows, keys, logsVisible(len(out.lines), available)
}

func (m *model) logsErrorRows() []string {
	label := escaped(m.logs.err.Error())
	if errors.Is(m.logs.err, context.DeadlineExceeded) {
		label = "The Podman request timed out."
	}
	rows := wrap(label, m.innerWidth())
	if len(rows) > 2 {
		rows = []string{rows[0], ansi.Truncate(rows[1]+"…", m.innerWidth(), "…")}
	}
	for i, row := range rows {
		rows[i] = warn.Render(row)
	}
	return rows
}

func logsContainerLabel(c project.Container, width int) string {
	state := "unknown"
	if c.State != "" {
		state = escaped(c.State)
	}
	// Leave room for the state even when a container name is very long.
	state = ansi.Truncate(state, max(1, width/3), "…")
	name := ansi.Truncate(escaped(c.Name), max(1, width-ansi.StringWidth(state)-4), "…")
	return name + "  [" + state + "]"
}

func (m *model) logsBodyHeight(keys int) int {
	height := m.height - 2 - keys // Title, subtitle, and key hints.
	if m.framed() {
		height -= 4 // Frame and its two blank lines.
	}
	return height
}

func logsVisible(total, available int) int {
	if total > available {
		available-- // Leave room for the range indicator.
	}
	return max(1, available)
}

func (m *model) logsPickVisible() int {
	return logsVisible(len(m.logs.containers), m.logsBodyHeight(len(logsPickKeys)))
}

func (m *model) logsPickStart(visible int) int {
	return min(max(0, m.logs.pickTop, m.logs.selected-visible+1), m.logs.selected, max(0, len(m.logs.containers)-visible))
}

func (out *logsOutput) start(visible int) int {
	last := max(0, len(out.lines)-visible)
	if out.top == logsAtTail {
		return last
	}
	return min(out.top, last)
}

func (out *logsOutput) rightLimit(width int) int {
	return max(0, out.maxWidth-width)
}

func logsLineWindow(line string, left, width int) string {
	// Skip whole characters, including wide ones that straddle the left edge.
	for left > 0 && line != "" {
		cluster, cells := ansi.FirstGraphemeCluster(line, ansi.GraphemeWidth)
		line = line[len(cluster):]
		left -= cells
	}
	return ansi.Truncate(line, width, "…")
}

func logsRange(label string, start, end, total int) string {
	return muted.Render(fmt.Sprintf("%s %d–%d of %d", label, start+1, end, total))
}

func (out *logsOutput) snapshot() {
	if out.capture == nil {
		return
	}
	raw, omitted, changed := out.capture.snapshot()
	if changed {
		out.lines = strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
		out.maxWidth = 0
		for i, line := range out.lines {
			out.lines[i] = escaped(line)
			out.maxWidth = max(out.maxWidth, ansi.StringWidth(out.lines[i]))
		}
		out.omitted = omitted
	}
}

// logsCapture retains the newest bytes without blocking Podman on UI updates.
type logsCapture struct {
	mu      sync.Mutex
	buf     [logsByteLimit]byte
	end     int
	size    int
	omitted bool
	changed bool
}

func (b *logsCapture) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if n == 0 {
		return 0, nil
	}
	if n > len(b.buf)-b.size {
		b.omitted = true
	}
	if n >= len(b.buf) {
		p = p[n-len(b.buf):]
		b.end = 0
	}
	first := copy(b.buf[b.end:], p)
	copy(b.buf[:], p[first:])
	b.end = (b.end + len(p)) % len(b.buf)
	b.size = min(b.size+len(p), len(b.buf))
	b.changed = true
	return n, nil
}

func (b *logsCapture) snapshot() (raw string, omitted, changed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.changed {
		return "", b.omitted, false
	}
	var s strings.Builder
	s.Grow(b.size)
	start := (b.end - b.size + len(b.buf)) % len(b.buf)
	first := min(b.size, len(b.buf)-start)
	s.Write(b.buf[start : start+first])
	s.Write(b.buf[:b.size-first])
	b.changed = false
	return s.String(), b.omitted, true
}
