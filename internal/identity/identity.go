// Package identity manages native age X25519 identities, with persistence only
// through explicit recovery file operations.
package identity

import (
	"errors"
	"fmt"
	"strings"

	"filippo.io/age"
)

// Identity holds the private half of a native age key pair.
// Its zero value is not a usable identity.
type Identity struct {
	key *age.X25519Identity
}

func Generate() (*Identity, error) {
	key, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, errors.New("could not generate an age identity")
	}
	return &Identity{key: key}, nil
}

// Parse accepts a single pasted native X25519 private identity.
func Parse(pasted string) (*Identity, error) {
	key, err := age.ParseX25519Identity(strings.TrimSpace(pasted))
	if err != nil {
		return nil, errors.New("expected a native age X25519 private identity")
	}
	return &Identity{key: key}, nil
}

func (i *Identity) Recipient() string {
	if i == nil || i.key == nil {
		return ""
	}
	return i.key.Recipient().String()
}

// ParseRecipients validates and canonicalizes a non-empty set of native
// public recipients. Errors never echo input, which may be a private key.
func ParseRecipients(inputs []string) ([]string, error) {
	if len(inputs) == 0 {
		return nil, errors.New("at least one age recipient is required")
	}
	seen := make(map[string]bool, len(inputs))
	recipients := make([]string, 0, len(inputs))
	for index, input := range inputs {
		recipient, err := age.ParseX25519Recipient(strings.TrimSpace(input))
		if err != nil {
			return nil, fmt.Errorf("recipient %d: expected a native age X25519 public recipient", index+1)
		}
		canonical := recipient.String()
		if seen[canonical] {
			return nil, fmt.Errorf("recipient %d: duplicate age recipient", index+1)
		}
		seen[canonical] = true
		recipients = append(recipients, canonical)
	}
	return recipients, nil
}

// ExportPrivate returns the recovery key. Call only for an explicit export.
func (i *Identity) ExportPrivate() string {
	return i.key.String()
}

// Unwrap implements age.Identity so the adapter can use the parsed identity
// directly, without exporting it or changing process environment variables.
func (i *Identity) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	if i == nil || i.key == nil {
		return nil, age.ErrIncorrectIdentity
	}
	return i.key.Unwrap(stanzas)
}

func (*Identity) String() string     { return "[age identity redacted]" }
func (i *Identity) GoString() string { return i.String() }
