package identity

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"golang.org/x/sys/unix"
)

const maxRecoverySize = 64 << 10

// WriteRecovery explicitly exports the private identity to a new, plaintext
// 0600 file. An existing destination, including a symlink, is never overwritten.
// Use a trusted directory. If the directory sync fails, the file is left in place.
func (i *Identity) WriteRecovery(path string) error {
	if i == nil || i.key == nil {
		return errors.New("an age identity is required to write a recovery file")
	}
	parent, name := filepath.Split(path)
	if name == "" {
		return errors.New("a recovery file path is required")
	}
	if parent == "" {
		parent = "."
	}
	dir, err := unix.Open(parent, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return errors.New("could not open the recovery file directory")
	}
	defer func() { _ = unix.Close(dir) }() // Directory durability is checked by Fsync below.

	fd, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return fmt.Errorf("recovery destination: %w", os.ErrExist)
	}
	if err != nil {
		return errors.New("could not create the recovery file")
	}
	file := os.NewFile(uintptr(fd), "recovery file")
	synced := false
	defer func() {
		if !synced {
			removePartialRecovery(dir, name, fd)
			_ = file.Close()
		}
	}()

	// Chmod restores bits masked by umask. Verify the mode before any secret
	// is written, in case the filesystem does not honor Unix permissions.
	if err := unix.Fchmod(fd, 0o600); err != nil {
		return errors.New("could not set recovery file permissions to 0600")
	}
	if info, err := file.Stat(); err != nil || info.Mode() != 0o600 {
		return errors.New("could not verify recovery file permissions are 0600")
	}
	if _, err := file.WriteString(i.key.String() + "\n"); err != nil {
		return errors.New("could not write the recovery file")
	}
	if err := file.Sync(); err != nil {
		return errors.New("could not sync the recovery file")
	}
	synced = true
	if err := file.Close(); err != nil {
		return errors.New("could not close the synced recovery file; it was left in place")
	}
	if err := unix.Fsync(dir); err != nil {
		return errors.New("recovery file was written, but its directory could not be synced")
	}
	return nil
}

func removePartialRecovery(dir int, name string, fd int) {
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

// ReadRecovery loads one native age X25519 private identity from a regular
// file of at most 64 KiB. It accepts age-keygen comments and blank lines, but
// does not follow a final symlink.
func ReadRecovery(path string) (*Identity, error) {
	if path == "" || strings.HasSuffix(path, "/") {
		return nil, errors.New("a recovery file path is required")
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ELOOP) {
		return nil, errors.New("recovery file must not be a symlink")
	}
	if err != nil {
		return nil, errors.New("could not open the recovery file")
	}
	file := os.NewFile(uintptr(fd), "recovery file")
	defer func() { _ = file.Close() }() // Read-only descriptor; no pending writes to flush.

	info, err := file.Stat()
	if err != nil {
		return nil, errors.New("could not inspect the recovery file")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("recovery file must be a regular file")
	}
	tooLarge := errors.New("recovery file exceeds the 64 KiB limit")
	if info.Size() > maxRecoverySize {
		return nil, tooLarge
	}
	data, err := io.ReadAll(io.LimitReader(file, maxRecoverySize+1))
	defer clear(data)
	if err != nil {
		return nil, errors.New("could not read the recovery file")
	}
	if len(data) > maxRecoverySize {
		return nil, tooLarge
	}

	invalid := errors.New("recovery file must contain exactly one native age X25519 private identity")
	var keyLine []byte
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		if keyLine != nil {
			return nil, invalid
		}
		keyLine = line
	}
	if keyLine == nil {
		return nil, invalid
	}
	key, err := age.ParseX25519Identity(string(keyLine))
	if err != nil {
		return nil, invalid
	}
	return &Identity{key: key}, nil
}
