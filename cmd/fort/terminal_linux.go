package main

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Poll allows an external signal to cancel terminal input and restore its mode.
type terminalReader struct {
	ctx context.Context //nolint:containedctx // The io.Reader interface cannot accept a context.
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
