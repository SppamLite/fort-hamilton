package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"golang.org/x/term"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/tui"
)

const usage = `Fort Hamilton — Your secrets. Your machine.

Usage:
  fort
  fort init
  fort key
  fort rotate [--new-key]
  fort rename-key NAME
  fort up
  fort status
  fort logs [--follow]
  fort --help | --version

Run fort to open the project home and edit secrets in the current directory.
Run fort init to name a key pair, save the private key and create .fort.json.
Run fort key to inspect the key name, fingerprint and full public key.
Run fort rotate to refresh .fort.json with the same key pair, or --new-key to generate a replacement pair.
Run fort rename-key NAME to change the key name in .fort.json, not the private key file.
Run fort up to start services detached. It needs compose.yaml and .fort.json.
At unlock, paste the private key or enter @path to a private key file.
Run fort status to list project containers, including stopped containers.
Run fort logs to pick a container and read its recent logs. Use --follow to wait for new lines.`

var version = "development"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return interactive("fort", tui.Config{}, stdout, stderr)
	}
	name, options := args[0], args[1:]
	switch name {
	case "--version":
		if len(options) == 0 {
			_, _ = fmt.Fprintf(stdout, "fort (%s)\n", version)
			return 0
		}
	case "--help", "-h":
		if len(options) == 0 {
			_, _ = fmt.Fprintln(stdout, usage)
			return 0
		}
	case "status", "logs":
		return inspectServices(name, options, stdout, stderr)
	case "init", "up", "rotate", "rename-key", "key":
		if slices.Equal(options, []string{"--help"}) || slices.Equal(options, []string{"-h"}) {
			_, _ = fmt.Fprintln(stdout, usage)
			return 0
		}
		var config tui.Config
		switch {
		case name == "key" && len(options) == 0:
			return keyDetails(stdout, stderr)
		case name == "init" && len(options) == 0:
			config.Command = tui.Initialize
		case name == "up" && (len(options) == 0 || slices.Equal(options, []string{"-d"})):
			config.Command = tui.Up
		case name == "rotate" && len(options) == 0:
			config.Command = tui.Rotate
		case name == "rotate" && slices.Equal(options, []string{"--new-key"}):
			config.Command = tui.ReplaceKey
		case name == "rename-key" && len(options) == 1:
			if err := identity.ValidateName(options[0]); err != nil {
				_, _ = fmt.Fprintf(stderr, "fort rename-key: %v\n", err)
				return 2
			}
			config.Command, config.NewName = tui.RenameKey, options[0]
		default:
			// Never echo invalid arguments, which may include a private key.
			_, _ = fmt.Fprintf(stderr, "fort %s: invalid arguments; see fort --help\n", name)
			return 2
		}
		return interactive("fort "+name, config, stdout, stderr)
	}
	_, _ = fmt.Fprintln(stderr, "fort: unsupported arguments; see fort --help")
	return 2
}

func interactive(label string, config tui.Config, stdout, stderr io.Writer) int {
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
		_, _ = fmt.Fprintf(stderr, "%s: this command needs an interactive terminal; see fort --help\n", label)
		return 1
	}
	local, err := project.Discover("")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: could not open the current project directory\n", label)
		return 1
	}
	if config.Command == tui.Initialize && local.Encrypted.Status != project.FileMissing {
		_, _ = fmt.Fprintln(stderr, "fort init: .fort.json already exists; no files changed")
		return 1
	}
	config.Project = local
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := tui.Run(ctx, config, secrets.FileStore{}, os.Stdin, out); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", label, err)
		return 1
	}
	return 0
}

func keyDetails(stdout, stderr io.Writer) int {
	info, err := (secrets.FileStore{}).Inspect(project.DefaultEncryptedName)
	if err == nil {
		err = identity.ValidateName(info.Name)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fort key: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "Key details from .fort.json (not verified)\nKey name: %s\nFingerprint: %s\nPublic key: %s\n",
		info.Name, identity.Fingerprint(info.PublicKey), info.PublicKey)
	return 0
}
