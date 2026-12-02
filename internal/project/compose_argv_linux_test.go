package project

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const podmanRecorder = `#!/bin/sh
set -eu
printf '%s\000' "$@" > "$FORT_PODMAN_RECORDS/$$"
case "$1" in
  --version|version) printf 'podman version 6.2.1\n' ;;
  ps)
    case " $* " in
      *" --format json "*) printf '[]\n' ;;
    esac ;;
  create|run|start|pull) ;;
  image) test "$2" = exists ;;
  *) exit 2 ;;
esac
`

// TestComposeProviderArgv is a compatibility gate, not part of the regular
// unit suite. Run it with make test-compose-argv against a trusted provider.
func TestComposeProviderArgv(t *testing.T) {
	if os.Getenv("FORT_TEST_COMPOSE_ARGV") != "1" {
		t.Skip("run make test-compose-argv to check an installed podman-compose")
	}
	provider, err := exec.LookPath("podman-compose")
	if err != nil || !filepath.IsAbs(provider) {
		t.Fatal("podman-compose must be installed on an absolute PATH entry")
	}
	projectDir, bin, records, home := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	dummy := copyComposeSmokeFixture(t, projectDir)
	podman := filepath.Join(bin, "podman")
	writeTestFile(t, podman, podmanRecorder, 0o700)

	// Pin the stub by path and put it first on PATH for name-based lookups.
	path := []string{bin}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			path = append(path, dir)
		}
	}
	env := []string{
		"HOME=" + home,
		"PATH=" + strings.Join(path, string(os.PathListSeparator)),
		"FORT_PODMAN_RECORDS=" + records,
		"FORT_SMOKE_SOURCE=" + dummy["FORT_SMOKE_SOURCE"],
		"FORT_SMOKE_INHERITED=" + dummy["FORT_SMOKE_INHERITED"],
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	command := func(args ...string) *exec.Cmd {
		args = append([]string{"--podman-path", podman, "--env-file", os.DevNull}, args...)
		cmd := exec.CommandContext(ctx, provider, args...) //nolint:gosec // G204: runs the explicitly requested provider with a test-owned Podman stub and fixture.
		cmd.Dir, cmd.Env = projectDir, env
		return cmd
	}
	version, err := command("version").Output()
	if err != nil {
		t.Fatalf("could not get the provider version with the Podman stub: %v", err)
	}
	for line := range strings.Lines(string(version)) {
		if strings.HasPrefix(line, "podman-compose version") {
			t.Log(strings.TrimSpace(line))
			break
		}
	}
	if err := command("-f", "compose.yaml", "up", "-d").Run(); err != nil {
		t.Errorf("provider could not complete the simulated launch: %v", err)
	}
	assertComposeArgv(t, records, dummy)
}

func copyComposeSmokeFixture(t *testing.T, dir string) map[string]string {
	t.Helper()
	fixture := filepath.Join("..", "..", "examples", "compose-smoke")
	dest, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dest.Close() }()
	var values string
	for _, name := range []string{"compose.yaml", "check.sh", "dummy-values.txt"} {
		data, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := dest.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if name == "dummy-values.txt" {
			values = string(data)
		}
	}
	dummy := make(map[string]string)
	for line := range strings.Lines(values) {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			dummy[key] = value
		}
	}
	if dummy["FORT_SMOKE_SOURCE"] == "" || dummy["FORT_SMOKE_INHERITED"] == "" ||
		dummy["FORT_SMOKE_SOURCE"] == dummy["FORT_SMOKE_INHERITED"] {
		t.Fatal("the smoke fixture needs two distinct non-empty dummy values")
	}
	return dummy
}

func assertComposeArgv(t *testing.T, dir string, dummy map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var launched, mappedLeaked, inheritedLeaked bool
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		args := bytes.Split(data, []byte{0})
		launched = launched || string(args[0]) == "create" || string(args[0]) == "run"
		for _, arg := range args {
			mappedLeaked = mappedLeaked || bytes.Contains(arg, []byte(dummy["FORT_SMOKE_SOURCE"]))
			inheritedLeaked = inheritedLeaked || bytes.Contains(arg, []byte(dummy["FORT_SMOKE_INHERITED"]))
		}
	}
	if !launched {
		t.Error("no Podman create or run call was captured; the check did not exercise container setup")
	}
	if mappedLeaked {
		t.Error("interpolated value (FORT_SMOKE_MAPPED) appeared in Podman argv")
	}
	if inheritedLeaked {
		t.Error("name-only value (FORT_SMOKE_INHERITED) appeared in Podman argv")
	}
}
