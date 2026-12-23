package tui

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// Ultraviolet would silently remove these sequences from a pasted value.
func TestCheckedInputMarksPastedEscapes(t *testing.T) {
	const input = "\x1b[A" + pasteStart + "a\x1b[31mb\x1b]0;x\a\x1b\x1b[20" + pasteEnd + "\x1b[B"
	const want = "\x1b[A" + pasteStart + "a\x00[31mb\x00]0;x\a\x00\x00[20" + pasteEnd + "\x1b[B"
	for name, src := range map[string]io.Reader{
		"whole": strings.NewReader(input),
		"split": iotest.OneByteReader(strings.NewReader(input)),
	} {
		got, err := io.ReadAll(&checkedInput{src: src})
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
}
