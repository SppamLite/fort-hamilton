package release

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

const (
	repo        = "SppamLite/fort-hamilton"
	destination = "sppamlitte/fort-hamilton/debian/trixie"
)

func run(ctx context.Context, out io.Writer, program string, args ...string) error {
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // G204: fixed commands or the maintainer's CLOUDSMITH executable, with separate arguments and no shell.
	cmd.Stdout = out
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", program, err)
	}
	return nil
}

func localCommit(ctx context.Context, tag string) (string, error) {
	var out bytes.Buffer
	if err := run(ctx, &out, "git", "rev-parse", "--quiet", "--verify", "refs/tags/"+tag+"^{commit}"); err != nil {
		return "", fmt.Errorf("no local commit for %s: %w", tag, err)
	}
	commit := strings.TrimSuffix(out.String(), "\n")
	if !commitID.MatchString(commit) {
		return "", fmt.Errorf("invalid local commit for %s", tag)
	}
	return commit, nil
}

func githubMetadata(ctx context.Context, tag, asset, commit string) error {
	var out bytes.Buffer
	if err := run(ctx, &out, "gh", "api", "repos/"+repo+"/releases/tags/"+tag); err != nil {
		return err
	}
	if err := checkRelease(out.Bytes(), tag, asset); err != nil {
		return err
	}
	out.Reset()
	if err := run(ctx, &out, "gh", "api", "repos/"+repo+"/commits/refs/tags/"+tag); err != nil {
		return err
	}
	return checkCommit(out.Bytes(), commit)
}

func download(ctx context.Context, tag, asset, dir string) error {
	return run(ctx, os.Stdout, "gh", "release", "download", tag, "--repo", repo,
		"--dir", dir, "--pattern", asset, "--pattern", "SHA256SUMS")
}

// Promote defaults to a preview. Make supplies confirm only for a command-line CONFIRM.
func Promote(ctx context.Context, confirm *string) error {
	tag := os.Getenv("VERSION")
	ci := os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != ""
	if err := authorize(tag, confirm, ci); err != nil {
		return err
	}
	cli := os.Getenv("CLOUDSMITH")
	if cli == "" {
		cli = "cloudsmith"
	}
	build, err := verify(ctx, tag, "")
	if err != nil {
		return err
	}
	if err := run(ctx, os.Stdout, cli, "whoami"); err != nil {
		return err
	}
	args := []string{"push", "deb"}
	if confirm == nil {
		args = append(args, "--dry-run")
	}
	args = append(args, "--component", "main", "--no-republish", destination, build.path)
	fmt.Printf("Cloudsmith: %s -> %s (main)\n", build.path, destination)
	// A concurrent build can replace dist/ while the network checks run.
	if err := build.recheck(); err != nil {
		return err
	}
	if err := run(ctx, os.Stdout, cli, args...); err != nil {
		return err
	}
	if confirm == nil {
		fmt.Printf("Dry run only. After review: make promote-apt VERSION=%s CONFIRM=%s\n", tag, tag)
	} else {
		fmt.Println("Check the APT candidate and compare the downloaded package with the local build. See docs/releases.md.")
	}
	return nil
}
