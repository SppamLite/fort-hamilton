// Package secrets defines the flat, ordered secret document Fort can edit.
package secrets

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var keyName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type Entry struct {
	Key   string
	Value string
}

func (Entry) String() string     { return "[secret entry redacted]" }
func (e Entry) GoString() string { return e.String() }

// Document preserves display order and can detect duplicate keys before saving.
type Document []Entry

func (d Document) Validate() error {
	seen := make(map[string]struct{}, len(d))
	for index, entry := range d {
		row := index + 1
		switch {
		case !keyName.MatchString(entry.Key):
			return fmt.Errorf("row %d: key must match %s", row, keyName)
		case entry.Key == "sops":
			return fmt.Errorf("row %d: key is reserved for SOPS metadata", row)
		case strings.HasSuffix(entry.Key, "_unencrypted"):
			return fmt.Errorf("row %d: SOPS would leave this key unencrypted", row)
		case strings.ContainsRune(entry.Value, '\x00'):
			return fmt.Errorf("row %d: value contains a NUL byte", row)
		case !utf8.ValidString(entry.Value):
			return fmt.Errorf("row %d: value is not valid UTF-8", row)
		}
		if _, duplicate := seen[entry.Key]; duplicate {
			return fmt.Errorf("row %d: duplicate key", row)
		}
		seen[entry.Key] = struct{}{}
	}
	return nil
}
