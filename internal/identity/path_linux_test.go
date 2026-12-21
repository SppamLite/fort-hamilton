package identity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestDefaultPath(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "app")
	home := filepath.Join(base, "home")
	t.Setenv("HOME", home)
	for _, tc := range []struct{ xdg, name, want string }{
		{"", "key", filepath.Join(home, ".config/fort/keys/key.private")},
		{base, "App_1.0", filepath.Join(base, "fort/keys/App_1.0.private")},
		{base, "../../other", ""},
		{base, ".", ""},
		{base, "", ""},
		{project, "key", ""},
		{project + "/config", "key", ""},
		{"relative", "key", ""},
	} {
		t.Setenv("XDG_CONFIG_HOME", tc.xdg)
		if got := DefaultPath(project, tc.name); got != tc.want {
			t.Errorf("DefaultPath = %q, want %q", got, tc.want)
		}
	}
	if entries, err := os.ReadDir(base); err != nil || len(entries) != 0 {
		t.Fatal("suggesting a path modified the filesystem")
	}
}

func TestResolvePath(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "app")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", base)
	for input, want := range map[string]string{
		"~/my keys/key": base + "/my keys/key", "../backup/key": base + "/backup/key",
		base + "/app-keys/./key": base + "/app-keys/key",
	} {
		if got, err := ResolvePath(project, input); err != nil || got != want {
			t.Errorf("ResolvePath(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", " ", "~", "~/", "~other/key", ".", "..", "key", project, "~/app/key", project + "/nested/key", "../dir/", "../dir/.", "../dir/../key", "../\x1b[2J", "../x\n", "../\x00", "../\u202e", "../\xff", "../" + strings.Repeat("x", 256)} {
		if path, err := ResolvePath(project, input); err == nil || path != "" {
			t.Errorf("accepted unsafe destination %q", input)
		}
	}
	t.Setenv("HOME", "relative")
	if _, err := ResolvePath(project, "~/key"); err == nil {
		t.Fatal("expanded a relative home directory")
	}
}

func TestKeyGitWarningForSiblingOfNestedProject(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	project := filepath.Join(repo, "services", "api")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	path, err := ResolvePath(project, "../keys/new.private")
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(repo, ".git")
	if err := os.Mkdir(marker, 0o700); err != nil {
		t.Fatal(err)
	}
	if warning := KeyGitWarning(path); !strings.Contains(warning, "Git worktree") {
		t.Fatalf("missing worktree warning: %q", warning)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("gitdir: ../metadata/worktrees/repo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if warning := KeyGitWarning(path); !strings.Contains(warning, "Git worktree") {
		t.Fatalf("missing linked worktree warning: %q", warning)
	}
	if warning := KeyGitWarning(filepath.Join(base, "repo-keys", "new.private")); warning != "" {
		t.Fatalf("unexpected warning outside worktree: %q", warning)
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview created the key directory")
	}
}

func TestOpenDirectory(t *testing.T) {
	base := t.TempDir()
	if fd, err := OpenDirectory(base + "/missing"); fd != -1 || !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing directory was created or unexpected error returned")
	}
	fd, err := OpenDirectory(base)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fd) }()
	if flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err != nil || flags&unix.FD_CLOEXEC == 0 {
		t.Fatal("directory descriptor could leak to child processes")
	}
	if err := unix.Mkdirat(fd, "child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := unix.Fsync(fd); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(base + "/child"); err != nil || !info.IsDir() {
		t.Fatal("descriptor does not refer to the requested directory")
	}
}

func TestNoSymlinks(t *testing.T) {
	root := t.TempDir()
	project := root + "/project"
	key := newKey(t)
	if err := key.WritePrivate(project+"/nested/key", "dummy"); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		root + "/alias": project, root + "/leaf": project + "/nested/key", root + "/dangling": root + "/missing",
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{root + "/alias", root + "/alias/nested", root + "/alias/..", root + "/dangling", root + "/leaf", project + "/nested/key"} {
		if fd, err := OpenDirectory(path); fd != -1 || err == nil {
			t.Fatal("opened a symlink or non-directory")
		}
	}
	for _, path := range []string{root + "/alias/nested/key", root + "/alias/new/key", root + "/leaf", root + "/dangling", root + "/dangling/key"} {
		if got, err := ResolvePath(project, path); got != "" || err == nil {
			t.Fatal("resolved a symlink")
		}
		if got, err := ReadPrivate(path); got != nil || err == nil {
			t.Fatal("read through a symlink")
		}
		if err := key.WritePrivate(path, "test"); err == nil {
			t.Fatal("wrote through a symlink")
		}
	}
	t.Setenv("XDG_CONFIG_HOME", root+"/alias")
	if DefaultPath(project, "test") != "" {
		t.Fatal("suggested a linked directory")
	}
	path, err := ResolvePath(project, root+"/swap/sub/key")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(project, root+"/swap"); err != nil {
		t.Fatal(err)
	}
	if err := key.WritePrivate(path, "test"); err == nil {
		t.Fatal("trusted a stale preview")
	}
	for _, path := range []string{root + "/missing", project + "/new", project + "/sub"} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("symlink target modified")
		}
	}
}
