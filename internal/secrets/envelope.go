package secrets

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"filippo.io/age"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

var (
	ErrAuthentication = errors.New("could not authenticate .fort.json; check for damage or changes")
	ErrWrongKey       = errors.New("this private key doesn’t match")
	errEncrypt        = errors.New("could not encrypt the environment")
)

type opened struct {
	file *envelope
	keys documentKeys
	rows Document
}

func (o *opened) clear() {
	clear(o.keys.auth)
	clear(o.rows)
	*o = opened{}
}

func wrap(master []byte, publicKey string) (string, error) {
	pub, err := age.ParseHybridRecipient(publicKey)
	if err != nil {
		return "", errEncrypt
	}
	var out bytes.Buffer
	w, err := age.Encrypt(&out, pub)
	if err != nil {
		return "", errEncrypt
	}
	n, err := w.Write(master)
	closeErr := w.Close()
	if err != nil || n != len(master) || closeErr != nil {
		return "", errEncrypt
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

func unwrap(text string, key *identity.PrivateKey) ([]byte, error) {
	wrapped, ok := decode(text, maxWrappedSize)
	if !ok {
		return nil, ErrCorrupt
	}
	r, err := age.Decrypt(bytes.NewReader(wrapped), key)
	if err != nil {
		return nil, ErrAuthentication
	}
	// Read one byte beyond the expected size: success requires authenticated EOF.
	master, err := io.ReadAll(io.LimitReader(r, 33))
	if err != nil || len(master) != 32 {
		clear(master)
		return nil, ErrAuthentication
	}
	return master, nil
}

func unlock(data []byte, key *identity.PrivateKey) (*opened, error) {
	e, err := parse(data)
	if err != nil {
		return nil, err
	}
	if key.PublicKey() != e.Encryption.PublicKey {
		return nil, fmt.Errorf("%w %s. Try again or press Esc to cancel", ErrWrongKey, e.Encryption.Name)
	}
	master, err := unwrap(e.Encryption.WrappedKey, key)
	if err != nil {
		return nil, err
	}
	keys, err := derive(master)
	clear(master)
	if err != nil {
		return nil, ErrAuthentication
	}
	mac, ok := decode(e.MAC, 32)
	if !ok || !hmac.Equal(mac, e.mac(keys.auth)) {
		clear(keys.auth)
		return nil, ErrAuthentication
	}
	o := &opened{file: e, keys: keys, rows: make(Document, 0, len(e.Env))}
	for _, name := range slices.Sorted(maps.Keys(e.Env)) {
		sealed, _ := decodeValue(e.Env[name]) // Already validated by parse.
		b, err := keys.values.Open(nil, nil, sealed, aad(name))
		if err != nil {
			o.clear()
			return nil, ErrAuthentication
		}
		o.rows = append(o.rows, Entry{Key: name, Value: string(b)})
		clear(b)
	}
	if o.rows.Validate() != nil {
		o.clear()
		return nil, ErrCorrupt
	}
	return o, nil
}

// sealNew is used for both initialization and explicit rotation. No value or
// wrapped key from another encryption generation is carried forward.
func sealNew(rows Document, name string, key *identity.PrivateKey) ([]byte, error) {
	if err := rows.Validate(); err != nil {
		return nil, err
	}
	if err := identity.ValidateName(name); err != nil {
		return nil, err
	}
	master := make([]byte, 32)
	defer clear(master)
	if _, err := rand.Read(master); err != nil {
		return nil, errEncrypt
	}
	pub := key.PublicKey()
	wrapped, err := wrap(master, pub)
	if err != nil {
		return nil, err
	}
	keys, err := derive(master)
	if err != nil {
		return nil, errEncrypt
	}
	o := opened{file: &envelope{Version: 1, Encryption: metadata{Name: name, PublicKey: pub, WrappedKey: wrapped}}, keys: keys}
	defer o.clear()
	return o.seal(rows, name)
}

// seal takes only authenticated old rows. A nil result means no write, even
// if the caller changed display order or the original JSON was reformatted.
func (o *opened) seal(rows Document, name string) ([]byte, error) {
	if err := rows.Validate(); err != nil {
		return nil, err
	}
	if err := identity.ValidateName(name); err != nil {
		return nil, err
	}
	old := make(map[string]string, len(o.rows))
	for _, entry := range o.rows {
		old[entry.Key] = entry.Value
	}
	defer clear(old)
	e := *o.file
	e.Encryption.Name = name
	e.Env = make(ciphertexts, len(rows))
	for _, entry := range rows {
		if value, exists := old[entry.Key]; exists && value == entry.Value {
			e.Env[entry.Key] = o.file.Env[entry.Key]
			continue
		}
		plain := []byte(entry.Value)
		sealed := o.keys.values.Seal(nil, nil, plain, aad(entry.Key)) //nolint:gosec // G407: NewGCMWithRandomNonce requires an empty nonce and generates it internally.
		clear(plain)
		e.Env[entry.Key] = "ENC[" + base64.StdEncoding.EncodeToString(sealed) + "]"
	}
	if o.file.Env != nil && name == o.file.Encryption.Name && maps.Equal(e.Env, o.file.Env) {
		return nil, nil
	}
	e.MAC = base64.StdEncoding.EncodeToString(e.mac(o.keys.auth))
	return e.marshal()
}

func verify(data []byte, key *identity.PrivateKey, name string, rows Document) error {
	o, err := unlock(data, key)
	if err != nil {
		return err
	}
	defer o.clear()
	if name != o.file.Encryption.Name || len(o.rows) != len(rows) {
		return errEncrypt
	}
	for _, entry := range rows {
		i, ok := slices.BinarySearchFunc(o.rows, entry.Key, func(e Entry, name string) int { return strings.Compare(e.Key, name) })
		if !ok || entry.Value != o.rows[i].Value {
			return errEncrypt
		}
	}
	return nil
}
