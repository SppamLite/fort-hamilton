package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"fort-hamilton.sppamlitte.us/internal/app"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/secrets/sops"
	"fort-hamilton.sppamlitte.us/internal/tui"
)

const usage = `Fort Hamilton — Your secrets. Your machine.

Usage:
  fort [--file PATH] [--compose PATH]
  fort init --recipient AGE [--recipient AGE ...] [--file PATH]
  fort --help | --version

Run fort to open the project home in the current directory.
init creates an empty SOPS JSON file. Use public age recipients only.`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		fmt.Fprintln(stdout, usage)
	case len(args) == 1 && args[0] == "--version":
		fmt.Fprintln(stdout, "fort (development)")
	case len(args) != 0 && args[0] == "init":
		return initFile(args[1:], stdout, stderr)
	case len(args) == 0 || strings.HasPrefix(args[0], "-"):
		return openHome(args, stdout, stderr)
	default:
		fmt.Fprintln(stderr, "fort: unsupported arguments; see fort --help")
		return 2
	}
	return 0
}

func openHome(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fort", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	file := flags.String("file", "", "encrypted file path")
	compose := flags.String("compose", "", "Compose file path")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, usage)
		return 0
	} else if err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "fort: invalid arguments; see fort --help")
		return 2
	}
	out, isFile := stdout.(*os.File)
	if !isFile || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
		fmt.Fprintln(stderr, "fort: the project home needs an interactive terminal; see fort --help")
		return 1
	}
	local, err := project.Discover("", *file, *compose)
	if err != nil {
		fmt.Fprintln(stderr, "fort: could not open the current project directory")
		return 1
	}
	config := tui.Config{Project: local, FileOverride: *file, ComposeOverride: *compose}
	store := secrets.NewFileStore(sops.Codec{})
	if err := tui.Run(context.Background(), config, store, os.Stdin, stdout); err != nil {
		fmt.Fprintln(stderr, "fort: terminal session ended unexpectedly")
		return 1
	}
	return 0
}

func initFile(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fort init", flag.ContinueOnError)
	// Flag errors can echo user input, including a mistaken private key.
	flags.SetOutput(io.Discard)
	path := flags.String("file", "sops.json", "encrypted file path")
	var recipients []string
	flags.Func("recipient", "public age recipient (repeatable)", func(input string) error {
		recipients = append(recipients, input)
		return nil
	})
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, usage)
		return 0
	} else if err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "fort init: invalid arguments; see fort --help")
		return 2
	}

	editor, err := app.NewEditor(secrets.NewFileStore(sops.Codec{}), *path, recipients)
	if err != nil {
		fmt.Fprintf(stderr, "fort init: %v\n", err)
		return 2
	}
	if err := editor.Save(); err != nil {
		if errors.Is(err, os.ErrExist) {
			fmt.Fprintln(stderr, "fort init: file already exists; choose a different path with --file")
		} else {
			fmt.Fprintf(stderr, "fort init: %v\n", err)
		}
		return 1
	}
	fmt.Fprintf(stdout, "Created %q. Keep a recovery copy of an authorized private age identity.\n", *path)
	return 0
}
