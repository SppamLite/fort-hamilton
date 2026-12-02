// Package sops is Fort's in-memory adapter for the age-only SOPS JSON subset.
package sops

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	upstream "github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	sopsage "github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/audit"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores"
	sopsjson "github.com/getsops/sops/v3/stores/json"
	"github.com/getsops/sops/v3/version"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

// Only the staged SOPS module used by Make provides this marker.
const _ = audit.FortCLIAuditOnly

var (
	ErrInvalidJSON = errors.New("expected a valid SOPS JSON document")
	ErrUnsupported = errors.New("unsupported SOPS policy or document; expected flat strings and native age recipients")
	ErrUnlock      = errors.New("could not unlock the SOPS document with the supplied age identity")
	ErrIntegrity   = errors.New("SOPS document integrity check failed")
)

var jsonStore = sopsjson.NewStore(&config.JSONStoreConfig{Indent: 2})

// Codec implements in-memory SOPS encryption for Fort's supported subset.
type Codec struct{}

// Encrypt creates a document that any of the supplied native recipients can open.
func (Codec) Encrypt(doc secrets.Document, recipients []string) ([]byte, error) {
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	canonical, err := identity.ParseRecipients(recipients)
	if err != nil {
		return nil, err
	}
	group := make(upstream.KeyGroup, 0, len(canonical))
	for _, recipient := range canonical {
		key, err := sopsage.MasterKeyFromRecipient(recipient)
		if err != nil {
			return nil, errors.New("could not prepare a SOPS age recipient")
		}
		group = append(group, key)
	}
	tree := upstream.Tree{Metadata: upstream.Metadata{
		KeyGroups:         []upstream.KeyGroup{group},
		UnencryptedSuffix: upstream.DefaultUnencryptedSuffix,
	}}
	dataKey, errs := tree.GenerateDataKey()
	defer clear(dataKey)
	if len(errs) > 0 {
		return nil, errors.New("could not generate and wrap the SOPS data key")
	}
	return seal(doc, tree.Metadata, dataKey)
}

// Decrypt returns only validated plaintext after the SOPS MAC is verified.
func (Codec) Decrypt(ciphertext []byte, id *identity.Identity) (secrets.Document, error) {
	doc, _, dataKey, err := open(ciphertext, id)
	clear(dataKey)
	return doc, err
}

// Reencrypt authenticates the original before sealing the replacement using
// the original wrapped data keys. Editing cannot change who can decrypt it.
func (Codec) Reencrypt(ciphertext []byte, replacement secrets.Document, id *identity.Identity) ([]byte, error) {
	if err := replacement.Validate(); err != nil {
		return nil, err
	}
	_, metadata, dataKey, err := open(ciphertext, id)
	if err != nil {
		return nil, err
	}
	defer clear(dataKey)
	return seal(replacement, metadata, dataKey)
}

func seal(doc secrets.Document, metadata upstream.Metadata, dataKey []byte) ([]byte, error) {
	branch := make(upstream.TreeBranch, 0, len(doc))
	for _, entry := range doc {
		branch = append(branch, upstream.TreeItem{Key: entry.Key, Value: entry.Value})
	}
	tree := upstream.Tree{Branches: upstream.TreeBranches{branch}, Metadata: metadata}
	cipher := aes.NewCipher()
	mac, err := tree.Encrypt(dataKey, cipher)
	if err != nil {
		return nil, errors.New("could not encrypt the SOPS document")
	}
	tree.Metadata.Version = version.Version
	tree.Metadata.LastModified = time.Now().UTC().Truncate(time.Second)
	tree.Metadata.MessageAuthenticationCode, err = cipher.Encrypt(mac, dataKey, tree.Metadata.LastModified.Format(time.RFC3339))
	if err != nil {
		return nil, errors.New("could not authenticate the SOPS document")
	}
	out, err := jsonStore.EmitEncryptedFile(tree)
	if err != nil {
		return nil, errors.New("could not serialize encrypted SOPS JSON")
	}
	return out, nil
}

func open(ciphertext []byte, id *identity.Identity) (_ secrets.Document, _ upstream.Metadata, _ []byte, err error) {
	var empty upstream.Metadata
	if !utf8.Valid(ciphertext) || !json.Valid(ciphertext) {
		return nil, empty, nil, ErrInvalidJSON
	}
	branches, err := jsonStore.LoadPlainFile(ciphertext)
	if err != nil {
		return nil, empty, nil, ErrInvalidJSON
	}
	// Check before ExtractMetadata, which can ignore unknown/alternate fields.
	for _, item := range branches[0] {
		if item.Key == stores.SopsMetadataKey {
			if !supportedMetadata(item.Value) {
				return nil, empty, nil, ErrUnsupported
			}
		}
	}
	branches, metadata, err := stores.ExtractMetadata(branches, stores.MetadataOpts{Flatten: stores.MetadataFlattenNone})
	if err != nil {
		return nil, empty, nil, ErrInvalidJSON
	}
	if !encryptedString(metadata.MessageAuthenticationCode) {
		return nil, empty, nil, ErrIntegrity
	}
	for _, item := range branches[0] {
		if value, ok := item.Value.(string); !ok || (value != "" && !encryptedString(value)) {
			return nil, empty, nil, ErrUnsupported
		}
	}
	dataKey, err := unwrap(metadata, id)
	if err != nil {
		return nil, empty, nil, err
	}
	defer func() {
		if err != nil {
			clear(dataKey)
		}
	}()
	tree := upstream.Tree{Branches: branches, Metadata: metadata}
	cipher := aes.NewCipher()
	mac, err := tree.Decrypt(dataKey, cipher)
	if err != nil {
		return nil, empty, nil, ErrIntegrity
	}
	storedMAC, err := cipher.Decrypt(metadata.MessageAuthenticationCode, dataKey, metadata.LastModified.Format(time.RFC3339))
	if err != nil || storedMAC != mac {
		return nil, empty, nil, ErrIntegrity
	}

	doc := make(secrets.Document, 0, len(branches[0]))
	for _, item := range branches[0] {
		key, keyOK := item.Key.(string)
		value, valueOK := item.Value.(string)
		if !keyOK || !valueOK {
			return nil, empty, nil, ErrUnsupported
		}
		doc = append(doc, secrets.Entry{Key: key, Value: value})
	}
	if err := doc.Validate(); err != nil {
		return nil, empty, nil, err
	}
	return doc, metadata, dataKey, nil
}

func unwrap(metadata upstream.Metadata, id *identity.Identity) ([]byte, error) {
	if len(metadata.KeyGroups) != 1 || metadata.ShamirThreshold != 0 {
		return nil, ErrUnsupported
	}
	keys := make([]*sopsage.MasterKey, 0, len(metadata.KeyGroups[0]))
	for _, key := range metadata.KeyGroups[0] {
		ageKey, ok := key.(*sopsage.MasterKey)
		if !ok || ageKey == nil {
			return nil, ErrUnsupported
		}
		keys = append(keys, ageKey)
	}
	if id.Recipient() == "" {
		return nil, ErrUnlock
	}
	identities := sopsage.ParsedIdentities{id}
	for _, key := range keys {
		candidate := *key
		identities.ApplyToMasterKey(&candidate)
		dataKey, err := candidate.Decrypt()
		if err == nil && len(dataKey) == 32 {
			return dataKey, nil
		}
		clear(dataKey)
	}
	return nil, ErrUnlock
}

// Only string payloads are supported. Check the tag before calling the SOPS
// cipher, whose IV cache cannot hold uncomparable decoded values such as []byte.
func encryptedString(value string) bool {
	return strings.HasPrefix(value, "ENC[") && strings.HasSuffix(value, ",type:str]") && strings.Count(value, "]") == 1
}
