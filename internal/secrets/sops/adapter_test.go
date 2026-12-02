package sops_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
	"fort-hamilton.sppamlitte.us/internal/secrets/sops"
)

var codec sops.Codec

func TestRoundTripAndEdit(t *testing.T) {
	first, second := newIdentity(t), newIdentity(t)
	original := secrets.Document{
		{Key: "EXAMPLE", Value: "dummy value — unicode"},
		{Key: "SPACES", Value: "  foo\nbar\r\n "},
		{Key: "EMPTY", Value: ""},
		{Key: "LEADING_ZERO", Value: "001"},
	}
	ciphertext := encrypt(t, original, first.Recipient(), second.Recipient())
	if bytes.Contains(ciphertext, []byte(original[0].Value)) {
		t.Fatal("plaintext appeared in the encrypted document")
	}
	wantDocument(t, ciphertext, first, original)
	wantDocument(t, ciphertext, second, original)

	replacement := secrets.Document{{Key: "RENAMED", Value: original[0].Value}, original[2], {Key: "ADDED", Value: "another dummy"}}
	updated, err := codec.Reencrypt(ciphertext, replacement, first)
	if err != nil {
		t.Fatal(err)
	}
	before := unpackMetadata(t, unpack(t, ciphertext))
	after := unpackMetadata(t, unpack(t, updated))
	if !reflect.DeepEqual(before["age"], after["age"]) {
		t.Fatal("ordinary edit changed the original wrapped recipient records")
	}
	wantDocument(t, updated, first, replacement)
	wantDocument(t, updated, second, replacement)
	wantDocument(t, encrypt(t, nil, first.Recipient()), first, secrets.Document{})
}

func TestEditDoesNotTrustRecipientLabels(t *testing.T) {
	first, second, wrong := newIdentity(t), newIdentity(t), newIdentity(t)
	original := secrets.Document{{Key: "EXAMPLE", Value: "dummy value"}}
	ciphertext := encrypt(t, original, first.Recipient(), second.Recipient())
	tampered := bytes.Replace(ciphertext, []byte(second.Recipient()), []byte(wrong.Recipient()), 1)

	updated, err := codec.Reencrypt(tampered, original, first)
	if err != nil {
		t.Fatal(err)
	}
	wantDocument(t, updated, second, original)
	if doc, err := codec.Decrypt(updated, wrong); doc != nil || !errors.Is(err, sops.ErrUnlock) {
		t.Fatal("editing must not grant access to a substituted recipient label")
	}
}

func TestDecryptFailsClosed(t *testing.T) {
	id, wrong := newIdentity(t), newIdentity(t)
	original := secrets.Document{{Key: "EXAMPLE", Value: "dummy value"}}
	ciphertext := encrypt(t, original, id.Recipient())
	// A valid ambient identity must not replace the supplied identity.
	t.Setenv("SOPS_AGE_KEY", id.ExportPrivate())
	if doc, err := codec.Decrypt(ciphertext, wrong); doc != nil || !errors.Is(err, sops.ErrUnlock) {
		t.Fatalf("wrong identity: got %v, want ErrUnlock without plaintext", err)
	}
	if doc, err := codec.Decrypt(ciphertext, nil); doc != nil || !errors.Is(err, sops.ErrUnlock) {
		t.Fatalf("missing identity: got %v, want ErrUnlock without plaintext", err)
	}

	for _, tc := range []struct {
		name   string
		mutate func([]byte) []byte
		want   error
	}{
		{"renamed key", func(b []byte) []byte { return bytes.Replace(b, []byte(`"EXAMPLE"`), []byte(`"DIFFERENT"`), 1) }, sops.ErrIntegrity},
		{"removed key", func(b []byte) []byte {
			return modify(t, b, func(root, _ map[string]any) { delete(root, "EXAMPLE") })
		}, sops.ErrIntegrity},
		{"stale MAC", func(b []byte) []byte {
			return modify(t, b, func(_, metadata map[string]any) { metadata["lastmodified"] = "2020-01-01T00:00:00Z" })
		}, sops.ErrIntegrity},
		{"nested value", func(b []byte) []byte {
			return modify(t, b, func(root, _ map[string]any) { root["EXAMPLE"] = map[string]any{"KEY": "dummy"} })
		}, sops.ErrUnsupported},
		{"non-string payload tag", func(b []byte) []byte {
			return bytes.Replace(b, []byte(`,type:str]`), []byte(`,type:bytes]`), 1)
		}, sops.ErrUnsupported},
		{"selective encryption", func(b []byte) []byte {
			return modify(t, b, func(_, metadata map[string]any) { metadata["encrypted_regex"] = "^EXAMPLE$" })
		}, sops.ErrUnsupported},
		{"non-age backend", func(b []byte) []byte {
			return modify(t, b, func(_, metadata map[string]any) { metadata["pgp"] = []any{map[string]any{"fp": "dummy"}} })
		}, sops.ErrUnsupported},
		{"alternate key groups", func(b []byte) []byte {
			return modify(t, b, func(_, metadata map[string]any) { metadata["key_groups"] = []any{} })
		}, sops.ErrUnsupported},
		{"unknown policy", func(b []byte) []byte {
			return modify(t, b, func(_, metadata map[string]any) { metadata["future_policy"] = true })
		}, sops.ErrUnsupported},
		{"trailing data", func(b []byte) []byte { return append(bytes.Clone(b), []byte(` {}`)...) }, sops.ErrInvalidJSON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := tc.mutate(ciphertext)
			if doc, err := codec.Decrypt(bad, id); doc != nil || !errors.Is(err, tc.want) {
				t.Fatalf("Decrypt: got %v, want %v without plaintext", err, tc.want)
			}
			if out, err := codec.Reencrypt(bad, original, id); out != nil || !errors.Is(err, tc.want) {
				t.Fatalf("Reencrypt: got %v, want %v without output", err, tc.want)
			}
		})
	}
}

func TestEncryptRejectsInvalidInput(t *testing.T) {
	id := newIdentity(t)
	for _, tc := range []struct {
		name string
		doc  secrets.Document
	}{
		{"invalid key", secrets.Document{{Key: "MY-VAR"}}},
		{"duplicate key", secrets.Document{{Key: "KEY"}, {Key: "KEY"}}},
		{"reserved key", secrets.Document{{Key: "sops"}}},
		{"NUL byte", secrets.Document{{Key: "KEY", Value: "dummy\x00value"}}},
		{"invalid UTF-8", secrets.Document{{Key: "KEY", Value: "\xff"}}},
		{"cleartext suffix", secrets.Document{{Key: "KEY_unencrypted", Value: "dummy value"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if out, err := codec.Encrypt(tc.doc, []string{id.Recipient()}); out != nil || err == nil {
				t.Fatal("encrypted an invalid document")
			}
		})
	}
	for _, recipients := range [][]string{nil, {"not-age"}, {id.ExportPrivate()}, {id.Recipient(), id.Recipient()}} {
		if out, err := codec.Encrypt(nil, recipients); out != nil || err == nil {
			t.Fatal("encrypted with invalid recipients")
		}
	}
}

func newIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pasted, err := identity.Parse("  " + id.ExportPrivate() + "\n")
	if err != nil || pasted.Recipient() != id.Recipient() {
		t.Fatal("could not parse generated identity")
	}
	return pasted
}

func encrypt(t *testing.T, doc secrets.Document, recipients ...string) []byte {
	t.Helper()
	data, err := codec.Encrypt(doc, recipients)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func wantDocument(t *testing.T, ciphertext []byte, id *identity.Identity, want secrets.Document) {
	t.Helper()
	got, err := codec.Decrypt(ciphertext, id)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("decrypted document differs from expected")
	}
}

func unpack(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	return root
}

func unpackMetadata(t *testing.T, root map[string]any) map[string]any {
	t.Helper()
	metadata, ok := root["sops"].(map[string]any)
	if !ok {
		t.Fatal("encrypted document is missing a SOPS metadata object")
	}
	return metadata
}

func modify(t *testing.T, data []byte, change func(root, metadata map[string]any)) []byte {
	t.Helper()
	root := unpack(t, data)
	change(root, unpackMetadata(t, root))
	out, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
