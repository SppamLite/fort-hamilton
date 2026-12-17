package identity

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

var validName = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,128}$`)

// ValidateName checks a key name before display or use as a filename stem.
func ValidateName(name string) error {
	if len(name) <= 128 && strings.Contains(strings.ToUpper(name), "AGE-SECRET-KEY-") {
		return errors.New("use a key name, not a private key")
	}
	if name == "." || name == ".." {
		return errors.New("a key name cannot be just one or two periods")
	}
	if !validName.MatchString(name) {
		return errors.New("use 1–128 letters (A–Z, a–z), digits, hyphens, underscores or periods for the key name")
	}
	return nil
}

// DefaultName suggests the project directory's basename without rewriting it.
func DefaultName(projectDir string) string {
	if projectDir == "" {
		return ""
	}
	project, err := filepath.Abs(projectDir)
	if err != nil {
		return ""
	}
	name := filepath.Base(project)
	if ValidateName(name) != nil {
		return ""
	}
	return name
}
