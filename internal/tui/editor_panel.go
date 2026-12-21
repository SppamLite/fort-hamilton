package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type editorAction int

const (
	noAction editorAction = iota
	addRow
	findRow
	revealRow
	deleteRow
	saveRows
	doneRow
	cancelRow
	acceptRemoval
	acceptDiscard
)

type editorButton struct {
	action   editorAction
	label    string
	disabled bool
}

func (m *model) buttons() []editorButton {
	visibility := "Reveal"
	if m.reveal {
		visibility = "Hide"
	}
	cancel := editorButton{cancelRow, "Cancel", false}
	switch m.screen {
	case rowForm:
		return []editorButton{{doneRow, "Done", false}, {revealRow, visibility, false}, cancel}
	case confirmRemove:
		return []editorButton{cancel, {acceptRemoval, "Delete", false}}
	case confirmDiscard:
		if !m.session.Dirty() {
			return []editorButton{cancel, {acceptDiscard, "Leave", false}}
		}
		return []editorButton{cancel, {acceptDiscard, "Discard", false}}
	default:
		empty := len(m.session.Find(m.query)) == 0
		return []editorButton{{addRow, "+ Add", false}, {findRow, "Find", false}, {revealRow, visibility, empty}, {deleteRow, "Delete", empty}, {saveRows, "Save", !m.session.NeedsSave()}}
	}
}

func (m *model) buttonKey(key string) tea.Cmd {
	buttons := m.buttons()
	for i, b := range buttons {
		if b.action != m.button {
			continue
		}
		switch key {
		case "left":
			m.button = buttons[(i+len(buttons)-1)%len(buttons)].action
		case "right":
			m.button = buttons[(i+1)%len(buttons)].action
		case "enter", "space":
			if !b.disabled {
				return m.activate(b.action)
			}
		case "esc", "up", "tab", "shift+tab":
			m.button = noAction
			if m.screen == rowForm {
				return m.focusField(m.valueFocus)
			}
			if m.screen != editor {
				return m.confirmKey("esc")
			}
		}
		break
	}
	return nil
}

func (m *model) activate(action editorAction) tea.Cmd {
	m.button = noAction
	switch action {
	case addRow:
		return m.editRow(-1)
	case findRow:
		return m.editorKey("/")
	case revealRow:
		m.reveal = !m.reveal
		if m.screen == rowForm {
			toggleVisibility(&m.value)
			return m.focusField(m.valueFocus)
		}
	case deleteRow:
		ids := m.session.Find(m.query)
		m.rowIndex = ids[min(m.selected, len(ids)-1)]
		m.screen, m.reveal, m.button = confirmRemove, false, cancelRow
		m.setNotice("", false)
	case saveRows:
		return m.save()
	case doneRow:
		if m.needsRowReview() {
			m.reveal = false
			m.value.EchoMode = textinput.EchoPassword
			m.startReview(confirmRow)
			return nil
		}
		m.applyRow()
		if m.screen == rowForm {
			return m.focusField(m.valueFocus)
		}
	case cancelRow:
		if m.screen != rowForm {
			return m.confirmKey("esc")
		}
		m.resetForm()
		m.screen = editor
		m.setNotice("", false)
	case acceptRemoval, acceptDiscard:
		return m.confirmKey("y")
	}
	return nil
}

// Hit regions and text share the same cell coordinates, including wrapped
// buttons. Recompute them on click so a resize cannot leave stale targets.
type editorPanel struct {
	lines []string
	hits  []editorHit
}

type editorHit struct {
	x, end, y int
	action    editorAction
	row       int
}

func (m *model) editorClick(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft || m.tooSmall() || !m.editorScreen() {
		return nil
	}
	x, y := msg.X, msg.Y-2 // Title and subtitle.
	if m.framed() {
		x -= frame.GetHorizontalFrameSize() / 2
		y -= 2 // Border and spacer.
	}
	for _, hit := range m.editorPanel().hits {
		if hit.y != y || x < hit.x || x >= hit.end {
			continue
		}
		if hit.action != noAction {
			return m.activate(hit.action)
		}
		value := x >= m.keyWidth()+4
		if m.screen == rowForm {
			return m.focusField(value)
		}
		m.selected, m.button, m.reveal = hit.row, noAction, false
		if x < 2 {
			return nil
		}
		cmd := m.editorKey("enter")
		if value && m.screen == rowForm {
			return m.focusField(true)
		}
		return cmd
	}
	return nil
}

func (m *model) editorScreen() bool {
	return m.screen == editor || m.screen == rowForm || m.screen == confirmRemove || m.screen == confirmDiscard
}

func (m *model) keyWidth() int { return min(m.innerWidth()/2, 28) }

func (m *model) editorPanel() editorPanel {
	var p editorPanel
	switch m.screen {
	case editor, rowForm:
		m.table(&p)
	case confirmRemove:
		name, _ := m.session.Key(m.rowIndex)
		p.lines = append(p.lines, reviewLines(name, m.innerWidth())...)
	case confirmDiscard:
		if m.session.Dirty() {
			p.lines = append(p.lines, "Discard this draft?")
		} else {
			p.lines = append(p.lines, "Leave without retrying sync?")
		}
	}
	w := m.innerWidth()
	p.lines = append(p.lines, muted.Render(strings.Repeat("─", w)))
	var line string
	x := 0
	for _, b := range m.buttons() {
		label := "[" + b.label + "]"
		style := text
		if b.disabled {
			style = muted
		} else if b.action == saveRows || b.action == doneRow {
			style = primary
		}
		if b.action == m.button {
			style = focus
			label = ">" + b.label + "<"
			if b.action == acceptRemoval || b.action == acceptDiscard {
				style = focus.Foreground(lipgloss.Color("#F87171"))
			}
		}
		size := ansi.StringWidth(label)
		if x+size > w {
			p.lines = append(p.lines, line)
			line, x = "", 0
		}
		if !b.disabled {
			p.hits = append(p.hits, editorHit{x: x, end: x + size, y: len(p.lines), action: b.action})
		}
		if x > 0 {
			line += " "
		}
		line += style.Render(label)
		x += size + 1
	}
	p.lines = append(p.lines, line)
	return p
}

func (m *model) table(p *editorPanel) {
	ids := m.session.Find(m.query)
	sel := min(m.selected, len(ids)-1)
	if m.screen == rowForm && m.rowIndex < 0 {
		sel = len(ids)
		ids = append(ids, -1)
	}
	w, kw := m.innerWidth(), m.keyWidth()
	vw := w - kw - 4
	label := "VALUE"
	if m.reveal {
		label = "VALUE · Visible"
	}
	p.lines = append(p.lines, muted.Render("  "+column("NAME", kw)+"  "+label))
	if len(ids) == 0 {
		p.lines = append(p.lines, muted.Render("No rows. Choose Add or Find."))
		return
	}
	visible := m.height - 14
	if m.session.SyncPending() {
		visible--
	}
	visible = max(1, visible)
	start := max(0, sel-visible+1)
	end := min(start+visible, len(ids))
	for i := start; i < end; i++ {
		if m.screen == editor || i == sel {
			p.hits = append(p.hits, editorHit{end: w, y: len(p.lines), row: i})
		}
		if i == sel && m.screen == rowForm {
			p.lines = append(p.lines, "  "+column(m.input.View(), kw)+"  "+m.value.View())
			continue
		}
		key, _ := m.session.Key(ids[i])
		value := "••••••"
		if i == sel && m.reveal {
			row, _ := m.session.Entry(ids[i])
			value = row.Value
			if value == "" {
				value = "(empty)"
			}
		}
		line := column(key, kw) + "  " + ansi.Truncate(value, vw, "…")
		if i == sel {
			p.lines = append(p.lines, focus.Width(w).Render("› "+line))
		} else {
			p.lines = append(p.lines, text.Render("  "+line))
		}
	}
	if len(ids) > visible {
		p.lines = append(p.lines, muted.Render(fmt.Sprintf("Rows %d–%d of %d", start+1, end, len(ids))))
	}
}
