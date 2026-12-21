// Package secrets defines the flat, ordered secret document Fort can edit.
package secrets

import (
	"fmt"
	"regexp"
)

const (
	maxEntries     = 4096
	maxValue       = 1 << 20
	maxEnvironment = 8 << 20
)

var keyName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func validVariable(key string) bool { return len(key) <= 255 && keyName.MatchString(key) }

// ValidValue reports whether value is empty or contains only printable ASCII.
// Document.Validate checks size limits separately.
func ValidValue(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] < 0x20 || value[i] > 0x7e {
			return false
		}
	}
	return true
}

type Entry struct {
	Key   string
	Value string
}

func (Entry) String() string     { return "[secret entry redacted]" }
func (e Entry) GoString() string { return e.String() }

// Document preserves display order and can detect duplicate keys before saving.
type Document []Entry

func (d Document) Validate() error {
	if len(d) > maxEntries {
		return fmt.Errorf("environment exceeds %d entries", maxEntries)
	}
	total := 0
	seen := make(map[string]struct{}, len(d))
	for index, entry := range d {
		row := index + 1
		total += len(entry.Key) + len(entry.Value)
		switch {
		case !validVariable(entry.Key):
			return fmt.Errorf("row %d: key must match %s and fit in 255 bytes", row, keyName)
		case len(entry.Value) > maxValue:
			return fmt.Errorf("row %d: value exceeds 1 MiB", row)
		case total > maxEnvironment:
			return fmt.Errorf("environment exceeds 8 MiB at row %d", row)
		case !ValidValue(entry.Value):
			return fmt.Errorf("row %d: value must contain only printable ASCII", row)
		}
		if _, duplicate := seen[entry.Key]; duplicate {
			return fmt.Errorf("row %d: duplicate key", row)
		}
		seen[entry.Key] = struct{}{}
	}
	return nil
}
