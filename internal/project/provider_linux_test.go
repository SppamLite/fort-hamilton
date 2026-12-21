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
	for _, key := range []string{"PROJECT_SECRET", "PRIVATE_KEY", "COMPOSE_FILE", "CONTAINER_HOST", "DOCKER_HOST", "PODMAN_COMPOSE_PROVIDER", "LD_PRELOAD", "TMPDIR"} {
		t.Setenv(key, dir)
	}
	podman := filepath.Join(bin, "podman")
	writeTestFile(t, filepath.Join(bin, "podman-compose"), "#!/bin/sh\ntest \"$1\" = version || exit 1\necho 'podman version 5.4.2'\necho 'podman-compose version 1.3.0'\n", 0o700)
	writeTestFile(t, filepath.Join(bin, "docker-compose"), "#!/bin/sh\nexit 99\n", 0o700)
	t.Setenv("PODMAN_COMPOSE_PROVIDER", filepath.Join(bin, "docker-compose"))
	writeTestFile(t, podman, `#!/bin/sh
set -eu
test "$#" -eq 3
test "$1" = --remote=false
shift
test "$1" = compose
test "$2" = version
case "$(pwd -P)" in
  /tmp/fort-compose-*) ;;
  *) exit 1 ;;
esac
test ! -e .env
test "$PATH" = "$HOME/bin"
test "$XDG_RUNTIME_DIR" = "$HOME/runtime"
test -z "${PROJECT_SECRET+x}${PRIVATE_KEY+x}${COMPOSE_FILE+x}${CONTAINER_HOST+x}${DOCKER_HOST+x}${LD_PRELOAD+x}${TMPDIR+x}"
test "$PODMAN_COMPOSE_PROVIDER" = "$HOME/bin/podman-compose"
exec "$PODMAN_COMPOSE_PROVIDER" "$2"
`, 0o700)

	p, err := Discover("")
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

func TestProbeDoesNotFallBackToDockerCompose(t *testing.T) {
	dir, bin := t.TempDir(), t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", bin+":.:")
	podman := filepath.Join(bin, "podman")
	writeTestFile(t, podman, "#!/bin/sh\nexit 0\n", 0o700)
	dockerCompose := filepath.Join(bin, "docker-compose")
	writeTestFile(t, dockerCompose, "#!/bin/sh\nexit 0\n", 0o700)
	writeTestFile(t, filepath.Join(dir, "podman-compose"), "#!/bin/sh\nexit 0\n", 0o700)
	t.Setenv("PODMAN_COMPOSE_PROVIDER", dockerCompose)
	if got := ProbeProvider(t.Context(), podman); got != ProviderNoPodmanCompose {
		t.Fatalf("probe status = %v, want ProviderNoPodmanCompose", got)
	}
}

func TestProbeProviderStatuses(t *testing.T) {
	podman := stubPodmanPath(t)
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

func TestRuntimeCompatibility(t *testing.T) {
	const baseline = "podman-compose version 1.3.0\npodman version 5.4.2\n"
	for _, tc := range []struct {
		output string
		want   ProviderStatus
	}{
		{baseline, ProviderAvailable},
		{"podman version 6.2.1\npodman-compose version 1.6.0", ProviderAvailable},
		{"podman-compose version 1.4.0\npodman version 5.4.12", ProviderAvailable},
		{"podman-compose version 1.5.1\npodman version 5.5.0", ProviderAvailable},
		{"podman-compose version 1.10.0\r\npodman version 5.10.0\r\n", ProviderAvailable},
		{"podman-compose version 1.2.99\npodman version 6.2.1", ProviderIncompatible},
		{"podman-compose version 2.0.0\npodman version 6.2.1", ProviderIncompatible},
		{"podman-compose version 1.3.0\npodman version 5.4.1", PodmanIncompatible},
		{"podman-compose version 1.6.0\npodman version 4.99.99", PodmanIncompatible},
		{"podman version 5.4.2", ProviderIncompatible},
		{"podman-compose version 1.3.0", PodmanIncompatible},
		{baseline + "podman-compose version 2.0.0", ProviderIncompatible},
		{baseline + "podman version 5.4.1", PodmanIncompatible},
	} {
		if got := runtimeCompatibility(tc.output); got != tc.want {
			t.Errorf("%q: got %v, want %v", tc.output, got, tc.want)
		}
	}
}

func TestRejectMalformedRuntimeVersion(t *testing.T) {
	for _, version := range []string{"", "1.3", "1.3.0.0", "1.6.01", "1.3.0-rc1", "1.+3.0", "1.3.0 other", "1.18446744073709551616.0"} {
		if got := versionLine("podman-compose version "+version, "podman-compose version "); got != nil {
			t.Errorf("accepted %q as %v", version, got)
		}
	}
}

func TestProbeProviderTimeout(t *testing.T) {
	podman := stubPodmanPath(t)
	writeTestFile(t, podman, "#!/bin/sh\n/bin/sleep 60\n", 0o700)
	start := time.Now()
	if got := ProbeProvider(t.Context(), podman); got != ProviderTimedOut {
		t.Fatalf("probe status = %v, want ProviderTimedOut", got)
	}
	if elapsed := time.Since(start); elapsed < 3*time.Second || elapsed > 10*time.Second {
		t.Fatalf("probe took %v, want approximately 3 seconds", elapsed)
	}
}

func stubPodmanPath(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	writeTestFile(t, filepath.Join(bin, "podman-compose"), "#!/bin/sh\nexit 0\n", 0o700)
	return filepath.Join(bin, "podman")
}
