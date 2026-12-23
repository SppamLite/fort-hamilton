package acceptance

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/testpty"
)

const mask = "••••"

// The format hint names the prefix without revealing key material.
const keyPrefixError = "start with AGE-SECRET-KEY-PQ-1"

var keyPrefixNotice = regexp.MustCompile(keyPrefixError + `\b`)

type step struct{ prompt, keys string }

func paste(text string) string { return "\x1b[200~" + text + "\x1b[201~" }

// Never include the transcript or keystrokes in a failure report.
func session(t *testing.T, binary, dir string, env, args []string, steps []step, rows uint16, status int) string {
	t.Helper()
	return driveSession(t, binary, dir, env, args, steps, rows, status, nil)
}

func driveSession(t *testing.T, binary, dir string, env, args []string, steps []step, rows uint16, status int, pollLaunch func(*os.File, *os.Process)) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...) //nolint:gosec // G204: explicitly selected Fort executable under test.
	cmd.Dir, cmd.Env = dir, env
	return driveTerminal(t, ctx, cancel, cmd, steps, rows, status, pollLaunch, io.WriteString)
}

func driveTerminal(t *testing.T, ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd, steps []step, rows uint16, status int, pollLaunch func(*os.File, *os.Process), send func(io.Writer, string) (int, error)) string {
	t.Helper()
	master, terminal := testpty.Open(t, rows, 140)
	defer func() { _ = master.Close() }()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	must(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	must(t, terminal.Close())
	var output strings.Builder
	var buf [16384]byte
	index, offset := 0, 0
	fd := master.Fd()
	if fd > math.MaxInt32 {
		t.Fatal("invalid terminal descriptor")
	}
	poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // G115: checked against MaxInt32 above.
	for {
		if ctx.Err() != nil {
			t.Fatalf("terminal timed out after %d of %d steps", index, len(steps))
		}
		if pollLaunch != nil && index == len(steps) {
			pollLaunch(master, cmd.Process)
		}
		ready, err := unix.Poll(poll, 200)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		must(t, err)
		if ready == 0 {
			continue
		}
		n, err := master.Read(buf[:])
		// Linux returns EIO when the last slave descriptor closes.
		if errors.Is(err, unix.EIO) || errors.Is(err, io.EOF) {
			break
		}
		must(t, err)
		output.Write(buf[:n])
		if index < len(steps) && strings.Contains(output.String()[offset:], steps[index].prompt) {
			_, err = send(master, steps[index].keys)
			must(t, err)
			offset = output.Len()
			index++
		}
	}
	err := cmd.Wait()
	if leaked(keyPrefixNotice.ReplaceAllString(output.String(), "")) {
		t.Fatal("plaintext credential in terminal output")
	}
	if index != len(steps) || cmd.ProcessState.ExitCode() != status {
		t.Fatalf("Fort exited after %d/%d steps with status %d, want %d (%v)", index, len(steps), cmd.ProcessState.ExitCode(), status, err)
	}
	return output.String()
}

func unlockSteps(key string) []step {
	return []step{{"y Confirm", "y"}, {"Enter the private key for fort-smoke:", paste(key)}, {mask, "\r"}}
}

func up(t *testing.T, binary, dir string, env []string, key, expectedError string, wrong bool) {
	t.Helper()
	var steps []step
	if key != "" {
		steps = unlockSteps(key)
	}
	if wrong {
		steps = append(steps, step{"match fort-smoke", "\x1b"})
		expectedError = "fort up: canceled"
	}
	status := 0
	if expectedError != "" {
		status = 1
	}
	out := session(t, binary, dir, env, []string{"up"}, steps, 72, status)
	review, unlock := strings.Index(out, "Confirm launch"), strings.Index(out, "Enter the private key for")
	if key == "" && (review >= 0 || unlock >= 0) {
		t.Fatal("preflight reached review or unlock")
	}
	if key != "" && (review < 0 || unlock <= review) {
		t.Fatal("expected launch review before unlock")
	}
	if !strings.Contains(out, expectedError) {
		t.Fatalf("missing launch error %q", expectedError)
	}
	if status == 0 && (!strings.Contains(out, "health was not checked") || strings.Contains(out, "Warning:")) {
		t.Fatal("expected a successful launch without warnings")
	}
}
