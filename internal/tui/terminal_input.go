package tui

import (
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

type checkedInput struct {
	src     io.Reader
	partial []byte
}

// Ultraviolet drops RuneError in both raw and bracketed input. Signal it
// with NUL instead: the value field rejects Ctrl+Space and pasted NUL.
// Keep incomplete UTF-8 across reads without reading ahead on the TTY.
func (in *checkedInput) Read(p []byte) (int, error) {
	if len(p) < utf8.UTFMax {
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
		if r == utf8.RuneError {
			p[written] = 0
			written++
		} else {
			written += copy(p[written:], data[:size])
		}
		data = data[size:]
	}
	return written, err
}
