package tui

import (
	"errors"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

// A single-line textinput normalizes newlines and retains immutable copies.
// Keep the original lines in one bounded buffer and render only a mask.
const maxUnlockBytes = 64 << 10

type privateInput struct {
	data          []byte
	raw, overflow bool
}

func (p *privateInput) reset() {
	clear(p.data)
	*p = privateInput{}
}

func (p *privateInput) append(s string, raw bool) {
	p.raw = p.raw || raw
	if p.overflow || len(s) > maxUnlockBytes-len(p.data) {
		clear(p.data)
		p.data, p.overflow = nil, true
		return
	}
	if p.data == nil {
		p.data = make([]byte, 0, maxUnlockBytes)
	}
	p.data = append(p.data, s...)
}

func (p *privateInput) read(dir string) (*identity.PrivateKey, error) {
	defer p.reset()
	if p.overflow {
		return nil, errors.New("private key input is too long")
	}
	input := string(p.data)
	if path, ok := strings.CutPrefix(input, "@"); ok {
		path = strings.TrimRight(path, "\r\n")
		if strings.ContainsAny(path, "\r\n") || strings.Contains(path, "AGE-SECRET-KEY-") {
			return nil, errors.New("use @ followed by a private key file path")
		}
		resolved, err := identity.ResolvePath(dir, path)
		if err != nil {
			return nil, err
		}
		return identity.ReadPrivate(resolved)
	}
	return identity.Parse(input)
}

func (m *model) inspect(next screen) tea.Cmd {
	info, err := m.store.Inspect(m.config.Project.Encrypted.Path)
	if err == nil {
		err = identity.ValidateName(info.Name)
	}
	if err != nil {
		return m.failAction(err)
	}
	m.keyInfo = info
	m.screen = next
	m.setNotice("", false)
	return nil
}

func (m *model) unlockKey(key tea.KeyPressMsg) tea.Cmd {
	p := &m.private
	switch key.String() {
	case "esc", "ctrl+c", "ctrl+d":
		p.reset()
		if m.config.Command != Home {
			return tea.Quit
		}
		m.screen = home
		if m.action == launchContainers {
			m.screen = confirmLaunch
		} else if m.keyChange != noKeyChange {
			m.backToKeyDetails()
		}
		m.setNotice("", false)
	case "ctrl+o":
		if len(p.data) == 0 && !p.overflow {
			p.append("@", false)
		}
	case "ctrl+u":
		p.reset()
		m.setNotice("", false)
	case "backspace", "ctrl+h":
		if len(p.data) > 0 {
			_, n := utf8.DecodeLastRune(p.data)
			cut := len(p.data) - n
			clear(p.data[cut:])
			p.data = p.data[:cut]
		}
	case "ctrl+j":
		p.append("\n", true)
	case "tab":
		p.append("\t", true)
	case "enter", "ctrl+g":
		if len(p.data) == 0 && !p.overflow {
			return nil
		}
		// Without bracketed paste a CR inside a file is indistinguishable
		// from Enter. Never submit a prefix, even across slow SSH reads.
		if key.String() == "enter" && p.raw {
			p.append("\n", true)
			return nil
		}
		id, err := p.read(m.config.Project.Dir)
		if err != nil {
			m.retryUnlock(err)
			return nil
		}
		if m.action == launchContainers {
			return m.startLaunch(id)
		}
		if m.keyChange != noKeyChange {
			return m.changeKey(id)
		}
		return m.open(id)
	default:
		if key.Text != "" {
			p.append(key.Text, true)
		}
	}
	return nil
}

func (m *model) retryUnlock(err error) {
	m.screen = unlock
	m.setNotice(err.Error(), true)
}

func (m *model) unlockBody() (string, string, []string, []string) {
	title := "Unlock secrets"
	switch m.keyChange {
	case rotateKey:
		title = "Rotate with the same key pair"
	case replaceKey:
		title = "Replace key pair"
	case renameKey:
		title = "Rename key"
	}
	if m.action == launchContainers {
		title = "Unlock to launch"
	}
	w := m.innerWidth()
	rows := wrap("Enter the private key for "+m.keyInfo.Name+":", w)
	rows = append(rows, primary.Render("› ")+text.Render(strings.Repeat("•", min(16, len(m.private.data)))))
	if m.keyChange == renameKey {
		rows = append(rows, wrap("New key name: "+m.setup.name, w)...)
	}
	if m.private.overflow {
		rows = append(rows, warn.Render("Too long. Ctrl+U to clear."))
	}
	submit := "Enter"
	if m.private.raw {
		submit = "Ctrl+G"
	}
	hint := "Paste key or use @path"
	if len(m.private.data) != 0 && m.private.data[0] == '@' {
		hint = "Private key path · Ctrl+U Clear"
	} else if m.private.raw {
		hint = "Enter New line · Ctrl+U Clear"
	}
	path := m.displayPath(m.config.Project.Encrypted.Path)
	if m.config.Command == Up {
		rows = append(rows, m.launchPathRows(m.launchSelection)...)
		path = "Podman Compose"
	}
	return title, path, rows, []string{hint, submit + " Unlock · Esc Cancel"}
}
