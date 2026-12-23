package acceptance

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func interruptLaunch(t *testing.T, binary, project string, env []string, key, phase, action string) {
	t.Helper()
	root := filepath.Dir(project)
	write(t, filepath.Join(root, "pause-"+phase), "")
	paused := filepath.Join(root, "paused")
	sent := false
	interrupt := func(terminal *os.File, fort *os.Process) {
		if sent || !exists(paused) {
			return
		}
		sent = true
		switch action {
		case "Esc":
			_, err := terminal.WriteString("\x1b")
			must(t, err)
		case "Ctrl+C":
			_, err := terminal.WriteString("\x03")
			must(t, err)
		case "SIGHUP":
			must(t, fort.Signal(unix.SIGHUP))
		default:
			t.Fatal("unknown interruption")
		}
	}
	out := driveSession(t, binary, project, env, []string{"up"}, unlockSteps(key), 72, 1, interrupt)
	if !sent || exists(filepath.Join(root, "pause-timeout")) || strings.Contains(out, "health was not checked") {
		t.Fatalf("%s did not interrupt %s", action, phase)
	}
	f, err := os.Open(paused)
	must(t, err)
	defer func() { _ = f.Close() }()
	if unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		t.Fatalf("%s left the %s subprocess running", action, phase)
	}
	must(t, os.Remove(paused))
	attempts, message := selectedSecrets, "staged secrets were retained"
	if phase == "staging" {
		attempts, message = 2, "No services were started"
	}
	if action != "SIGHUP" && !strings.Contains(out, message) {
		t.Fatalf("%s did not report %s cancellation", action, phase)
	}
	staged := filepath.Join(root, "staged")
	if len(read(t, staged)) != attempts {
		t.Fatalf("unexpected secret creation count during %s", phase)
	}
	must(t, os.Remove(staged))
}

// Each retry is a separate invocation with the same approved files and key.
func (p livePodman) checkInterruptions(binary, project string, env []string, key string, retry func()) {
	t := p.t
	before, old := p.containers(""), p.secrets()
	interruptLaunch(t, binary, project, env, key, "staging", "Esc")
	if !slices.Equal(before, p.containers("")) || !slices.Equal(old, p.secrets()) {
		t.Fatal("staging cancellation changed the running generation or left unused secrets")
	}
	p.checkValues(rotatedValue)
	t.Log("Esc during staging: original services and secrets intact")
	for _, action := range []string{"Esc", "Ctrl+C", "SIGHUP"} {
		original := p.container("check")
		old = p.secrets()
		start := time.Now()
		interruptLaunch(t, binary, project, env, key, "observer", action)
		retained := p.checkPartial(original, old)
		retry()
		p.checkValues(rotatedValue)
		t.Logf("%s: interruption and retry through verified application access took %s (downtime upper bound)", action, time.Since(start).Round(time.Millisecond))
		p.checkPruned(retained)
	}
}
