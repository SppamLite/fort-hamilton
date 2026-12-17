package secrets

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	maxDotenvSize   = 8 << 20
	dotenvSpace     = " \t"
	dotenvValueSize = "value exceeds 1 MiB"
)

// ParseDotenv reads a UTF-8 dotenv file, without shell evaluation or environment
// access. It preserves assignment order. On error it returns no document and
// reports the physical source line without including input or reader errors.
//
// Lines end in LF or CRLF; the final line need not be terminated. NUL and bare
// CR are invalid. Blank lines and lines starting with # (after spaces or tabs)
// are ignored. Assignments are KEY=VALUE, optionally preceded by "export"
// followed by at least one space or tab. Spaces and tabs are allowed at the
// start of the line and around =. Keys follow the Document rules.
//
// Values are empty, a single unquoted token, or one single- or double-quoted
// string. An inline comment must be separated by a space or tab; a # directly
// after = or inside an unquoted token is literal. After a value, only spaces,
// tabs, and an optional comment are allowed. Quoted values preserve whitespace,
// with physical LF and CRLF both becoming LF. Single quotes are entirely
// literal (no escapes); double quotes recognize backslash, double quote, dollar,
// backtick, and the letter escapes a, b, f, n, r, t, and v after a backslash.
// Unknown escapes and backslash-newline continuations are rejected.
//
// In unquoted and double-quoted values, bare backticks and dollars followed by
// an ASCII letter, digit, underscore, or one of {([*@#?-$! are rejected.
// Other dollars are literal. Unquoted values also reject quotes, backslashes,
// the operators ;&|<>() and a tilde at the start or just after a colon. No
// globbing or other expansions are performed. Use quotes to disambiguate
// literal data. The input is limited to 8 MiB, in addition to Document limits.
func ParseDotenv(r io.Reader) (Document, error) {
	p := dotenvReader{r: bufio.NewReader(io.LimitReader(r, maxDotenvSize+1))}
	var doc Document
	seen := make(map[string]int)
	total := 0
	for {
		text, err := p.readLine()
		if errors.Is(err, io.EOF) {
			return doc, nil
		}
		if err != nil {
			return nil, err
		}
		text = bytes.TrimLeft(text, dotenvSpace)
		if len(text) == 0 || text[0] == '#' {
			continue
		}
		line := p.line
		if rest, ok := bytes.CutPrefix(text, []byte("export")); ok && len(rest) > 0 && isDotenvSpace(rest[0]) {
			// "export = value" assigns to the key named export.
			if rest = bytes.TrimLeft(rest, dotenvSpace); len(rest) > 0 && rest[0] != '=' {
				text = rest
			}
		}
		name, raw, ok := bytes.Cut(text, []byte("="))
		if !ok {
			return nil, dotenvError(line, "expected a key=value assignment")
		}
		key := string(bytes.TrimRight(name, dotenvSpace))
		if !validVariable(key) {
			return nil, dotenvError(line, "invalid key; expected an ASCII identifier of at most 255 bytes")
		}
		if first, duplicate := seen[key]; duplicate {
			return nil, fmt.Errorf("dotenv line %d: duplicate key (first assigned on line %d)", line, first)
		}
		if len(doc) == maxEntries {
			return nil, fmt.Errorf("dotenv line %d: environment exceeds %d entries", line, maxEntries)
		}
		value, err := p.value(raw)
		if err != nil {
			return nil, err
		}
		total += len(key) + len(value)
		if total > maxEnvironment {
			return nil, dotenvError(line, "environment exceeds 8 MiB")
		}
		seen[key] = line
		doc = append(doc, Entry{Key: key, Value: value})
	}
}

type dotenvReader struct {
	r    *bufio.Reader
	line int
	size int
	eof  bool
}

func (p *dotenvReader) readLine() ([]byte, error) {
	if p.eof {
		return nil, io.EOF
	}
	text, err := p.r.ReadBytes('\n')
	if err == io.EOF {
		p.eof = true
		if len(text) == 0 {
			return nil, io.EOF
		}
	}
	p.line++
	p.size += len(text)
	if p.size > maxDotenvSize {
		return nil, dotenvError(p.line, "input exceeds 8 MiB")
	}
	if err != nil && err != io.EOF {
		return nil, dotenvError(p.line, "could not read input")
	}
	if text, ok := bytes.CutSuffix(text, []byte("\n")); ok {
		return checkDotenvLine(bytes.TrimSuffix(text, []byte("\r")), p.line)
	}
	return checkDotenvLine(text, p.line)
}

func checkDotenvLine(text []byte, line int) ([]byte, error) {
	switch {
	case bytes.IndexByte(text, '\r') >= 0:
		return nil, dotenvError(line, "bare carriage return")
	case bytes.IndexByte(text, 0) >= 0:
		return nil, dotenvError(line, "NUL byte")
	case !utf8.Valid(text):
		return nil, dotenvError(line, "invalid UTF-8")
	default:
		return text, nil
	}
}

func (p *dotenvReader) value(raw []byte) (string, error) {
	text := bytes.TrimLeft(raw, dotenvSpace)
	if len(text) == 0 || (len(text) < len(raw) && text[0] == '#') {
		return "", nil
	}
	if text[0] == '\'' || text[0] == '"' {
		return p.quoted(text)
	}
	end := bytes.IndexAny(text, dotenvSpace)
	if end < 0 {
		end = len(text)
	}
	if !dotenvValueEnd(text[end:]) {
		return "", dotenvError(p.line, "unexpected text after unquoted value; quote values containing whitespace")
	}
	word := text[:end]
	if len(word) > maxValue {
		return "", dotenvError(p.line, dotenvValueSize)
	}
	for i, c := range word {
		switch c {
		case '`':
			return "", dotenvError(p.line, "command substitution is not supported")
		case '$':
			if dotenvExpansion(word[i+1:]) {
				return "", dotenvError(p.line, "dollar expansion is not supported")
			}
		case '\'', '"', '\\', ';', '&', '|', '<', '>', '(', ')':
			return "", dotenvError(p.line, "unsupported unquoted syntax; quote literal values")
		case '~':
			if i == 0 || word[i-1] == ':' {
				return "", dotenvError(p.line, "unquoted tilde expansion is not supported")
			}
		}
	}
	return string(word), nil
}

func (p *dotenvReader) quoted(text []byte) (string, error) {
	quote, openingLine := text[0], p.line
	text = text[1:]
	var value strings.Builder
	for {
		for i := 0; i < len(text); i++ {
			c := text[i]
			if c == quote {
				if !dotenvValueEnd(text[i+1:]) {
					return "", dotenvError(p.line, "unexpected text after quoted value")
				}
				return value.String(), nil
			}
			if quote == '"' {
				switch c {
				case '`':
					return "", dotenvError(p.line, "command substitution is not supported")
				case '$':
					if dotenvExpansion(text[i+1:]) {
						return "", dotenvError(p.line, "dollar expansion is not supported")
					}
				case '\\':
					i++
					if i == len(text) {
						return "", dotenvError(p.line, "incomplete double-quoted escape; continuations are not supported")
					}
					const escapes = "\\\"$`abfnrtv"
					const decoded = "\\\"$`\a\b\f\n\r\t\v"
					j := strings.IndexByte(escapes, text[i])
					if j < 0 {
						return "", dotenvError(p.line, "unsupported double-quoted escape")
					}
					c = decoded[j]
				}
			}
			_ = value.WriteByte(c)
			if value.Len() > maxValue {
				return "", dotenvError(p.line, dotenvValueSize)
			}
		}
		line := p.line
		next, err := p.readLine()
		if errors.Is(err, io.EOF) {
			return "", dotenvError(openingLine, "unterminated quoted value")
		}
		if err != nil {
			return "", err
		}
		_ = value.WriteByte('\n')
		if value.Len() > maxValue {
			return "", dotenvError(line, dotenvValueSize)
		}
		text = next
	}
}

func dotenvValueEnd(text []byte) bool {
	tail := bytes.TrimLeft(text, dotenvSpace)
	return len(tail) == 0 || (len(tail) < len(text) && tail[0] == '#')
}

func isDotenvSpace(c byte) bool { return c == ' ' || c == '\t' }

func dotenvExpansion(afterDollar []byte) bool {
	if len(afterDollar) == 0 {
		return false
	}
	c := afterDollar[0]
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' ||
		strings.IndexByte("_{([*@#?-$!", c) >= 0
}

func dotenvError(line int, reason string) error {
	return fmt.Errorf("dotenv line %d: %s", line, reason)
}
