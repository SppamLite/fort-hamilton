// Package packages compares GoReleaser artifacts with the original local build.
package packages

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
)

const (
	binary  = "dist/fort_linux_amd64_v1/fort"
	notices = "THIRD-PARTY-NOTICES.txt"
)

// Check reads an existing build in dist. A tag also requires the release archive
// name and the exact version from the original executable, not a packaged copy.
func Check(ctx context.Context, tag string) error {
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	archive, err := artifact(root, "*.tar.gz")
	if err != nil {
		return err
	}
	deb, err := artifact(root, "fort-hamilton_*_amd64.deb")
	if err != nil {
		return err
	}
	rpm, err := artifact(root, "fort-hamilton-*.x86_64.rpm")
	if err != nil {
		return err
	}

	fort, err := original(root, binary)
	if err != nil {
		return err
	}
	if tag != "" {
		if archive != "dist/fort-linux-amd64.tar.gz" {
			return fmt.Errorf("expected fort-linux-amd64.tar.gz for %s, got %s", tag, archive)
		}
		version, err := output(exec.CommandContext(ctx, binary, "--version"))
		if err != nil {
			return err
		}
		if strings.TrimRight(string(version), "\n") != "fort ("+tag+")" {
			return fmt.Errorf("expected fort (%s), got %q", tag, version)
		}
	}
	license, err := original(root, "LICENSE")
	if err != nil {
		return err
	}
	thirdParty, err := original(root, "dist/licenses/"+notices)
	if err != nil {
		return err
	}
	for _, marker := range []string{
		"filippo.io/age ", "The age Authors", "Kirill Simonov", "Lucent Technologies Inc.",
		"Developed at SunSoft", "Takatoshi Nakagawa", "the fiat-crypto authors",
	} {
		if !bytes.Contains(thirdParty, []byte(marker)) {
			return fmt.Errorf("missing third-party notice: %s", marker)
		}
	}
	copyright, err := original(root, "dist/licenses/copyright")
	if err != nil {
		return err
	}
	if !bytes.Equal(copyright, bytes.Join([][]byte{license, thirdParty}, []byte("\n"))) {
		return fmt.Errorf("dist/licenses/copyright does not match LICENSE and %s", notices)
	}

	data, err := root.ReadFile(archive)
	if err != nil {
		return err
	}
	if err := compareGzip(archive, data, map[string][]byte{
		"fort": fort, "LICENSE": license, notices: thirdParty,
	}); err != nil {
		return err
	}
	if err := checkDeb(ctx, deb, fort, copyright); err != nil {
		return err
	}
	return checkRPM(ctx, root, rpm, fort, license, thirdParty)
}

func checkDeb(ctx context.Context, deb string, fort, copyright []byte) error {
	members, err := output(exec.CommandContext(ctx, "ar", "t", deb)) //nolint:gosec // G204: the validated dist/ path is a single non-option operand.
	if err != nil {
		return err
	}
	// ar p can return just the first matching member of a malformed package.
	count := 0
	for name := range strings.SplitSeq(string(members), "\n") {
		if name == "data.tar.gz" {
			count++
		}
	}
	if count != 1 {
		return fmt.Errorf("%s: expected exactly one data.tar.gz", deb)
	}
	data, err := output(exec.CommandContext(ctx, "ar", "p", deb, "data.tar.gz")) //nolint:gosec // G204: the validated dist/ path is a single non-option operand.
	if err != nil {
		return err
	}
	return compareGzip(deb, data, map[string][]byte{
		"usr/bin/fort":                          fort,
		"usr/share/doc/fort-hamilton/copyright": copyright,
	})
}

func checkRPM(ctx context.Context, root *os.Root, rpm string, fort, license, thirdParty []byte) error {
	// Reading stdin makes rpm2archive write a plain tar stream to stdout, not dist/.
	file, err := root.Open(rpm)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	cmd := exec.CommandContext(ctx, "rpm2archive", "-n", "-")
	cmd.Stdin = file
	data, err := output(cmd)
	if err != nil {
		return fmt.Errorf("%s: %w", rpm, err)
	}
	const licenses = "usr/share/licenses/fort-hamilton/"
	return compareTar(rpm, bytes.NewReader(data), map[string][]byte{
		"usr/bin/fort":       fort,
		licenses + "LICENSE": license,
		licenses + notices:   thirdParty,
	})
}

func artifact(root *os.Root, pattern string) (string, error) {
	matches, err := fs.Glob(root.FS(), "dist/"+pattern)
	if err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("expected exactly one dist/%s, found %d", pattern, len(matches))
	}
	return matches[0], regular(root, matches[0])
}

func regular(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("expected a nonempty regular file: %s", name)
	}
	return nil
}

func original(root *os.Root, name string) ([]byte, error) {
	if err := regular(root, name); err != nil {
		return nil, err
	}
	return root.ReadFile(name)
}

func output(cmd *exec.Cmd) ([]byte, error) {
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cmd, err)
	}
	return data, nil
}
