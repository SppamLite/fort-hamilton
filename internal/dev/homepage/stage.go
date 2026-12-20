// Package homepage stages the complete GitHub Pages site for Fort.
package homepage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Stage validates the files in docs before creating a new output directory.
func Stage(ctx context.Context, docs, output string) error {
	info, err := os.Lstat(docs)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected a directory, not a file or symlink: %s", docs)
	}
	source, err := os.OpenRoot(docs)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	// Pages replaces the entire site. Only these files belong in the artifact.
	public := []string{"index.html", "fort.css", "fort-editor.png", "install.sh", "fort-hamilton.sources"}
	files := make(map[string][]byte)
	for _, name := range append(public, "debian-install.md") {
		info, err := source.Lstat(name)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("expected a nonempty regular file: %s", name)
		}
		files[name], err = source.ReadFile(name)
		if err != nil {
			return err
		}
	}
	if err := validate(ctx, files); err != nil {
		return err
	}

	if err := os.Mkdir(output, 0o700); err != nil {
		return err
	}
	if err := writeSite(output, public, files); err != nil {
		_ = os.RemoveAll(output)
		return err
	}
	return nil
}

func validate(ctx context.Context, files map[string][]byte) error {
	installer := files["install.sh"]
	cmd := exec.CommandContext(ctx, "sh", "-n")
	cmd.Stdin = bytes.NewReader(installer)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("install.sh syntax: %w: %s", err, bytes.TrimSpace(output))
	}

	pin := fmt.Sprintf("SHA256:%x", sha256.Sum256(files["fort-hamilton.sources"]))
	for _, guide := range []string{"debian-install.md", "index.html"} {
		if !bytes.Contains(files[guide], []byte(pin)) {
			return fmt.Errorf("missing or incorrect fort-hamilton.sources SHA-256 pin in %s", guide)
		}
	}
	for line := range strings.SplitSeq(string(installer), "\n") {
		if line == "pin="+pin {
			return nil
		}
	}
	return fmt.Errorf("missing or incorrect fort-hamilton.sources SHA-256 pin in install.sh")
}

func writeSite(output string, public []string, files map[string][]byte) error {
	site, err := os.OpenRoot(output)
	if err != nil {
		return err
	}
	defer func() { _ = site.Close() }()
	for _, name := range public {
		if err := site.WriteFile(name, files[name], 0o600); err != nil {
			return err
		}
		// Explicit modes keep the artifact independent of the caller's umask.
		if err := site.Chmod(name, 0o644); err != nil {
			return err
		}
	}
	return site.Chmod(".", 0o755)
}
