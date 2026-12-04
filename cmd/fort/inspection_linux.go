package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/term"

	"fort-hamilton.sppamlitte.us/internal/project"
)

func inspectServices(name string, args []string, stdout, stderr io.Writer) int {
	if slices.Equal(args, []string{"--help"}) || slices.Equal(args, []string{"-h"}) {
		_, _ = fmt.Fprintln(stdout, usage)
		return 0
	}
	logs := name == "logs"
	follow := logs && slices.Equal(args, []string{"--follow"})
	if len(args) != 0 && !follow {
		return inspectionError(name, stderr, 2, errors.New("invalid arguments; see fort --help"))
	}
	if logs {
		out, ok := stdout.(*os.File)
		if !ok || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
			return inspectionError(name, stderr, 1, errors.New("use an interactive terminal to pick a container"))
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := displayServices(ctx, logs, follow, terminalReader{ctx: ctx, in: os.Stdin}, stdout); err != nil {
		if logs && errors.Is(err, context.Canceled) {
			return 0
		}
		return inspectionError(name, stderr, 1, err)
	}
	return 0
}

func displayServices(ctx context.Context, logs, follow bool, in io.Reader, out io.Writer) error {
	local, err := project.Discover("")
	if err != nil {
		return errors.New("could not open the current project directory")
	}
	inspection, err := project.PrepareInspection(local)
	if err != nil {
		return err
	}
	containers, err := inspection.Containers(ctx)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Project: %s\n", inspection.Name())
	if len(containers) == 0 {
		_, _ = fmt.Fprintln(out, "No containers found. Run fort up to start this project.")
		return nil
	}
	for i, c := range containers {
		if logs {
			_, _ = fmt.Fprintf(out, "%d. ", i+1)
		}
		_, _ = fmt.Fprintf(out, "%q  [%s]\n", c.Name, displayContainerState(c.State))
	}
	if !logs {
		return nil
	}
	index, selected, err := selectContainer(in, out, len(containers))
	if err != nil || !selected {
		return err
	}
	viewer := "Recent logs"
	if follow {
		viewer = "Following logs (Ctrl+C to stop)"
	}
	_, _ = fmt.Fprintf(out, "\n%s for %q:\n", viewer, containers[index].Name)
	return inspection.Logs(ctx, containers[index], follow, out)
}

func displayContainerState(state string) string {
	switch state {
	case "", "unknown":
		return "unknown"
	case "configured", "created", "initialized", "running", "stopped", "paused", "exited", "removing", "stopping":
		return state
	default:
		return strconv.Quote(state)
	}
}

func selectContainer(in io.Reader, out io.Writer, count int) (int, bool, error) {
	input := bufio.NewScanner(in)
	for {
		if _, err := fmt.Fprint(out, "Container number (Enter to cancel): "); err != nil {
			return 0, false, errors.New("could not write the container prompt")
		}
		if !input.Scan() {
			if err := input.Err(); err != nil {
				if errors.Is(err, context.Canceled) {
					return 0, false, err
				}
				return 0, false, errors.New("could not read the container number")
			}
			return 0, false, nil
		}
		line := strings.TrimSpace(input.Text())
		if line == "" {
			return 0, false, nil
		}
		if number, err := strconv.Atoi(line); err == nil && number >= 1 && number <= count {
			return number - 1, true, nil
		}
		_, _ = fmt.Fprintf(out, "Enter a number from 1 to %d.\n", count)
	}
}

func inspectionError(name string, stderr io.Writer, status int, err error) int {
	_, _ = fmt.Fprintf(stderr, "fort %s: %v\n", name, err)
	return status
}
