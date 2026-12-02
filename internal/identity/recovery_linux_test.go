package identity

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"golang.org/x/sys/unix"
)

func newRecoveryIdentity(t *testing.T) *Identity {
	t.Helper()
	id, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestWriteRecovery(t *testing.T) {
	id := newRecoveryIdentity(t)
	path := filepath.Join(t.TempDir(), "recovery.txt")
	if err := id.WriteRecovery(path); err != nil {
		t.Fatal("could not write recovery file")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != id.ExportPrivate()+"\n" {
		t.Fatal("recovery file is not exactly one native private key line with a newline")
	}
	got, err := ReadRecovery(path)
	if err != nil || got.Recipient() != id.Recipient() {
		t.Fatal("recovery file did not round-trip")
	}

	t.Run("age-keygen", func(t *testing.T) {
		keygen, err := exec.LookPath("age-keygen")
		if err != nil {
			t.Skip("age-keygen is not installed")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, keygen, "-y", path).Output() //nolint:gosec // G204: resolves age-keygen by name and passes a test-owned path.
		if err != nil || string(out) != id.Recipient()+"\n" {
			t.Fatal("age-keygen -y did not return the corresponding public recipient")
		}
	})
}

func TestWriteRecoveryRestrictiveUmask(t *testing.T) {
	// The umask is process-wide, so change it only in a test subprocess.
	const child = "FORT_HAMILTON_RECOVERY_UMASK_CHILD"
	const name = "recovery.txt"
	if os.Getenv(child) == "1" {
		unix.Umask(0o777)
		if err := newRecoveryIdentity(t).WriteRecovery(name); err != nil {
			t.Fatal("could not write a recovery file under a restrictive umask")
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWriteRecoveryRestrictiveUmask$") //nolint:gosec // G204: re-executes this test binary with a fixed selector.
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), child+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("umask subprocess: %v\n%s", err, out)
	}
	info, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != 0o600 {
		t.Fatalf("recovery file mode = %v, want 0600", info.Mode())
	}
}

func TestWriteRecoveryDoesNotClobber(t *testing.T) {
	id := newRecoveryIdentity(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "existing.txt")
	link := filepath.Join(dir, "link.txt")
	dangling := filepath.Join(dir, "dangling.txt")
	missing := filepath.Join(dir, "missing.txt")
	const original = "original contents"
	if err := os.WriteFile(file, []byte(original), 0o644); err != nil { //nolint:gosec // G306: the pre-existing non-secret fixture is deliberately not mode 0600.
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(missing, dangling); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, link, dangling, dir} {
		if err := id.WriteRecovery(path); !errors.Is(err, os.ErrExist) {
			t.Errorf("expected os.ErrExist for %s", filepath.Base(path))
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != original {
		t.Fatal("existing file contents changed")
	}
	for path, want := range map[string]string{link: file, dangling: missing} {
		if got, err := os.Readlink(path); err != nil || got != want {
			t.Fatal("existing symlink changed")
		}
	}
	if _, err := os.Lstat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("dangling symlink target was created")
	}
}

func TestReadRecoveryAgeKeygenComments(t *testing.T) {
	id := newRecoveryIdentity(t)
	path := filepath.Join(t.TempDir(), "recovery.txt")
	data := "# created: 2021-01-02T15:30:45+01:00\r\n" +
		"# public key: " + id.Recipient() + "\r\n\r\n" + id.ExportPrivate() + "\r\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRecovery(path)
	if err != nil || got.Recipient() != id.Recipient() {
		t.Fatal("could not read the recovery file with age-keygen comments")
	}
}

func TestReadRecoveryRejectsInvalidContents(t *testing.T) {
	id := newRecoveryIdentity(t)
	key := id.ExportPrivate()
	hybrid, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal("could not generate a hybrid identity for testing")
	}
	const marker = "do-not-echo-this"
	for _, tc := range []struct{ name, data string }{
		{"empty", ""},
		{"comments only", "# " + marker + "\n"},
		{"multiple keys", key + "\n" + key + "\n"},
		{"hybrid key", hybrid.String() + "\n"},
		{"public key", id.Recipient() + "\n"},
		{"malformed key", "AGE-SECRET-KEY-" + marker + "\n"},
		{"oversized", key + "\n#" + strings.Repeat("x", maxRecoverySize)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), marker)
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadRecovery(path)
			if err == nil || got != nil {
				t.Fatal("invalid recovery file was accepted")
			}
			for _, raw := range []string{marker, key, hybrid.String(), id.Recipient()} {
				if strings.Contains(err.Error(), raw) {
					t.Fatal("recovery error includes unredacted input")
				}
			}
		})
	}
}

func TestReadRecoveryRejectsNonRegularFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recovery.txt")
	if err := newRecoveryIdentity(t).WriteRecovery(path); err != nil {
		t.Fatal("could not write recovery file")
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, dir, fifo} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			rejected := make(chan bool, 1)
			go func() {
				id, err := ReadRecovery(path)
				rejected <- id == nil && err != nil
			}()
			select {
			case ok := <-rejected:
				if !ok {
					t.Fatal("non-regular recovery path was accepted")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("reading a non-regular recovery path blocked")
			}
		})
	}
}
