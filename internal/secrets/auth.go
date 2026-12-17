package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"maps"
	"slices"
)

const (
	valueLabel = "fort/v1/value-encryption"
	authLabel  = "fort/v1/document-authentication"
)

type documentKeys struct {
	values cipher.AEAD
	auth   []byte
}

func derive(master []byte) (documentKeys, error) {
	key, err := hkdf.Key(sha256.New, master, nil, valueLabel, 32)
	if err != nil {
		return documentKeys{}, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return documentKeys{}, err
	}
	values, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return documentKeys{}, err
	}
	auth, err := hkdf.Key(sha256.New, master, nil, authLabel, 32)
	if err != nil {
		return documentKeys{}, err
	}
	return documentKeys{values, auth}, nil
}

func aad(name string) []byte {
	b := binary.BigEndian.AppendUint32([]byte("fort/v1/value\x00"), 1)
	b = binary.BigEndian.AppendUint32(b, uint32(len(name))) //nolint:gosec // Validated variable names are at most 255 bytes.
	return append(b, name...)
}

// Authenticate canonical field *text*, not incidental JSON representation.
// Prefix each string with its byte length, and sort variable names by byte.
func (e *envelope) mac(key []byte) []byte {
	h := hmac.New(sha256.New, key)
	number := func(n int) {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(n)) //nolint:gosec // Version, counts and lengths are bounded by the v1 parser.
		h.Write(b[:])
	}
	field := func(s string) { number(len(s)); h.Write([]byte(s)) }
	h.Write([]byte("fort/v1/document\x00"))
	number(e.Version)
	field(e.Encryption.Name)
	field(e.Encryption.PublicKey)
	field(e.Encryption.WrappedKey)
	number(len(e.Env))
	for _, name := range slices.Sorted(maps.Keys(e.Env)) {
		field(name)
		field(e.Env[name])
	}
	return h.Sum(nil)
}
