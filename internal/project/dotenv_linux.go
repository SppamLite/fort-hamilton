package project

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

var errDotenvChanged = errors.New("the dotenv file changed or is unavailable. Fort wrote no files. Start the import again to review the current file")

// DotenvRevision binds the review to the selected file and its exact input bytes.
type DotenvRevision struct {
	info   os.FileInfo
	digest [sha256.Size]byte
}

func openDotenv(dir, name string) (*os.File, os.FileInfo, error) {
	if !isDotenvName(name) {
		return nil, nil, errors.New("select an eligible dotenv file in the project directory")
	}
	// O_NONBLOCK makes open safe if the selected path was replaced by a FIFO.
	fd, err := unix.Open(filepath.Join(dir, name), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, errors.New("could not open the selected dotenv file")
	}
	file := os.NewFile(uintptr(fd), "dotenv file")
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, errors.New("the selected dotenv file must be regular")
	}
	return file, stat, nil
}

// ReadDotenv hashes the same bounded stream the parser reads, including comments.
func ReadDotenv(dir, name string) (secrets.Document, DotenvRevision, error) {
	file, info, err := openDotenv(dir, name)
	if err != nil {
		return nil, DotenvRevision{}, err
	}
	defer func() { _ = file.Close() }()
	h := sha256.New()
	rows, err := secrets.ParseDotenv(io.TeeReader(file, h))
	if err != nil {
		return nil, DotenvRevision{}, err
	}
	rev := DotenvRevision{info: info}
	copy(rev.digest[:], h.Sum(nil))
	if !rev.matchesPath(dir, name) {
		clear(rows)
		return nil, DotenvRevision{}, errDotenvChanged
	}
	return rows, rev, nil
}

func (r DotenvRevision) matchesPath(dir, name string) bool {
	info, err := os.Lstat(filepath.Join(dir, name))
	return err == nil && os.SameFile(r.info, info) && r.info.Size() == info.Size() && r.info.ModTime().Equal(info.ModTime())
}

// Check rejects a replaced file even when the replacement has identical bytes.
func (r DotenvRevision) Check(dir, name string) error {
	file, info, err := openDotenv(dir, name)
	if err != nil {
		return errDotenvChanged
	}
	defer func() { _ = file.Close() }()
	if r.info == nil || !os.SameFile(r.info, info) || r.info.Size() != info.Size() {
		return errDotenvChanged
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, r.info.Size()+1))
	if err != nil || n != r.info.Size() || [sha256.Size]byte(h.Sum(nil)) != r.digest || !r.matchesPath(dir, name) {
		return errDotenvChanged
	}
	return nil
}
