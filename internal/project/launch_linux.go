package project

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

var (
	ErrLaunchPaths       = errors.New("launch needs an available Podman executable and regular project files")
	ErrLaunchProvider    = errors.New("launch needs Docker Compose v2 or newer on PATH as docker-compose")
	ErrLaunchProbe       = errors.New("could not check Docker Compose through Podman")
	ErrLaunchEnvironment = errors.New("encrypted variables cannot be used for launch")
	ErrLaunchStart       = errors.New("could not start Podman Compose")
	ErrLaunchFailed      = errors.New("could not complete Podman Compose launch")
)

// LaunchPlan keeps the confirmed paths and provider together from preflight to
// execution. It never contains the unlocked document or an age identity.
type LaunchPlan struct {
	project Project
	env     []string
}

// PrepareLaunch verifies the selected provider without loading project files or
// starting containers. Use the same absolute provider for both subprocesses:
// podman-compose is not a fallback because it can put decrypted values in argv.
func PrepareLaunch(ctx context.Context, p Project) (LaunchPlan, error) {
	if !filepath.IsAbs(p.Podman) || !filepath.IsAbs(p.Dir) || !filepath.IsAbs(p.Compose.Path) ||
		!filepath.IsAbs(p.Encrypted.Path) || p.Encrypted.Status != FileRegular || p.Compose.Status != FileRegular {
		return LaunchPlan{}, ErrLaunchPaths
	}
	env := providerEnv()
	provider := findComposeProvider(env)
	if provider == "" {
		return LaunchPlan{}, ErrLaunchProvider
	}
	env = append(env, "PODMAN_COMPOSE_PROVIDER="+provider)
	var version versionOutput
	//exhaustive:enforce
	switch probeProvider(ctx, p.Podman, env, &version) {
	case ProviderCanceled:
		return LaunchPlan{}, context.Canceled
	case ProviderTimedOut:
		return LaunchPlan{}, context.DeadlineExceeded
	case ProviderUnchecked, ProviderNoPodman, ProviderUnavailable:
		return LaunchPlan{}, ErrLaunchProbe
	case ProviderAvailable:
		if version.supported() {
			return LaunchPlan{project: p, env: env}, nil
		}
	}
	return LaunchPlan{}, ErrLaunchProvider
}

func findComposeProvider(env []string) string {
	for _, setting := range env {
		if path, ok := strings.CutPrefix(setting, "PATH="); ok {
			for _, dir := range filepath.SplitList(path) {
				if provider, err := exec.LookPath(filepath.Join(dir, "docker-compose")); err == nil {
					return provider
				}
			}
		}
	}
	return ""
}

// Only a bounded, recognizable version line is used; no provider output is
// returned as a diagnostic or passed to the UI.
type versionOutput struct {
	line     [256]byte
	n        int
	overflow bool
}

func (v *versionOutput) Write(p []byte) (int, error) {
	n := copy(v.line[v.n:], p)
	v.n += n
	v.overflow = v.overflow || n != len(p)
	return len(p), nil
}

func (v *versionOutput) supported() bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(string(v.line[:v.n])), "Docker Compose version v")
	major, _, hasDot := strings.Cut(rest, ".")
	n, err := strconv.Atoi(major)
	return !v.overflow && ok && hasDot && err == nil && n >= 2
}

// Launch starts the confirmed stack with the authenticated environment. Success
// means Compose exited successfully, not that the application is healthy.
func (p LaunchPlan) Launch(ctx context.Context, doc secrets.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(p.env) == 0 || inspectFile(p.project.Compose.Path, true).Status != FileRegular {
		return ErrLaunchPaths
	}
	env, err := launchEnv(p.env, doc)
	if err != nil {
		return err
	}
	defer clear(env)
	// The explicit empty env file disables the provider's default .env lookup
	// without writing a file. Explicit env_file entries in Compose still apply.
	cmd := composeCommand(ctx, p.project.Podman, p.project.Dir, env,
		[]string{"--env-file", "/dev/null", "-f", p.project.Compose.Path, "up", "-d"})
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			return ErrLaunchFailed
		}
		return ErrLaunchStart
	}
	return nil
}

func launchEnv(runtime []string, doc secrets.Document) ([]string, error) {
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLaunchEnvironment, err)
	}
	for i, entry := range doc {
		if isRuntimeControl(entry.Key) {
			return nil, fmt.Errorf("%w: row %d uses a reserved runtime name", ErrLaunchEnvironment, i+1)
		}
		for _, setting := range runtime {
			if name, _, _ := strings.Cut(setting, "="); name == entry.Key {
				return nil, fmt.Errorf("%w: row %d conflicts with a runtime setting", ErrLaunchEnvironment, i+1)
			}
		}
	}
	env := make([]string, 0, len(runtime)+len(doc))
	env = append(env, runtime...)
	for _, entry := range doc {
		env = append(env, entry.Key+"="+entry.Value)
	}
	return env, nil
}

func isRuntimeControl(name string) bool {
	// Also reserve lower-case proxy variables used by network clients.
	name = strings.ToUpper(name)
	switch name {
	case "HOME", "PATH", "PWD", "TMPDIR", "TMP", "TEMP", "ENV", "BASH_ENV", "SHELL", "IFS",
		"GCONV_PATH", "LOCPATH", "NLSPATH", "GLIBC_TUNABLES", "GODEBUG", "GOTRACEBACK",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "SSLKEYLOGFILE", "SSL_CERT_FILE", "SSL_CERT_DIR",
		"REGISTRY_AUTH_FILE", "STORAGE_DRIVER", "STORAGE_OPTS", "DBUS_SESSION_BUS_ADDRESS":
		return true
	}
	for _, prefix := range []string{"LD_", "DYLD_", "XDG_", "SOPS_", "DOCKER_", "COMPOSE_", "PODMAN_", "CONTAINER_", "CONTAINERS_", "BUILDAH_", "PYTHON"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
