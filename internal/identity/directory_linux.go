package identity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const dirFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// OpenDirectory opens an existing directory without following any symlinks.
// The caller owns the returned descriptor and must close it with unix.Close.
func OpenDirectory(path string) (int, error) {
	return walkDirectory(path, false)
}

// Walk the original components, not filepath.Clean(path): cleaning could
// silently erase a symlink followed by "..". Pin each parent through openat.
func walkDirectory(path string, create bool) (int, error) {
	if path == "" {
		return -1, errors.New("a directory path is required")
	}
	start := "."
	if filepath.IsAbs(path) {
		start = "/"
	}
	dir, err := unix.Open(start, dirFlags, 0)
	if err != nil {
		return -1, errors.New("could not open the starting directory")
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." {
			continue
		}
		next, err := unix.Openat(dir, part, dirFlags, 0)
		if create && errors.Is(err, unix.ENOENT) {
			next, err = createDirectory(dir, part)
		}
		_ = unix.Close(dir)
		if err != nil {
			switch {
			case errors.Is(err, unix.ENOENT):
				return -1, os.ErrNotExist
			case errors.Is(err, unix.ENOTDIR), errors.Is(err, unix.ELOOP):
				return -1, errors.New("directory path contains a link or a non-directory")
			default:
				return -1, errors.New("could not open or prepare the directory")
			}
		}
		dir = next
	}
	return dir, nil
}

func createDirectory(parent int, name string) (int, error) {
	if err := unix.Mkdirat(parent, name, 0o700); err != nil {
		if errors.Is(err, unix.EEXIST) {
			return unix.Openat(parent, name, dirFlags, 0)
		}
		return -1, err
	}

	// A restrictive umask can remove even owner access. O_PATH pins the
	// directory for permission repair without chmod through a mutable name.
	pin, err := unix.Openat(parent, name, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	defer func() { _ = unix.Close(pin) }()
	var stat unix.Stat_t
	if err := unix.Fstat(pin, &stat); err != nil || int(stat.Uid) != os.Geteuid() || stat.Mode&0o077 != 0 {
		return -1, unix.EPERM
	}
	if stat.Mode&0o7777 != 0o700 {
		if err := unix.Fchmodat(pin, "", 0o700, unix.AT_EMPTY_PATH); err != nil {
			return -1, err
		}
		if err := unix.Fstat(pin, &stat); err != nil || stat.Mode&0o7777 != 0o700 {
			return -1, unix.EPERM
		}
	}
	dir, err := unix.Openat(pin, ".", dirFlags, 0)
	if err != nil {
		return -1, err
	}
	// Persist both the new inode and its entry before descending further.
	if err := unix.Fsync(dir); err != nil {
		_ = unix.Close(dir)
		return -1, err
	}
	if err := unix.Fsync(parent); err != nil {
		_ = unix.Close(dir)
		return -1, err
	}
	return dir, nil
}
