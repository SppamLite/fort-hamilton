package project

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverDefaultsToWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", "")

	p, err := Discover("")
	if err != nil {
		t.Fatal(err)
	}
	if p.Dir != dir || p.Podman != "" {
		t.Fatalf("got directory %q and Podman path %q, want %q and no Podman", p.Dir, p.Podman, dir)
	}
	encrypted := filepath.Join(dir, ".fort.json")
	checkFile(t, p.Encrypted, "", FileMissing)
	checkFile(t, p.Compose, filepath.Join(dir, "compose.yaml"), FileMissing)

	writeTestFile(t, encrypted, "not parsed during discovery", 0o600)
	p, err = Discover(".")
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Encrypted, encrypted, FileRegular)
}

func TestDiscoverRecognizesNamedDocumentsOnlyInCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "nested")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(child, ".fort.json"), "", 0o600)
	for _, name := range []string{"compose.yml", "fort.json", ".fort.json.bak", ".FORT.json"} {
		writeTestFile(t, filepath.Join(dir, name), "", 0o600)
	}

	p, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := filepath.Join(dir, "project-name-sandbox.fort.json")
	compose := filepath.Join(dir, "compose.yaml")
	checkFile(t, p.Encrypted, "", FileMissing)
	checkFile(t, p.Compose, compose, FileMissing)
	writeTestFile(t, encrypted, "", 0o600)
	writeTestFile(t, compose, "", 0o600)
	p, err = Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Encrypted, encrypted, FileRegular)
	checkFile(t, p.Compose, compose, FileRegular)
}

func TestDiscoverRejectsAmbiguousDocuments(t *testing.T) {
	for _, second := range []string{".fort.json", "second.fort.json"} {
		t.Run(second, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFile(t, filepath.Join(dir, "first.fort.json"), "", 0o600)
			// Even a dangling symlink counts as a candidate, so discovery never guesses.
			if err := os.Symlink("missing", filepath.Join(dir, second)); err != nil {
				t.Fatal(err)
			}
			if _, err := Discover(dir); !errors.Is(err, ErrMultipleEncrypted) {
				t.Fatalf("expected an ambiguity error, got %v", err)
			}
		})
	}
}

func TestDiscoverUnusablePaths(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular")
	writeTestFile(t, regular, "", 0o600)
	writeTestFile(t, filepath.Join(dir, "compose.yml"), "", 0o600)
	encrypted := filepath.Join(dir, ".fort.json")
	if err := os.Symlink(regular, encrypted); err != nil {
		t.Fatal(err)
	}
	compose := filepath.Join(dir, "compose.yaml")
	if err := os.Mkdir(compose, 0o700); err != nil {
		t.Fatal(err)
	}

	p, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Encrypted, encrypted, FileUnusable)
	checkFile(t, p.Compose, compose, FileUnusable)

	if err := os.Remove(compose); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(regular, compose); err != nil {
		t.Fatal(err)
	}
	p, err = Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Compose, compose, FileRegular)

	if _, err := Discover(regular); err == nil {
		t.Fatal("Discover accepted a file as the project directory")
	}
}

func checkFile(t *testing.T, got File, path string, status FileStatus) {
	t.Helper()
	if want := (File{Path: path, Status: status}); got != want {
		t.Fatalf("got file %+v, want %+v", got, want)
	}
}

func writeTestFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}
