package identity

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

func privateParent(path string, create bool) (int, string, error) {
	if !validFilePath(path) {
		return -1, "", errPath
	}
	parent, leaf := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	dir, err := walkDirectory(parent, create)
	return dir, leaf, err
}

// WritePrivate explicitly exports a key to a new 0600 file. Pass the resolved
// destination in a trusted directory. Never replace an existing file or link.
func (k *PrivateKey) WritePrivate(path, name string) error {
	if k == nil || k.key == nil {
		return errors.New("a private key is required")
	}
	if err := ValidateName(name); err != nil {
		return err
	}
	dir, leaf, err := privateParent(path, true)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dir) }()
	fd, err := unix.Openat(dir, leaf, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return fmt.Errorf("private key destination: %w", os.ErrExist)
	}
	if err != nil {
		return errors.New("could not create the private key file")
	}
	file := os.NewFile(uintptr(fd), "private key file")
	synced := false
	defer func() {
		if !synced {
			removePartial(dir, leaf, fd)
			_ = file.Close()
		}
	}()

	// Restore owner bits masked by umask, then verify before writing secrets.
	if err := file.Chmod(0o600); err != nil {
		return errors.New("could not set private key file permissions to 0600")
	}
	if info, err := file.Stat(); err != nil || info.Mode() != 0o600 {
		return errors.New("could not verify private key file permissions are 0600")
	}
	header := "# key name: " + name + "\n# created: " + time.Now().UTC().Format(time.RFC3339) + "\n# public key: " + k.PublicKey() + "\n"
	if _, err := file.WriteString(header); err != nil {
		return errors.New("could not write private key comments")
	}
	secret := append([]byte(k.ExportPrivate()), '\n')
	_, err = file.Write(secret)
	clear(secret)
	if err != nil {
		return errors.New("could not write the private key file")
	}
	if err := file.Sync(); err != nil {
		return errors.New("could not sync the private key file")
	}
	synced = true
	if err := file.Close(); err != nil {
		return errors.New("could not close the saved private key file; it was left in place")
	}
	if err := unix.Fsync(dir); err != nil {
		return errors.New("private key was written, but its directory could not be synced")
	}
	return nil
}

func removePartial(dir int, name string, fd int) {
	// Keep the descriptor open and skip cleanup if the name now refers to a
	// different inode. Linux does not provide an atomic compare-and-unlink.
	var created, current unix.Stat_t
	if unix.Fstat(fd, &created) == nil && unix.Fstatat(dir, name, &current, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		created.Dev == current.Dev && created.Ino == current.Ino {
		if unix.Unlinkat(dir, name, 0) == nil {
			_ = unix.Fsync(dir)
		}
	}
}

// ReadPrivate reads one private key from an owner-only regular file, never
// following symlinks. Filenames and comments do not identify or verify keys.
func ReadPrivate(path string) (*PrivateKey, error) {
	dir, leaf, err := privateParent(path, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dir) }()
	fd, err := unix.Openat(dir, leaf, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ELOOP) {
		return nil, errors.New("private key file must not be a link")
	}
	if errors.Is(err, unix.ENOENT) {
		return nil, fmt.Errorf("private key: %w", os.ErrNotExist)
	}
	if err != nil {
		return nil, errors.New("could not open the private key file")
	}
	file := os.NewFile(uintptr(fd), "private key file")
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("private key file must be a regular file")
	}
	if info.Mode() != 0o600 && info.Mode() != 0o400 {
		return nil, errors.New("set private key file permissions to 0600 or 0400")
	}
	if info.Size() > maxPrivateSize {
		return nil, errTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPrivateSize+1))
	defer clear(data)
	if err != nil {
		return nil, errors.New("could not read the private key file")
	}
	return parsePrivateFile(string(data))
}
