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

const maxPrivateSize = 64 << 10

var errTooLarge = errors.New("private key input exceeds the 64 KiB limit")

// Parse accepts a pasted key or a single-key file, including blank lines and
// descriptive comments. Terminals can deliver line breaks as CR, LF or CRLF.
func Parse(pasted string) (*PrivateKey, error) {
	if len(pasted) > maxPrivateSize {
		return nil, errTooLarge
	}
	if !utf8.ValidString(pasted) {
		return nil, errors.New("invalid private key text")
	}
	var encoded string
	for pasted != "" {
		line := pasted
		if end := strings.IndexAny(pasted, "\r\n"); end >= 0 {
			line, pasted = pasted[:end], pasted[end+1:]
		} else {
			pasted = ""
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
	if strings.HasPrefix(encoded, "AGE-SECRET-KEY-1") || strings.HasPrefix(encoded, "AGE-PLUGIN-") {
		return nil, errors.New("unsupported private key type")
	}
	key, err := age.ParseHybridIdentity(encoded)
	if err != nil {
		return nil, errors.New("invalid private key; check that the entire key was pasted")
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
