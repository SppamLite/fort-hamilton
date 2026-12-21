package project

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Dotenv names are .env, .env.<nonempty suffix>, or <prefix>.env. The
// env markers are case-sensitive; template markers are not.
func isDotenvName(name string) bool {
	if filepath.Base(name) != name || strings.ContainsRune(name, '\x00') {
		return false
	}
	switch {
	case name == ".env":
		return true
	case strings.HasSuffix(name, ".env"):
		return !isDotenvTemplate(strings.TrimSuffix(name, ".env"))
	case strings.HasPrefix(name, ".env.") && name != ".env.":
		return !isDotenvTemplate(name)
	default:
		return false
	}
}

// The last dot-separated part of the suffix (or the stem of <prefix>.env)
// identifies templates such as .env.production.example and app.sample.env.
func isDotenvTemplate(name string) bool {
	switch strings.ToLower(name[strings.LastIndexByte(name, '.')+1:]) {
	case "example", "sample", "template":
		return true
	default:
		return false
	}
}

const dotenvGitTimeout = 2 * time.Second

const dotenvGitUnknown = "Fort could not determine whether Git tracks or ignores this dotenv file."

// DotenvGitWarning distinguishes an ignored, untracked file from a failed query.
// It does not read the dotenv contents.
func DotenvGitWarning(ctx context.Context, dir, name string) string {
	if !isDotenvName(name) || ctx.Err() != nil {
		return ""
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return dotenvGitUnknown
	}
	ctx, cancel := context.WithTimeout(ctx, dotenvGitTimeout)
	defer cancel()

	// Use dir's repository and our own pathspec settings, despite ambient overrides.
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
			"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS":
			return true
		default:
			return false
		}
	})
	command := func(args ...string) *exec.Cmd {
		// Disable an optional hook even when the repository has one configured.
		args = append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)
		cmd := exec.CommandContext(ctx, git, args...) //nolint:gosec // G204: Git receives a fixed command and a validated literal operand after --, without a shell.
		cmd.Dir = dir
		cmd.Env = env
		cmd.WaitDelay = 100 * time.Millisecond
		return cmd
	}

	// check-ignore examines the named path without a glob search. The ./ prefix
	// prevents leading colon pathspec magic; --no-index leaves tracking to ls-files.
	err = command("check-ignore", "--quiet", "--no-index", "--", "./"+name).Run()
	var exit *exec.ExitError
	if ctx.Err() != nil || (err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1)) {
		return dotenvGitUnknown
	}
	ignored := err == nil

	tracked, err := command("--literal-pathspecs", "ls-files", "--cached", "-z", "--", name).Output()
	if err != nil || ctx.Err() != nil {
		return dotenvGitUnknown
	}
	// A literal path can also match tracked descendants of a directory that
	// used to have this name. Only an exact match means this file is tracked.
	for path := range bytes.SplitSeq(tracked, []byte{0}) {
		if string(path) == name {
			return "Git tracks this dotenv file; ignoring it does not untrack it."
		}
	}

	if !ignored {
		return "Git does not ignore this dotenv file."
	}
	return ""
}
