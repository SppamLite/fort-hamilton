package identity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// DefaultPath suggests an absolute XDG destination for a user-selected name.
// It does not create anything or look up a key by document metadata.
func DefaultPath(projectDir, name string) string {
	if ValidateName(name) != nil {
		return ""
	}
	config, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(config) {
		return ""
	}
	path, err := ResolvePath(projectDir, config+"/fort/keys/"+name+".private")
	if err != nil {
		return ""
	}
	return path
}

var errPath = errors.New("choose a valid private key file path")

// ResolvePath previews a private key destination outside the project. Relative
// paths start at projectDir. Only the current user's ~/ prefix is expanded.
// WritePrivate independently enforces no-follow and exclusive creation.
func ResolvePath(projectDir, input string) (string, error) {
	if !safePath(projectDir) || !validFilePath(input) {
		return "", errPath
	}
	project, err := filepath.Abs(projectDir)
	if err != nil {
		return "", errPath
	}
	if dir, err := OpenDirectory(project); err == nil {
		_ = unix.Close(dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	switch {
	case strings.HasPrefix(input, "~/"):
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) || !safePath(home) {
			return "", errors.New("could not find a safe home directory")
		}
		input = filepath.Join(home, input[2:])
	case strings.HasPrefix(input, "~"):
		return "", errPath
	case !filepath.IsAbs(input):
		input = filepath.Join(project, input)
	}
	path := filepath.Clean(input)
	if !validFilePath(path) {
		return "", errPath
	}
	rel, err := filepath.Rel(project, path)
	if err != nil || filepath.IsLocal(rel) {
		return "", errors.New("choose a private key file outside the project")
	}

	parent, leaf := filepath.Split(path)
	dir, err := OpenDirectory(parent)
	if errors.Is(err, os.ErrNotExist) {
		return path, nil // Missing parents will be created only on explicit save.
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = unix.Close(dir) }()
	var stat unix.Stat_t
	err = unix.Fstatat(dir, leaf, &stat, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) || (err == nil && stat.Mode&unix.S_IFMT == unix.S_IFREG) {
		return path, nil
	}
	return "", errors.New("private key path must not be a link or a special file")
}

// KeyGitWarning checks a resolved destination without running Git. Linked
// worktrees and submodules use a .git file instead of a directory.
func KeyGitWarning(path string) string {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		switch {
		case err == nil:
			return "This private key path is inside a Git worktree. Choose a path outside the repository."
		case !errors.Is(err, os.ErrNotExist):
			return "Fort could not check whether the private key path is inside a Git worktree."
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

func validFilePath(path string) bool {
	_, leaf := filepath.Split(path)
	return leaf != "" && leaf != "." && leaf != ".." && safePath(path)
}

// Allow leading ../ for sibling destinations, but never clean away a path
// component that could be a symlink. Reject terminal controls before display.
func safePath(path string) bool {
	if strings.TrimSpace(path) == "" || len(path) >= unix.PathMax || !utf8.ValidString(path) {
		return false
	}
	for _, r := range path {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	canAscend := !filepath.IsAbs(path)
	for part := range strings.SplitSeq(path, "/") {
		switch part {
		case "", ".":
		case "..":
			if !canAscend {
				return false
			}
		default:
			if len(part) > unix.NAME_MAX {
				return false
			}
			canAscend = false
		}
	}
	return true
}
