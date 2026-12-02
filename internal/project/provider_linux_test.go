package project

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProbeProviderUsesNeutralDirectoryAndFilteredEnvironment(t *testing.T) {
	dir, home := t.TempDir(), t.TempDir()
	t.Chdir(dir)
	writeTestFile(t, filepath.Join(dir, ".env"), "PROJECT_SECRET=never-forward", 0o600)
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+":relative:")
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "runtime"))
	for _, key := range []string{"PROJECT_SECRET", "SOPS_AGE_KEY", "COMPOSE_FILE", "CONTAINER_HOST", "DOCKER_HOST", "PODMAN_COMPOSE_PROVIDER", "LD_PRELOAD", "TMPDIR"} {
		t.Setenv(key, dir)
	}
	podman := filepath.Join(bin, "podman")
	writeTestFile(t, podman, `#!/bin/sh
set -eu
test "$#" -eq 2
test "$1" = compose
test "$2" = version
case "$(pwd -P)" in
  /tmp/fort-compose-*) ;;
  *) exit 1 ;;
esac
test ! -e .env
test "$PATH" = "$HOME/bin"
test "$XDG_RUNTIME_DIR" = "$HOME/runtime"
test -z "${PROJECT_SECRET+x}${SOPS_AGE_KEY+x}${COMPOSE_FILE+x}${CONTAINER_HOST+x}${DOCKER_HOST+x}${PODMAN_COMPOSE_PROVIDER+x}${LD_PRELOAD+x}${TMPDIR+x}"
`, 0o700)

	p, err := Discover("", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Podman != podman {
		t.Fatalf("Discover found Podman at %q, want %q", p.Podman, podman)
	}
	if got := ProbeProvider(t.Context(), p.Podman); got != ProviderAvailable {
		t.Fatalf("probe status = %v, want ProviderAvailable", got)
	}
}

func TestProbeProviderStatuses(t *testing.T) {
	podman := filepath.Join(t.TempDir(), "podman")
	writeTestFile(t, podman, "#!/bin/sh\necho 'fake provider stdout'\necho 'fake provider stderr' >&2\nexit 1\n", 0o700)
	if got := ProbeProvider(t.Context(), podman); got != ProviderUnavailable {
		t.Fatalf("probe status = %v, want ProviderUnavailable", got)
	}
	if got := ProbeProvider(t.Context(), ""); got != ProviderNoPodman {
		t.Fatalf("probe status = %v, want ProviderNoPodman", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := ProbeProvider(ctx, podman); got != ProviderCanceled {
		t.Fatalf("probe status = %v, want ProviderCanceled", got)
	}
}

func TestProbeProviderTimeout(t *testing.T) {
	podman := filepath.Join(t.TempDir(), "podman")
	writeTestFile(t, podman, "#!/bin/sh\n/bin/sleep 60\n", 0o700)
	start := time.Now()
	if got := ProbeProvider(t.Context(), podman); got != ProviderTimedOut {
		t.Fatalf("probe status = %v, want ProviderTimedOut", got)
	}
	if elapsed := time.Since(start); elapsed < 3*time.Second || elapsed > 10*time.Second {
		t.Fatalf("probe took %v, want approximately 3 seconds", elapsed)
	}
}
