package project

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// ProviderStatus reports the outcome without exposing subprocess output.
type ProviderStatus uint8

const (
	ProviderUnchecked ProviderStatus = iota
	ProviderNoPodman
	ProviderNoPodmanCompose
	ProviderAvailable
	ProviderIncompatible
	ProviderUnavailable
	ProviderTimedOut
	ProviderCanceled
)

const providerTimeout = 3 * time.Second

// Only the disposable Debian acceptance build changes this at link time.
var providerVersion = "1.6.0"

// RequiredProviderVersion returns the exact provider version for this binary.
func RequiredProviderVersion() string { return providerVersion }

// ProbeProvider checks podman-compose by running "podman --remote=false compose version" with
// that provider explicitly selected. It never starts services or falls back to
// another provider. Pass the absolute Podman path returned by Discover.
func ProbeProvider(ctx context.Context, podman string) ProviderStatus {
	if podman == "" {
		return ProviderNoPodman
	}
	if !filepath.IsAbs(podman) {
		return ProviderUnavailable
	}
	return probeProvider(ctx, podman, providerEnv())
}

func probeProvider(ctx context.Context, podman string, env []string) ProviderStatus {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	if ctx.Err() != nil {
		return probeFailure(ctx)
	}
	if env == nil {
		return ProviderNoPodmanCompose
	}

	// Don't let a project-local TMPDIR put Compose back in the project tree.
	dir, err := os.MkdirTemp("/tmp", "fort-compose-")
	if err != nil {
		return probeFailure(ctx)
	}
	defer func() { _ = os.RemoveAll(dir) }() // Best-effort cleanup of the probe directory.

	out, err := localPodmanCommand(ctx, podman, dir, env, "compose", "version").Output()
	if err != nil {
		return probeFailure(ctx)
	}
	if !slices.Contains(strings.Split(strings.TrimSpace(string(out)), "\n"), "podman-compose version "+providerVersion) {
		return ProviderIncompatible
	}
	return ProviderAvailable
}

func localPodmanCommand(ctx context.Context, podman, dir string, env []string, args ...string) *exec.Cmd {
	return podmanCommand(ctx, podman, dir, env, append([]string{"--remote=false"}, args...)...)
}

func checkRootlessStore(ctx context.Context, podman, dir string, env []string, operation string) error {
	out, err := localPodmanCommand(ctx, podman, dir, env, "info", "--format", "{{.Host.Security.Rootless}}").Output()
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		return preflightError(ctx, operation+" needs a working local rootless Podman store")
	}
	return nil
}

func preflightError(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New(message)
}

func podmanCommand(ctx context.Context, podman, dir string, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, podman, args...) //nolint:gosec // G204: callers use an absolute executable path and pass validated arguments without a shell.
	cmd.Dir, cmd.Env = dir, env
	// Podman can delegate to a child provider; cancel the whole process group.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	// Leaving stdin, stdout and stderr unset connects them to the null device.
	return cmd
}

func probeFailure(ctx context.Context) ProviderStatus {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return ProviderTimedOut
	case context.Canceled:
		return ProviderCanceled
	default:
		return ProviderUnavailable
	}
}

func providerEnv() []string {
	env, dirs := localPodmanEnv()
	for _, dir := range dirs {
		if path, err := exec.LookPath(filepath.Join(dir, "podman-compose")); err == nil {
			return append(env, "PODMAN_COMPOSE_PROVIDER="+path)
		}
	}
	return nil
}

func localPodmanEnv() (env, dirs []string) {
	// Don't let empty or relative PATH entries select cwd-local executables.
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	env = make([]string, 0, 7)
	for _, key := range []string{"HOME", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator))), dirs
}
