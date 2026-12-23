package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
)

var (
	primary = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#C084FC"))
	muted   = lipgloss.NewStyle().Foreground(lipgloss.Color("#A1A1AA"))
	text    = lipgloss.NewStyle().Foreground(lipgloss.Color("#E4E4E7"))
	good    = lipgloss.NewStyle().Foreground(lipgloss.Color("#86EFAC"))
	warn    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FBBF24"))
	bad     = lipgloss.NewStyle().Foreground(lipgloss.Color("#F87171"))
	focus   = text.Bold(true).Background(lipgloss.Color("#49316B"))
	frame   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#40374E")).Padding(0, 1)
)

func (m *model) tooSmall() bool { return m.width < 32 || m.height < 15 }
func (m *model) framed() bool   { return m.width >= 46 && m.height >= 23 }

func (m *model) innerWidth() int {
	w := m.width
	if m.framed() {
		w -= frame.GetHorizontalFrameSize()
	}
	return max(1, w)
}

func (m *model) sizeInputs() {
	if m.screen == rowForm {
		m.input.SetWidth(max(1, m.keyWidth()-3))
		m.value.SetWidth(max(1, m.innerWidth()-m.keyWidth()-7))
		return
	}
	w := max(1, m.innerWidth()-3)
	m.input.SetWidth(w)
	m.value.SetWidth(w)
}

func (m *model) View() tea.View {
	if m.tooSmall() {
		lines := []string{"Fort Hamilton", "Resize to at least 32 × 15.", "Ctrl+C Quit"}
		switch m.screen {
		case confirmDiscard:
			lines = []string{"Discard unsaved changes?", "y Discard · Esc Cancel"}
			if m.session.SyncPending() {
				lines = append([]string{"Directory sync failed."}, lines...)
				if !m.session.Dirty() {
					lines = []string{"Directory sync failed.", "y Leave · Esc Cancel"}
				}
			}
		case resolveConflict:
			lines = []string{"Edit conflict", "Resize to at least 32 × 15.", "Esc Cancel merge"}
		case busy:
			lines = []string{m.busyLabel}
		case launchBusy:
			lines = []string{m.busyLabel, "Esc Cancel launch"}
		case launchResult:
			lines = []string{"Launch result", "Resize to read the result.", "Esc Back"}
		case unlock:
			lines = []string{"Unlock", "Resize to at least 32 × 15.", "Esc Cancel"}
		case logsPick, logsView:
			lines = []string{"Container logs", "Resize to at least 32 × 15.", "Esc Back"}
		case importPick:
			lines = []string{"Import env file", "Resize to at least 32 × 15.", "Esc Back"}
		}
		return altView(fitLines(lines[:min(len(lines), max(0, m.height))], m.innerWidth()))
	}

	w := m.innerWidth()
	var title, subtitle string
	var body, keys []string
	if m.screen == home {
		title, subtitle = "FORT HAMILTON", "Your secrets. Your machine."
		body = m.homeBody()
		keys = []string{"↑↓ Move · Enter Select · r Check · q Quit"}
		if w < 42 {
			keys = []string{"↑↓ Move  Enter Select  r Check  q Quit"}
			if w < 38 {
				keys = []string{"↑↓ Move  ↵ Select  r Check  q Quit"}
			}
		}
	} else {
		title, subtitle, body, keys = m.detailBody()
	}

	head := []string{primary.Render(title), muted.Render(subtitle)}
	if m.framed() {
		head = append(head, "")
	}
	var foot []string
	if m.session != nil && m.session.SyncPending() {
		foot = append(foot, warn.Render("Directory sync failed. Use Save."))
	}
	if m.notice != "" && m.screen != launchResult {
		style := good
		if m.warning {
			style = warn
		}
		lines := wrap(escaped(m.notice), w)
		if m.screen == home && len(lines) > 1 {
			lines = []string{ansi.Truncate(escaped(m.notice), w, "…")}
		} else if len(lines) > 2 {
			lines = []string{lines[0], ansi.Truncate(lines[1]+"…", w, "…")}
		}
		for _, line := range lines {
			foot = append(foot, style.Render(line))
		}
	}
	if m.framed() {
		foot = append(foot, "")
	}
	for _, key := range keys {
		foot = append(foot, muted.Render(key))
	}
	height := m.height
	if m.framed() {
		height -= 2
	}
	body = body[:min(len(body), max(0, height-len(head)-len(foot)))]
	lines := append(append(head, body...), foot...)
	content := fitLines(lines, w)
	if m.framed() {
		content = frame.Width(m.width).Render(content)
	}
	view := altView(content)
	if m.editorScreen() {
		view.MouseMode = tea.MouseModeCellMotion
	}
	return view
}

func altView(content string) tea.View {
	view := tea.NewView(content)
	view.AltScreen = true
	view.BackgroundColor = lipgloss.Color("#17151F")
	view.ForegroundColor = lipgloss.Color("#E4E4E7")
	return view
}

func (m *model) homeBody() []string {
	p := m.config.Project
	projectName := filepath.Base(p.Dir)
	if projectName == "." || projectName == "/" {
		projectName = p.Dir
	}
	body := []string{primary.Render("Project") + "  " + text.Render(escaped(projectName))}
	if m.framed() {
		body = append(body, muted.Render(escaped(p.Dir)), "")
	}
	body = append(body, m.fileRow("Environment", p.Encrypted),
		m.fileRow("Compose file", p.Compose))
	if p.Podman == "" {
		body = append(body, indicator("○", "Podman", "Not on PATH", warn))
	} else if m.provider == project.PodmanIncompatible {
		body = append(body, indicator("!", "Podman", "Needs 5.4.2+", warn))
	} else {
		body = append(body, indicator("✓", "Podman", "Available", good))
	}
	body = append(body, m.providerRow())
	if p.Podman != "" {
		body = append(body, m.lingerRow())
	}
	if m.framed() {
		if p.Podman != "" && m.linger == project.LingerDisabled {
			body = append(body, warn.Render("Containers may stop at logout."))
		}
		body = append(body, "")
	}
	first := m.firstHomeAction()
	for i, name := range actionTitles[first:] {
		action := first + homeAction(i)
		if action == editSecrets && p.Encrypted.Status == project.FileMissing {
			name = "Create secrets"
		} else if action == importSecrets && len(p.Dotenv) == 1 {
			name = "Import " + escaped(p.Dotenv[0])
		}
		if action == max(m.action, first) {
			body = append(body, focus.Render("› "+name))
		} else {
			body = append(body, text.Render("  "+name))
		}
	}

	return body
}

func (m *model) fileRow(label string, file project.File) string {
	name := m.displayPath(file.Path)
	//exhaustive:enforce
	switch file.Status {
	case project.FileRegular:
		return indicator("✓", label, name, good)
	case project.FileUnusable:
		return indicator("!", label, "Unusable · "+name, bad)
	case project.FileMissing:
		if file.Path == "" {
			return indicator("○", label, "Not created yet", warn)
		}
		return indicator("○", label, "Missing · "+name, warn)

	}
	return indicator("!", label, "Unknown status · "+name, warn)
}

func (m *model) displayPath(path string) string {
	if path == "" {
		return "—"
	}
	if rel, err := filepath.Rel(m.config.Project.Dir, path); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		return escaped(rel)
	}
	return escaped(path)
}

func (m *model) lingerRow() string {
	const label = "User lingering"
	//exhaustive:enforce
	switch m.linger {
	case project.LingerEnabled:
		return indicator("✓", label, "Enabled", good)
	case project.LingerDisabled:
		row := indicator("!", label, "Disabled", warn)
		const hint = " · loginctl enable-linger"
		if ansi.StringWidth(row+hint) <= m.innerWidth() {
			row += muted.Render(hint)
		}
		return row
	case project.LingerUnavailable:
		return indicator("○", label, "Unavailable", muted)
	case project.LingerUnknown:
		return indicator("?", label, "Unknown", muted)
	case project.LingerUnchecked:
		return indicator("…", label, "Checking…", muted)
	}
	return indicator("?", label, "Unknown", muted)
}

func (m *model) providerRow() string {
	const label = "podman-compose"
	if m.probing {
		return indicator("…", label, "Checking…", muted)
	}
	if m.config.Project.Podman == "" {
		return indicator("○", label, "Needs Podman", warn)
	}
	//exhaustive:enforce
	switch m.provider {
	case project.ProviderNoPodmanCompose:
		return indicator("○", label, "Not on PATH", warn)
	case project.ProviderAvailable, project.PodmanIncompatible:
		return indicator("✓", label, "Available", good)
	case project.ProviderIncompatible:
		return indicator("!", label, "Needs 1.3.0+ (1.x)", warn)
	case project.ProviderUnavailable:
		return indicator("!", label, "Unavailable", bad)
	case project.ProviderTimedOut:
		return indicator("!", label, "Check timed out", warn)
	case project.ProviderUnchecked, project.ProviderNoPodman, project.ProviderCanceled:
		return indicator("○", label, "Not checked", muted)
	}
	return indicator("!", label, "Unknown status", warn)
}

func indicator(mark, label, value string, style lipgloss.Style) string {
	return style.Render(mark) + " " + muted.Render(fmt.Sprintf("%-16s", label)) + " " + text.Render(value)
}

func (m *model) detailBody() (title, subtitle string, rows, keys []string) {
	path := m.displayPath(m.config.Project.Encrypted.Path)
	w := m.innerWidth()
	//exhaustive:enforce
	switch m.screen {
	case unlock:
		return m.unlockBody()
	case importPick:
		return m.importPickBody()
	case keyName, keyPath, confirmSetup, setupResult:
		return m.setupBody()
	case keyDetails:
		rows = wrap("Key name: "+m.keyInfo.Name, w)
		rows = append(rows, wrap("Fingerprint: "+identity.Fingerprint(m.keyInfo.PublicKey), w)...)
		rows = append(rows, "p  View full public key", "n  Rename key", "r  Rotate document", "k  Replace key pair")
		return "Key details", path + " · Not verified", rows, []string{"Esc Back"}
	case publicKey:
		page, size := m.currentPublicPage(), m.pageSize()
		lines := m.publicKeyLines()
		return "Public key", fmt.Sprintf("Not verified · Page %d/%d", page+1, m.publicPages()),
			lines[page*size : min(len(lines), (page+1)*size)], []string{"↑↓ Page · Esc Back"}
	case resolveConflict:
		conflict, _ := m.session.Conflict()
		local, disk := "l  Keep local value", "d  Keep value on disk"
		if conflict.LocalDeleted {
			local = "l  Delete as in local draft"
		}
		if conflict.DiskDeleted {
			disk = "d  Keep deletion on disk"
		}
		return fmt.Sprintf("Edit conflict %d/%d", conflict.Number, conflict.Total), "Choose a version for this name:",
			strings.Split(ansi.Hardwrap(conflict.Name, w, false), "\n"), []string{local, disk, "Esc  Cancel merge"}
	case editor, rowForm, confirmRemove, confirmDiscard:
		title, subtitle = "Environment", "Saved · "+path
		if m.session.SyncPending() {
			subtitle = "Sync pending · " + path
		}
		if m.session.Dirty() {
			subtitle = "Unsaved changes · " + path
		}
		if m.query != "" {
			title += " / Find: " + escaped(m.query)
		}
		keys = []string{"↑↓ Row · Enter Edit · Esc Back", "Tab Actions · Shift+Tab Save"}
		switch m.screen {
		case rowForm:
			title = "Environment / Edit"
			if m.rowIndex < 0 {
				title = "Environment / Add"
			}
			keys = []string{"Tab Value · ↓ Actions", "Esc Cancel"}
			if m.valueFocus {
				keys = []string{"Printable ASCII only", "⇧Tab Name · ↓ Done · Esc Cancel"}
			}
		case confirmRemove:
			title, subtitle = "Environment / Delete", "Delete this name from the draft?"
		case confirmDiscard:
			title, subtitle = "Unsaved changes", "The file will not change."
			if !m.session.Dirty() {
				title, subtitle = "Sync pending", "A crash could lose this save."
			}
		}
		if m.button != noAction {
			keys = []string{"←→ Action · Enter Select", "Esc Back"}
		}
		if ansi.StringWidth(strings.Join(keys, "     ")) <= w {
			keys = []string{strings.Join(keys, "     ")}
		}
		return title, subtitle, m.editorPanel().lines, keys
	case searchForm:
		return "Find secrets", "Search matches variable names only.", []string{m.input.View()}, []string{"Enter Apply · Esc Cancel"}
	case confirmLaunch:
		return m.reviewBody("Confirm launch", "Review the launch plan")
	case confirmRow:
		return m.reviewBody("Confirm variable", "Apply this edit to the draft?")
	case launchBusy:
		return m.busyLabel, "Podman Compose", nil, []string{"Esc Cancel launch"}
	case launchResult:
		style, status := good, "Launch complete"
		if !m.launchStarted {
			status = "Launch did not complete"
		}
		if m.warning {
			style = warn
		}
		for line := range strings.SplitSeq(m.notice, "\n") {
			for _, row := range wrap(escaped(line), w) {
				rows = append(rows, style.Render(row))
			}
		}
		return status, "Podman Compose", rows, []string{"Enter or Esc Back"}
	case logsPick, logsView:
		return m.logsBody()
	case home, busy:
		return m.busyLabel, path, nil, nil
	}
	return "", path, nil, nil
}

func (m *model) publicKeyLines() []string {
	return strings.Split(ansi.Hardwrap(m.keyInfo.PublicKey, m.innerWidth(), true), "\n")
}

func (m *model) pageSize() int {
	height := m.height - 3 // Header, subtitle, and keys.
	if m.framed() {
		height -= 4
	}
	return max(1, height)
}

func (m *model) publicPages() int {
	size := m.pageSize()
	return (len(m.publicKeyLines()) + size - 1) / size
}

func (m *model) currentPublicPage() int {
	return min(m.publicPage, m.publicPages()-1)
}

func column(value string, width int) string {
	value = ansi.Truncate(value, width, "…")
	return value + strings.Repeat(" ", max(0, width-ansi.StringWidth(value)))
}

func fitLines(lines []string, width int) string {
	fitted := make([]string, len(lines))
	for i, line := range lines {
		fitted[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(fitted, "\n")
}

func wrap(line string, width int) []string {
	return strings.Split(ansi.Wrap(line, width, ""), "\n")
}
