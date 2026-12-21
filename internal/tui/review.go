package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Wrap identifiers without inserting or dropping spaces at line boundaries.
func reviewLines(s string, width int) []string {
	return strings.Split(ansi.Hardwrap(escaped(s), width, true), "\n")
}

func (m *model) startReview(next screen) {
	m.screen, m.reviewPage = next, 0
	m.setNotice("", false)
	if m.tooSmall() {
		return
	}
	switch next {
	case confirmLaunch:
		m.reviewRows = m.launchReviewRows()
	case confirmSetup:
		m.reviewRows = m.setupReview()
	case confirmRow:
		m.reviewRows = m.rowReview()
	}
}

func (m *model) reviewSize() int {
	size := m.pageSize()
	if m.session != nil && m.session.SyncPending() {
		size--
	}
	return max(1, size)
}

func (m *model) reviewBody(title, subtitle string) (string, string, []string, []string) {
	size := m.reviewSize()
	start := m.reviewPage * size
	end := min(start+size, len(m.reviewRows))
	keys := "y Confirm · Esc Cancel"
	if m.screen == confirmSetup && m.keyChange != rotateKey {
		keys = "y Confirm · n Edit · Esc Cancel"
	}
	if len(m.reviewRows) > size {
		subtitle = fmt.Sprintf("Page %d/%d", m.reviewPage+1, (len(m.reviewRows)+size-1)/size)
		keys = "↑ Back · y Confirm · Esc Cancel"
		if end < len(m.reviewRows) {
			keys = "↓ Next · ↑ Back · Esc Cancel"
		} else if m.screen == confirmSetup && m.keyChange != rotateKey {
			keys = "↑ Back  y Confirm  n Edit  Esc"
		}
	}
	return title, subtitle, m.reviewRows[start:end], []string{keys}
}

func (m *model) reviewKey(key string) tea.Cmd {
	last := (m.reviewPage+1)*m.reviewSize() >= len(m.reviewRows)
	switch key {
	case "down", "pgdown":
		if !last {
			m.reviewPage++
		}
	case "up", "pgup":
		m.reviewPage = max(0, m.reviewPage-1)
	case "y":
		if !last || len(m.reviewRows) == 0 {
			return nil
		}
		switch m.screen {
		case confirmLaunch:
			if m.launchPlan.run != nil {
				m.screen = unlock
			}
		case confirmSetup:
			if m.keyChange != noKeyChange {
				return m.unlockReviewedKey()
			}
			return m.changeKey(nil)
		case confirmRow:
			m.screen = rowForm
			m.sizeInputs()
			m.applyRow()
			if m.screen == rowForm {
				return m.focusField(m.valueFocus)
			}
		}
	case "esc", "n":
		switch m.screen {
		case confirmLaunch:
			m.clearLaunch()
			if m.config.Command == Up {
				return tea.Quit
			}
			m.screen = home
		case confirmSetup:
			if key == "n" && m.keyChange != rotateKey {
				if m.keyChange == renameKey {
					return m.beginInput(keyName, m.setup.name, false)
				}
				return m.beginInput(keyPath, m.setup.path, false)
			}
			if m.keyChange != noKeyChange {
				m.backToKeyDetails()
			} else {
				m.resetSetup()
				m.screen = home
			}
		case confirmRow:
			m.screen = rowForm
			m.sizeInputs()
			return m.focusField(m.valueFocus)
		}
	}
	return nil
}
