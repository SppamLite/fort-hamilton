package secrets

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

const (
	maxCiphertextSize = 16 << 20
	tempPrefix        = ".fort-tmp-"
)

var (
	ErrConflict   = errors.New("encrypted file changed; reopen it before saving")
	ErrBusy       = errors.New("another save is in progress in the project directory; retry")
	ErrNotRegular = errors.New("encrypted path must be a regular file, not a symlink")
	ErrTooLarge   = errors.New("encrypted file exceeds the 16 MiB limit")
)

// Codec authenticates and encrypts documents in memory. Only its encrypted
// output is passed to the filesystem layer.
type Codec interface {
	Encrypt(Document, []string) ([]byte, error)
	Decrypt([]byte, *identity.Identity) (Document, error)
	Reencrypt([]byte, Document, *identity.Identity) ([]byte, error)
}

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

type FileStore struct{ codec Codec }

func NewFileStore(codec Codec) FileStore { return FileStore{codec: codec} }

// Create installs a new file without overwriting any existing directory entry.
func (s FileStore) Create(path string, doc Document, recipients []string) (Revision, error) {
	t, err := openTarget(path)
	if err != nil {
		return Revision{}, err
	}
	defer t.close()
	data, err := s.codec.Encrypt(doc, recipients)
	if err != nil {
		return Revision{}, err
	}
	if err := t.lock(); err != nil {
		return Revision{}, err
	}
	return t.install(data, nil)
}

// Open returns an authenticated document and its opaque change token.
func (s FileStore) Open(path string, id *identity.Identity) (Document, Revision, error) {
	t, err := openTarget(path)
	if err != nil {
		return nil, Revision{}, err
	}
	defer t.close()
	data, rev, err := t.read()
	if err != nil {
		return nil, Revision{}, err
	}
	doc, err := s.codec.Decrypt(data, id)
	if err != nil {
		return nil, Revision{}, err
	}
	return doc, rev, nil
}

// Save replaces the file only if it still matches the opened revision.
func (s FileStore) Save(before Revision, doc Document, id *identity.Identity) (Revision, error) {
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
	data, err := s.codec.Reencrypt(current, doc, id)
	if err != nil {
		return Revision{}, err
	}
	return t.install(data, &before)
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
	abs, err := filepath.Abs(path)
	if err != nil {
		return target{}, err
	}
	dir, name := filepath.Split(abs)
	if name == "" {
		return target{}, ErrNotRegular
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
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
	if !sameFileState(before.info, latest.info) || before.digest != latest.digest {
		return nil, ErrConflict
	}
	return data, nil
}

func sameFileState(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.Mode() == b.Mode() && a.ModTime().Equal(b.ModTime())
}

func (t target) install(data []byte, before *Revision) (Revision, error) {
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
	info, err := writeTemp(os.NewFile(uintptr(fd), temp), data)
	if err != nil {
		return Revision{}, fmt.Errorf("prepare encrypted temporary file: %w", err)
	}

	if before == nil {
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
	if err := t.dir.Sync(); err != nil {
		return rev, &DurabilityError{Err: err}
	}
	return rev, nil
}

func writeTemp(file *os.File, data []byte) (_ os.FileInfo, err error) {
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
	if _, err := file.Write(data); err != nil {
		return nil, err
	}
	if err := file.Sync(); err != nil {
		return nil, err
	}
	return file.Stat()
}
