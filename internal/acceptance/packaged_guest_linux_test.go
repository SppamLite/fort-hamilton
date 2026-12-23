package acceptance

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// An alias must name a dedicated guest in OpenSSH configuration. The caller
// opts in to running the test as that guest's user.
type packageGuest struct {
	host, config, root string
}

type approvedPackage struct {
	version          string
	digest           string
	executableDigest string
	path             string
}

var (
	packageHostAlias = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	packageGuestID   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	packageGuestDir  = regexp.MustCompile(`^/tmp/fort-package-[A-Za-z0-9]{10}$`)
)

func shellWords(argv ...string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return strings.Join(quoted, " ")
}

func (g packageGuest) command(ctx context.Context, tty bool, argv ...string) *exec.Cmd {
	args := []string{
		"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ClearAllForwardings=yes",
		"-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "ConnectTimeout=8",
	}
	if g.config != "" {
		args = append(args, "-F", g.config)
	}
	if tty {
		args = append(args, "-tt", "-e", "none")
	} else {
		args = append(args, "-T")
	}
	args = append(args, "--", g.host, shellWords(argv...))
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.WaitDelay = 2 * time.Second
	if tty {
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	}
	return cmd
}

func (g packageGuest) run(ctx context.Context, stdin io.Reader, argv ...string) (string, error) {
	cmd := g.command(ctx, false, argv...)
	cmd.Stdin = stdin
	out, err := cmd.Output()
	// Do not report argv, stdin or stderr. Some commands return fixture data
	// or read test credentials. Callers provide a safe operation name.
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return string(out), fmt.Errorf("SSH on %s: %w", g.host, err)
	}
	return string(out), nil
}

func (g packageGuest) mustRun(t *testing.T, label string, argv ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	out, err := g.run(ctx, nil, argv...)
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	return out
}

func (g packageGuest) terminal(t *testing.T, dir string, env, args []string, steps []step, status int, forbidden ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
	defer cancel()
	command := []string{
		"/bin/sh", "-c", `cd "$1" && shift && exec "$@"`, "fort-test", dir,
		"/usr/bin/env", "-u", "TEA_TRACE", "-u", "TEA_DEBUG", "TERM=xterm-256color",
	}
	command = append(command, env...)
	command = append(command, "/usr/bin/timeout", "--kill-after=2s", "70s", "/usr/bin/fort")
	cmd := g.command(ctx, true, append(command, args...)...)
	out := driveTerminal(t, ctx, cancel, cmd, steps, 72, status, nil, io.WriteString)
	plain := ansi.Strip(out)
	for _, value := range forbidden {
		if value != "" && (strings.Contains(out, value) || strings.Contains(plain, value)) {
			t.Fatal("plaintext credential in terminal output")
		}
	}
	return out
}

func (g packageGuest) preflight(t *testing.T) string {
	t.Helper()
	id := g.checkGuest(t)
	g.mustRun(t, "require no existing Fort", "/bin/sh", "-eu", "-c", `
		if command -v fort >/dev/null || test -e /usr/bin/fort || test -L /usr/bin/fort ||
		   dpkg-query -W fort-hamilton >/dev/null 2>&1; then exit 1; fi
	`)
	return id
}

func (g packageGuest) checkGuest(t *testing.T) string {
	t.Helper()
	release := g.mustRun(t, "read guest OS", "/usr/bin/cat", "/etc/os-release")
	if !strings.Contains("\n"+release+"\n", "\nID=debian\n") ||
		!strings.Contains("\n"+release+"\n", "\nVERSION_ID=\"13\"\n") ||
		strings.TrimSpace(g.mustRun(t, "read guest architecture", "/usr/bin/dpkg", "--print-architecture")) != "amd64" {
		t.Fatalf("%s must run Debian 13 amd64", g.host)
	}
	g.mustRun(t, "require unprivileged guest user", "/bin/sh", "-eu", "-c", `test "$(/usr/bin/id -u)" -ne 0`)
	id := strings.TrimSpace(g.mustRun(t, "read guest machine ID", "/usr/bin/cat", "/etc/machine-id"))
	if !packageGuestID.MatchString(id) || id == strings.Repeat("0", 32) {
		t.Fatal("expected a valid machine ID on the guest")
	}
	return id
}

func (g packageGuest) workspace(t *testing.T) packageGuest {
	t.Helper()
	g.root = strings.TrimSpace(g.mustRun(t, "create remote workspace", "/usr/bin/mktemp", "-d", "/tmp/fort-package-XXXXXXXXXX"))
	if !packageGuestDir.MatchString(g.root) {
		t.Fatal("unexpected workspace path; left it untouched")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := g.run(ctx, nil, "/usr/bin/rm", "-rf", "--", g.root); err != nil {
			t.Errorf("remove test workspace on %s: %v", g.host, err)
		}
	})
	return g
}

func (g packageGuest) upload(t *testing.T, path string, data io.Reader) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	_, err := g.run(ctx, data, "/bin/sh", "-eu", "-c", `umask 077; set -C; cat > "$1"`, "fort-upload", path)
	if err != nil {
		t.Fatalf("upload test file: %v", err)
	}
}

func (g packageGuest) prepareApproved(t *testing.T, data string, digest string) approvedPackage {
	t.Helper()
	if !packageGuestDir.MatchString(g.root) {
		t.Fatal("expected a guest workspace for the approved package")
	}
	path := filepath.Join(g.root, "fort-hamilton.deb")
	g.upload(t, path, strings.NewReader(data))
	sum := strings.Fields(g.mustRun(t, "hash uploaded package", "/usr/bin/sha256sum", "--", path))
	if len(sum) < 1 || sum[0] != digest {
		t.Fatal("uploaded .deb does not match the selected package")
	}
	metadata := strings.Split(strings.TrimSpace(g.mustRun(t, "read package identity", "/usr/bin/dpkg-deb", "-f", path, "Package", "Architecture", "Version")), "\n")
	if len(metadata) != 3 || !slices.Contains(metadata, "Package: fort-hamilton") || !slices.Contains(metadata, "Architecture: amd64") {
		t.Fatal("expected a fort-hamilton amd64 package")
	}
	var version string
	for _, line := range metadata {
		if value, ok := strings.CutPrefix(line, "Version: "); ok {
			version = value
		}
	}
	if version == "" {
		t.Fatal("package did not report a version")
	}
	g.mustRun(t, "validate package version", "/usr/bin/dpkg", "--validate-version", version)
	extract := filepath.Join(g.root, "package")
	g.mustRun(t, "extract approved package without sudo", "/bin/sh", "-eu", "-c", `
		test "$(/usr/bin/id -u)" -ne 0
		exec /usr/bin/dpkg-deb -x "$1" "$2"
	`, "fort-extract", path, extract)
	// A link outside the archive could make the reference hash the installed Fort.
	exe := strings.Fields(g.mustRun(t, "hash Fort from the approved package", "/bin/sh", "-eu", "-c", `
		test -f "$1"
		test "$(/usr/bin/realpath -e -- "$1")" = "$1"
		exec /usr/bin/sha256sum -- "$1"
	`, "fort-hash", filepath.Join(extract, "usr/bin/fort")))
	if len(exe) != 2 {
		t.Fatal("could not read approved executable digest")
	}
	return approvedPackage{version: version, digest: digest, executableDigest: exe[0], path: path}
}

func (g packageGuest) install(t *testing.T, data string, digest string) string {
	t.Helper()
	approved := g.prepareApproved(t, data, digest)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute+10*time.Second)
	defer cancel()
	if _, err := g.run(ctx, nil, "/usr/bin/sudo", "-n", "/usr/bin/timeout", "--kill-after=5s", "120s",
		"/usr/bin/env", "DEBIAN_FRONTEND=noninteractive", "/usr/bin/apt-get", "install", "-y", "--no-remove", approved.path); err != nil {
		t.Fatalf("install approved local .deb: %v", err)
	}
	return g.verifyInstalled(t, approved)
}

func (g packageGuest) verifyInstalled(t *testing.T, approved approvedPackage) string {
	t.Helper()
	if installed := g.mustRun(t, "read installed package version", "/usr/bin/dpkg-query", "-W", "-f=${db:Status-Status} ${Version}", "fort-hamilton"); installed != "installed "+approved.version {
		t.Fatal("installed Fort package does not match the selected version")
	}
	if path := strings.TrimSpace(g.mustRun(t, "resolve installed Fort", "/bin/sh", "-c", "command -v fort")); path != "/usr/bin/fort" {
		t.Fatal("installed Fort must resolve to /usr/bin/fort")
	}
	exe := strings.Fields(g.mustRun(t, "hash installed Fort", "/usr/bin/sha256sum", "--", "/usr/bin/fort"))
	if len(exe) != 2 {
		t.Fatal("could not read installed executable digest")
	}
	if exe[0] != approved.executableDigest {
		t.Fatalf("installed Fort SHA-256 %s does not match approved executable SHA-256 %s", exe[0], approved.executableDigest)
	}
	t.Logf("%s: installed fort-hamilton %s, approved .deb SHA-256 %s, installed executable SHA-256 %s", g.host, approved.version, approved.digest, exe[0])
	return strings.TrimSpace(g.mustRun(t, "read installed Fort version", "/usr/bin/fort", "--version"))
}

func TestPackageGuestShellWords(t *testing.T) {
	argv := []string{"one argument", "apostrophe'quote", "$literal; exit 1", ""}
	command := "set -- " + shellWords(argv...) + `; printf '%s\0' "$@"`
	out, err := exec.CommandContext(t.Context(), "/bin/sh", "-c", command).Output() //nolint:gosec // G204: fixed test arguments round-trip through shell quoting.
	must(t, err)
	if !slices.Equal(strings.Split(string(out), "\x00"), append(argv, "")) {
		t.Fatal("remote arguments did not round-trip as literals")
	}
}
