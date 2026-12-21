package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

// Collect the visible text, not the underlying review buffer. Check that
// confirmation cannot skip a page, including after moving backwards.
func readReview(t *testing.T, m *model) string {
	t.Helper()
	var text strings.Builder
	for page := 0; ; page++ {
		view := rendered(t, m)
		lines := strings.Split(view, "\n")
		if len(lines) > m.height || strings.Contains(view, "…") {
			t.Fatal("review clipped vertically or truncated a field")
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > m.width {
				t.Fatal("review exceeds terminal width")
			}
		}
		_, _, rows, _ := m.detailBody()
		for _, row := range rows {
			plain := ansi.Strip(row)
			if !strings.Contains(view, plain) {
				t.Fatal("review row not visible")
			}
			text.WriteString(plain)
		}
		if strings.Contains(view, "y Confirm") {
			return text.String()
		}
		before := m.screen
		if !strings.Contains(view, "↓ Next") || press(m, 'y', 0) != nil || m.screen != before {
			t.Fatal("confirmation available before final page or missing navigation")
		}
		press(m, tea.KeyDown, 0)
		if m.reviewPage != page+1 {
			t.Fatal("review did not advance")
		}
		if page == 0 {
			press(m, tea.KeyUp, 0)
			if rendered(t, m) != view {
				t.Fatal("back did not restore the first page")
			}
			press(m, tea.KeyDown, 0)
		}
	}
}

func TestFullLaunchReview(t *testing.T) {
	prefix := strings.Repeat("A", 254)
	service := project.ServiceReview{
		Name: strings.Repeat("s", 247), Image: "localhost/" + strings.Repeat("app", 50) + ":release",
		ImageID: strings.Repeat("a", 64), Digest: strings.Repeat("b", 64),
		Secrets: []project.SecretReview{
			{Key: prefix + "X", Alias: "first", Type: "env", Target: prefix + "Y"},
			{Key: prefix + "Y", Alias: "second", Type: "mount", Target: prefix + "X"},
		},
	}
	for _, command := range []Command{Home, Up} {
		m := fixture(t, project.FileRegular)
		m.config.Command, m.action = command, launchContainers
		dir := "/tmp/" + strings.Repeat("deep dir/", 80)
		m.config.Project.Encrypted.Path = dir + "demo.fort.json"
		plan := launchPreview{name: "fort-demo", compose: dir + "compose.yaml", services: []project.ServiceReview{service}, secretCount: 2, run: new(capture).run}
		plan.hint.Name = strings.Repeat("k", 128)
		m.prepareLaunch = func(context.Context, project.Project) (launchPreview, error) { return plan, nil }
		if command == Up {
			complete(t, m, m.Init())
		} else {
			complete(t, m, press(m, tea.KeyEnter, 0))
		}
		for _, size := range []tea.WindowSizeMsg{{Width: 32, Height: 15}, {Width: 80, Height: 24}} {
			m.Update(size)
			if m.screen != confirmLaunch || m.reviewPage != 0 || strings.Contains(rendered(t, m), "y Confirm") {
				t.Fatal("expected review from the first page")
			}
			m.Update(tea.PasteMsg{Content: "private-marker"})
			text := readReview(t, m)
			if strings.Contains(text, "private-marker") || len(m.private.data) != 0 {
				t.Fatal("review accepted private input")
			}
			for _, part := range []string{
				plan.compose, m.config.Project.Encrypted.Path, plan.hint.Name, service.Name, service.Image, service.ImageID, service.Digest,
				"Variable: " + prefix + "XAlias: firstEnv: " + prefix + "Y", "Variable: " + prefix + "YAlias: secondFile: /run/secrets/" + prefix + "X",
			} {
				if !strings.Contains(text, part) {
					t.Fatalf("missing complete review field at %dx%d", size.Width, size.Height)
				}
			}
		}
		press(m, 'y', 0)
		if m.screen != unlock {
			t.Fatal("approval did not reach the unlock prompt")
		}
	}
}

func TestLongVariableReviewAndDelete(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 32, Height: 15}, {Width: 80, Height: 24}} {
		m, key := existing(t)
		complete(t, m, m.open(key))
		m.Update(size)
		prefix := strings.Repeat("K", 254)
		for _, suffix := range []string{"A", "B"} {
			if err := m.session.Add(secrets.Entry{Key: prefix + suffix, Value: "private-marker"}); err != nil {
				t.Fatal(err)
			}
		}
		m.selected = 3
		press(m, tea.KeyEnter, 0)
		m.input.SetValue(prefix + "C")
		press(m, tea.KeyDown, 0)
		press(m, tea.KeyEnter, 0)
		text := readReview(t, m)
		if !strings.Contains(text, prefix+"B") || !strings.Contains(text, prefix+"C") || strings.Contains(text, "private-marker") {
			t.Fatal("incorrect rename review")
		}
		press(m, 'y', 0)
		clickText(t, m, "[Delete]")
		view := rendered(t, m)
		if m.screen != confirmRemove || m.button != cancelRow || strings.Contains(view, "private-marker") || strings.Contains(view, "…") {
			t.Fatal("unsafe delete review")
		}
		var shown strings.Builder
		for _, line := range strings.Split(view, "\n") {
			line = strings.Trim(line, " │")
			if strings.HasPrefix(line, "KK") {
				shown.WriteString(line)
			}
		}
		if shown.String() != prefix+"C" {
			t.Fatalf("wrong or clipped name at %dx%d", size.Width, size.Height)
		}
		clickText(t, m, "[Delete]")
		if len(m.session.Find(prefix+"A")) != 1 || len(m.session.Find(prefix+"C")) != 0 {
			t.Fatal("deleted the wrong row")
		}
	}
}

func TestDeepSetupReview(t *testing.T) {
	m := importFixture(t, map[string]string{".env": "TOKEN=private-marker\n"})
	complete(t, m, press(m, tea.KeyEnter, 0))
	m.Update(tea.PasteMsg{Content: "demo"})
	press(m, tea.KeyEnter, 0)
	path := filepath.Join(t.TempDir(), strings.Repeat("nested/", 120), "key.private")
	m.Update(tea.PasteMsg{Content: path})
	press(m, tea.KeyEnter, 0)
	for _, size := range []tea.WindowSizeMsg{{Width: 32, Height: 15}, {Width: 80, Height: 24}} {
		m.Update(size)
		text := readReview(t, m)
		if strings.Contains(text, "private-marker") || !strings.Contains(text, path) || !strings.Contains(text, filepath.Join(m.config.Project.Dir, ".env")) || !strings.Contains(text, filepath.Join(m.config.Project.Dir, "demo.fort.json")) {
			t.Fatal("incomplete import review or exposed value")
		}
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != home {
		t.Fatal("could not cancel setup review")
	}
}
