// Package identity manages Fort key pairs and explicit private key exports.
package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf8"

	"filippo.io/age"
)

// KeyInfo is public metadata. A document's key name is never a lookup path.
type KeyInfo struct {
	Name      string
	PublicKey string
}

// PrivateKey holds a native hybrid key. Its zero value cannot unlock anything.
type PrivateKey struct { //nolint:recvcheck // Redact both values and pointers, but only *PrivateKey implements age.Identity.
	key *age.HybridIdentity
}

var _ age.Identity = (*PrivateKey)(nil)

func Generate() (*PrivateKey, error) {
	key, err := age.GenerateHybridIdentity()
	if err != nil {
		return nil, errors.New("could not generate a key pair")
	}
	return &PrivateKey{key: key}, nil
}

const (
	maxPrivateSize   = 64 << 10
	privateKeyPrefix = "AGE-SECRET-KEY-PQ-1"
)

var errTooLarge = errors.New("private key input exceeds the 64 KiB limit")

// Parse accepts only the private key line for pasted or typed input.
func Parse(input string) (*PrivateKey, error) {
	if len(input) > maxPrivateSize {
		return nil, errTooLarge
	}
	return parsePrivateLine(strings.TrimRight(input, " \t\r\n"))
}

// parsePrivateFile accepts blank lines and descriptive comments around one key.
func parsePrivateFile(input string) (*PrivateKey, error) {
	if len(input) > maxPrivateSize {
		return nil, errTooLarge
	}
	if !utf8.ValidString(input) {
		return nil, errors.New("invalid private key text")
	}
	var encoded string
	for input != "" {
		line := input
		if end := strings.IndexAny(input, "\r\n"); end >= 0 {
			line, input = input[:end], input[end+1:]
		} else {
			input = ""
		}
		line = strings.Trim(line, " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if encoded != "" {
			return nil, errors.New("enter exactly one private key")
		}
		encoded = line
	}
	if encoded == "" {
		return nil, errors.New("a private key is required")
	}
	return parsePrivateLine(encoded)
}

func parsePrivateLine(encoded string) (*PrivateKey, error) {
	if !strings.HasPrefix(encoded, privateKeyPrefix) {
		return nil, errors.New("start with " + privateKeyPrefix)
	}
	if strings.ContainsAny(encoded, "\r\n") {
		return nil, errors.New("enter exactly one private key line")
	}
	key, err := age.ParseHybridIdentity(encoded)
	if err != nil {
		return nil, errors.New("invalid private key; use the complete key line")
	}
	return &PrivateKey{key: key}, nil
}

// PublicKey returns the canonical text encoding of the corresponding public key.
func (k *PrivateKey) PublicKey() string {
	if k == nil || k.key == nil {
		return ""
	}
	return k.key.Recipient().String()
}

// Fingerprint hashes the canonical public key text, without a trailing newline.
// Callers must validate document keys first and compare full keys to unlock.
func Fingerprint(publicKey string) string {
	sum := sha256.Sum256([]byte(publicKey))
	return hex.EncodeToString(sum[:])
}

// ExportPrivate returns the bare private key only for explicit export. Go
// strings cannot be wiped, so avoid holding on to the result.
func (k *PrivateKey) ExportPrivate() string {
	if k == nil || k.key == nil {
		return ""
	}
	return k.key.String()
}

// Unwrap implements age.Identity without exposing the underlying key.
func (k *PrivateKey) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	if k == nil || k.key == nil {
		return nil, age.ErrIncorrectIdentity
	}
	// Fort v1 never permits additional recipients, even if one matches.
	if len(stanzas) != 1 || stanzas[0] == nil || stanzas[0].Type != "mlkem768x25519" {
		return nil, age.ErrIncorrectIdentity
	}
	fileKey, err := k.key.Unwrap(stanzas)
	if errors.Is(err, age.ErrIncorrectIdentity) {
		return nil, age.ErrIncorrectIdentity
	}
	if err != nil {
		return nil, errors.New("invalid encrypted key")
	}
	return fileKey, nil
}

func (PrivateKey) String() string     { return "[private key redacted]" }
func (k PrivateKey) GoString() string { return k.String() }
