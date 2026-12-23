package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Fort filters the child environment. Select the recorder by executable name
// and keep its configuration next to the symlink in a private directory.
func TestMain(m *testing.M) {
	if name := filepath.Base(os.Args[0]); name == "podman" || name == "podman-compose" {
		// The provider invokes podman by name from a separate probe directory.
		path, err := exec.LookPath(os.Args[0])
		if err != nil || !filepath.IsAbs(path) {
			os.Exit(125)
		}
		os.Exit(record(filepath.Dir(path), os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestRecorderByName(t *testing.T) {
	root := t.TempDir()
	installFake(t, root)
	write(t, filepath.Join(root, "version"), "probe\n")
	cmd := exec.CommandContext(t.Context(), filepath.Join(root, "podman"), "--remote=false", "compose", "version") //nolint:gosec // G204: private symlink to this test binary.
	cmd.Args[0] = "podman"
	cmd.Dir, cmd.Env = t.TempDir(), []string{"PATH=" + root}
	out, err := cmd.Output()
	must(t, err)
	if string(out) != "probe\n" || !exists(filepath.Join(root, "probe")) {
		t.Fatal("provider probe missed the recorder directory")
	}
}

func installRecorder(t *testing.T, root, real string) {
	t.Helper()
	self, err := os.Executable()
	must(t, err)
	must(t, os.Symlink(self, filepath.Join(root, "podman")))
	if real != "" {
		write(t, filepath.Join(root, "runtime"), real)
	}
}

func leaked(text string) bool {
	return strings.Contains(text, "dummy") || strings.Contains(text, "private-sample-") || strings.Contains(text, "AGE-SECRET-KEY-")
}

func marker(root *os.Root, name string) bool {
	_, err := root.Stat(name)
	return err == nil
}

// The lock lets the driver verify that cancellation stopped the blocked child.
func pauseLaunch(root *os.Root, marker string) int {
	f, err := root.Open(marker)
	if err != nil {
		return 125
	}
	defer func() { _ = f.Close() }()
	if unix.Flock(int(f.Fd()), unix.LOCK_EX) != nil || root.Rename(marker, "paused") != nil {
		return 125
	}
	time.Sleep(30 * time.Second)
	_ = root.WriteFile("pause-timeout", nil, 0o600)
	return 125
}

func record(dir string, args []string) int {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 125
	}
	defer func() { _ = root.Close() }()
	reject := func() int {
		_ = root.WriteFile("violation", nil, 0o600)
		return 125
	}
	if slices.ContainsFunc(args, leaked) || slices.ContainsFunc(os.Environ(), leaked) {
		return reject()
	}
	real, err := root.ReadFile("runtime")
	if os.IsNotExist(err) {
		return fakePodman(root, args)
	}
	if err != nil || len(args) == 0 {
		return reject()
	}
	cmd := args
	if cmd[0] == "--remote=false" {
		cmd = cmd[1:]
	}
	if len(cmd) == 0 {
		return reject()
	}
	probe := cmd[0] == "--version" || slices.Equal(cmd, []string{"compose", "version"}) ||
		(len(cmd) > 1 && cmd[0] == "image" && cmd[1] == "inspect")
	if !probe {
		if root.WriteFile("podman-called", nil, 0o600) != nil {
			return reject()
		}
	}
	switch cmd[0] {
	case "pull", "build":
		return reject()
	case "secret":
		if len(cmd) > 1 && cmd[1] == "create" {
			// Count staging attempts without reading or copying secret stdin.
			f, err := root.OpenFile("staged", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
			if err != nil {
				return reject()
			}
			_, err = f.WriteString(".")
			if f.Close() != nil || err != nil {
				return reject()
			}
			if marker(root, "pause-staging") {
				if info, err := root.Stat("staged"); err == nil && info.Size() == 2 {
					return pauseLaunch(root, "pause-staging")
				}
			}
		}
	case "create", "run":
		i := slices.Index(cmd, "--pull")
		never := slices.Contains(cmd, "--pull=never") || (i >= 0 && i+1 < len(cmd) && cmd[i+1] == "never")
		if !never || root.WriteFile("create-seen", nil, 0o600) != nil {
			return reject()
		}
		if slices.Contains(cmd, "com.docker.compose.service=observer") && marker(root, "pause-observer") {
			return pauseLaunch(root, "pause-observer")
		}
		if slices.Contains(cmd, "com.docker.compose.service=observer") && marker(root, "fail-observer") {
			if root.Rename("fail-observer", "injected") != nil {
				return reject()
			}
			return 125
		}
	}
	// Replace the recorder so signals, exit status and secret stdin go directly to Podman.
	_ = unix.Exec(string(real), append([]string{string(real)}, args...), os.Environ())
	return reject()
}
