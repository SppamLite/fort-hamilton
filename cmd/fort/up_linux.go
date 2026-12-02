package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/project"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/secrets/sops"
)

func up(args []string, stdout, stderr io.Writer) int {
	if slices.Equal(args, []string{"--help"}) || slices.Equal(args, []string{"-h"}) {
		_, _ = fmt.Fprintln(stdout, usage)
		return 0
	}
	// Keep the old spelling working; there is no foreground launch mode.
	if len(args) != 0 && !slices.Equal(args, []string{"-d"}) {
		return upError(stderr, 2, errors.New("run fort up from the project directory"))
	}
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return upError(stderr, 1, errors.New("launch needs an interactive terminal for confirmation and unlock"))
	}
	local, err := project.Discover("")
	if err != nil {
		return upError(stderr, 1, errors.New("could not open the current project directory"))
	}
	plan, err := project.PrepareLaunch(local)
	if err != nil {
		return upError(stderr, 1, err)
	}
	_, _ = fmt.Fprintf(stdout, "Project: %s\nCompose: %q\nEncrypted file: %q\nSelected Compose secrets: %d\nOnly launch trusted Compose files. Services may access the host or be recreated.\n",
		plan.Name(), local.Compose.Path, local.Encrypted.Path, plan.SecretCount())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	id, err := confirmAndUnlock(ctx, os.Stdin, out)
	if err != nil {
		return upError(stderr, 1, err)
	}
	doc, _, err := secrets.NewFileStore(sops.Codec{}).Open(local.Encrypted.Path, id)
	if err != nil {
		return upError(stderr, 1, errors.New("could not authenticate the encrypted file; check the key and file"))
	}
	defer clear(doc)
	_, _ = fmt.Fprintln(stdout, "Staging selected secrets and starting Compose…")
	launched, err := plan.Run(ctx, doc)
	if !launched {
		return upError(stderr, 1, err)
	}
	_, _ = fmt.Fprintf(stdout, "Compose project %s started. Application health was not checked.\n", plan.Name())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fort up: warning: %v\n", err)
	}
	return 0
}

func upError(stderr io.Writer, status int, err error) int {
	_, _ = fmt.Fprintf(stderr, "fort up: %v\n", err)
	return status
}

func confirmAndUnlock(ctx context.Context, in, out *os.File) (*identity.Identity, error) {
	fd := int(in.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, errors.New("could not prepare the launch terminal")
	}
	defer func() { _ = term.Restore(fd, state) }()
	tty := term.NewTerminal(struct {
		io.Reader
		io.Writer
	}{terminalReader{ctx: ctx, in: in}, out}, "Continue? [y/N] ")
	answer, err := tty.ReadLine()
	if err != nil || !strings.EqualFold(strings.TrimSpace(answer), "y") || ctx.Err() != nil {
		return nil, errors.New("launch canceled; no services were started")
	}
	key, err := tty.ReadPassword("Age key or @recovery-file (hidden): ")
	if err != nil || ctx.Err() != nil {
		return nil, errors.New("launch canceled; no services were started")
	}
	if path, ok := strings.CutPrefix(key, "@"); ok {
		return identity.ReadRecovery(path)
	}
	return identity.Parse(key)
}

// Poll allows an external signal to cancel terminal input and restore its mode.
type terminalReader struct {
	ctx context.Context //nolint:containedctx // The term.Terminal Reader interface cannot accept a context.
	in  *os.File
}

func (r terminalReader) Read(buf []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(r.in.Fd()), Events: unix.POLLIN}} //nolint:gosec // Linux file descriptors fit in int32.
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := unix.Poll(fds, 100)
		if errors.Is(err, unix.EINTR) || (err == nil && n == 0) {
			continue
		}
		if err != nil {
			return 0, err
		}
		return r.in.Read(buf)
	}
}
