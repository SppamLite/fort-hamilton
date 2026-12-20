package homepage

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sources = "Types: deb\nSuites: trixie\n"

var pin = fmt.Sprintf("SHA256:%x", sha256.Sum256([]byte(sources)))

func fixture(t *testing.T) (docs, output string) {
	t.Helper()
	base := t.TempDir()
	docs = filepath.Join(base, "docs")
	if err := os.Mkdir(docs, 0o700); err != nil {
		t.Fatal(err)
	}

	for name, data := range map[string]string{
		"fort-hamilton.sources": sources,
		"install.sh":            "#!/bin/sh\npin=" + pin + "\nexit 42\n",
		"debian-install.md":     "download " + pin + " &&\n",
		"index.html":            "<code>" + pin + "</code>\n",
		"fort.css":              "body {}\n",
		"fort-editor.png":       "\x89PNG\x00\xff",
		"private.txt":           "not for publication",
	} {
		if err := os.WriteFile(filepath.Join(docs, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return docs, filepath.Join(base, "new site")
}

func TestStage(t *testing.T) {
	docs, output := fixture(t)
	if err := Stage(t.Context(), docs, output); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(output)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o755 {
		t.Fatalf("expected a 0755 directory, got %v, %v", info, err)
	}
	entries, err := os.ReadDir(output)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"fort-editor.png", "fort-hamilton.sources", "fort.css", "index.html", "install.sh"}
	if len(entries) != len(want) {
		t.Fatalf("unexpected site contents: %v", entries)
	}
	for i, name := range want {
		info, err := entries[i].Info()
		if err != nil || info.Name() != name || info.Mode() != 0o644 {
			t.Fatalf("expected a 0644 file %s, got %v, %v", name, info, err)
		}
		if read(t, output, name) != read(t, docs, name) {
			t.Errorf("staging changed %s", name)
		}
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInvalidInputLeavesNoSite(t *testing.T) {
	for _, tc := range []struct{ name, file, content, reason string }{
		{"empty", "fort.css", "", "nonempty"},
		{"changed source", "fort-hamilton.sources", "changed", "SHA-256"},
		{"guide pin", "debian-install.md", "wrong", "debian-install.md"},
		{"homepage pin", "index.html", "wrong", "index.html"},
		{"missing installer pin", "install.sh", "exit 0", "SHA-256"},
		{"commented pin", "install.sh", "#pin=" + pin, "SHA-256"},
		{"pin with suffix", "install.sh", "pin=" + pin + "0", "SHA-256"},
		{"installer syntax", "install.sh", "pin=" + pin + "\nif true; then\n", "syntax"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			docs, output := fixture(t)
			if err := os.WriteFile(filepath.Join(docs, tc.file), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			reject(t, docs, output, tc.reason)
		})
	}
}

func TestRejectsSymlinks(t *testing.T) {
	for _, name := range []string{".", "install.sh", "fort-hamilton.sources", "debian-install.md", "fort-editor.png"} {
		t.Run(name, func(t *testing.T) {
			docs, output := fixture(t)
			path := filepath.Join(docs, name)
			if err := os.Rename(path, path+".real"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Base(path)+".real", path); err != nil {
				t.Fatal(err)
			}
			reject(t, docs, output, filepath.Base(path))
		})
	}
}

func TestMissingOrNonregularFile(t *testing.T) {
	docs, output := fixture(t)
	path := filepath.Join(docs, "fort.css")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reject(t, docs, output, "fort.css")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	reject(t, docs, output, "fort.css")
}

func reject(t *testing.T, docs, output, reason string) {
	t.Helper()
	if err := Stage(t.Context(), docs, output); err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("expected an error containing %q, got %v", reason, err)
	}
	if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no output, got %v", err)
	}
}

func TestRequiresNewOutput(t *testing.T) {
	docs, output := fixture(t)
	if err := Stage(t.Context(), docs, filepath.Join(output, "missing-parent")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing parent: %v", err)
	}
	if err := os.Symlink(docs, output); err != nil {
		t.Fatal(err)
	}
	for _, existing := range []string{docs, filepath.Join(docs, "private.txt"), output} {
		if err := Stage(t.Context(), docs, existing); !errors.Is(err, os.ErrExist) {
			t.Errorf("existing output %s: %v", existing, err)
		}
	}
	if read(t, output, "private.txt") != "not for publication" {
		t.Fatal("staging modified existing output")
	}
}
