package acceptance

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

const latePaste = "private-sample-late-paste"

func sendSplitPaste(w io.Writer, keys string) (int, error) {
	const start, end = "\x1b[200~", "\x1b[201~"
	opening := strings.Index(keys, start)
	closing := strings.Index(keys, end)
	if opening < 0 || closing < 0 {
		return io.WriteString(w, keys)
	}
	first := opening + 2
	if keys == paste(latePaste) {
		first = opening + 1 // Esc alone must cancel before the rest arrives.
	}
	last := closing + 1
	var written int
	for i, part := range []string{keys[:first], keys[first:last], keys[last:]} {
		if i > 0 {
			time.Sleep(350 * time.Millisecond)
		}
		n, err := io.WriteString(w, part)
		written += n
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func runSplitPaste(t *testing.T, binary, host string) {
	t.Helper()
	root := t.TempDir()
	fixtures := makeFixtures(t, root)
	dir := filepath.Join(root, "project")
	must(t, os.Mkdir(dir, 0o700))
	path := filepath.Join(dir, "fort-smoke.fort.json")
	must(t, os.Rename(filepath.Join(fixtures, "initial.json"), path))
	keyLine := readPrivateLine(t, filepath.Join(fixtures, "launch.private"))
	key, err := identity.Parse(keyLine)
	must(t, err)

	env := offlineEnv(root, root)
	run := func(steps []step) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary)
		cmd.Dir, cmd.Env = dir, env
		if host != "" {
			// The configured SSH alias must reach the same checkout and test
			// directory. Send credentials only as terminal input, never argv.
			quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
			remote := "cd " + quote(dir) + " && exec /usr/bin/env -i"
			for _, entry := range env {
				remote += " " + quote(entry)
			}
			remote += " " + quote(binary)
			cmd = exec.CommandContext(ctx, "ssh", "-tt", "-e", "none", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ClearAllForwardings=yes", "--", host, remote) //nolint:gosec // G204: Explicit test host, with each remote argument quoted.
		}
		driveTerminal(t, ctx, cancel, cmd, steps, 48, 0, nil, sendSplitPaste)
	}

	const prompt = "Enter the private key for fort-smoke:"
	const suffix = "private-sample-split-terminal"
	run([]step{
		{"Edit secrets", "\r"},
		{prompt, paste(latePaste)},
		{"Fort rejected the paste", "\r"},
		{prompt, paste(keyLine)},
		{mask, "\r"},
		{"API_TOKEN", "\r"},
		{"[Done]", "\t\x05" + paste(suffix) + "\x1b[B\r"},
		{"Unsaved changes", "\x1b[Z\r"},
		{"Encrypted document saved", "\x03"},
	})
	run([]step{
		{"Edit secrets", "\r"}, {prompt, paste(keyLine)}, {mask, "\r"}, {"API_TOKEN", "\x03"},
	})
	doc, _, err := (secrets.FileStore{}).Open(path, key)
	must(t, err)
	for _, entry := range doc {
		if entry.Key == "API_TOKEN" && entry.Value == initialValue+suffix {
			return
		}
	}
	t.Fatal("the saved value does not match the split paste")
}
