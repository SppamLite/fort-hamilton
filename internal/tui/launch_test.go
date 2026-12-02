package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/secrets/sops"
)

func TestLaunchDisabledByDefault(t *testing.T) {
	fixture, store := launchModel(t)
	m := newModel(t.Context(), fixture.config, store)
	m.action, m.provider = launchContainers, project.ProviderAvailable
	if !strings.Contains(ansi.Strip(m.View().Content), "Launch containers  ·  Unavailable") {
		t.Fatal("project home must mark Launch unavailable even with a provider installed")
	}
	if cmd := press(m, tea.KeyEnter, 0); cmd != nil || m.screen != home || m.launchSelection.Dir != "" || !strings.Contains(m.notice, "disabled") {
		t.Fatal("the default model must not start a command or request an identity for Launch")
	}
}

func TestLaunchUnlocksOnceWithoutAnEditor(t *testing.T) {
	for _, mode := range []string{"paste", "file"} {
		t.Run(mode, func(t *testing.T) {
			const value = "dummy value only for launch"
			m, store := launchModel(t)
			id, wrong := testIdentity(t), testIdentity(t)
			if _, err := store.Create(m.config.Project.Encrypted.Path, secrets.Document{{Key: "APP_VALUE", Value: value}}, []string{id.Recipient()}); err != nil {
				t.Fatal(err)
			}
			cmd := press(m, tea.KeyEnter, 0)
			if m.screen != confirmLaunch || cmd != nil {
				t.Fatal("selecting Launch must first show a review without running a command")
			}
			view := ansi.Strip(m.View().Content)
			for _, label := range []string{"Project", "Encrypted file", "Compose file", "may access the host", "y Confirm"} {
				if !strings.Contains(view, label) {
					t.Fatalf("launch review is missing %q", label)
				}
			}
			cmd = press(m, 'y', 0)
			if cmd == nil || m.screen != launchBusy {
				t.Fatal("confirmation must check the provider before prompting for a key")
			}
			m.Update(cmd())
			if m.screen != unlock || m.input.EchoMode != textinput.EchoPassword {
				t.Fatal("launch should ask for a masked key after the provider check")
			}
			m.Update(tea.PasteMsg{Content: wrong.ExportPrivate()})
			m.Update(press(m, tea.KeyEnter, 0)())
			if m.screen != unlock || !m.warning || m.input.Value() != "" {
				t.Fatal("a wrong key should return to an empty unlock form")
			}
			marker := filepath.Join(m.config.Project.Dir, "launched")
			if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("a wrong key started the stack")
			}
			if mode == "file" {
				keyPath := filepath.Join(t.TempDir(), "key.agekey")
				if err := id.WriteRecovery(keyPath); err != nil {
					t.Fatal(err)
				}
				press(m, 'o', tea.ModCtrl)
				m.input.SetValue(keyPath)
			} else {
				m.Update(tea.PasteMsg{Content: id.ExportPrivate()})
			}
			cmd = press(m, tea.KeyEnter, 0)
			if cmd == nil || m.screen != launchBusy || m.input.Value() != "" || m.session != nil {
				t.Fatal("launch should clear the form and never create an editor session")
			}
			m.Update(cmd())
			view = ansi.Strip(m.View().Content)
			if m.screen != launchResult || m.warning || !strings.Contains(view, "Application health was not checked") || m.launchSelection.Dir != "" {
				t.Fatal("expected a successful result distinct from application health")
			}
			if strings.Contains(view, value) || strings.Contains(view, id.ExportPrivate()) {
				t.Fatal("launch result exposed sensitive data")
			}
			if data, err := os.ReadFile(marker); err != nil || string(data) != "launched" {
				t.Fatal("Compose did not start with the decrypted value")
			}
		})
	}
}

func TestLaunchReviewFitsOrRequiresResize(t *testing.T) {
	m, _ := launchModel(t)
	m.launchSelection, m.screen = m.config.Project, confirmLaunch
	m.launchSelection.Dir = "/tmp/fort"
	m.launchSelection.Encrypted.Path = "/tmp/fort/project.sops.json"
	m.launchSelection.Compose.Path = "/tmp/fort/compose.yaml"
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 32, Height: 15}} {
		m.Update(size)
		view := ansi.Strip(m.View().Content)
		for _, part := range []string{"/tmp/fort/project.sops.json", "/tmp/fort/compose.yaml", "y Confirm"} {
			if !strings.Contains(view, part) {
				t.Fatalf("launch review at %dx%d is missing %q", size.Width, size.Height, part)
			}
		}
		if len(strings.Split(view, "\n")) > size.Height {
			t.Fatal("launch review exceeds the terminal height")
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > size.Width {
				t.Fatal("launch review exceeds the terminal width")
			}
		}
	}
	m.launchSelection.Compose.Path = "/" + strings.Repeat("nested/", 100) + "compose.yaml"
	if cmd := press(m, 'y', 0); cmd != nil || m.screen != confirmLaunch {
		t.Fatal("should not confirm a path that doesn't fit on the review screen")
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "Enlarge the terminal") {
		t.Fatal("launch review should explain how to show all paths")
	}
}

func TestLaunchCancellationBeforeUnlock(t *testing.T) {
	m, _ := launchModel(t)
	press(m, tea.KeyEnter, 0)
	cmd := press(m, 'y', 0)
	press(m, tea.KeyEscape, 0)
	m.Update(cmd())
	if m.screen != launchResult || !strings.Contains(m.notice, "No services were started") || m.launchSelection.Dir != "" {
		t.Fatal("canceling the provider check must not open the unlock prompt")
	}
}

func launchModel(t *testing.T) (*model, secrets.FileStore) {
	t.Helper()
	dir := t.TempDir()
	p := project.Project{
		Dir:       dir,
		Podman:    filepath.Join(dir, "stub-podman"),
		Encrypted: project.File{Path: filepath.Join(dir, "sops.json"), Status: project.FileRegular},
		Compose:   project.File{Path: filepath.Join(dir, "compose.yaml"), Status: project.FileRegular},
	}
	store := secrets.NewFileStore(sops.Codec{})
	m := newModel(t.Context(), Config{Project: p}, store)
	m.action = launchContainers
	m.prepareLaunch = func(ctx context.Context, selected project.Project) (launchRunner, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if selected != p {
			return nil, errors.New("unexpected project selection")
		}
		return func(ctx context.Context, doc secrets.Document) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(doc) != 1 || doc[0].Key != "APP_VALUE" || doc[0].Value != "dummy value only for launch" {
				return errors.New("unexpected decrypted document")
			}
			return os.WriteFile(filepath.Join(selected.Dir, "launched"), []byte("launched"), 0o600)
		}, nil
	}
	return m, store
}
