package project

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

var (
	ErrLaunchPaths = errors.New("launch needs an available Podman executable and regular project files")

	ErrLaunchEnvironment = errors.New("encrypted variables cannot be used for launch")
	ErrLaunchStart       = errors.New("could not start Podman Compose")
	ErrLaunchFailed      = errors.New("could not complete Podman Compose launch")
)

// launchPlan is exercised with fake providers only. No production code builds
// a plan until podman-compose can launch without placing secrets in child argv.
type launchPlan struct {
	project Project
	env     []string
}

// launch runs Compose with the supplied environment. Success means the
// subprocess exited successfully, not that the application is healthy.
func (p launchPlan) launch(ctx context.Context, doc secrets.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !filepath.IsAbs(p.project.Podman) || !filepath.IsAbs(p.project.Dir) || !filepath.IsAbs(p.project.Compose.Path) ||
		len(p.env) == 0 || inspectFile(p.project.Compose.Path, true).Status != FileRegular {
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
