package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type LingerStatus uint8

const (
	LingerUnchecked LingerStatus = iota
	LingerUnavailable
	LingerUnknown
	LingerDisabled
	LingerEnabled
)

// ProbeLinger reads the current account's setting without requesting authorization.
func ProbeLinger(ctx context.Context) LingerStatus {
	path, err := exec.LookPath("loginctl")
	if err != nil || !filepath.IsAbs(path) {
		return LingerUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "show-user", strconv.Itoa(os.Getuid()), "--property=Linger", "--value") //nolint:gosec // G204: absolute path and fixed arguments with the current UID.
	cmd.Dir = "/"
	cmd.Env = []string{"LC_ALL=C"}
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return LingerUnknown
	}
	switch strings.TrimSpace(string(out)) {
	case "yes":
		return LingerEnabled
	case "no":
		return LingerDisabled
	default:
		return LingerUnknown
	}
}
