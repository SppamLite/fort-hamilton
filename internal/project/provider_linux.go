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
	ProviderAvailable
	ProviderUnavailable
	ProviderTimedOut
	ProviderCanceled
)

const providerTimeout = 3 * time.Second

// ProbeProvider checks for a Compose provider by running only "podman compose
// version". Pass the absolute Podman path returned by Discover; an empty path
// means Podman was not found. The probe is opt-in and never launches services.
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

	// Don't let a project-local TMPDIR put Compose back in the project tree.
	dir, err := os.MkdirTemp("/tmp", "fort-compose-")
	if err != nil {
		return probeFailure(ctx)
	}
	defer func() { _ = os.RemoveAll(dir) }() // Best-effort cleanup of the probe directory.

	cmd := exec.CommandContext(ctx, podman, "compose", "version")
	cmd.Dir = dir
	cmd.Env = providerEnv()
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
	if err := cmd.Run(); err != nil {
		return probeFailure(ctx)
	}
	return ProviderAvailable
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
	env := make([]string, 0, 6)
	for _, key := range []string{"HOME", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	// Don't let empty or relative PATH entries select a cwd-local provider.
	var dirs []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) != 0 {
		env = append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
	}
	return env
}
