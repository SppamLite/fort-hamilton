package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

const supportedVersion = `if [ "$2" = version ]; then
  printf 'Docker Compose version v5.6.0\n'
  exit 0
fi
`

func launchFixture(t *testing.T, script string) Project {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	podman := filepath.Join(bin, "podman")
	writeTestFile(t, podman, "#!/bin/sh\nset -eu\n"+script, 0o700)
	writeTestFile(t, filepath.Join(bin, "docker-compose"), "#!/bin/sh\nexit 99\n", 0o700)
	writeTestFile(t, filepath.Join(dir, "sops.json"), "fixture", 0o600)
	writeTestFile(t, filepath.Join(dir, "compose config.yaml"), "fixture", 0o600)
	p, err := Discover(dir, "", "compose config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLaunchArgumentsAndEnvironment(t *testing.T) {
	p := launchFixture(t, `test "$1" = compose
 test "$PODMAN_COMPOSE_PROVIDER" = "$PATH/docker-compose"
 test -z "${SOPS_AGE_KEY+x}${AMBIENT_SECRET+x}${DOCKER_HOST+x}${CONTAINER_HOST+x}${COMPOSE_FILE+x}${LD_PRELOAD+x}"
 if [ "$2" = version ]; then
   test "$#" -eq 2
   case "$PWD" in /tmp/fort-compose-*) ;; *) exit 1;; esac
   test -z "${DEMO_VALUE+x}${DEMO_EMPTY+x}"
   printf 'Docker Compose version v2.24.0\n'
   exit 0
 fi
 test "$#" -eq 7
 test "$2" = --env-file
 test "$3" = /dev/null
 test "$4" = -f
 test "$5" = "$PWD/compose config.yaml"
 test "$6" = up
 test "$7" = -d
 test -f .env
 test "$XDG_RUNTIME_DIR" = "$HOME/runtime"
 test "$DEMO_VALUE" = ' first=line
 second line '
 test "${DEMO_EMPTY+present}" = present && test -z "$DEMO_EMPTY"
 `)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "runtime"))
	for _, name := range []string{"SOPS_AGE_KEY", "AMBIENT_SECRET", "DOCKER_HOST", "CONTAINER_HOST", "COMPOSE_FILE", "LD_PRELOAD", "PODMAN_COMPOSE_PROVIDER"} {
		t.Setenv(name, "not forwarded")
	}
	writeTestFile(t, filepath.Join(p.Dir, ".env"), "DEMO_VALUE=never use this", 0o600)
	plan, err := PrepareLaunch(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Launch(t.Context(), secrets.Document{{Key: "DEMO_VALUE", Value: " first=line\n second line "}, {Key: "DEMO_EMPTY"}}); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareLaunchRejectsIncompatibleProvider(t *testing.T) {
	for _, version := range []string{"podman-compose version 1.6.0", "docker-compose version 1.29.2", "unexpected-provider-output"} {
		t.Run(version, func(t *testing.T) {
			p := launchFixture(t, fmt.Sprintf("printf '%%s\\n' %q\n", version))
			if _, err := PrepareLaunch(t.Context(), p); !errors.Is(err, ErrLaunchProvider) {
				t.Fatal("preflight accepted an unsupported provider")
			}
		})
	}
}

func TestLaunchRejectsInvalidEnvironmentBeforeExec(t *testing.T) {
	p := launchFixture(t, supportedVersion+"printf ran > launched\n")
	plan, err := PrepareLaunch(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"PATH", "HOME", "LD_PRELOAD", "SOPS_AGE_KEY", "COMPOSE_FILE", "DOCKER_HOST", "PODMAN_COMPOSE_PROVIDER", "CONTAINER_HOST", "XDG_RUNTIME_DIR", "http_proxy", "a=b"} {
		if err := plan.Launch(t.Context(), secrets.Document{{Key: key, Value: "dummy"}}); !errors.Is(err, ErrLaunchEnvironment) {
			t.Fatalf("launch did not reject %s: %v", key, err)
		}
	}
	for _, doc := range []secrets.Document{
		{{Key: "APP_KEY"}, {Key: "APP_KEY"}},
		{{Key: "APP_KEY", Value: "nul\x00"}},
	} {
		if err := plan.Launch(t.Context(), doc); !errors.Is(err, ErrLaunchEnvironment) {
			t.Fatalf("launch accepted an invalid document: %v", err)
		}
	}
	if _, err := launchEnv([]string{"FUTURE_RUNTIME_SETTING=private"}, secrets.Document{{Key: "FUTURE_RUNTIME_SETTING"}}); !errors.Is(err, ErrLaunchEnvironment) {
		t.Fatal("launch environment silently overwrote an inherited runtime setting")
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "launched")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a rejected document started Podman Compose")
	}
}

func TestLaunchFailureDoesNotExposeOutput(t *testing.T) {
	p := launchFixture(t, supportedVersion+`printf '%s\n' "$APP_VALUE"
printf '%s\n' "$APP_VALUE" >&2
exit 42
`)
	plan, err := PrepareLaunch(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Launch(t.Context(), secrets.Document{{Key: "APP_VALUE", Value: "dummy provider output"}}); !errors.Is(err, ErrLaunchFailed) {
		t.Fatal("wanted a sanitized launch failure")
	}
}

func TestLaunchCancelsDelegatedProvider(t *testing.T) {
	p := launchFixture(t, supportedVersion+`/bin/sh -c 'echo "$$" > provider-pid; exec /bin/sleep 60' &
wait
`)
	plan, err := PrepareLaunch(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- plan.Launch(ctx, nil) }()
	pidFile := filepath.Join(p.Dir, "provider-pid")
	var pid int
	waitForLaunchTest(t, "provider to start", func() bool {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return false
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(data)))
		return err == nil && pid > 0
	})
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("launch returned %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("launch did not return after cancellation")
	}
	waitForLaunchTest(t, "delegated provider to exit", func() bool {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if errors.Is(err, os.ErrNotExist) {
			return true
		}
		stat := string(data)
		i := strings.LastIndex(stat, ") ")
		return i >= 0 && strings.HasPrefix(stat[i+2:], "Z ")
	})
}

func waitForLaunchTest(t *testing.T, goal string, ready func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if ready() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", goal)
}
