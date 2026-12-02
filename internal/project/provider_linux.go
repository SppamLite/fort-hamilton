package project

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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
	ProviderUnavailable
	ProviderTimedOut
	ProviderCanceled
)

const providerTimeout = 3 * time.Second

// ProbeProvider checks podman-compose by running "podman compose version" with
// that provider explicitly selected. It never starts services or falls back to
// another provider. Pass the absolute Podman path returned by Discover.
func ProbeProvider(ctx context.Context, podman string) ProviderStatus {
	if podman == "" {
		return ProviderNoPodman
	}
	if !filepath.IsAbs(podman) {
		return ProviderUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	if ctx.Err() != nil {
		return probeFailure(ctx)
	}
	env := providerEnv()
	if env == nil {
		return ProviderNoPodmanCompose
	}

	// Don't let a project-local TMPDIR put Compose back in the project tree.
	dir, err := os.MkdirTemp("/tmp", "fort-compose-")
	if err != nil {
		return probeFailure(ctx)
	}
	defer func() { _ = os.RemoveAll(dir) }() // Best-effort cleanup of the probe directory.

	cmd := composeCommand(ctx, podman, dir, env, []string{"version"})

	if err := cmd.Run(); err != nil {
		return probeFailure(ctx)
	}
	return ProviderAvailable
}

func composeCommand(ctx context.Context, podman, dir string, env, args []string) *exec.Cmd {
	return podmanCommand(ctx, podman, dir, env, append([]string{"compose"}, args...)...)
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
	// Don't let empty or relative PATH entries select a cwd-local provider.
	var dirs []string
	var provider string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		dirs = append(dirs, dir)
		if provider == "" {
			if path, err := exec.LookPath(filepath.Join(dir, "podman-compose")); err == nil {
				provider = path
			}
		}
	}
	if provider == "" {
		return nil
	}
	env := make([]string, 0, 7)
	for _, key := range []string{"HOME", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator)), "PODMAN_COMPOSE_PROVIDER="+provider)
}
