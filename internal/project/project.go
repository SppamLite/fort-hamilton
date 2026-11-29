// Package project discovers local project files and reports Compose availability.
package project

import (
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

// Discover inspects dir (the current directory if empty). Relative overrides
// are resolved against that directory. It does not run Podman or read files.
func Discover(dir, encryptedOverride, composeOverride string) (Project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, fmt.Errorf("resolve project directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return Project{}, fmt.Errorf("inspect project directory: %w", err)
	}
	if !info.IsDir() {
		return Project{}, fmt.Errorf("project path %q is not a directory", dir)
	}

	if encryptedOverride == "" {
		encryptedOverride = "sops.json"
	}
	p := Project{
		Dir:       dir,
		Encrypted: inspectFile(resolve(dir, encryptedOverride), false),
		Compose:   discoverCompose(dir, composeOverride),
	}
	if path, err := exec.LookPath("podman"); err == nil && filepath.IsAbs(path) {
		p.Podman = path
	}
	return p, nil
}

func discoverCompose(dir, override string) File {
	if override != "" {
		return inspectFile(resolve(dir, override), true)
	}
	// A higher-priority unusable entry is reported rather than hidden by a fallback.
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
		if f := inspectFile(filepath.Join(dir, name), true); f.Status != FileMissing {
			return f
		}
	}
	return File{Path: filepath.Join(dir, "compose.yaml"), Status: FileMissing}
}

func resolve(dir, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dir, path)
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
