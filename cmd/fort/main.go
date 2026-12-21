package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/tui"
)

const usage = `Fort Hamilton — Your secrets. Your machine.

Usage:
  fort
  fort up
  fort --help | --version

Run fort in your project directory to create and edit secrets, manage keys,
and view container status and logs.
Run fort up to start services detached. The current directory needs
compose.yaml and exactly one encrypted document (.fort.json or <name>.fort.json).
Review the images and secret destinations. Press y on the last page to confirm.
At the masked prompt, paste the private key. Keep the key file off the server.`

var version = "development"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return interactive("fort", tui.Home, stdout, stderr)
	}
	if len(args) == 1 {
		switch args[0] {
		case "up":
			return interactive("fort up", tui.Up, stdout, stderr)
		case "--help":
			_, _ = fmt.Fprintln(stdout, usage)
			return 0
		case "--version":
			_, _ = fmt.Fprintf(stdout, "fort (%s)\n", version)
			return 0
		}
	}
	// Never echo invalid arguments, which may include a private key.
	_, _ = fmt.Fprintln(stderr, "fort: unsupported arguments; see fort --help")
	return 2
}

func interactive(label string, command tui.Command, stdout, stderr io.Writer) int {
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
		_, _ = fmt.Fprintf(stderr, "%s: this command needs an interactive terminal; see fort --help\n", label)
		return 1
	}
	local, err := project.Discover("")
	if err != nil {
		if !errors.Is(err, project.ErrMultipleEncrypted) {
			err = errors.New("could not open the current project directory")
		}
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", label, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := tui.Run(ctx, tui.Config{Project: local, Command: command}, secrets.FileStore{}, os.Stdin, out); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", label, err)
		return 1
	}
	return 0
}
