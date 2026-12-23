package project

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

const (
	maxComposeSize = 2 << 20
	secretLimit    = 512000 // Podman rejects this size and larger.
	launchTimeout  = 15 * time.Second
	stagingTimeout = time.Minute
	composeTimeout = 5 * time.Minute
)

var (
	imageIDPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	ErrLaunchChanged = errors.New("launch inputs changed; review the project and launch again")
	ErrLaunchPartial = errors.New("the Compose launch did not finish; some resources may have started and staged secrets were retained")
	ErrLaunchCleanup = errors.New("could not clean up all unused Fort secrets")
)

// LaunchPlan is a single-use snapshot of the confirmed Compose configuration.
// It contains no values from the encrypted file.
type LaunchPlan struct {
	dir, podman                string
	source, resolved, document string
	compose                    composeRevision
	revision                   secrets.Revision
	hint                       identity.KeyInfo
	images                     map[string]imageRevision
	scope, generation          string
	env                        []string
	config                     composeConfig
	used                       atomic.Bool
}

// PrepareLaunch resolves local images and snapshots both inputs before approval.
func PrepareLaunch(ctx context.Context, local Project) (*LaunchPlan, error) {
	if local.Compose.Status != FileRegular || !filepath.IsAbs(local.Compose.Path) {
		return nil, errors.New("launch needs a regular compose.yaml in the current directory")
	}
	//exhaustive:enforce
	switch local.Encrypted.Status {
	case FileRegular:
	case FileMissing:
		return nil, errors.New("launch needs a .fort.json or <name>.fort.json in the current directory")
	case FileUnusable:
		return nil, errors.New("the encrypted document must be a regular file, not a directory or symlink")
	}
	if !filepath.IsAbs(local.Podman) {
		return nil, errors.New("launch needs Podman on an absolute PATH entry")
	}
	env := providerEnv()
	if env == nil {
		return nil, errors.New("launch needs podman-compose on an absolute PATH entry")
	}

	path, scope, err := resolveComposeScope(local.Compose.Path)
	if err != nil {
		return nil, err
	}
	data, revision, err := readCompose(path)
	if err != nil {
		return nil, err
	}
	plan := &LaunchPlan{
		source: local.Compose.Path, resolved: path, compose: revision,
		document: local.Encrypted.Path, images: make(map[string]imageRevision),
		dir: filepath.Dir(path), podman: local.Podman, env: env,
		scope: scope, generation: strings.ToLower(rand.Text()),
	}
	ctx, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	names := composeNames{directory: filepath.Base(plan.dir), environment: os.Getenv("COMPOSE_PROJECT_NAME")}
	plan.config, err = rewriteWithImages(data, plan.scope, plan.generation, names, func(images []string) (map[string]string, error) {
		if err := plan.CheckProvider(ctx); err != nil {
			return nil, err
		}
		ids := make(map[string]string, len(images))
		for _, image := range images {
			current, err := plan.inspectImage(ctx, image)
			if err != nil {
				return nil, err
			}
			plan.images[image] = current
			ids[image] = current.id
		}
		return ids, nil
	})
	if err != nil {
		return nil, err
	}
	if names.environment != "" {
		plan.env = append(plan.env, "COMPOSE_PROJECT_NAME="+names.environment)
	}
	plan.hint, plan.revision, err = (secrets.FileStore{}).Inspect(plan.document)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (p *LaunchPlan) Document() (identity.KeyInfo, secrets.Revision) { return p.hint, p.revision }
func (p *LaunchPlan) ComposePath() string                            { return p.resolved }

type composeRevision struct {
	info   os.FileInfo
	digest [sha256.Size]byte
}

func readCompose(path string) ([]byte, composeRevision, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, composeRevision{}, errors.New("could not open the Compose file")
	}
	file := os.NewFile(uintptr(fd), "Compose file")
	defer func() { _ = file.Close() }()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return nil, composeRevision{}, errors.New("the Compose file must be regular")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxComposeSize+1))
	if err != nil || len(data) > maxComposeSize {
		return nil, composeRevision{}, errors.New("could not read the Compose file (limit: 2 MiB)")
	}
	return data, composeRevision{stat, sha256.Sum256(data)}, nil
}

// Name is the Compose project name, independent of the Fort secret scope.
func (p *LaunchPlan) Name() string { return p.config.project }

// SecretCount is the number of opted-in Compose aliases, not the number of variables in the encrypted document.
func (p *LaunchPlan) SecretCount() int { return len(p.config.bindings) }

// Run stages only the selected entries and starts the stack. A cleanup error
// alone reports a successful launch with incomplete pruning.
func (p *LaunchPlan) Run(ctx context.Context, doc secrets.Document) (launched bool, err error) {
	return p.run(ctx, doc, stagingTimeout, composeTimeout)
}

func (p *LaunchPlan) run(ctx context.Context, doc secrets.Document, stageLimit, composeLimit time.Duration) (bool, error) {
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
	unlock, err := lockDirectory(p.dir)
	if err != nil {
		return false, err
	}
	defer unlock()
	if dir := filepath.Dir(p.document); dir != p.dir {
		release, err := lockDirectory(dir)
		if err != nil {
			return false, err
		}
		defer release()
	}
	if err := p.checkRuntime(ctx); err != nil {
		return false, err
	}
	delegate, removeDelegate, err := p.localDelegate(ctx)
	if err != nil {
		return false, err
	}
	defer removeDelegate()
	if err := p.recheck(ctx); err != nil {
		return false, err
	}
	if err := p.stage(ctx, values, stageLimit); err != nil {
		return false, p.abandon(ctx, err)
	}
	compose, cancelCompose := context.WithTimeout(ctx, composeLimit)
	defer cancelCompose()
	cmd := p.composeUp(compose, delegate)
	if err := cmd.Start(); err != nil {
		return false, p.abandon(ctx, preflightError(compose, "could not start Podman Compose"))
	}
	// After Start, even a timeout can leave containers using the new secrets.
	if err := cmd.Wait(); err != nil || compose.Err() != nil {
		if errors.Is(compose.Err(), context.DeadlineExceeded) {
			return false, fmt.Errorf("the Compose launch timed out (%w): %w", compose.Err(), ErrLaunchPartial)
		}
		return false, errors.Join(compose.Err(), ErrLaunchPartial)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(delegate), "failed")); !errors.Is(err, os.ErrNotExist) {
		return false, ErrLaunchPartial
	}
	if err := p.checkDeployment(ctx, true); err != nil {
		return false, errors.Join(err, ErrLaunchPartial)
	}
	cleanup, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	return true, p.clean(cleanup, false)
}

func (p *LaunchPlan) stage(ctx context.Context, values []string, limit time.Duration) error {
	// Bound the entire generation, not just each individual Podman call.
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for i, b := range p.config.bindings {
		cmd := p.command(ctx, "secret", "create", "--label", scopeLabel+"="+p.scope,
			"--label", generationLabel+"="+p.generation, b.name, "-")
		cmd.Stdin = strings.NewReader(values[i])
		cmd.WaitDelay = time.Second
		if err := cmd.Run(); err != nil || ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("secret creation timed out before Compose started: %w", ctx.Err())
			}
			return preflightError(ctx, "could not stage a Fort secret; no Compose launch was attempted")
		}
		values[i] = ""
	}
	return nil
}

func (p *LaunchPlan) composeUp(ctx context.Context, delegate string) *exec.Cmd {
	cmd := p.command(ctx, "compose", "--podman-path", delegate,
		"--in-pod=false", "--env-file", "/dev/null", "-f", "-", "up", "-d", "--no-build")
	cmd.Env = append(slices.Clone(p.env), "FORT_LOCAL_PODMAN="+p.podman)
	cmd.Stdin = bytes.NewReader(p.config.yaml)
	cmd.WaitDelay = time.Second
	return cmd
}

//go:embed delegate.sh
var delegateScript []byte

func (p *LaunchPlan) localDelegate(ctx context.Context) (string, func(), error) {
	dir, err := os.MkdirTemp("/tmp", "fort-podman-")
	if err != nil {
		return "", nil, errors.New("could not prepare a local Podman delegate")
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "podman")
	for service, plan := range p.config.services {
		// The delegate prepends each option, so write in reverse order.
		var data strings.Builder
		for _, option := range slices.Backward(plan.options) {
			data.WriteString(option + "\n")
		}
		if err := os.WriteFile(filepath.Join(dir, "service-"+service), []byte(data.String()), 0o600); err != nil {
			cleanup()
			return "", nil, errors.New("could not prepare Podman secret options")
		}
	}
	if err := os.WriteFile(path, delegateScript, 0o700); err != nil { //nolint:gosec // The wrapper is executable only by its owner and contains no secrets.
		cleanup()
		return "", nil, errors.New("could not prepare a local Podman delegate")
	}
	ctx, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	if err := podmanCommand(ctx, path, dir, p.env, "--fort-check").Run(); err != nil {
		cleanup()
		return "", nil, preflightError(ctx, "cannot execute the Podman delegate in /tmp")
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
			return nil, fmt.Errorf("the encrypted document is missing selected variable %q", b.key)
		case value == "":
			return nil, fmt.Errorf("selected variable %q is empty; Podman secrets require a nonempty value", b.key)
		case len(value) >= secretLimit:
			return nil, fmt.Errorf("selected variable %q exceeds the Podman secret limit of 511,999 bytes", b.key)
		}
		values[i] = value
	}
	if err := p.config.checkProcessLimits(byKey); err != nil {
		clear(values)
		return nil, err
	}
	return values, nil
}

func lockDirectory(dir string) (func(), error) {
	fd, err := identity.OpenDirectory(dir)
	if err != nil {
		return nil, errors.New("could not open a project directory for launch")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		return nil, errors.New("could not lock a project directory; check for another Fort operation")
	}
	return func() { _ = unix.Close(fd) }, nil
}

func (p *LaunchPlan) command(ctx context.Context, args ...string) *exec.Cmd {
	return localPodmanCommand(ctx, p.podman, p.dir, p.env, args...)
}

// CheckProvider uses the launch environment both before unlock and before staging.
func (p *LaunchPlan) CheckProvider(ctx context.Context) error {
	switch probeProvider(ctx, p.podman, p.env) {
	case ProviderAvailable:
		return nil
	case ProviderIncompatible:
		return errors.New("launch needs podman-compose 1.3.0 or newer in the 1.x series")
	case PodmanIncompatible:
		return errors.New("launch needs Podman 5.4.2 or newer")
	case ProviderTimedOut:
		return context.DeadlineExceeded
	default:
		return preflightError(ctx, "could not check the Podman and podman-compose versions")
	}
}

func (p *LaunchPlan) checkRuntime(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	if err := p.CheckProvider(ctx); err != nil {
		return err
	}
	if err := checkRootlessStore(ctx, p.podman, p.dir, p.env, "launch"); err != nil {
		return err
	}
	return p.checkDeployment(ctx, false)
}

type imageRevision struct{ id, digest string }

func (p *LaunchPlan) inspectImage(ctx context.Context, image string) (imageRevision, error) {
	out, err := p.command(ctx, "image", "inspect", "--format", "{{.Id}} {{.Digest}}", image).Output()
	id, digest, ok := strings.Cut(strings.TrimSpace(string(out)), " sha256:")
	id = strings.TrimPrefix(id, "sha256:")
	if err != nil || !ok || !imageIDPattern.MatchString(id) || !imageIDPattern.MatchString(digest) {
		return imageRevision{}, preflightError(ctx, fmt.Sprintf("required image %q is not available in the local Podman store with a valid SHA-256 digest", image))
	}
	return imageRevision{id, digest}, nil
}

func (p *LaunchPlan) recheck(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	for _, image := range p.config.images {
		imageState, err := p.inspectImage(ctx, image)
		if err != nil {
			return err
		}
		if imageState != p.images[image] {
			return ErrLaunchChanged
		}
	}
	path, err := filepath.EvalSymlinks(p.source)
	if err != nil || path != p.resolved {
		return ErrLaunchChanged
	}
	_, current, err := readCompose(path)
	if err != nil || !os.SameFile(current.info, p.compose.info) || current.digest != p.compose.digest ||
		current.info.Mode() != p.compose.info.Mode() || !current.info.ModTime().Equal(p.compose.info.ModTime()) {
		return ErrLaunchChanged
	}
	if err := p.revision.Check(); err != nil {
		return ErrLaunchChanged
	}
	return ctx.Err()
}
