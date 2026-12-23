package identity

import (
	"errors"
	"fmt"

	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// WritePrivate explicitly exports a key to a new 0600 file. Pass the resolved
// destination in a trusted directory. Never replace an existing file or link.
func (k *PrivateKey) WritePrivate(path, name string) error {
	if k == nil || k.key == nil {
		return errors.New("a private key is required")
	}
	if err := ValidateName(name); err != nil {
		return err
	}
	if !validFilePath(path) {
		return errPath
	}
	parent, leaf := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	dir, err := walkDirectory(parent, true)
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
