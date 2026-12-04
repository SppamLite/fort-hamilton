package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/project"
)

const logsTestID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestLogsPickerAndTail(t *testing.T) {
	containers := make([]project.Container, 0, 30)
	for i := range 29 {
		containers = append(containers, project.Container{Name: fmt.Sprintf("app-%02d", i), State: "running"})
	}
	containers[0].State = "running\a"
	containers = append(containers, project.Container{Name: "z\x1b]0;\n", State: "exited"})
	m := logsTestModel(t, containers, `
    test "$#" = 4
    printf 'first\033[2J\t\r\n\n'
    i=0
    while [ "$i" -lt 50 ]; do
      echo "line-$i"
      i=$((i+1))
    done
    echo tail-last >&2
`)
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	cmd := m.startLogs()
	assertLogsView(t, m, "Loading containers", "Esc Back")
	m.Update(cmd())
	assertLogsView(t, m, "› app-00", `[running\a]`, "Containers 1–", "Enter Read · f Follow · Esc Back")
	press(m, tea.KeyPgDown, 0)
	if m.logs.selected <= 1 {
		t.Fatal("Page Down did not advance the container selection")
	}
	press(m, tea.KeyEnd, 0)
	assertLogsView(t, m, `› z\x1b]0;\n  [exited]`, "of 30")
	m.Update(tea.WindowSizeMsg{Width: 46, Height: 23})
	assertLogsView(t, m, `› z\x1b]0;\n  [exited]`, "Enter Read")

	cmd = press(m, tea.KeyEnter, 0)
	if cmd == nil || m.screen != logsView {
		t.Fatal("Enter did not open the selected container's logs")
	}
	assertLogsView(t, m, "Loading logs", "Ctrl+C Stop")
	m.Update(cmd())
	assertLogsView(t, m, "Recent logs", "tail-last", "of 53")
	press(m, tea.KeyHome, 0)
	assertLogsView(t, m, `first\x1b[2J\t\r`, "line-0", "Lines 1–")
	if got := m.logs.output.lines[:3]; !slices.Equal(got, []string{`first\x1b[2J\t\r`, "", "line-0"}) {
		t.Fatalf("log line boundaries not preserved: %q", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	assertLogsView(t, m, `first\x1b[2J\t\r`, "Esc Back")
	press(m, tea.KeyEnd, 0)
	assertLogsView(t, m, "tail-last")

	m.Update(tea.WindowSizeMsg{Width: 25, Height: 10})
	press(m, tea.KeyEscape, 0)
	if m.screen != logsPick || m.logs.selected != len(containers)-1 {
		t.Fatal("Escape should go back to the same selection even in a small terminal")
	}
	if cmd := press(m, tea.KeyEnter, 0); cmd != nil || m.screen != logsPick {
		t.Fatal("Enter should not start log work below the minimum size")
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != home || m.logs.inspection != nil {
		t.Fatal("Escape should leave the picker and clear its inspection")
	}
}

func TestLogsHorizontalScroll(t *testing.T) {
	const line = `{"level":"info","message":"this line is wider than the terminal","service":"app","trace":"abcdef0123456789","end":"done"}`
	m := logsTestModel(t, []project.Container{{Name: "app", State: "running"}}, `printf '%s\n' '`+line+`'`)
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	m.action = viewLogs
	m.Update(press(m, tea.KeyEnter, 0)())
	m.Update(press(m, tea.KeyEnter, 0)())

	want := escaped(line)
	limit := len(want) - 32 // The escaped JSON is all single-column ASCII.
	var seen string
	for range len(want) {
		plain := assertLogsView(t, m, "↑↓ Lines · ←→ Scroll · PgUp/PgDn", "f Follow · Esc Back")
		row := strings.TrimSuffix(strings.Split(plain, "\n")[2], "…")
		left := m.logs.output.left
		if left > len(seen) || left > limit {
			t.Fatalf("horizontal scroll skipped text at column %d", left)
		}
		seen = seen[:left] + row
		if !strings.HasPrefix(want, seen) {
			t.Fatalf("horizontal scroll rendered unexpected text at column %d: %q", left, row)
		}
		if left == limit {
			break
		}
		press(m, tea.KeyRight, 0)
	}
	if seen != want {
		t.Fatalf("scroll did not show the whole line:\ngot  %q\nwant %q", seen, want)
	}
	press(m, tea.KeyRight, 0)
	if m.logs.output.left != limit {
		t.Fatal("Right should stop at the end of the line")
	}
	m.Update(tea.WindowSizeMsg{Width: 48, Height: 23})
	assertLogsView(t, m, want[len(want)-m.innerWidth():], "Home/End")
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	for range len(want) {
		press(m, tea.KeyLeft, 0)
	}
	if m.logs.output.left != 0 {
		t.Fatal("Left should stop at the beginning of the line")
	}
	assertLogsView(t, m, want[:31]+"…")
}

func TestLogsHorizontalScrollWithWideCharacters(t *testing.T) {
	const suffix = `0123456789012345678901234567890`
	line := "abcdefgh界" + suffix
	if got := logsLineWindow(line, 8, 32); got != "界"+suffix[:29]+"…" {
		t.Fatalf("window at wide character = %q", got)
	}
	if got := logsLineWindow(line, 9, 32); got != suffix {
		t.Fatalf("rightmost window split a wide character or clipped the end: %q", got)
	}
}

func TestLogsEmptyAndErrorStates(t *testing.T) {
	t.Run("empty list", func(t *testing.T) {
		m := logsTestModel(t, nil, "")
		m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
		m.Update(m.startLogs()())
		assertLogsView(t, m, "No containers found. Choose Up", "Esc Back")
		if cmd := press(m, tea.KeyEnter, 0); cmd != nil {
			t.Fatal("Enter started work without a selection")
		}
	})
	t.Run("inspection error", func(t *testing.T) {
		m := newModel(t.Context(), Config{}, nil)
		m.Update(m.startLogs()())
		assertLogsView(t, m, "inspection needs a regular compose.yaml")
	})
	for _, tc := range []struct{ name, body, want string }{
		{"empty log", "exit 0", "No logs yet."},
		{"log error", `printf 'error\033[2J\n' >&2; exit 1`, "could not read project container logs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := logsTestModel(t, []project.Container{{Name: "app", State: "stopped"}}, tc.body)
			m.Update(m.startLogs()())
			assertLogsView(t, m, "app  [stopped]")
			m.Update(press(m, tea.KeyEnter, 0)())
			assertLogsView(t, m, tc.want)
		})
	}
}

func TestLogsFollowAndCancel(t *testing.T) {
	for _, key := range []struct {
		name string
		code rune
		mod  tea.KeyMod
		want screen
	}{
		{"ctrl+c", 'c', tea.ModCtrl, logsView},
		{"esc", tea.KeyEscape, 0, logsPick},
	} {
		t.Run(key.name, func(t *testing.T) {
			m := logsTestModel(t, []project.Container{{Name: "app", State: "running"}}, `
    test "$#" = 5
    test "$4" = --follow
    echo live-output
    exec /bin/sleep 60
`)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			m.ctx = ctx
			m.Update(m.startLogs()())
			cmd := press(m, 'f', 0)
			if cmd == nil {
				t.Fatal("f did not start follow")
			}
			batch, ok := cmd().(tea.BatchMsg)
			if !ok || len(batch) != 2 {
				t.Fatal("follow should start a worker and a UI poll")
			}
			assertLogsView(t, m, "Following logs", "Waiting for log output")
			done := make(chan tea.Msg, 1)
			go func() { done <- batch[0]() }()
			poll := batch[1]
			for len(m.logs.output.lines) == 0 {
				_, poll = m.Update(poll())
				select {
				case msg := <-done:
					t.Fatalf("follow exited before cancellation: %v", msg)
				case <-ctx.Done():
					t.Fatal("follow did not deliver live output")
				default:
				}
			}
			assertLogsView(t, m, "live-output", "Ctrl+C Stop")
			if m.runtimeWork.TryLock() {
				m.runtimeWork.Unlock()
				t.Fatal("follow did not hold the shared runtime lock")
			}
			m.Update(tea.WindowSizeMsg{Width: 25, Height: 10})
			if cmd := press(m, key.code, key.mod); cmd != nil || m.screen != key.want {
				t.Fatalf("%s did not stop follow at a small terminal size", key.name)
			}
			select {
			case msg := <-done:
				result, ok := msg.(logsMsg)
				if !ok || !errors.Is(result.err, context.Canceled) {
					t.Fatalf("follow worker was not canceled: %v", msg)
				}
				m.Update(msg)
			case <-ctx.Done():
				t.Fatal("follow worker did not exit on cancellation")
			}
			m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
			if key.want == logsView {
				assertLogsView(t, m, "Log read stopped.", "live-output", "f Follow")
			} else {
				assertLogsView(t, m, "app  [running]", "Enter Read")
			}
		})
	}
}

func TestLogsIgnoreStaleResults(t *testing.T) {
	m := logsTestModel(t, nil, "")
	old := m.startLogs()()
	press(m, tea.KeyEscape, 0)
	current := m.startLogs()
	m.Update(old)
	assertLogsView(t, m, "Loading containers")
	m.Update(current())
	assertLogsView(t, m, "No containers found")
}

func TestLogsNoisyTailShowsOmission(t *testing.T) {
	m := logsTestModel(t, []project.Container{{Name: "app"}}, `
    i=0
    while [ "$i" -lt 1000 ]; do
      printf '%080d\n' "$i"
      i=$((i+1))
    done
    echo newest
`)
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 15})
	m.Update(m.startLogs()())
	m.Update(press(m, tea.KeyEnter, 0)())
	assertLogsView(t, m, "Earlier log text was omitted.", "newest")
}

func TestLogsCaptureKeepsLatestBytes(t *testing.T) {
	var b logsCapture
	a := strings.Repeat("a", logsByteLimit-3)
	if n, err := b.Write([]byte(a)); n != len(a) || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if got, omitted, changed := b.snapshot(); got != a || omitted || !changed {
		t.Fatalf("first snapshot size = %d, omitted = %t, changed = %t", len(got), omitted, changed)
	}
	_, _ = b.Write([]byte("12345"))
	if got, omitted, changed := b.snapshot(); got != a[2:]+"12345" || !omitted || !changed {
		t.Fatalf("wrapped snapshot size = %d, omitted = %t, changed = %t", len(got), omitted, changed)
	}
	if _, _, changed := b.snapshot(); changed {
		t.Fatal("unchanged buffer reported a new snapshot")
	}
	large := strings.Repeat("b", 2*logsByteLimit) + "\nlast\n"
	if n, err := b.Write([]byte(large)); n != len(large) || err != nil {
		t.Fatalf("large Write = %d, %v", n, err)
	}
	if got, omitted, changed := b.snapshot(); got != large[len(large)-logsByteLimit:] || !omitted || !changed {
		t.Fatalf("large snapshot size = %d, omitted = %t, changed = %t", len(got), omitted, changed)
	}
}

func logsTestModel(t *testing.T, containers []project.Container, body string) *model {
	t.Helper()
	dir := t.TempDir()
	local := project.Project{
		Dir:     dir,
		Compose: project.File{Path: filepath.Join(dir, "compose.yaml"), Status: project.FileRegular},
		Podman:  filepath.Join(dir, "podman"),
	}
	if err := os.WriteFile(local.Compose.Path, []byte("invalid YAML: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	inspection, err := project.PrepareInspection(local)
	if err != nil {
		t.Fatal(err)
	}
	type containerRow struct {
		ID, State string
		Names     []string
		Labels    map[string]string
	}
	rows := make([]containerRow, 0, len(containers))
	for i, c := range containers {
		id := fmt.Sprintf("%064x", i)
		if i == len(containers)-1 {
			id = logsTestID
		}
		rows = append(rows, containerRow{
			ID:     id,
			State:  c.State,
			Names:  []string{c.Name},
			Labels: map[string]string{"io.podman.compose.project": inspection.Name()},
		})
	}
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
set -eu
test "$1" = --remote=false
shift
case "$1" in
  info) echo true ;;
  ps)
    test "$2" = --all
    test "$4" = 'label=io.podman.compose.project=` + inspection.Name() + `'
    /bin/cat <<'JSON'
` + string(data) + `
JSON
    ;;
  logs)
    test "$2" = --tail
    test "$3" = 100
    for id in "$@"; do :; done
    test "$id" = '` + logsTestID + `'
    ` + body + `
    ;;
  *) exit 99 ;;
esac
`
	if err := os.WriteFile(local.Podman, []byte(script), 0o700); err != nil { //nolint:gosec // The test owns the executable stub.
		t.Fatal(err)
	}
	return newModel(t.Context(), Config{Project: local}, nil)
}

func assertLogsView(t *testing.T, m *model, want ...string) string {
	t.Helper()
	view := m.View().Content
	plain := ansi.Strip(view)
	for _, label := range want {
		if !strings.Contains(plain, label) {
			t.Fatalf("view at %dx%d is missing %q:\n%s", m.width, m.height, label, plain)
		}
	}
	if strings.ContainsAny(plain, "\r\a\t\u001b") || strings.Contains(view, "\x1b[2J") || strings.Contains(view, "\x1b]0;") {
		t.Fatalf("view includes raw container controls: %q", view)
	}
	lines := strings.Split(plain, "\n")
	if len(lines) > m.height {
		t.Fatalf("view uses %d lines, terminal allows %d", len(lines), m.height)
	}
	for _, line := range lines {
		if width := ansi.StringWidth(line); width > m.width {
			t.Fatalf("view line uses %d columns, terminal allows %d: %q", width, m.width, line)
		}
	}
	return plain
}
