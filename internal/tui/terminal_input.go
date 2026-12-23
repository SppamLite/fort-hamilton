package tui

import (
	"bytes"
	"io"
	"os"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// Keep the file descriptor available for raw mode and cancellable reads.
type terminalFile struct {
	*os.File
	decoder *checkedInput
}

func (f terminalFile) Read(p []byte) (int, error) { return f.decoder.Read(p) }

func terminalInput(r io.Reader) io.Reader {
	if r == nil {
		return nil
	}
	in := &checkedInput{src: r}
	if f, ok := r.(*os.File); ok {
		in.waitEscape = func() (bool, error) { return escapeContinuation(f) }
		return terminalFile{f, in}
	}
	return in
}

const (
	pasteStart    = "\x1b[200~"
	pasteEnd      = "\x1b[201~"
	escapeKey     = "\x1b[27u" // Unambiguous Escape in the CSI-u key protocol.
	rejectedPaste = "\x00"
)

type checkedInput struct {
	src                          io.Reader
	waitEscape                   func() (bool, error)
	partial                      [len(pasteStart) - 1]byte
	pending                      int
	lateEscape, pasting, discard bool
	err                          error
}

// Keep both paste markers whole before handing them to Ultraviolet. Its
// escape timeout can otherwise turn the rest of a marker into ordinary input.
func (in *checkedInput) Read(p []byte) (int, error) {
	// Leave room to encode a bare Esc and to mark a rejected paste with NUL.
	const reserve = len(escapeKey) - 1 + len(rejectedPaste)
	if len(p) < reserve+len(pasteStart) {
		return 0, io.ErrShortBuffer
	}
	if in.err != nil {
		return 0, in.err
	}
	raw := p[reserve:]
	start := copy(raw, in.partial[:in.pending])
	in.pending = 0
	n, err := in.src.Read(raw[start:])
	in.err = err
	data := raw[:start+n]
	out := p[:0]
	for len(data) > 0 {
		if data[0] == '\x1b' {
			marker := pasteStart
			if in.pasting {
				marker = pasteEnd
			}
			if bytes.HasPrefix(data, []byte(marker)) {
				if in.pasting {
					in.pasting, in.discard = false, false
					out = append(out, pasteEnd...)
				} else {
					in.pasting, in.discard = true, in.lateEscape
					out = append(out, pasteStart...)
					if in.discard {
						out = append(out, rejectedPaste...)
					}
				}
				in.lateEscape = false
				data = data[len(marker):]
				continue
			}
			if err == nil && bytes.HasPrefix([]byte(marker), data) {
				in.pending = copy(in.partial[:], data)
				if len(data) == 1 && !in.pasting && !in.lateEscape && in.waitEscape != nil {
					ready, waitErr := in.waitEscape()
					if waitErr != nil {
						return 0, waitErr
					}
					if !ready {
						// Esc and the first byte of a paste are identical. If Esc
						// already went through, consume any late paste in full.
						in.lateEscape = true
						out = append(out, escapeKey...)
					}
				}
				break
			}
			if in.lateEscape {
				in.lateEscape = false
				data = data[1:]
				continue
			}
		}
		if err == nil && !utf8.FullRune(data) {
			in.pending = copy(in.partial[:], data)
			break
		}
		r, size := utf8.DecodeRune(data)
		if !in.discard {
			// Ultraviolet drops these bytes. Make the value field reject
			// the input instead of accepting a changed value.
			if r == utf8.RuneError || (in.pasting && r == '\x1b') {
				out = append(out, 0)
			} else {
				out = append(out, data[:size]...)
			}
		}
		data = data[size:]
	}
	if len(out) != 0 {
		return len(out), nil
	}
	return 0, err
}

func escapeContinuation(f *os.File) (bool, error) {
	fd := f.Fd()
	if fd > 1<<31-1 {
		return false, os.ErrInvalid
	}
	poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	// Wait only for a lone Esc. A confirmed marker prefix uses the normal
	// cancellable terminal read, so a slow link cannot expire that prefix.
	deadline := time.Now().Add(50 * time.Millisecond)
	for remaining := time.Until(deadline); remaining > 0; remaining = time.Until(deadline) {
		n, err := unix.Poll(poll, int((remaining+time.Millisecond-1)/time.Millisecond))
		if err != unix.EINTR {
			return n > 0, err
		}
	}
	return false, nil
}
