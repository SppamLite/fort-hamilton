package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestMenuLaunchReportsMissingPodmanBeforeUnlock(t *testing.T) {
	m := fixture(t, project.FileRegular)
	m.action = launchContainers
	complete(t, m, press(m, tea.KeyEnter, 0))
	if m.screen != launchResult || !m.warning || !strings.Contains(m.notice, "needs Podman") {
		t.Fatalf("expected a prerequisite error before unlocking, got %q", m.notice)
	}
}

func TestLaunchRejectsIncompatibleProviderBeforeUnlock(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	podman := filepath.Join(bin, "podman")
	if err := os.WriteFile(podman, []byte("#!/bin/sh\necho 'podman-compose version 1.2.9'\necho 'podman version 5.4.2'\n"), 0o700); err != nil { //nolint:gosec // Only the test user can execute this Podman stub.
		t.Fatal(err)
	}
	if err := os.Symlink(podman, filepath.Join(bin, "podman-compose")); err != nil {
		t.Fatal(err)
	}
	const compose = `services:
  app:
    image: localhost/app:1
    secrets: [{source: token, target: token}]
secrets:
  token: {x-fort-sops: TOKEN}
`
	for _, command := range []Command{Home, Up} {
		m := fixture(t, project.FileRegular)
		m.config.Project.Podman = podman
		m.config.Command = command
		if err := os.WriteFile(m.config.Project.Compose.Path, []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}
		if command == Up {
			complete(t, m, m.Init())
			if m.commandErr == nil || !strings.Contains(m.commandErr.Error(), "needs podman-compose 1.3.0") {
				t.Fatalf("unexpected up result: %v", m.commandErr)
			}
		} else {
			m.action = launchContainers
			complete(t, m, press(m, tea.KeyEnter, 0))
			if m.screen != launchResult || !strings.Contains(m.notice, "needs podman-compose 1.3.0") {
				t.Fatalf("unexpected menu result: %q", m.notice)
			}
		}
	}
}

type capture struct {
	calls int
	doc   secrets.Document
	err   error
}

func (c *capture) run(_ context.Context, doc secrets.Document) (bool, error) {
	c.calls++
	c.doc = slices.Clone(doc)
	return c.err == nil, c.err
}

func launchModel(t *testing.T, command Command) (*model, *identity.PrivateKey, *capture) {
	t.Helper()
	m, key := existing(t)
	m.config.Command = command
	m.action = launchContainers
	c := &capture{}
	m.prepareLaunch = func(_ context.Context, selected project.Project) (launchPreview, error) {
		if !reflect.DeepEqual(selected, m.config.Project) {
			return launchPreview{}, errors.New("unexpected project selection")
		}
		hint, rev, err := m.store.Inspect(selected.Encrypted.Path)
		return launchPreview{hint: hint, revision: rev, compose: selected.Compose.Path, name: "fort-test", secretCount: 1, run: c.run}, err
	}
	if command == Up {
		complete(t, m, m.Init())
	} else {
		complete(t, m, press(m, tea.KeyEnter, 0))
	}
	if m.screen != confirmLaunch {
		t.Fatalf("unexpected launch screen %v in mode %v", m.screen, command)
	}
	return m, key, c
}

func TestLingerWarningDoesNotBlockLaunch(t *testing.T) {
	for _, command := range []Command{Home, Up} {
		m, _, _ := launchModel(t, command)
		for _, status := range []project.LingerStatus{project.LingerEnabled, project.LingerUnavailable, project.LingerUnknown, project.LingerDisabled} {
			m.launchPlan.linger = status
			m.startReview(confirmLaunch)
			view := rendered(t, m)
			for _, label := range []string{"Containers may stop when you log out", "loginctl enable-linger"} {
				if strings.Contains(view, label) != (status == project.LingerDisabled) {
					t.Fatalf("unexpected warning for status %v:\n%s", status, view)
				}
			}
		}
		press(m, 'y', 0)
		if m.screen != unlock {
			t.Fatal("disabled lingering blocked launch")
		}
	}
}

func TestLaunchUnlocksOnceWithoutAnEditor(t *testing.T) {
	for _, command := range []Command{Home, Up} {
		for _, mode := range []string{"paste", "retryAfterPath"} {
			m, key, c := launchModel(t, command)
			view := rendered(t, m)
			labels := []string{"Environment", "Compose file", "fort-test", "Selected secrets: 1", "may access the host", "y Confirm"}
			for _, label := range labels {
				if !strings.Contains(view, label) {
					t.Fatalf("launch view is missing %q", label)
				}
			}
			press(m, 'y', 0)
			if m.screen != unlock || !strings.Contains(rendered(t, m), "Enter the private key for sandbox:") {
				t.Fatal("launch must show the named prompt")
			}
			m.Update(tea.PasteMsg{Content: testKey(t).ExportPrivate()})
			complete(t, m, press(m, tea.KeyEnter, 0))
			if m.screen != unlock || !m.warning || len(m.private.data) != 0 || !strings.Contains(m.notice, "sandbox") || c.calls != 0 {
				t.Fatal("wrong key did not return to an empty unlock form before deployment")
			}
			if mode == "retryAfterPath" {
				path := filepath.Join(t.TempDir(), "changed-name.private")
				if err := key.WritePrivate(path, "different-comment"); err != nil {
					t.Fatal(err)
				}
				for _, input := range []string{path, "@" + path} {
					m.Update(tea.PasteMsg{Content: input})
					if cmd := press(m, tea.KeyEnter, 0); cmd != nil || m.screen != unlock || !m.warning || len(m.private.data) != 0 || c.calls != 0 || m.notice != keyPrefixError || strings.Contains(rendered(t, m), "changed-name.private") {
						t.Fatal("a valid key path must be rejected without echoing it or launching")
					}
				}
			}
			m.Update(tea.PasteMsg{Content: key.ExportPrivate() + "\r\n"})
			cmd := press(m, tea.KeyEnter, 0)
			if m.screen != launchBusy || len(m.private.data) != 0 || m.session != nil {
				t.Fatal("launch should clear the form and never create an editor session")
			}
			complete(t, m, cmd)
			view = rendered(t, m) + m.result
			if (command == Home && m.screen != launchResult) || m.warning || !strings.Contains(view, "Application health was not checked") || m.launchSelection.Dir != "" {
				t.Fatal("expected a successful result distinct from application health")
			}
			if strings.Contains(view, "dummy") || strings.Contains(view, key.ExportPrivate()[:20]) || c.calls != 1 || !slices.Equal(c.doc, testEnvironment()) {
				t.Fatal("launch exposed or changed the environment, or did not hand it off exactly once")
			}
			if entries, err := os.ReadDir(m.config.Project.Dir); err != nil || len(entries) != 1 || entries[0].Name() != ".fort.json" {
				t.Fatal("launch left unexpected files in the project")
			}
		}
	}
}

func TestLaunchFailureAndCancellation(t *testing.T) {
	for _, mode := range []string{"cancel", "corrupt", "deployment"} {
		t.Run(mode, func(t *testing.T) {
			m, key, c := launchModel(t, Up)
			press(m, 'y', 0)
			m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
			if mode == "corrupt" {
				if err := os.WriteFile(m.config.Project.Encrypted.Path, []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c.err = errors.New("deployment failed")
			cmd := press(m, tea.KeyEnter, 0)
			if mode == "cancel" {
				press(m, tea.KeyEscape, 0)
			}
			complete(t, m, cmd)
			if m.commandErr == nil || m.result != "" || m.screen == unlock {
				t.Fatal("launch failure should not be success or a private key typo")
			}
			if mode == "deployment" {
				if c.calls != 1 || !strings.Contains(m.commandErr.Error(), "deployment failed") {
					t.Fatal("deployment error was lost")
				}
			} else if c.calls != 0 {
				t.Fatal("launch called the deployment boundary before verification or after cancellation")
			}
		})
	}
}

func TestLaunchCancellationBeforeUnlock(t *testing.T) {
	m, _, c := launchModel(t, Home)
	press(m, 'y', 0)
	m.Update(tea.PasteMsg{Content: "dummy private input"})
	press(m, tea.KeyEscape, 0)
	if m.screen != confirmLaunch || len(m.private.data) != 0 {
		t.Fatal("Escape must clear the unlock input and return to review")
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != home || m.launchPlan.run != nil {
		t.Fatal("leaving the review must discard the launch plan")
	}
	cmd := press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEscape, 0)
	complete(t, m, cmd)
	if m.screen != launchResult || !strings.Contains(m.notice, "No services were started") || m.launchSelection.Dir != "" || c.calls != 0 {
		t.Fatal("canceling preparation must not open the unlock prompt")
	}
}

func TestLaunchRejectsSameKeyUpdate(t *testing.T) {
	for _, command := range []Command{Home, Up} {
		m, key, c := launchModel(t, command)
		updateWithSameKey(t, m, key)
		press(m, 'y', 0)
		m.Update(tea.PasteMsg{Content: key.ExportPrivate()})
		complete(t, m, press(m, tea.KeyEnter, 0))
		if c.calls != 0 || m.launchPlan.run != nil || (command == Home && m.screen != launchResult) || (command == Up && m.commandErr == nil) {
			t.Fatal("launch accepted an update after review")
		}
	}
}
