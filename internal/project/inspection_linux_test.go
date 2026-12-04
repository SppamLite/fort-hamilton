package project

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const inspectionTestID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func inspectionFixture(t *testing.T) *Inspection {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+":relative:")
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(bin, "runtime"))
	writeTestFile(t, filepath.Join(dir, "compose.yaml"), "invalid YAML: [", 0o600)
	writeTestFile(t, filepath.Join(bin, "podman"), "#!/bin/sh\n: > unexpected\nexit 99\n", 0o700)
	local, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := PrepareInspection(local)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "unexpected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("PrepareInspection ran Podman: %v", err)
	}
	return inspection
}

func writeInspectionPodman(t *testing.T, p *Inspection, body string) {
	t.Helper()
	writeTestFile(t, p.podman, `#!/bin/sh
set -eu
test "$PATH" = "${0%/*}"
test "$XDG_RUNTIME_DIR" = "$PATH/runtime"
test -z "${SOPS_AGE_KEY+x}${AMBIENT_SECRET+x}${CONTAINER_HOST+x}${CONTAINER_CONNECTION+x}${DOCKER_HOST+x}${PODMAN_COMPOSE_PROVIDER+x}${COMPOSE_FILE+x}${LD_PRELOAD+x}"
test "$1" = --remote=false
shift
if [ "$1" = info ]; then
  test "$#" -eq 3
  test "$2" = --format
  test "$3" = '{{.Host.Security.Rootless}}'
  echo true
  exit
fi
`+body, 0o700)
}

func TestInspectionUsesLaunchScopeThroughComposeSymlink(t *testing.T) {
	launch := launchFixture(t)
	path := filepath.Join(launch.dir, "compose.yaml")
	alias := t.TempDir()
	if err := os.Symlink(path, filepath.Join(alias, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	local, err := Discover(alias)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := PrepareInspection(local)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(path))
	want := fmt.Sprintf("fort-%x", hash[:16])
	if launch.Name() != want || inspection.Name() != want || inspection.dir != launch.dir {
		t.Fatalf("launch name = %q, inspection = %q in %q; want %q in %q", launch.Name(), inspection.Name(), inspection.dir, want, launch.dir)
	}
}

func TestInspectionContainers(t *testing.T) {
	for _, key := range []string{"SOPS_AGE_KEY", "AMBIENT_SECRET", "CONTAINER_HOST", "CONTAINER_CONNECTION", "DOCKER_HOST", "PODMAN_COMPOSE_PROVIDER", "COMPOSE_FILE", "LD_PRELOAD"} {
		t.Setenv(key, "not forwarded")
	}
	p := inspectionFixture(t)
	stoppedID := strings.Repeat("a", 64)
	writeInspectionPodman(t, p, fmt.Sprintf(`
test "$#" -eq 6
test "$1" = ps
test "$2" = --all
test "$3" = --filter
test "$4" = 'label=io.podman.compose.project=%[1]s'
test "$5" = --format
test "$6" = json
/bin/cat <<'JSON'
[
  {"Id":"%[2]s","Names":["z-app","alias"],"State":"running","Labels":{"io.podman.compose.project":"%[1]s"}},
  {"Id":"%[3]s","Names":["a-stopped"],"State":"exited","Labels":{"io.podman.compose.project":"%[1]s"}},
  {"Id":"%[2]s","Names":["unrelated"],"State":"running","Labels":{"io.podman.compose.project":"%[1]s-extra"}},
  {"Id":"%[2]s","Names":["unlabeled"],"State":"running","Labels":{}},
  {"Id":"%[2]s","Names":["infra"],"State":"running","Labels":{"io.podman.compose.project":"%[1]s"},"IsInfra":true},
  {"Id":"0123456789ab","Names":["truncated"],"State":"running","Labels":{"io.podman.compose.project":"%[1]s"}},
  {"Id":"%[4]s","Names":["invalid"],"State":"running","Labels":{"io.podman.compose.project":"%[1]s"}}
]
JSON
`, p.Name(), inspectionTestID, stoppedID, strings.Repeat("z", 64)))
	got, err := p.Containers(t.Context())
	want := []Container{
		{Name: "a-stopped", State: "exited", id: stoppedID, inspection: p},
		{Name: "z-app", State: "running", id: inspectionTestID, inspection: p},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Containers = %+v, %v; want %+v", got, err, want)
	}
}

func TestInspectionContainersEmptyAndFailures(t *testing.T) {
	for _, tc := range []struct{ name, reply, want string }{
		{"empty", `echo '[]'`, ""},
		{"only unrelated", `echo '[{"Id":"` + inspectionTestID + `","Names":["other"],"Labels":{"io.podman.compose.project":"different"}}]'`, ""},
		{"invalid JSON", `echo 'private diagnostic'`, "could not decode the Podman container list"},
		{"command error", `echo 'private diagnostic' >&2; exit 23`, "could not list project containers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := inspectionFixture(t)
			writeInspectionPodman(t, p, "test \"$1\" = ps\n"+tc.reply+"\n")
			got, err := p.Containers(t.Context())
			if len(got) != 0 || (tc.want == "" && err != nil) || (tc.want != "" && (err == nil || err.Error() != tc.want)) {
				t.Fatalf("Containers = %+v, %v; want no rows and error %q", got, err, tc.want)
			}
		})
	}
}

func TestInspectionRejectsRootfulStore(t *testing.T) {
	p := inspectionFixture(t)
	writeTestFile(t, p.podman, `#!/bin/sh
if [ "$2" != info ]; then
  : > unexpected
  exit 1
fi
echo 'private diagnostic' >&2
echo false
`, 0o700)
	selected := Container{id: inspectionTestID, inspection: p}
	_, listErr := p.Containers(t.Context())
	logErr := p.Logs(t.Context(), selected, false, io.Discard)
	for _, err := range []error{listErr, logErr} {
		if err == nil || err.Error() != "inspection needs a working local rootless Podman store" {
			t.Fatalf("unexpected store check result: %v", err)
		}
	}
	if _, err := os.Stat(filepath.Join(p.dir, "unexpected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ran a container command after failed store check: %v", err)
	}
}

func TestInspectionLogsUseOnlySelectedID(t *testing.T) {
	p := inspectionFixture(t)
	writeInspectionPodman(t, p, fmt.Sprintf(`
case "$1" in
  ps) echo '[{"Id":"%[1]s","Names":["service"],"Labels":{"io.podman.compose.project":"%[2]s"}}]';;
  logs)
    test "$2" = --tail
    test "$3" = 100
    if [ "$#" -eq 5 ]; then
      test "$4" = --follow
      shift
      echo follow
    else
      test "$#" -eq 4
    fi
    test "$4" = '%[1]s'
    echo stdout
    echo stderr >&2;;
  *) exit 99;;
esac
`, inspectionTestID, p.Name()))
	containers, err := p.Containers(t.Context())
	if err != nil || len(containers) != 1 {
		t.Fatalf("Containers = %+v, %v; want one row", containers, err)
	}
	selected := containers[0]
	selected.Name, selected.State = "--latest", "--since"
	for _, follow := range []bool{false, true} {
		var out bytes.Buffer
		want := "stdout\nstderr\n"
		if follow {
			want = "follow\n" + want
		}
		if err := p.Logs(t.Context(), selected, follow, &out); err != nil || out.String() != want {
			t.Fatalf("Logs (follow %t) = %q, %v; want %q", follow, out.String(), err, want)
		}
	}
	for _, invalid := range []Container{{Name: "--latest"}, {id: inspectionTestID, inspection: &Inspection{}}, {id: "--latest", inspection: p}} {
		if err := p.Logs(t.Context(), invalid, false, io.Discard); err == nil || err.Error() != "select a container from this project's list" {
			t.Fatalf("invalid selection = %v", err)
		}
	}
}

func TestInspectionLogsFailureAndCancellation(t *testing.T) {
	p := inspectionFixture(t)
	selected := Container{id: inspectionTestID, inspection: p}
	writeInspectionPodman(t, p, `test "$1" = logs; echo 'private diagnostic' >&2; exit 23`+"\n")
	if err := p.Logs(t.Context(), selected, false, io.Discard); err == nil || err.Error() != "could not read project container logs" {
		t.Fatalf("failed Logs error = %v", err)
	}
	writeInspectionPodman(t, p, "test \"$1\" = logs\n: > following\n/bin/sleep 60\n")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- p.Logs(ctx, selected, true, io.Discard) }()
	waitForLaunchTest(t, "logs to start", func() bool {
		_, err := os.Stat(filepath.Join(p.dir, "following"))
		return err == nil
	})
	cancel()
	if err := waitForLaunchResult(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Logs error = %v", err)
	}
}
