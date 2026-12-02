package project

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

const (
	maxComposeSize = 2 << 20
	secretLimit    = 512000 // Podman rejects this size and larger.
	launchTimeout  = 15 * time.Second
)

var (
	ErrLaunchPartial = errors.New("the Compose launch did not finish; some resources may have started and staged secrets were retained")
	ErrLaunchCleanup = errors.New("could not clean up all unused Fort secrets")
)

// LaunchPlan is a single-use snapshot of the confirmed Compose configuration.
// It contains no values from the encrypted file.
type LaunchPlan struct {
	dir, podman       string
	scope, generation string
	env               []string
	config            composeConfig
	used              atomic.Bool
}

// PrepareLaunch reads the trusted configuration but does not run any commands.
func PrepareLaunch(local Project) (*LaunchPlan, error) {
	if local.Compose.Status != FileRegular || !filepath.IsAbs(local.Compose.Path) {
		return nil, errors.New("launch needs a regular compose.yaml in the current directory")
	}
	//exhaustive:enforce
	switch local.Encrypted.Status {
	case FileRegular:
	case FileAmbiguous:
		return nil, errors.New("multiple SOPS files found; leave exactly one *.sops.json or sops.json in the current directory")
	case FileMissing:
		return nil, errors.New("launch needs one *.sops.json or sops.json in the current directory")
	case FileUnusable:
		return nil, errors.New("the SOPS file must be regular, not a directory or symlink")
	}
	if !filepath.IsAbs(local.Podman) {
		return nil, errors.New("launch needs Podman on an absolute PATH entry")
	}
	env := providerEnv()
	if env == nil {
		return nil, errors.New("launch needs podman-compose on an absolute PATH entry")
	}

	path, err := filepath.EvalSymlinks(local.Compose.Path)
	if err != nil {
		return nil, errors.New("could not resolve the Compose path")
	}
	data, err := readCompose(path)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(path))
	plan := &LaunchPlan{
		dir: filepath.Dir(path), podman: local.Podman, env: env,
		scope: "fort-" + fmt.Sprintf("%x", hash[:16]), generation: strings.ToLower(rand.Text()),
	}
	plan.config, err = rewriteCompose(data, plan.scope+"-"+plan.generation+"-", plan.generation)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func readCompose(path string) ([]byte, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, errors.New("could not open the Compose file")
	}
	file := os.NewFile(uintptr(fd), "Compose file")
	defer func() { _ = file.Close() }()
	if stat, err := file.Stat(); err != nil || !stat.Mode().IsRegular() {
		return nil, errors.New("the Compose file must be regular")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxComposeSize+1))
	if err != nil || len(data) > maxComposeSize {
		return nil, errors.New("could not read the Compose file (limit: 2 MiB)")
	}
	return data, nil
}

// Name is the Compose project name and the scope of Fort-managed secrets.
func (p *LaunchPlan) Name() string { return p.scope }

// SecretCount is the number of opted-in Compose aliases, not the number of SOPS keys.
func (p *LaunchPlan) SecretCount() int { return len(p.config.bindings) }

// Run stages only the selected entries and starts the stack. A cleanup error
// alone reports a successful launch with incomplete pruning.
func (p *LaunchPlan) Run(ctx context.Context, doc secrets.Document) (launched bool, err error) {
	if p.used.Swap(true) {
		return false, errors.New("launch plan has already been used")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	values, err := p.selectValues(doc)
	if err != nil {
		return false, err
	}
	defer clear(values)
	unlock, err := p.lock()
	if err != nil {
		return false, err
	}
	defer unlock()
	if err := p.checkRuntime(ctx); err != nil {
		return false, err
	}
	delegate, removeDelegate, err := localDelegate()
	if err != nil {
		return false, err
	}
	defer removeDelegate()
	for i, b := range p.config.bindings {
		cmd := p.command(ctx, "secret", "create", "--label", scopeLabel+"="+p.scope,
			"--label", generationLabel+"="+p.generation, b.name, "-")
		cmd.Stdin = strings.NewReader(values[i])
		if err := cmd.Run(); err != nil {
			return false, p.abandon(ctx, errors.New("could not stage a Fort secret; no Compose launch was attempted"))
		}
		values[i] = ""
	}

	cmd := p.command(ctx, "compose", "--podman-path", delegate,
		"--env-file", "/dev/null", "-f", "-", "-p", p.scope, "up", "-d", "--no-build", "--pull=never")
	cmd.Env = append(slices.Clone(p.env), "FORT_LOCAL_PODMAN="+p.podman)
	cmd.Stdin = bytes.NewReader(p.config.yaml)
	if err := cmd.Start(); err != nil {
		return false, p.abandon(ctx, errors.New("could not start Podman Compose"))
	}
	if err := cmd.Wait(); err != nil {
		return false, errors.Join(ctx.Err(), ErrLaunchPartial)
	}
	cleanup, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	return true, p.clean(cleanup, false)
}

func localDelegate() (string, func(), error) {
	// podman-compose inserts --podman-args after the subcommand, where Podman
	// rejects --remote=false. Prefix it via a private, value-free wrapper.
	dir, err := os.MkdirTemp("/tmp", "fort-podman-")
	if err != nil {
		return "", nil, errors.New("could not prepare a local Podman delegate")
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "podman")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec \"$FORT_LOCAL_PODMAN\" --remote=false \"$@\"\n"), 0o700); err != nil { //nolint:gosec // The wrapper is executable only by its owner and contains no secrets.
		cleanup()
		return "", nil, errors.New("could not prepare a local Podman delegate")
	}
	return path, cleanup, nil
}

func (p *LaunchPlan) abandon(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), launchTimeout)
	defer cancel()
	return errors.Join(err, p.clean(cleanup, true))
}

func (p *LaunchPlan) selectValues(doc secrets.Document) ([]string, error) {
	if err := doc.Validate(); err != nil {
		return nil, errors.New("the encrypted document is not valid for launch")
	}
	byKey := make(map[string]string, len(doc))
	for _, entry := range doc {
		byKey[entry.Key] = entry.Value
	}
	values := make([]string, len(p.config.bindings))
	for i, b := range p.config.bindings {
		value, ok := byKey[b.key]
		switch {
		case !ok:
			return nil, fmt.Errorf("the encrypted file is missing selected key %q", b.key)
		case len(value) == 0 || len(value) >= secretLimit:
			return nil, fmt.Errorf("selected key %q must contain 1–511,999 bytes for Podman", b.key)
		}
		values[i] = value
	}
	return values, nil
}

func (p *LaunchPlan) lock() (func(), error) {
	fd, err := unix.Open(p.dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, errors.New("could not open the Compose directory for launch")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		return nil, errors.New("could not lock the Compose directory; check for another Fort launch")
	}
	return func() { _ = unix.Close(fd) }, nil
}

func (p *LaunchPlan) command(ctx context.Context, args ...string) *exec.Cmd {
	return podmanCommand(ctx, p.podman, p.dir, p.env, append([]string{"--remote=false"}, args...)...)
}

func (p *LaunchPlan) checkRuntime(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	// Probe outside the trusted project, as in the TUI's availability check.
	version := podmanCommand(ctx, p.podman, "/tmp", p.env, "--remote=false", "compose", "version")
	out, err := version.Output()
	if err != nil || !slices.Contains(strings.Split(strings.TrimSpace(string(out)), "\n"), "podman-compose version 1.6.0") {
		return preflightError(ctx, "launch needs podman-compose 1.6.0")
	}
	out, err = p.command(ctx, "info", "--format", "{{.Host.Security.Rootless}}").Output()
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		return preflightError(ctx, "launch needs a working local rootless Podman store")
	}
	for _, image := range p.config.images {
		if err := p.command(ctx, "image", "exists", image).Run(); err != nil {
			return preflightError(ctx, fmt.Sprintf("required image %q is not available in the local Podman store", image))
		}
	}
	return nil
}

func preflightError(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New(message)
}
