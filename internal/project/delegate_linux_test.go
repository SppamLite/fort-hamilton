package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDelegateServiceOptions(t *testing.T) {
	plan := launchFixture(t)
	writeTestFile(t, plan.podman, "#!/bin/sh\nprintf '%s\\000' \"$@\" > args\n", 0o700)
	path, cleanup, err := plan.localDelegate(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, tc := range []struct {
		op, service string
		pull        []string
	}{
		{"run", "app", []string{"--pull", "never"}},
		{"create", "app", []string{"--pull=never"}},
		{"create", "helper", []string{"--pull=never"}},
	} {
		args := []string{"--label", serviceLabel + "=" + tc.service}
		args = append(args, tc.pull...)
		args = append(args, "localhost/app:1", "--secret", "not a secret", "--label", serviceLabel+"=helper", "", "two\nlines")
		cmd := podmanCommand(t.Context(), path, plan.dir, []string{"FORT_LOCAL_PODMAN=" + plan.podman}, append([]string{tc.op}, args...)...)
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		want := []string{"--remote=false", tc.op}
		if tc.service == "app" {
			want = append(want, "--secret", plan.config.bindings[0].name+",type=mount,target=app-token",
				"--secret", plan.config.bindings[1].name+",type=env,target=APP_TOKEN")
		}
		want = append(want, args...)
		if got := readLaunchTest(t, plan, "args"); got != strings.Join(want, "\x00")+"\x00" {
			t.Fatalf("unexpected %s arguments: %q", tc.op, got)
		}
	}
}

func TestDelegateRefusesUnsafeCalls(t *testing.T) {
	plan := launchFixture(t)
	writeTestFile(t, plan.podman, "#!/bin/sh\n: > unexpected\n", 0o700)
	path, cleanup, err := plan.localDelegate(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, args := range [][]string{
		{"pull", "example"},
		{"build", "."},
		{"create", "--pull=never"},
		{"run", "--label", serviceLabel + "=missing", "--pull=never"},
		{"run", "--label", serviceLabel + "=app", "--pull", "always"},
		{"create", "--label", serviceLabel + "=app", "--label", serviceLabel + "=helper", "--pull=never"},
	} {
		if err := podmanCommand(t.Context(), path, plan.dir, []string{"FORT_LOCAL_PODMAN=" + plan.podman}, args...).Run(); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	assertNoLaunchFile(t, plan, "unexpected")
}

func TestLaunchRetainsSecretsOnMaskedCreateFailure(t *testing.T) {
	for _, op := range []string{"create", "run"} {
		plan := launchFixture(t)
		writeLauncher(t, plan, `
case "$1" in
  secret) if [ "$2" = create ]; then /bin/cat >/dev/null; else : > unexpected; fi ;;
  compose) "$3" `+op+` --label com.docker.compose.service=app --pull=never localhost/app:1 || exit 0 ;;
  create|run) : > attempted; exit 125 ;;
  *) exit 88 ;;
esac
`)
		if launched, err := plan.Run(t.Context(), launchDoc()); launched || !errors.Is(err, ErrLaunchPartial) {
			t.Fatalf("masked %s: launched=%v err=%v", op, launched, err)
		}
		readLaunchTest(t, plan, "attempted")
		assertNoLaunchFile(t, plan, "unexpected")
	}
}

// TestLaunchProvider probes and launches a trusted provider with simulated Podman.
func TestLaunchProvider(t *testing.T) {
	provider := os.Getenv("FORT_TEST_LAUNCH_PROVIDER")
	if !filepath.IsAbs(provider) {
		t.Skip("set FORT_TEST_LAUNCH_PROVIDER to an absolute podman-compose path")
	}
	t.Setenv("COMPOSE_PROJECT_NAME", "")
	plan := launchFixture(t)
	plan.env = []string{"PATH=" + filepath.Dir(plan.podman) + ":/usr/bin", "HOME=" + t.TempDir(), "TEST_PROVIDER=" + provider}
	fixture := strings.ReplaceAll(launchYAML, "localhost/app:1", "docker.io/library/busybox:1")
	fixture = strings.Replace(fixture, "  app:", "  app:\n    volumes: [pgdata:/data]\n    scale: 2", 1)
	fixture = strings.Replace(fixture, "  helper:", "  helper:\n    container_name: fixed-helper", 1)
	writeTestFile(t, plan.podman, `#!/bin/sh
set -eu
if [ "$1" = --remote=false ]; then shift; fi
case "$1" in
  compose) shift; exec "$TEST_PROVIDER" "$@" ;;
  --version) echo "podman version $TEST_RUNTIME" ;;
  ps) case "$*" in *json*) echo '[]';; esac ;;
  volume|network|start) exit 0 ;;
  run|create)
    for arg do
      case "$arg" in
        --name=*_app_1|--name=*_app_2|--name=fixed-helper)
          printf '%s\000' "$@" > "record-${arg#*=}"; exit 0 ;;
      esac
    done
    exit 125 ;;
  *) : > unexpected; exit 125 ;;
esac
`, 0o700)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for _, runtime := range []string{"5.4.2", "6.2.1"} {
		plan.env = append(plan.env, "TEST_RUNTIME="+runtime)
		if err := plan.CheckProvider(ctx); err != nil {
			t.Fatalf("provider probe with Podman %s: %v", runtime, err)
		}
		for _, gen := range []string{"first", "rotated"} {
			data := fixture + "volumes:\n  pgdata: {}\n"
			wantProject := filepath.Base(plan.dir)
			if runtime == "6.2.1" {
				data = "name: existing-app\n" + data
				wantProject = "existing-app"
			}
			cfg, err := rewriteWithImages([]byte(data), plan.scope, gen, composeNames{directory: filepath.Base(plan.dir)}, nil)
			if err != nil {
				t.Fatal(err)
			}
			plan.config = cfg
			path, cleanup, err := plan.localDelegate(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if out, err := plan.composeUp(ctx, path).CombinedOutput(); err != nil {
				t.Fatalf("provider: %v: %s", err, out)
			}
			assertNoLaunchFile(t, plan, "unexpected")
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), "failed")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("delegate rejected a provider operation")
			}
			if len(cfg.containers) != 3 {
				t.Fatal("expected two replicas and one helper")
			}
			for name, want := range cfg.containers {
				args := strings.Split(readLaunchTest(t, plan, "record-"+name), "\x00")
				for _, label := range []string{composeProjectLabel + "=" + wantProject, dockerProjectLabel + "=" + wantProject, scopeLabel + "=" + plan.scope, serviceLabel + "=" + want.service, replicaLabel + "=" + want.number, generationLabel + "=" + gen} {
					if !slices.Contains(args, label) {
						t.Fatalf("%s missing %s in %q", name, label, args)
					}
				}
				if want.service == "app" && !slices.ContainsFunc(args, func(arg string) bool {
					return strings.HasPrefix(arg, wantProject+"_pgdata:/data") || strings.Contains(arg, ",source="+wantProject+"_pgdata,")
				}) {
					t.Fatalf("wrong named volume in %q", args)
				}
				if want.service == "helper" && slices.Contains(args, "--secret") {
					t.Fatal("helper received a secret")
				}
				for _, option := range []string{plan.scope + "-" + gen + "-1,type=mount,target=app-token", plan.scope + "-" + gen + "-2,type=env,target=APP_TOKEN", "preexisting"} {
					if want.service == "app" && !slices.Contains(args, option) {
						t.Fatalf("missing %s in %q", option, args)
					}
				}
				if err := os.Remove(filepath.Join(plan.dir, "record-"+name)); err != nil {
					t.Fatal(err)
				}
			}
		}
		plan.env = plan.env[:len(plan.env)-1]
	}
}
