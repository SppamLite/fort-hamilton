package tui

import (
	"bytes"
	"io"
	"os"
	"unicode/utf8"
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
		return terminalFile{f, in}
	}
	return in
}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

type checkedInput struct {
	src     io.Reader
	partial []byte
	started int // Bytes of pasteStart seen so far.
	pasting bool
}

// Ultraviolet drops RuneError in both raw and bracketed input, and escape
// sequences inside a bracketed paste. Signal them with NUL instead: the value
// field rejects Ctrl+Space and pasted NUL. Keep incomplete UTF-8 and paste end
// markers across reads without reading ahead on the TTY.
func (in *checkedInput) Read(p []byte) (int, error) {
	if len(p) < len(pasteEnd) {
		return 0, io.ErrShortBuffer
	}
	start := copy(p, in.partial)
	in.partial = in.partial[:0]
	n, err := in.src.Read(p[start:])
	data := p[:start+n]
	written := 0
	for len(data) > 0 {
		if err == nil && !utf8.FullRune(data) {
			in.partial = append(in.partial, data...)
			break
		}
		r, size := utf8.DecodeRune(data)
		dropped := r == utf8.RuneError
		switch {
		case !in.pasting:
			switch data[0] {
			case pasteStart[in.started]:
				in.started++
			case pasteStart[0]:
				in.started = 1
			default:
				in.started = 0
			}
			if in.started == len(pasteStart) {
				in.started, in.pasting = 0, true
			}
		case r == '\x1b':
			if err == nil && len(data) < len(pasteEnd) && bytes.HasPrefix([]byte(pasteEnd), data) {
				in.partial = append(in.partial, data...)
				return written, nil
			}
			if bytes.HasPrefix(data, []byte(pasteEnd)) {
				in.pasting, size = false, len(pasteEnd)
			} else {
				dropped = true
			}
		}
		if dropped {
			p[written] = 0
			written++
		} else {
			written += copy(p[written:], data[:size])
		}
		data = data[size:]
	}
	return written, err
}
