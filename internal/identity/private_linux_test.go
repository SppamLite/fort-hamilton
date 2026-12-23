package identity

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"golang.org/x/sys/unix"
)

func TestWritePrivate(t *testing.T) {
	key := newKey(t)
	base := t.TempDir()
	if err := os.Chmod(base, 0o750); err != nil { //nolint:gosec // Test that existing parent permissions are not changed.
		t.Fatal(err)
	}
	path := filepath.Join(base, "fort/keys/dummy.private")
	if err := key.WritePrivate(path, "dummy"); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]os.FileMode{base: 0o750, base + "/fort": 0o700, base + "/fort/keys": 0o700, path: 0o600} {
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != want {
			t.Errorf("wrong permissions for %s; want %o", dir, want)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(data)
	if !bytes.HasPrefix(data, []byte("# key name: dummy\n# created: ")) || !bytes.HasSuffix(data, []byte("\n# public key: "+key.PublicKey()+"\n"+key.ExportPrivate()+"\n")) {
		t.Fatal("unexpected private key file format")
	}
	ids, err := age.ParseIdentities(bytes.NewReader(data))
	if err != nil || len(ids) != 1 {
		t.Fatal("age did not recognize a single private key")
	}
	hybrid, ok := ids[0].(*age.HybridIdentity)
	if !ok || hybrid.Recipient().String() != key.PublicKey() {
		t.Fatal("age did not derive the matching public key")
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Fatal("unexpected extra file beside private key")
	}
	renamed := filepath.Join(base, "renamed")
	if err := os.Rename(path, renamed); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPrivate(renamed)
	if err != nil || got.PublicKey() != key.PublicKey() {
		t.Fatal("renamed private key did not round-trip")
	}
}

func TestAgeKeygen(t *testing.T) {
	keygen, err := exec.LookPath("age-keygen")
	if err != nil {
		t.Skip("age-keygen is not installed")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	help, err := exec.CommandContext(ctx, keygen, "--help").CombinedOutput() //nolint:gosec // Test-only age-keygen capability check.
	if err != nil || !bytes.Contains(help, []byte("-pq")) {
		t.Skip("age-keygen does not advertise hybrid key support")
	}
	key := newKey(t)
	path := filepath.Join(t.TempDir(), "key.private")
	if err := key.WritePrivate(path, "dummy"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(ctx, keygen, "-y", path).Output() //nolint:gosec // Test-owned file containing only a dummy key.
	if err != nil || string(out) != key.PublicKey()+"\n" {
		t.Fatal("age-keygen could not derive the matching public key")
	}
	data, err := exec.CommandContext(ctx, keygen, "-pq").Output() //nolint:gosec // Test-only generation of a dummy key.
	defer clear(data)
	if err != nil {
		t.Fatal("age-keygen failed to generate a test key")
	}
	parsed, err := parsePrivateFile(string(data))
	if err != nil || !bytes.Contains(data, []byte("# public key: "+parsed.PublicKey())) {
		t.Fatal("could not import a commented age-keygen file")
	}
}

// Isolate process-wide umask, signal and resource limit changes in a child.
// The parent receives its temporary directory to check the resulting files.
func runWriteChild(t *testing.T) string {
	t.Helper()
	const child = "FORT_HAMILTON_PRIVATE_WRITE_CHILD"
	if os.Getenv(child) == t.Name() {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^"+t.Name()+"$") //nolint:gosec // Re-executes this test binary with the current test name.
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), child+"="+t.Name())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("private key write subprocess: %v\n%s", err, out)
	}
	return dir
}

func TestWritePrivateShortWrite(t *testing.T) {
	dir := runWriteChild(t)
	if dir == "" {
		key := newKey(t)
		var original unix.Rlimit
		if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &original); err != nil {
			t.Fatal(err)
		}
		// Allow the complete header and only part of the private key.
		limit := original
		limit.Cur = uint64(len(key.PublicKey()) + 80)
		signal.Ignore(unix.SIGXFSZ)
		defer signal.Reset(unix.SIGXFSZ)
		if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		err := key.WritePrivate("test.private", "dummy")
		if restore := unix.Setrlimit(unix.RLIMIT_FSIZE, &original); restore != nil {
			t.Fatal(restore)
		}
		if err == nil || err.Error() != "could not write the private key file" {
			t.Fatal("expected failure during private key write")
		}
		return
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("failed write left a partial private key")
	}
}

func TestWritePrivateRestrictiveUmask(t *testing.T) {
	const name = "keys/test.private"
	dir := runWriteChild(t)
	if dir == "" {
		previous := unix.Umask(0o777)
		defer unix.Umask(previous)
		if err := newKey(t).WritePrivate(name, "dummy"); err != nil {
			t.Fatal(err)
		}
		return
	}
	for path, want := range map[string]os.FileMode{"keys": 0o700, name: 0o600} {
		if info, err := os.Stat(filepath.Join(dir, path)); err != nil || info.Mode().Perm() != want {
			t.Fatalf("wrong permissions for %s under restrictive umask", path)
		}
	}
}

func TestWritePrivateDoesNotClobber(t *testing.T) {
	key := newKey(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "existing")
	link := filepath.Join(dir, "link")
	const original = "original contents"
	if err := os.WriteFile(file, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, link, dir} {
		if err := key.WritePrivate(path, "test"); !errors.Is(err, os.ErrExist) {
			t.Fatal("expected os.ErrExist for an occupied destination")
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != original {
		t.Fatal("existing file contents changed")
	}
	if got, err := os.Readlink(link); err != nil || got != file {
		t.Fatal("existing symlink changed")
	}
	bad := dir + "/new/key"
	if key.WritePrivate(bad, "\n# injected") == nil || (*PrivateKey)(nil).WritePrivate(bad, "test") == nil {
		t.Fatal("accepted missing key or invalid name")
	}
	if _, err := os.Stat(filepath.Dir(bad)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid save created a directory")
	}
}

func TestPartialCleanup(t *testing.T) {
	dir := t.TempDir()
	parent, err := OpenDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(parent) }()
	fd, err := unix.Openat(parent, "partial", unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fd) }()
	if err := os.WriteFile(dir+"/other", []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	removePartial(parent, "other", fd)
	removePartial(parent, "partial", fd)
	if _, err := os.Stat(dir + "/partial"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial file left behind")
	}
	if _, err := os.Stat(dir + "/other"); err != nil {
		t.Fatal("cleanup removed a different inode")
	}
}

func TestReadPrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "do-not-echo")
	if key, err := ReadPrivate(path); key != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing file not reported")
	}
	key := newKey(t)
	for _, data := range []string{"", "# do-not-echo", "# \xff\n" + key.ExportPrivate(), key.ExportPrivate() + "\n" + key.ExportPrivate(), key.ExportPrivate() + "\n#" + strings.Repeat("x", maxPrivateSize)} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadPrivate(path); got != nil || err == nil || strings.Contains(err.Error(), "do-not-echo") || strings.Contains(err.Error(), key.ExportPrivate()) {
			t.Fatal("invalid private key accepted or error leaked input")
		}
	}
	data := "# public key: ignored\r\n\r\n" + key.ExportPrivate() + "\r\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil { //nolint:gosec // Deliberately unsafe permissions on a dummy key.
		t.Fatal(err)
	}
	if got, err := ReadPrivate(path); got != nil || err == nil {
		t.Fatal("accepted a group-readable key")
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadPrivate(path); err != nil || got.PublicKey() != key.PublicKey() {
		t.Fatal("failed to load a read-only key with comments")
	}
}

func TestReadPrivateRejectsNonRegularFiles(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, fifo} {
		rejected := make(chan bool, 1)
		go func() {
			key, err := ReadPrivate(path)
			rejected <- key == nil && err != nil
		}()
		select {
		case ok := <-rejected:
			if !ok {
				t.Fatal("non-regular file accepted")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("reading a non-regular file blocked")
		}
	}
}
