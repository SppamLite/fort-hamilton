package project

import (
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
	checkFile(t, p.Encrypted, filepath.Join(dir, "sops.json"), FileMissing)
	checkFile(t, p.Compose, filepath.Join(dir, "compose.yaml"), FileMissing)

	writeTestFile(t, filepath.Join(dir, "sops.json"), "not parsed during discovery", 0o600)
	p, err = Discover(".")
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Encrypted, filepath.Join(dir, "sops.json"), FileRegular)
}

func TestDiscoverUsesOnlyProjectDirectory(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "nested")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(child, "production.sops.json"), "", 0o600)
	writeTestFile(t, filepath.Join(dir, "compose.yml"), "", 0o600)
	writeTestFile(t, filepath.Join(dir, "arbitrary.json"), "", 0o600)

	p, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Encrypted, filepath.Join(dir, "sops.json"), FileMissing)
	checkFile(t, p.Compose, filepath.Join(dir, "compose.yaml"), FileMissing)

	encrypted := filepath.Join(dir, "sandbox.sops.json")
	compose := filepath.Join(dir, "compose.yaml")
	writeTestFile(t, encrypted, "", 0o600)
	writeTestFile(t, compose, "", 0o600)
	p, err = Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Encrypted, encrypted, FileRegular)
	checkFile(t, p.Compose, compose, FileRegular)

	if err := os.Symlink("missing", filepath.Join(dir, "sops.json")); err != nil {
		t.Fatal(err)
	}
	p, err = Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, p.Encrypted, "", FileAmbiguous)
}

func TestDiscoverUnusablePaths(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular")
	writeTestFile(t, regular, "", 0o600)
	writeTestFile(t, filepath.Join(dir, "compose.yml"), "", 0o600)
	encrypted := filepath.Join(dir, "sops.json")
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
