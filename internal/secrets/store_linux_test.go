package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

type testCodec struct {
	data         string
	beforeUpdate func()
}

func (c testCodec) Encrypt(Document, []string) ([]byte, error) { return []byte(c.data), nil }
func (testCodec) Decrypt([]byte, *identity.Identity) (Document, error) {
	return Document{{Key: "DEMO", Value: "dummy value"}}, nil
}

func (c testCodec) Reencrypt(_ []byte, _ Document, _ *identity.Identity) ([]byte, error) {
	if c.beforeUpdate != nil {
		c.beforeUpdate()
	}
	return []byte(c.data), nil
}

func TestFileStoreCreateAndReplace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sops.json")
	original := NewFileStore(testCodec{data: "ciphertext A"})
	updated := NewFileStore(testCodec{data: "ciphertext B"})
	created, err := original.Create(path, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "ciphertext A")
	if _, err := updated.Create(path, nil, nil); !errors.Is(err, os.ErrExist) {
		t.Fatalf("Create over an existing file: got %v, want os.ErrExist", err)
	}
	assertFile(t, path, "ciphertext A")

	doc, before, err := original.Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc) != 1 || doc[0].Value != "dummy value" {
		t.Fatal("Open did not return the decoded document")
	}
	after, err := updated.Save(before, doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before.info, after.info) {
		t.Fatal("Save updated the old inode rather than replacing it")
	}
	assertFile(t, path, "ciphertext B")
	if _, err := original.Save(created, doc, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save with an old revision: got %v, want ErrConflict", err)
	}
	if _, err := original.Save(after, doc, nil); err != nil {
		t.Fatalf("Save with the just-returned revision: %v", err)
	}
	assertFile(t, path, "ciphertext A")
	assertNoTemps(t, path)
}

func TestFileStoreDetectsExternalChangeDuringSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sops.json")
	store := NewFileStore(testCodec{
		data: "old ciphertext",
		beforeUpdate: func() {
			// Keep length, pathname, inode, mode and mtime the same. Only the
			// bytes change, and the change occurs after the first check.
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("new ciphertext"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
		},
	})
	before, err := store.Create(path, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(before, nil, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save over an external edit: got %v, want ErrConflict", err)
	}
	assertFile(t, path, "new ciphertext")
	assertNoTemps(t, path)
}

func TestFileStoreRejectsSymlinksAndSpecialFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sops.json")
	referent := filepath.Join(dir, "other.json")
	store := NewFileStore(testCodec{data: "ciphertext"})
	before, err := store.Create(path, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, referent); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(before, nil, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save over a deleted file: got %v, want ErrConflict", err)
	}
	if err := os.Symlink(referent, path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Open(path, nil); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("Open with a symlink: got %v, want ErrNotRegular", err)
	}
	if _, err := store.Save(before, nil, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save over a symlink: got %v, want ErrConflict", err)
	}
	if _, err := store.Create(path, nil, nil); !errors.Is(err, os.ErrExist) {
		t.Fatalf("Create over a symlink: got %v, want os.ErrExist", err)
	}
	assertFile(t, referent, "ciphertext")

	fifo := filepath.Join(dir, "pipe")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Open(fifo, nil); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("Open with a FIFO: got %v, want ErrNotRegular", err)
	}
	assertNoTemps(t, path)
}

func TestFileStoreSerializesWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sops.json")
	store := NewFileStore(testCodec{data: "ciphertext"})
	rev, err := store.Create(path, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	writer := NewFileStore(testCodec{
		data: "next ciphertext",
		beforeUpdate: func() {
			if _, err := store.Save(rev, nil, nil); !errors.Is(err, ErrBusy) {
				t.Fatalf("Overlapping save: got %v, want ErrBusy", err)
			}
		},
	})
	if _, err := writer.Save(rev, nil, nil); err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "next ciphertext")
	assertNoTemps(t, path)
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != 0o600 {
		t.Fatalf("file mode is %v, want regular and 0600", info.Mode())
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Fatalf("file contents differ, read error: %v", err)
	}
}

func assertNoTemps(t *testing.T, path string) {
	t.Helper()
	entries, err := filepath.Glob(filepath.Join(filepath.Dir(path), tempPrefix+"*"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary files remain: %v (%v)", entries, err)
	}
}
