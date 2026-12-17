// Package project discovers local project files and manages local Podman operations.
package project

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

// FileStatus describes the path on disk, not the file's contents.
type FileStatus uint8

const (
	FileMissing FileStatus = iota
	FileRegular
	FileUnusable
)

const DefaultEncryptedName = ".fort.json"

// File is a candidate project file with an absolute path.
type File struct {
	Path   string
	Status FileStatus
}

// Project is the local state needed by the project home screen.
type Project struct {
	Dir       string
	Encrypted File
	Compose   File
	Podman    string // Absolute executable path, or empty if not found.
}

// Discover looks for compose.yaml and .fort.json in dir (the current
// directory if empty). It does not run Podman or read file contents.
func Discover(dir string) (Project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, fmt.Errorf("resolve project directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return Project{}, fmt.Errorf("inspect project directory: %w", err)
	}
	if !info.IsDir() {
		return Project{}, errors.New("project path is not a directory")
	}
	p := Project{
		Dir:       dir,
		Encrypted: inspectFile(filepath.Join(dir, DefaultEncryptedName), false),
		Compose:   inspectFile(filepath.Join(dir, "compose.yaml"), true),
	}
	if path, err := exec.LookPath("podman"); err == nil && filepath.IsAbs(path) {
		p.Podman = path
	}
	return p, nil
}

func resolveComposeScope(path string) (resolved, scope string, err error) {
	resolved, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", errors.New("could not resolve the Compose path")
	}
	hash := sha256.Sum256([]byte(resolved))
	return resolved, "fort-" + fmt.Sprintf("%x", hash[:16]), nil
}

func inspectFile(path string, followSymlink bool) File {
	// The encrypted store rejects a symlink at the final path component.
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return File{Path: path, Status: FileMissing}
	}
	if err == nil && followSymlink && info.Mode()&os.ModeSymlink != 0 {
		info, err = os.Stat(path)
	}
	if err == nil && info.Mode().IsRegular() {
		return File{Path: path, Status: FileRegular}
	}
	return File{Path: path, Status: FileUnusable}
}
