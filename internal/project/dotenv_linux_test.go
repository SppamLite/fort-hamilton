package project

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestDiscoverDotenv(t *testing.T) {
	dir := t.TempDir()
	bin := t.TempDir()
	gitMarker := filepath.Join(bin, "git-ran")
	t.Setenv("PATH", bin)
	t.Setenv("FORT_TEST_GIT_MARKER", gitMarker)
	writeTestFile(t, filepath.Join(bin, "git"), "#!/bin/sh\n: > \"$FORT_TEST_GIT_MARKER\"\n", 0o700)

	for _, name := range []string{
		"web.env", ".env.local", ".env", "worker.example-dev.env",
		".env.", ".ENV", "env", "prod.env.bak", ".env.example", ".env.sample",
		".env.template", ".env.production.example", "example.env", "worker.SAMPLE.env",
	} {
		writeTestFile(t, filepath.Join(dir, name), "not parsed during discovery", 0o600)
	}
	child := filepath.Join(dir, ".env.directory")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(child, "nested.env"), "", 0o600)
	if err := os.Symlink(".env", filepath.Join(dir, ".env.link")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(dir, ".env.pipe"), 0o600); err != nil {
		t.Fatal(err)
	}

	p, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".env", ".env.local", "web.env", "worker.example-dev.env"}; !slices.Equal(p.Dotenv, want) {
		t.Fatalf("dotenv candidates = %q, want %q", p.Dotenv, want)
	}
	if _, err := os.Stat(gitMarker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discovery must not run Git; marker stat: %v", err)
	}
}

func TestDiscoverDotenvHiddenByEncryptedCandidate(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".env"), "TEST_KEY=value\n", 0o600)
	encrypted := filepath.Join(dir, "project.fort.json")
	for _, status := range []FileStatus{FileUnusable, FileRegular} {
		if status == FileUnusable {
			if err := os.Symlink("missing", encrypted); err != nil {
				t.Fatal(err)
			}
		} else {
			writeTestFile(t, encrypted, "", 0o600)
		}
		p, err := Discover(dir)
		if err != nil {
			t.Fatal(err)
		}
		checkFile(t, p.Encrypted, encrypted, status)
		if len(p.Dotenv) != 0 {
			t.Fatalf("dotenv candidates offered with an encrypted candidate: %q", p.Dotenv)
		}
		if err := os.Remove(encrypted); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadDotenvUsesOnlySelectedSource(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".env"), "UNSELECTED=unused\n", 0o600)
	writeTestFile(t, filepath.Join(dir, "selected.env"), "FIRST=selected\nSECOND=other\n", 0o600)
	doc, _, err := ReadDotenv(dir, "selected.env")
	if err != nil {
		t.Fatal(err)
	}
	want := secrets.Document{{Key: "FIRST", Value: "selected"}, {Key: "SECOND", Value: "other"}}
	if !slices.Equal(doc, want) {
		t.Fatal("read did not return the selected dotenv entries in order")
	}
}

func TestReadDotenvRejectsIneligibleNames(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "directory")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(parent, ".env"), filepath.Join(dir, ".env"),
		filepath.Join(dir, ".env.production.example"), filepath.Join(dir, "sample.env"),
		filepath.Join(dir, ".ENV"), filepath.Join(dir, ".env."),
	} {
		writeTestFile(t, path, "TEST_KEY=value\n", 0o600)
	}
	for _, name := range []string{
		"../.env", "./.env", filepath.Join(parent, ".env"), ".env.production.example",
		"sample.env", ".ENV", ".env.", ".env\x00", "",
	} {
		if doc, _, err := ReadDotenv(dir, name); err == nil || doc != nil {
			t.Errorf("read accepted an ineligible name %q", name)
		}
	}
}

func TestReadDotenvRejectsSwappedSource(t *testing.T) {
	for _, kind := range []string{"symlink", "fifo", "directory"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".env")
			old := filepath.Join(dir, "original")
			writeTestFile(t, path, "TEST_KEY=value\n", 0o600)
			p, err := Discover(dir)
			if err != nil || len(p.Dotenv) != 1 {
				t.Fatalf("could not discover initial dotenv file: %v", err)
			}
			if err := os.Rename(path, old); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "symlink":
				err = os.Symlink(old, path)
			case "fifo":
				err = unix.Mkfifo(path, 0o600)
			case "directory":
				err = os.Mkdir(path, 0o700)
			}
			if err != nil {
				t.Fatal(err)
			}
			rejected := make(chan bool, 1)
			go func() {
				doc, _, err := ReadDotenv(dir, p.Dotenv[0])
				rejected <- err != nil && doc == nil
			}()
			select {
			case ok := <-rejected:
				if !ok {
					t.Fatalf("read accepted a %s", kind)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("read blocked opening a %s", kind)
			}
		})
	}
}

func TestReadDotenvRedactsErrors(t *testing.T) {
	dir := t.TempDir()
	const private = "private-fixture-must-not-be-reported"
	writeTestFile(t, filepath.Join(dir, ".env"), "VALID=preceding\n"+private+"\n", 0o600)
	if doc, _, err := ReadDotenv(dir, ".env"); doc != nil || err == nil ||
		!strings.Contains(err.Error(), "line 2") || strings.Contains(err.Error(), private) || errors.Unwrap(err) != nil {
		t.Fatal("parse failure did not return a redacted line error and no entries")
	}
	if doc, _, err := ReadDotenv(dir, private+".env"); doc != nil || err == nil ||
		strings.Contains(err.Error(), private) || errors.Unwrap(err) != nil {
		t.Fatal("open failure did not return a generic error and no entries")
	}
}

func TestDotenvGitWarning(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git is not available")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	gitDir := filepath.Join(repo, ".git")
	run := func(args ...string) {
		t.Helper()
		args = append([]string{"--git-dir=" + gitDir, "--work-tree=" + repo}, args...)
		cmd := exec.CommandContext(t.Context(), git, args...) //nolint:gosec // G204: runs Git with test-owned fixtures and arguments.
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git fixture %v: %v\n%s", args, err, out)
		}
	}
	run("init", "--quiet", "--template=")
	dir := filepath.Join(repo, "nested")
	archived := filepath.Join(dir, ".env.archived")
	if err := os.MkdirAll(archived, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(repo, ".gitignore"), ".env.ignored\n.env.archived\n", 0o600)
	for _, name := range []string{".env", ".env.ignored", "other.env", "*.env", ":(glob)*.env", ".env.archived/old"} {
		writeTestFile(t, filepath.Join(dir, name), "TEST_KEY=value\n", 0o600)
	}
	run("add", "--", "nested/other.env")
	run("add", "--force", "--", "nested/.env.archived/old")
	if err := os.RemoveAll(archived); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, archived, "TEST_KEY=value\n", 0o600)

	const (
		tracked   = "Git tracks this dotenv file; ignoring it does not untrack it."
		unignored = "Git does not ignore this dotenv file."
	)
	check := func(dir, name, want string) {
		t.Helper()
		if got := DotenvGitWarning(t.Context(), dir, name); got != want {
			t.Errorf("warning for %q = %q, want %q", name, got, want)
		}
	}
	check(dir, ".env", unignored)
	check(dir, ".env.ignored", "")
	check(dir, ".env.archived", "") // A tracked descendant is not the selected file.
	check(dir, "other.env", tracked)
	check(dir, "*.env", unignored)
	check(dir, ":(glob)*.env", unignored)
	check(dir, ".env.template", "")
	check(dir, "../nested/.env", "")

	run("add", "--force", "--", "nested/.env.ignored")
	run("--literal-pathspecs", "add", "--", "nested/:(glob)*.env")
	check(dir, ".env.ignored", tracked)
	check(dir, ":(glob)*.env", tracked)

	outside := t.TempDir()
	writeTestFile(t, filepath.Join(outside, ".env"), "TEST_KEY=value\n", 0o600)
	t.Setenv("GIT_DIR", gitDir)
	t.Setenv("GIT_WORK_TREE", dir)
	t.Setenv("GIT_LITERAL_PATHSPECS", "1")
	check(outside, ".env", dotenvGitUnknown)
	check(gitDir, ".env", dotenvGitUnknown)
	check(dir, "other.env", tracked)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := DotenvGitWarning(ctx, dir, "other.env"); got != "" {
		t.Errorf("warning after cancellation = %q, want none", got)
	}
	t.Setenv("PATH", "")
	check(dir, "other.env", dotenvGitUnknown)
}

func TestDotenvGitWarningFailedQuery(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, script := range []string{
		"exit 128",
		"case \"$*\" in *check-ignore*) exit 0;; esac\nexit 128",
	} {
		writeTestFile(t, filepath.Join(dir, "git"), "#!/bin/sh\n"+script+"\n", 0o700)
		if got := DotenvGitWarning(t.Context(), dir, ".env"); got == "" || got != dotenvGitUnknown {
			t.Fatalf("failed Git query returned %q, want unknown status", got)
		}
	}
}

func TestDotenvGitWarningTimesOut(t *testing.T) {
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("sleep is not available")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	writeTestFile(t, filepath.Join(dir, "git"), "#!/bin/sh\n: > git-ran\nexec sleep 30\n", 0o700)
	writeTestFile(t, filepath.Join(dir, ".env"), "TEST_KEY=value\n", 0o600)
	result := make(chan string, 1)
	go func() { result <- DotenvGitWarning(t.Context(), dir, ".env") }()
	select {
	case got := <-result:
		if got != dotenvGitUnknown {
			t.Errorf("warning from timed-out Git = %q, want unknown status", got)
		}
		if _, err := os.Stat(filepath.Join(dir, "git-ran")); err != nil {
			t.Fatalf("Git fixture did not run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Git warning check did not time out")
	}
}
