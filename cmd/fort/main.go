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
  fort
  fort init --save-key PATH [--file PATH]
  fort init --recipient AGE [--recipient AGE ...] [--file PATH]
  fort up
  fort status
  fort logs [--follow]
  fort --help | --version

Run fort to open the project home in the current directory.
Run fort up to start services detached. It needs compose.yaml and one *.sops.json or sops.json.
Run fort status to list project containers, including stopped containers.
Run fort logs to pick a container and read its recent logs. Use --follow to wait for new lines.
init --save-key generates a private recovery key and creates an empty SOPS JSON file.
Use --recipient only to encrypt for existing public age recipients.`

var version = "development"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// CLI messages are best-effort. The exit status describes the requested operation,
// including when a completed write is followed by a failed confirmation message.
func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		_, _ = fmt.Fprintln(stdout, usage)
	case len(args) == 1 && args[0] == "--version":
		_, _ = fmt.Fprintf(stdout, "fort (%s)\n", version)
	case len(args) != 0 && args[0] == "init":
		return initFile(args[1:], stdout, stderr)
	case len(args) != 0 && args[0] == "up":
		return up(args[1:], stdout, stderr)
	case len(args) != 0 && (args[0] == "status" || args[0] == "logs"):
		return inspectServices(args[0], args[1:], stdout, stderr)
	case len(args) == 0:
		return openHome(stdout, stderr)
	default:
		_, _ = fmt.Fprintln(stderr, "fort: unsupported arguments; see fort --help")
		return 2
	}
	return 0
}

func openHome(stdout, stderr io.Writer) int {
	out, isFile := stdout.(*os.File)
	if !isFile || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
		_, _ = fmt.Fprintln(stderr, "fort: the project home needs an interactive terminal; see fort --help")
		return 1
	}
	local, err := project.Discover("")
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "fort: could not open the current project directory")
		return 1
	}
	config := tui.Config{Project: local}
	store := secrets.NewFileStore(sops.Codec{})
	if err := tui.Run(context.Background(), config, store, os.Stdin, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "fort: terminal session ended unexpectedly")
		return 1
	}
	return 0
}

func initFile(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fort init", flag.ContinueOnError)
	// Flag errors can echo user input, including a mistaken private key.
	flags.SetOutput(io.Discard)
	path := flags.String("file", project.DefaultEncryptedName, "encrypted file path")
	keyPath := flags.String("save-key", "", "new private recovery key file")
	var recipients []string
	flags.Func("recipient", "public age recipient (repeatable)", func(input string) error {
		recipients = append(recipients, input)
		return nil
	})
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(stdout, usage)
		return 0
	} else if err != nil || flags.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "fort init: invalid arguments; see fort --help")
		return 2
	}

	keyFlag := false
	flags.Visit(func(f *flag.Flag) { keyFlag = keyFlag || f.Name == "save-key" })
	if keyFlag && len(recipients) != 0 {
		_, _ = fmt.Fprintln(stderr, "fort init: use --save-key PATH or --recipient, not both")
		return 2
	}
	if keyFlag && (*keyPath == "" || strings.Contains(*keyPath, "AGE-SECRET-KEY-")) {
		_, _ = fmt.Fprintln(stderr, "fort init: --save-key needs a file path, not a private key")
		return 2
	}
	if !keyFlag && len(recipients) == 0 {
		_, _ = fmt.Fprintln(stderr, "fort init: specify --save-key PATH or --recipient, or run fort for interactive setup")
		return 2
	}

	if *path == project.DefaultEncryptedName {
		local, err := project.Discover("")
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "fort init: could not read the current project directory")
			return 1
		}
		if local.Encrypted.Status != project.FileMissing {
			_, _ = fmt.Fprintln(stderr, "fort init: a SOPS file already exists here; keep one file per project directory")
			return 1
		}
	}

	store := secrets.NewFileStore(sops.Codec{})
	var editor *app.Editor
	var err error
	if keyFlag {
		editor, err = app.NewEditorWithRecovery(store, *path, *keyPath)
		if errors.Is(err, os.ErrExist) {
			_, _ = fmt.Fprintln(stderr, "fort init: file already exists; choose a different path with --file")
			return 1
		}
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "fort init: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintf(stdout, "Saved a private recovery key to %q. Keep it separate from the encrypted file.\n", *keyPath)
	} else {
		editor, err = app.NewEditor(store, *path, recipients)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "fort init: %v\n", err)
			return 2
		}
	}
	if err := editor.Save(); err != nil {
		if errors.Is(err, os.ErrExist) {
			_, _ = fmt.Fprintln(stderr, "fort init: file already exists; choose a different path with --file")
		} else {
			_, _ = fmt.Fprintf(stderr, "fort init: %v\n", err)
		}
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "Created %q. Keep a recovery copy of an authorized private age identity.\n", *path)
	return 0
}
