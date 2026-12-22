package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

func testKey(tb testing.TB) *identity.PrivateKey {
	tb.Helper()
	key, err := identity.Generate()
	if err != nil {
		tb.Fatal(err)
	}
	return key
}

func TestFileStoreCreateAndReplace(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".fort.json")
	key, store := testKey(t), FileStore{}
	rows := Document{{Key: "DEMO", Value: "dummy value"}}
	created, err := store.Create(path, rows, "test", key)
	if err != nil {
		t.Fatal(err)
	}
	original := readFile(t, path)
	if strings.Contains(original, "dummy value") || strings.Contains(original, key.ExportPrivate()) {
		t.Fatal("secret on disk")
	}
	if _, err := store.Create(path, nil, "test", key); !errors.Is(err, os.ErrExist) {
		t.Fatal("overwrote file")
	}
	doc, before, err := store.Open(path, key)
	if err != nil || !slices.Equal(rows, doc) {
		t.Fatal("bad round trip")
	}
	same, err := store.Save(before, rows, key)
	if err != nil || !os.SameFile(before.info, same.info) {
		t.Fatal("no-op replaced file")
	}
	if _, err := store.Save(before, nil, testKey(t)); !errors.Is(err, ErrWrongKey) {
		t.Fatal("wrong key on save")
	}
	if _, err := store.Save(before, Document{{Key: "!"}}, key); err == nil {
		t.Fatal("invalid save")
	}
	assertFile(t, path, original)
	doc[0].Value = "changed"
	after, err := store.Save(before, doc, key)
	if err != nil || os.SameFile(before.info, after.info) {
		t.Fatal("save did not replace file")
	}
	if _, err := store.Save(created, rows, key); !errors.Is(err, ErrConflict) {
		t.Fatal("stale revision")
	}
	if err := store.Rename(after, key, "renamed"); err != nil {
		t.Fatal(err)
	}
	info, _, err := store.Inspect(path)
	if err != nil || info.Name != "renamed" || info.PublicKey != key.PublicKey() {
		t.Fatal("bad name update")
	}
	_, rev, err := store.Open(path, key)
	if err != nil {
		t.Fatal(err)
	}
	replacement := testKey(t)
	if err := store.Rotate(rev, key, replacement, "next", nil); err != nil {
		t.Fatal(err)
	}
	if got, _, err := store.Open(path, key); !errors.Is(err, ErrWrongKey) || got != nil {
		t.Fatal("old key accepted")
	}
	if got, _, err := store.Open(path, replacement); err != nil || !slices.Equal(doc, got) {
		t.Fatal("bad replacement")
	}
	assertNoTemps(t, path)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCreateRejectsOtherEncryptedEntries(t *testing.T) {
	key := testKey(t)
	for _, tc := range []struct {
		name string
		make func(string) error
	}{
		{".fort.json", func(path string) error { return os.WriteFile(path, nil, 0o600) }},
		{"other.fort.json", func(path string) error { return os.Symlink("missing", path) }},
		{"hidden.backup.fort.json", func(path string) error { return os.Mkdir(path, 0o700) }},
		{"pipe.fort.json", func(path string) error { return unix.Mkfifo(path, 0o600) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := tc.make(filepath.Join(dir, tc.name)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "new.fort.json")
			if _, err := (FileStore{}).Create(path, nil, "test", key); !errors.Is(err, os.ErrExist) {
				t.Fatalf("Create: got %v, want os.ErrExist", err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != tc.name {
				t.Fatalf("unexpected directory after refusal: %v, %v", entries, err)
			}
		})
	}
}

func TestCreateIgnoresNonCandidates(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"other.fort.json.bak", "other.FORT.JSON", "fort.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := (FileStore{}).Create(filepath.Join(dir, "new.fort.json"), nil, "test", testKey(t)); err != nil {
		t.Fatal(err)
	}
}

func TestCreateSeesCommitAfterDirectoryOpen(t *testing.T) {
	dir := t.TempDir()
	store := FileStore{}
	// Both writers can open the directory before either one acquires the lock.
	second, err := openTarget(filepath.Join(dir, "second.fort.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.close()
	if _, err := store.Create(filepath.Join(dir, "first.fort.json"), nil, "test", testKey(t)); err != nil {
		t.Fatal(err)
	}
	if err := second.lock(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.install(second, []byte("fixture"), nil); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second install: got %v, want os.ErrExist", err)
	}
	assertNoTemps(t, second.path)
}

func TestCreateRequiresVisibleTemp(t *testing.T) {
	dir := t.TempDir()
	store := FileStore{syncFile: func(f *os.File) error {
		return os.Remove(filepath.Join(dir, f.Name()))
	}}
	path := filepath.Join(dir, "new.fort.json")
	if _, err := store.Create(path, nil, "test", testKey(t)); err == nil || !strings.Contains(err.Error(), "directory listing") {
		t.Fatalf("expected an incomplete directory listing error, got %v", err)
	}
}

func TestCreateChecksLockedDirectoryBeforeInstall(t *testing.T) {
	root := t.TempDir()
	dir, moved := filepath.Join(root, "project"), filepath.Join(root, "moved")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	store := FileStore{syncFile: func(f *os.File) error {
		info, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		if info.IsDir() {
			t.Fatal("unexpected directory sync after a competing document appeared")
		}
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return os.WriteFile(filepath.Join(moved, "other.fort.json"), nil, 0o600)
	}}
	if _, err := store.Create(filepath.Join(dir, ".fort.json"), nil, "test", testKey(t)); !errors.Is(err, os.ErrExist) {
		t.Fatalf("Create: got %v, want os.ErrExist", err)
	}
}

func TestSaveFullDiskAndDirectorySyncRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".fort.json")
	key, store := testKey(t), FileStore{}
	before, err := store.Create(path, nil, "test", key)
	if err != nil {
		t.Fatal(err)
	}
	original := readFile(t, path)
	rows := Document{{Key: "DEMO", Value: "changed"}}
	var fileSyncs, dirSyncs int
	store.syncFile = func(f *os.File) error {
		info, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		if info.IsDir() {
			dirSyncs++
			if dirSyncs <= 2 {
				return unix.EIO
			}
		} else {
			fileSyncs++
			if fileSyncs == 1 {
				return unix.ENOSPC
			}
		}
		return f.Sync()
	}
	var installed *DurabilityError
	if _, err := store.Save(before, rows, key); !errors.Is(err, unix.ENOSPC) || errors.As(err, &installed) {
		t.Fatalf("full disk reported as an installed file: %v", err)
	}
	assertFile(t, path, original)
	assertNoTemps(t, path)
	rev, err := store.Save(before, rows, key)
	if !errors.As(err, &installed) || !errors.Is(err, unix.EIO) {
		t.Fatalf("missing directory sync warning: %v", err)
	}
	got, current, err := store.Open(path, key)
	if err != nil || !slices.Equal(got, rows) || !rev.Matches(current) {
		t.Fatal("installed revision was not usable after a failed sync")
	}
	if _, err := store.Save(before, rows, key); !errors.Is(err, ErrConflict) {
		t.Fatal("sync retry accepted a stale revision")
	}
	retry, err := store.Save(rev, rows, key)
	if !errors.As(err, &installed) || !rev.Matches(retry) {
		t.Fatalf("failed retry lost the installed revision: %v", err)
	}
	synced, err := store.Save(retry, rows, key)
	if err != nil || !rev.Matches(synced) || fileSyncs != 2 || dirSyncs != 3 {
		t.Fatalf("retry rewrote the file or skipped sync: files=%d dirs=%d err=%v", fileSyncs, dirSyncs, err)
	}
	assertNoTemps(t, path)
}

func TestFileStoreDetectsExternalChangeDuringSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".fort.json")
	key, store := testKey(t), FileStore{}
	before, err := store.Create(path, nil, "test", key)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(readFile(t, path), "test", "edit", 1)
	_, err = store.replace(before, key, func(o *opened) ([]byte, error) {
		if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, before.info.ModTime(), before.info.ModTime()); err != nil {
			t.Fatal(err)
		}
		return o.updated(nil, "new", key)
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatal("missed external edit")
	}
	assertFile(t, path, changed)
	assertNoTemps(t, path)
}

func TestFileStoreRejectsSymlinksAndSpecialFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".fort.json")
	referent := filepath.Join(dir, "other.json")
	store, key := FileStore{}, testKey(t)
	before, err := store.Create(path, nil, "test", key)
	if err != nil {
		t.Fatal(err)
	}
	original := readFile(t, path)
	if err := os.Rename(path, referent); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(before, nil, key); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save over a deleted file: got %v, want ErrConflict", err)
	}
	if err := os.Symlink(referent, path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Open(path, nil); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("Open with a symlink: got %v, want ErrNotRegular", err)
	}
	if _, err := store.Save(before, nil, key); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save over a symlink: got %v, want ErrConflict", err)
	}
	if _, err := store.Create(path, nil, "test", key); !errors.Is(err, os.ErrExist) {
		t.Fatalf("Create over a symlink: got %v, want os.ErrExist", err)
	}
	assertFile(t, referent, original)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	for _, unsafe := range []string{filepath.Join(alias, "other.json"), alias + "/../other.json"} {
		if _, _, err := store.Open(unsafe, key); err == nil {
			t.Fatal("followed a symlinked parent")
		}
	}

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
	path := filepath.Join(t.TempDir(), ".fort.json")
	store, key := FileStore{}, testKey(t)
	rev, err := store.Create(path, nil, "test", key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.replace(rev, key, func(o *opened) ([]byte, error) {
		if _, err := store.Save(rev, nil, key); !errors.Is(err, ErrBusy) {
			t.Fatal("missing writer lock")
		}
		return o.updated(nil, "updated", key)
	})
	if err != nil {
		t.Fatal(err)
	}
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
