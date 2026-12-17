package secrets

import (
	"bytes"
	"encoding/base64"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"strings"

	"filippo.io/age"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

const (
	maxCiphertextSize = 16 << 20
	maxWrappedSize    = 4096
	valueOverhead     = 12 + 16 // nonce and tag
)

var (
	ErrCorrupt  = errors.New("invalid or damaged .fort.json")
	ErrVersion  = errors.New("unsupported .fort.json version")
	ErrTooLarge = errors.New("encrypted file exceeds the 16 MiB limit")
)

type envelope struct {
	Version    int         `json:"version"`
	Encryption metadata    `json:"encryption"`
	Env        ciphertexts `json:"env"`
	MAC        string      `json:"mac"`
}

type metadata struct {
	Name       string `json:"keyName"`
	PublicKey  string `json:"publicKey"`
	WrappedKey string `json:"wrappedKey"`
}

type ciphertexts map[string]string

// Bound the number of members while reading, rather than allocating an
// arbitrarily large map and checking it after unmarshal. jsontext rejects
// duplicate names and invalid UTF-8, including in nested objects.
func (env *ciphertexts) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	if t, err := d.ReadToken(); err != nil || t.Kind() != '{' {
		return ErrCorrupt
	}
	*env = make(ciphertexts)
	total := 0
	for d.PeekKind() != '}' {
		if len(*env) >= maxEntries {
			return ErrCorrupt
		}
		name, err := d.ReadToken()
		if err != nil || name.Kind() != '"' {
			return ErrCorrupt
		}
		key := name.String()
		if !validVariable(key) {
			return ErrCorrupt
		}
		value, err := d.ReadToken()
		if err != nil || value.Kind() != '"' {
			return ErrCorrupt
		}
		text := value.String()
		sealed, ok := decodeValue(text)
		if !ok {
			return ErrCorrupt
		}
		total += len(key) + len(sealed) - valueOverhead
		if total > maxEnvironment {
			return ErrCorrupt
		}
		(*env)[key] = text
	}
	_, err := d.ReadToken()
	return err
}

func decode(text string, limit int) ([]byte, bool) {
	if text == "" || len(text) > base64.StdEncoding.EncodedLen(limit) || strings.ContainsAny(text, "\r\n") {
		return nil, false
	}
	b, err := base64.StdEncoding.Strict().DecodeString(text)
	return b, err == nil && len(b) <= limit
}

func decodeValue(text string) ([]byte, bool) {
	body, ok := strings.CutPrefix(text, "ENC[")
	if !ok || !strings.HasSuffix(body, "]") {
		return nil, false
	}
	b, ok := decode(body[:len(body)-1], maxValue+valueOverhead)
	return b, ok && len(b) >= valueOverhead
}

func parse(data []byte) (*envelope, error) {
	if len(data) > maxCiphertextSize {
		return nil, ErrTooLarge
	}
	// Every v1 string uses an ASCII alphabet that requires no JSON escaping.
	var e envelope
	if bytes.IndexByte(data, '\\') >= 0 || json.Unmarshal(data, &e, json.RejectUnknownMembers(true)) != nil {
		return nil, ErrCorrupt
	}
	m := e.Encryption
	if e.Version == 0 || e.Env == nil || identity.ValidateName(m.Name) != nil || len(m.PublicKey) > 2048 {
		return nil, ErrCorrupt
	}
	if e.Version != 1 {
		return nil, ErrVersion
	}
	if b, ok := decode(e.MAC, 32); !ok || len(b) != 32 {
		return nil, ErrCorrupt
	}
	if _, ok := decode(m.WrappedKey, maxWrappedSize); !ok {
		return nil, ErrCorrupt
	}
	pub, err := age.ParseHybridRecipient(m.PublicKey)
	if err != nil || pub.String() != m.PublicKey {
		return nil, ErrCorrupt
	}
	return &e, nil
}

func (e *envelope) marshal() ([]byte, error) {
	data, err := json.Marshal(e, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, ErrCorrupt
	}
	if len(data) >= maxCiphertextSize {
		return nil, ErrTooLarge
	}
	return append(data, '\n'), nil
}
