package acceptance

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const liveImage = "docker.io/library/busybox:1.38.0"

const selectedSecrets = 5 // Two private files, two private environment values and one shared file.

const liveCompose = `services:
  check:
    image: ` + liveImage + `
    pull_policy: always
    network_mode: none
    command:
      - sh
      - -c
      - |
        trap 'echo fort-smoke-log-stderr >&2; exit 0' TERM
        seq 101 | sed 's/^/fort-smoke-log-stdout-/'
        while true; do sleep 1; done
    secrets:
      - source: smoke-file
        target: app-token
      - source: smoke-env
        target: FORT_SMOKE_TOKEN
        type: env
      - source: shared
        target: shared
  worker:
    image: ` + liveImage + `
    network_mode: none
    depends_on: [check]
    user: "1000:1000"
    command: ["sleep", "86400"]
    secrets:
      - source: worker-file
        target: app-token
      - source: worker-env
        target: FORT_SMOKE_TOKEN
        type: env
      - source: shared
        target: shared
secrets:
  worker-file: {x-fort-sops: WORKER_FILE}
  worker-env: {x-fort-sops: WORKER_TOKEN}
  shared: {x-fort-sops: SHARED}
  smoke-file: {x-fort-sops: APP_ENV}
  smoke-env: {x-fort-sops: API_TOKEN}
  unused: {x-fort-sops: OPTIONAL_VALUE}
`

type livePodman struct {
	t                    *testing.T
	path, scope, project string
	env                  []string
	debian               bool
}

func liveDigest(data string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
}

func liveCommand(binary string, env []string, timeout time.Duration, combined bool, args ...string) (string, error) {
	// Cleanup runs after the test context has been canceled.
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...) //nolint:gosec // G204: absolute Fort or Podman path and explicit test arguments, without a shell.
	cmd.Env = env
	cmd.WaitDelay = time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	output := cmd.Output
	if combined {
		output = cmd.CombinedOutput
	}
	data, err := output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return "", fmt.Errorf("%s %v: %w", binary, args, err)
	}
	return strings.TrimSpace(string(data)), nil
}

func (p livePodman) run(args ...string) string {
	p.t.Helper()
	out, err := liveCommand(p.path, p.env, 30*time.Second, false, append([]string{"--remote=false"}, args...)...)
	must(p.t, err)
	return out
}

func (p livePodman) remove(args ...string) {
	p.t.Helper()
	if _, err := liveCommand(p.path, p.env, 30*time.Second, false, append([]string{"--remote=false"}, args...)...); err != nil {
		p.t.Error(err)
	}
}

func (p livePodman) secrets() []string {
	ids := strings.Fields(p.run("secret", "ls", "-q", "--filter", "name=^"+p.scope+"-"))
	slices.Sort(ids)
	return ids
}

func (p livePodman) checkPruned(old []string) {
	p.t.Helper()
	current := p.secrets()
	if len(current) != selectedSecrets || slices.ContainsFunc(current, func(id string) bool { return slices.Contains(old, id) }) {
		p.t.Fatal("expected only fresh secrets after pruning all earlier generations")
	}
}

func (p livePodman) containers(service string) []string {
	args := []string{"ps", "-aq", "--no-trunc", "--filter", "label=com.docker.compose.project=" + p.project}
	if service != "" {
		args = append(args, "--filter", "name=^"+p.project+"_"+service+"_1$")
	}
	return strings.Fields(p.run(args...))
}

func (p livePodman) container(service string) string {
	p.t.Helper()
	ids := p.containers(service)
	if len(ids) != 1 || !liveFullID.MatchString(ids[0]) {
		p.t.Fatalf("expected one full %s container ID, got %v", service, ids)
	}
	return ids[0]
}

var liveFullID = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (p livePodman) pods() []string {
	return strings.Fields(p.run("pod", "ps", "-q", "--no-trunc", "--filter", "name=^pod_"+p.project+"$"))
}

func (p livePodman) requireEmpty() {
	p.t.Helper()
	if len(p.secrets()) != 0 || len(p.containers("")) != 0 || len(p.pods()) != 0 {
		p.t.Fatalf("unexpected Podman resources for %s", p.scope)
	}
}

func (p livePodman) prepare() {
	p.requireEmpty()
	// Separate callbacks keep later cleanup running even if a listing fails.
	p.t.Cleanup(p.requireEmpty)
	if p.debian {
		name := p.run("network", "create", "--internal", p.scope)
		p.t.Cleanup(func() { p.remove("network", "rm", p.scope) })
		if name != p.scope {
			p.t.Fatalf("unexpected network name %q", name)
		}
	}
	p.t.Cleanup(func() {
		// Compose may recreate the pod during rotation. Remove only the final empty pod.
		for _, id := range p.pods() {
			p.remove("pod", "rm", id)
		}
	})
	p.t.Cleanup(func() {
		for _, id := range p.secrets() {
			p.remove("secret", "rm", id)
		}
	})
	p.t.Cleanup(func() {
		// Podman can refuse to remove a container while a dependent still exists.
		for _, service := range []string{"observer", "worker", "check"} {
			for _, id := range p.containers(service) {
				p.remove("rm", "-f", "-t", "2", id)
			}
		}
	})
}

func checkLivePlaintext(t *testing.T, data, source string) {
	t.Helper()
	if strings.Contains(data, "private-sample-") || strings.Contains(data, "AGE-SECRET-KEY-") {
		t.Fatalf("plaintext in %s", source)
	}
}

func (p livePodman) checkLogs(id string) {
	p.t.Helper()
	logs, err := liveCommand(p.path, p.env, 10*time.Second, true, "--remote=false", "logs", id)
	must(p.t, err)
	checkLivePlaintext(p.t, logs, "container logs")
}

func (p livePodman) checkService(service, uid, file, token string) string {
	p.t.Helper()
	id := p.container(service)
	// Hash inside the container. Check the entire set of mounts and dummy
	// environment values so an extra delivery under another name also fails.
	out := p.run("exec", id, "sh", "-ec", `
		id -u
		cd /run/secrets
		sha256sum *
		env | grep 'private-sample-' | sha256sum
	`)
	want := strings.Join([]string{
		uid,
		liveDigest(file) + "  app-token",
		liveDigest(sharedValue) + "  shared",
		liveDigest("FORT_SMOKE_TOKEN="+token+"\n") + "  -",
	}, "\n")
	if out != want {
		p.t.Fatalf("%s: unexpected user, mounted files or environment secrets", service)
	}
	p.checkLogs(id)
	return id
}

func (p livePodman) checkValues(expected string) string {
	p.t.Helper()
	id := p.checkService("check", "0", fileValue, expected)
	p.checkService("worker", "1000", workerFile, workerToken(expected))
	if p.debian {
		p.checkApplication(expected)
	}
	return id
}

func checkLiveLogs(t *testing.T, binary, project string, env []string, name string) {
	t.Helper()
	output := session(t, binary, project, env, nil, []step{
		{"Create secrets", "\x1b[A\r"},
		{name + "  [exited]", "\r"},
		{"fort-smoke-log-stderr", "\x1b"},
		{"Container logs", "\x1b"},
		{"FORT HAMILTON", "q"},
	}, 120, 0)
	checkLivePlaintext(t, output, "Logs view")
	// The 100-line tail contains stdout lines 3..101 and the TERM trap's stderr line.
	seen := make(map[int]bool)
	for _, match := range regexp.MustCompile(`fort-smoke-log-stdout-(\d+)`).FindAllStringSubmatch(output, -1) {
		n, err := strconv.Atoi(match[1])
		must(t, err)
		if n < 3 || n > 101 {
			t.Fatalf("unexpected stdout line %d in Logs tail", n)
		}
		seen[n] = true
	}
	if len(seen) != 99 {
		t.Fatalf("got %d distinct stdout lines in Logs tail, want 99", len(seen))
	}
}

func runLive(t *testing.T, binary string, debian bool) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("use an unprivileged account")
	}
	binary, err := filepath.Abs(binary)
	must(t, err)
	real, err := exec.LookPath("podman")
	must(t, err)
	provider, err := exec.LookPath("podman-compose")
	must(t, err)
	if !filepath.IsAbs(real) || !filepath.IsAbs(provider) {
		t.Fatal("use absolute Podman and podman-compose paths")
	}
	p := livePodman{t: t, path: real, debian: debian}
	for _, name := range []string{"HOME", "PATH", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		if value, ok := os.LookupEnv(name); ok {
			p.env = append(p.env, name+"="+value)
		}
	}
	if debian {
		checkDebianHost(t, real, provider)
		p.env = append(p.env, "PODMAN_COMPOSE_PROVIDER="+provider)
	}
	if p.run("info", "--format", "{{.Host.Security.Rootless}}") != "true" {
		t.Fatal("use local rootless Podman")
	}
	if debian {
		p.checkBaseline(binary)
	}
	_, err = liveCommand(real, p.env, 15*time.Second, false, "--remote=false", "image", "exists", liveImage)
	must(t, err)

	root, err := os.MkdirTemp("/tmp", "fort-up-smoke-")
	must(t, err)
	t.Cleanup(func() { must(t, os.RemoveAll(root)) })
	fixtures := makeFixtures(t, root)
	key := filepath.Join(fixtures, "launch.private")
	wrong := filepath.Join(fixtures, "wrong.private")
	keyLine := readPrivateLine(t, key)
	p.project = filepath.Base(root)
	project := filepath.Join(root, p.project)
	must(t, os.Mkdir(project, 0o700))
	compose := filepath.Join(project, "compose.yaml")
	encrypted := filepath.Join(project, "fort-smoke.fort.json")
	p.scope = "fort-" + liveDigest(compose)[:32]
	definition := liveCompose
	if debian {
		definition = debianCompose(p.scope)
	}
	write(t, filepath.Join(project, ".env"), "FORT_SMOKE_TOKEN=do-not-load\n")
	installRecorder(t, root, real)
	called := filepath.Join(root, "podman-called")
	t.Cleanup(func() {
		if exists(filepath.Join(root, "violation")) {
			t.Error("a secret reached Podman argv/env or pulling was attempted")
		}
	})
	inspection := append(slices.Clone(p.env), "TERM=xterm-256color")
	for i, entry := range inspection {
		if path, ok := strings.CutPrefix(entry, "PATH="); ok {
			inspection[i] = "PATH=" + root + ":" + path
		}
	}
	env := append(slices.Clone(inspection), "AMBIENT_SECRET=private-sample-ambient")
	const partialFailure = "staged secrets were retained"
	launch := func(unlock, expectedError string, wrongKey bool) {
		t.Helper()
		up(t, binary, project, env, unlock, expectedError, wrongKey)
		staged := filepath.Join(root, "staged")
		if !wrongKey && (expectedError == "" || expectedError == partialFailure) {
			if len(read(t, staged)) != selectedSecrets {
				t.Fatal("expected one staging attempt per selected secret")
			}
			must(t, os.Remove(staged))
		} else if exists(staged) {
			t.Fatal("preflight or unlock failure staged secrets")
		}
	}
	p.prepare()
	launch("", "needs a regular compose.yaml", false)
	write(t, compose, definition)
	launch("", "needs a .fort.json or <name>.fort.json", false)
	initial := filepath.Join(fixtures, "initial.json")
	must(t, os.Symlink(initial, encrypted))
	launch("", "encrypted document must be a regular file", false)
	must(t, os.Remove(encrypted))
	must(t, os.Rename(initial, encrypted))
	launch(readPrivateLine(t, wrong), "", true)
	if exists(called) {
		t.Fatal("failed discovery or unlock invoked more than version and image probes")
	}
	p.requireEmpty()

	launch(keyLine, "", false)
	if !exists(filepath.Join(root, "create-seen")) {
		t.Fatal("the Podman recorder did not see container creation")
	}
	entries, err := os.ReadDir(project)
	must(t, err)
	for _, entry := range entries {
		info, err := entry.Info()
		must(t, err)
		if info.Mode().IsRegular() {
			checkLivePlaintext(t, read(t, filepath.Join(project, entry.Name())), entry.Name())
		}
	}
	original := p.checkValues(initialValue)
	originalWorker := p.container("worker")
	t.Log("Worker mount UID:GID and mode:", p.run("exec", originalWorker, "stat", "-c", "%u:%g %a", "/run/secrets/app-token"))
	old := p.secrets()
	if len(old) != selectedSecrets {
		t.Fatal("unexpected number of staged secrets")
	}
	unchanged := func() {
		t.Helper()
		if !slices.Equal(p.secrets(), old) || p.checkValues(initialValue) != original || p.container("worker") != originalWorker {
			t.Fatal("failed launch changed the original stack")
		}
	}
	write(t, compose, strings.ReplaceAll(definition, liveImage, "localhost/"+p.scope+"-missing:1"))
	launch("", "not available in the local Podman store", false)
	unchanged()
	if debian {
		p.checkCollision(func(reserved string) {
			write(t, compose, strings.Replace(definition, "  check:\n", "  check:\n    container_name: "+reserved+"\n", 1))
			launch(keyLine, "not uniquely owned", false)
		})
		unchanged()
	}
	write(t, compose, definition)
	must(t, os.Rename(filepath.Join(fixtures, "rotated.json"), encrypted))
	if debian {
		write(t, filepath.Join(root, "fail-observer"), "")
		launch(keyLine, partialFailure, false)
		if !exists(filepath.Join(root, "injected")) {
			t.Fatal("observer failure was not exercised")
		}
		old = p.checkPartial(original, old)
	}
	launch(keyLine, "", false)
	rotated := p.checkValues(rotatedValue)
	worker := p.container("worker")
	if rotated == original || worker == originalWorker {
		t.Fatal("rotation did not recreate both containers")
	}
	p.checkPruned(old)
	if debian {
		p.checkInterruptions(binary, project, env, keyLine, func() { launch(keyLine, "", false) })
		rotated, worker = p.container("check"), p.container("worker")
	}
	p.run("restart", "--time", "2", rotated, worker)
	p.checkValues(rotatedValue)
	name := strings.TrimLeft(p.run("inspect", "--format", "{{.Name}}", rotated), "/")
	if debian {
		p.run("rm", "-f", "-t", "2", p.container("observer"))
	}
	p.run("rm", "-f", "-t", "2", worker)
	p.run("stop", "--time", "5", rotated)
	for _, path := range []string{encrypted, key, wrong} {
		must(t, os.Remove(path))
	}
	checkLiveLogs(t, binary, project, inspection, name)
}
