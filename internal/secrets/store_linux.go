package secrets

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

const (
	EncryptedSuffix = ".fort.json"
	tempPrefix      = ".fort-tmp-"
)

var (
	ErrConflict   = errors.New("encrypted file changed; reopen it before saving")
	ErrBusy       = errors.New("another save is in progress in the project directory; retry")
	ErrNotRegular = errors.New("encrypted path must be a regular file, not a symlink")
)

// Revision identifies the file and ciphertext observed by Create, Open, or
// Save. It contains no plaintext or private key. The zero value cannot be saved.
type Revision struct {
	path   string
	info   os.FileInfo
	digest [sha256.Size]byte
}

// DurabilityError means the new file is visible and the returned revision is
// usable, but the project directory could not be flushed to disk.
type DurabilityError struct{ Err error }

func (e *DurabilityError) Error() string {
	return "encrypted file installed, but directory sync failed: " + e.Err.Error()
}
func (e *DurabilityError) Unwrap() error { return e.Err }

type FileStore struct {
	// Tests can fail the file or directory flush without changing other stores.
	syncFile func(*os.File) error
}

func (s FileStore) sync(f *os.File) error {
	if s.syncFile != nil {
		return s.syncFile(f)
	}
	return f.Sync()
}

// Inspect returns validated but unauthenticated hints for the unlock prompt.
func (FileStore) Inspect(path string) (identity.KeyInfo, Revision, error) {
	t, err := openTarget(path)
	if err != nil {
		return identity.KeyInfo{}, Revision{}, err
	}
	defer t.close()
	data, rev, err := t.read()
	if err != nil {
		return identity.KeyInfo{}, Revision{}, err
	}
	e, err := parse(data)
	if err != nil {
		return identity.KeyInfo{}, Revision{}, err
	}
	return identity.KeyInfo{Name: e.Encryption.Name, PublicKey: e.Encryption.PublicKey}, rev, nil
}

// Matches compares a reviewed file with the revision authenticated at unlock.
func (r Revision) Matches(other Revision) bool {
	return r.info != nil && other.info != nil && r.path == other.path && sameFileState(r.info, other.info) && r.digest == other.digest
}

// Check rereads the reviewed ciphertext. The caller holds the directory lock.
func (r Revision) Check() error {
	t, err := openTarget(r.path)
	if err != nil {
		return err
	}
	defer t.close()
	_, err = t.readMatching(r)
	return err
}

// Create installs the directory's first encrypted document without overwriting any entry.
func (s FileStore) Create(path string, doc Document, name string, key *identity.PrivateKey) (Revision, error) {
	t, err := openTarget(path)
	if err != nil {
		return Revision{}, err
	}
	defer t.close()
	data, err := sealNew(doc, name, key)
	if err != nil {
		return Revision{}, err
	}
	if err := verify(data, key, name, doc); err != nil {
		return Revision{}, err
	}
	if err := t.lock(); err != nil {
		return Revision{}, err
	}
	return s.install(t, data, nil)
}

// Open returns an authenticated document and its opaque change token.
func (FileStore) Open(path string, key *identity.PrivateKey) (Document, Revision, error) {
	t, err := openTarget(path)
	if err != nil {
		return nil, Revision{}, err
	}
	defer t.close()
	data, rev, err := t.read()
	if err != nil {
		return nil, Revision{}, err
	}
	o, err := unlock(data, key)
	if err != nil {
		return nil, Revision{}, err
	}
	doc := o.rows
	o.rows = nil
	o.clear()
	return doc, rev, nil
}

// Save replaces the file only if it still matches the opened revision.
func (s FileStore) Save(before Revision, doc Document, key *identity.PrivateKey) (Revision, error) {
	return s.replace(before, key, func(o *opened) ([]byte, error) {
		return o.updated(doc, o.file.Encryption.Name, key)
	})
}

func (s FileStore) Rename(before Revision, key *identity.PrivateKey, name string) error {
	_, err := s.replace(before, key, func(o *opened) ([]byte, error) { return o.updated(o.rows, name, key) })
	return err
}

func (s FileStore) Rotate(before Revision, oldKey, newKey *identity.PrivateKey, name string, saveKey func() error) error {
	_, err := s.replace(before, oldKey, func(o *opened) ([]byte, error) {
		data, err := sealNew(o.rows, name, newKey)
		if err != nil {
			return nil, err
		}
		if err := verify(data, newKey, name, o.rows); err != nil {
			return nil, err
		}
		// Export only after authenticating the approved revision under the directory lock.
		if saveKey != nil {
			if err := before.Check(); err != nil {
				return nil, err
			}
			if err := saveKey(); err != nil {
				return nil, err
			}
		}
		return data, nil
	})
	return err
}

func (o *opened) updated(rows Document, name string, key *identity.PrivateKey) ([]byte, error) {
	data, err := o.seal(rows, name)
	if err != nil || data == nil {
		return nil, err
	}
	return data, verify(data, key, name, rows)
}

func (s FileStore) replace(before Revision, key *identity.PrivateKey, update func(*opened) ([]byte, error)) (Revision, error) {
	if before.info == nil {
		return Revision{}, errors.New("an opened revision is required to save")
	}
	t, err := openTarget(before.path)
	if errors.Is(err, os.ErrNotExist) {
		return Revision{}, ErrConflict
	}
	if err != nil {
		return Revision{}, err
	}
	defer t.close()
	if err := t.lock(); err != nil {
		return Revision{}, err
	}
	current, err := t.readMatching(before)
	if err != nil {
		return Revision{}, err
	}
	o, err := unlock(current, key)
	if err != nil {
		return Revision{}, err
	}
	defer o.clear()
	data, err := update(o)
	if err != nil {
		return Revision{}, err
	}
	if data == nil {
		// A previous rename may still need a directory sync. The revision
		// was checked under the lock, so retry without rewriting ciphertext.
		return s.syncDirectory(t, before)
	}
	return s.install(t, data, &before)
}

// Keep operations relative to one open directory so a concurrent directory
// rename cannot redirect any individual filesystem operation.
type target struct {
	path, name string
	dir        *os.File
}

func openTarget(path string) (target, error) {
	if path == "" {
		return target{}, errors.New("an encrypted file path is required")
	}
	if filepath.Clean(path) != path {
		return target{}, errors.New("use a clean encrypted file path without redundant components")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return target{}, err
	}
	dir, name := filepath.Split(abs)
	if name == "" {
		return target{}, ErrNotRegular
	}
	fd, err := identity.OpenDirectory(dir)
	if err != nil {
		return target{}, fmt.Errorf("open encrypted file directory: %w", err)
	}
	return target{path: abs, name: name, dir: os.NewFile(uintptr(fd), dir)}, nil
}

func (t target) fd() int { return int(t.dir.Fd()) }

func (t target) close() {
	// Close releases the directory descriptor and its advisory lock. install
	// reports any directory sync error before this cleanup.
	_ = t.dir.Close()
}

func (t target) lock() error {
	err := unix.Flock(t.fd(), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrBusy
	}
	if err != nil {
		return fmt.Errorf("lock encrypted file directory: %w", err)
	}
	return nil
}

func (t target) read() ([]byte, Revision, error) {
	fd, err := unix.Openat(t.fd(), t.name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if errors.Is(err, unix.ELOOP) {
		return nil, Revision{}, ErrNotRegular
	}
	if err != nil {
		return nil, Revision{}, fmt.Errorf("open encrypted file: %w", err)
	}
	file := os.NewFile(uintptr(fd), t.path)
	defer func() { _ = file.Close() }() // Read-only descriptor; no pending writes to flush.
	before, err := file.Stat()
	if err != nil {
		return nil, Revision{}, err
	}
	if !before.Mode().IsRegular() {
		return nil, Revision{}, ErrNotRegular
	}
	if before.Size() > maxCiphertextSize {
		return nil, Revision{}, ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(file, maxCiphertextSize+1))
	if err != nil {
		return nil, Revision{}, err
	}
	if len(data) > maxCiphertextSize {
		return nil, Revision{}, ErrTooLarge
	}
	after, err := file.Stat()
	if err != nil {
		return nil, Revision{}, err
	}
	if !sameFileState(before, after) || int64(len(data)) != after.Size() {
		return nil, Revision{}, ErrConflict
	}
	return data, Revision{path: t.path, info: after, digest: sha256.Sum256(data)}, nil
}

func (t target) readMatching(before Revision) ([]byte, error) {
	data, latest, err := t.read()
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrNotRegular) || errors.Is(err, ErrTooLarge) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if !before.Matches(latest) {
		return nil, ErrConflict
	}
	return data, nil
}

func sameFileState(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.Mode() == b.Mode() && a.ModTime().Equal(b.ModTime())
}

// A directory opened before locking can return a stale listing on OverlayFS.
// Open a fresh stream relative to the locked directory, not its possibly moved path.
func (t target) checkFirstDocument(temp string) error {
	fd, err := unix.Openat(t.fd(), ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("reopen encrypted file directory: %w", err)
	}
	dir := os.NewFile(uintptr(fd), t.dir.Name())
	defer func() { _ = dir.Close() }()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return fmt.Errorf("inspect encrypted file directory: %w", err)
	}
	foundTemp := false
	for _, name := range names {
		if strings.HasSuffix(name, EncryptedSuffix) {
			return fmt.Errorf("encrypted document already exists in the project directory: %w", os.ErrExist)
		}
		if name == temp {
			foundTemp = true
		}
	}
	if !foundTemp {
		return errors.New("project directory listing does not include the encrypted temporary file")
	}
	return nil
}

func (s FileStore) install(t target, data []byte, before *Revision) (Revision, error) {
	if len(data) > maxCiphertextSize {
		return Revision{}, ErrTooLarge
	}
	temp := tempPrefix + rand.Text()
	fd, err := unix.Openat(t.fd(), temp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return Revision{}, fmt.Errorf("create encrypted temporary file: %w", err)
	}
	installed := false
	defer func() {
		if !installed {
			_ = unix.Unlinkat(t.fd(), temp, 0)
		}
	}()
	info, err := s.writeTemp(os.NewFile(uintptr(fd), temp), data)
	if err != nil {
		return Revision{}, fmt.Errorf("prepare encrypted temporary file: %w", err)
	}

	if before == nil {
		if err := t.checkFirstDocument(temp); err != nil {
			return Revision{}, err
		}
		err = unix.Renameat2(t.fd(), temp, t.fd(), t.name, unix.RENAME_NOREPLACE)
	} else {
		// Check again after the write and flush. The advisory lock serializes
		// Fort writers; external writers can still race this final rename.
		if _, err := t.readMatching(*before); err != nil {
			return Revision{}, err
		}
		err = unix.Renameat(t.fd(), temp, t.fd(), t.name)
	}
	if err != nil {
		return Revision{}, fmt.Errorf("install encrypted file: %w", err)
	}
	installed = true
	rev := Revision{path: t.path, info: info, digest: sha256.Sum256(data)}
	return s.syncDirectory(t, rev)
}

func (s FileStore) syncDirectory(t target, rev Revision) (Revision, error) {
	if err := s.sync(t.dir); err != nil {
		return rev, &DurabilityError{Err: err}
	}
	return rev, nil
}

func (s FileStore) writeTemp(file *os.File, data []byte) (_ os.FileInfo, err error) {
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	// Openat restricts the initial mode; set it explicitly in case umask
	// removed the owner's own read or write access.
	if err := file.Chmod(0o600); err != nil {
		return nil, err
	}
	if info, err := file.Stat(); err != nil || info.Mode() != 0o600 {
		return nil, errors.New("could not verify encrypted file permissions")
	}
	if _, err := file.Write(data); err != nil {
		return nil, err
	}
	if err := s.sync(file); err != nil {
		return nil, err
	}
	return file.Stat()
}
