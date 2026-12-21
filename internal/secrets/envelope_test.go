package secrets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
)

func TestFormatVectors(t *testing.T) {
	master := make([]byte, 32)
	for i := range master {
		master[i] = byte(i)
	}
	keys, err := derive(master)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(keys.auth) != "8d2411e54b0dfce1168e2f8809199a8c6578efb2324764893e2d605c5a2e5600" {
		t.Fatal("authentication key")
	}
	if hex.EncodeToString(aad("API_KEY")) != "666f72742f76312f76616c75650000000001000000074150495f4b4559" {
		t.Fatal("AAD framing")
	}
	e := envelope{Version: 1, Encryption: metadata{"demo", "public", "wrapped"}, Env: ciphertexts{"Z": "ENC[z]", "A": "ENC[a]"}}
	if hex.EncodeToString(e.mac(keys.auth)) != "111bed4d03fd99f0f10c9134504a9e7d001a5243bef49a0ebfc54a1e0543c94c" {
		t.Fatal("document framing or MAC")
	}
	// Check the other HKDF vector without exposing key bytes in the production API.
	k, err := hex.DecodeString("3aedb2b4d8fa743c066a2b9f0b0fad1d70850f75724f0769a41cc9bb00cf9996")
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	sealed := gcm.Seal(nil, nil, []byte("sample"), aad("API_KEY")) //nolint:gosec // G407: random-nonce AEAD requires nil.
	if plain, err := keys.values.Open(nil, nil, sealed, aad("API_KEY")); err != nil || string(plain) != "sample" {
		t.Fatal("value key")
	}
	if _, err := keys.values.Open(nil, nil, sealed, aad("api_key")); err == nil {
		t.Fatal("name not bound independently of MAC")
	}
}

func environment(n int) Document {
	rows := make(Document, n)
	for i := range rows {
		rows[i] = Entry{fmt.Sprintf("VAR_%04d", i), strings.Repeat("ab", 16)}
	}
	return rows
}

func TestValidValue(t *testing.T) {
	if !ValidValue("") || !ValidValue(strings.Repeat("~", maxValue+1)) {
		t.Fatal("character check imposed a length limit")
	}
	for i := range 256 {
		value := "a" + string([]byte{byte(i)}) + "z"
		want := i >= 0x20 && i <= 0x7e
		err := (Document{{"KEY", value}}).Validate()
		if ValidValue(value) != want || (err == nil) != want {
			t.Errorf("incorrect validation for byte 0x%02x", i)
		}
	}
}

func TestUnlockRejectsNonASCII(t *testing.T) {
	key := testKey(t)
	_, o := fixture(t, key, Document{{"KEY", "value"}})
	sealed := o.keys.values.Seal(nil, nil, []byte("🚢"), aad("KEY")) //nolint:gosec // Random-nonce AEAD requires nil.
	o.file.Env["KEY"] = "ENC[" + base64.StdEncoding.EncodeToString(sealed) + "]"
	o.file.MAC = base64.StdEncoding.EncodeToString(o.file.mac(o.keys.auth))
	data, err := o.file.marshal()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := unlock(data, key); got != nil || !errors.Is(err, ErrCorrupt) {
		t.Fatalf("expected corrupt document, got %v", err)
	}
}

func TestRoundTrip(t *testing.T) {
	key := testKey(t)
	for _, doc := range []Document{nil, {{"EMPTY", ""}, {"QUOTED", " ' \"$x=private-marker~\\ "}, {"VALUE_unencrypted", strings.Repeat("v", maxValue)}}, environment(maxEntries)} {
		data, err := sealNew(doc, "demo", key)
		if err != nil {
			t.Fatal(err)
		}
		if err := verify(data, key, "demo", doc); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("private-marker")) || bytes.Contains(data, []byte(key.ExportPrivate())) {
			t.Fatal("plaintext in document")
		}
	}
	for _, doc := range []Document{{{"KEY", "\xff"}}, {{"KEY", "\x00"}}, {{"KEY", strings.Repeat("a", maxValue+1)}}, {{strings.Repeat("X", 256), ""}}, environment(maxEntries + 1)} {
		if data, err := sealNew(doc, "test", key); err == nil || data != nil {
			t.Fatal("invalid environment accepted")
		}
	}
}

func fixture(tb testing.TB, key *identity.PrivateKey, rows Document) ([]byte, *opened) {
	tb.Helper()
	data, err := sealNew(rows, "demo", key)
	if err != nil {
		tb.Fatal(err)
	}
	o, err := unlock(data, key)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(o.clear)
	return data, o
}

func TestEditAndRotate(t *testing.T) {
	key := testKey(t)
	rows := Document{{"A", ""}, {"B", "two"}, {"C", "three"}}
	_, o := fixture(t, key, rows)
	if data, err := o.seal(rows, "demo"); err != nil || data != nil {
		t.Fatal("no-op encoded")
	}
	data, err := o.seal(rows, "next")
	if err != nil {
		t.Fatal(err)
	}
	nameOnly, err := unlock(data, key)
	if err != nil {
		t.Fatal(err)
	}
	defer nameOnly.clear()
	first := o.file
	if first.MAC == nameOnly.file.MAC || first.Encryption.WrappedKey != nameOnly.file.Encryption.WrappedKey || !maps.Equal(first.Env, nameOnly.file.Env) {
		t.Fatal("name-only change")
	}
	next := Document{{"A", ""}, {"B", "changed"}, {"D", "three"}, {"E", ""}}
	data, err = o.seal(next, "demo")
	if err != nil {
		t.Fatal(err)
	}
	edited, err := unlock(data, key)
	if err != nil {
		t.Fatal(err)
	}
	defer edited.clear()
	e := edited.file
	if !slices.Equal(edited.rows, next) || first.Encryption != e.Encryption || e.Env["A"] != first.Env["A"] || e.Env["B"] == first.Env["B"] || e.Env["D"] == first.Env["C"] || e.Env["E"] == "" || e.Env["C"] != "" {
		t.Fatal("incremental update")
	}
	again, err := o.seal(next, "demo")
	if err != nil || bytes.Equal(data, again) {
		t.Fatal("nonce reuse")
	}
	_, rotated := fixture(t, key, rows)
	if first.Encryption.WrappedKey == rotated.file.Encryption.WrappedKey || bytes.Equal(o.keys.auth, rotated.keys.auth) {
		t.Fatal("master reuse")
	}
	for name, value := range first.Env {
		if rotated.file.Env[name] == value {
			t.Fatal("ciphertext reused across generations")
		}
	}
}

func flip(text string) string {
	if text[0] == 'A' {
		return "B" + text[1:]
	}
	return "A" + text[1:]
}

func TestTampering(t *testing.T) {
	key := testKey(t)
	rows := Document{{"A", "first"}, {"B", "second"}}
	_, o := fixture(t, key, rows)
	_, other := fixture(t, key, rows)
	past, err := o.seal(Document{{"A", "previous"}, rows[1]}, "demo")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := parse(past)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*envelope){
		"version":        func(e *envelope) { e.Version++ },
		"name":           func(e *envelope) { e.Encryption.Name = "else" },
		"public":         func(e *envelope) { e.Encryption.PublicKey = testKey(t).PublicKey() },
		"wrapped":        func(e *envelope) { e.Encryption.WrappedKey = flip(e.Encryption.WrappedKey) },
		"MAC":            func(e *envelope) { e.MAC = flip(e.MAC) },
		"swap":           func(e *envelope) { e.Env["A"], e.Env["B"] = e.Env["B"], e.Env["A"] },
		"rename":         func(e *envelope) { e.Env["C"] = e.Env["A"]; delete(e.Env, "A") },
		"insert":         func(e *envelope) { e.Env["C"] = e.Env["B"] },
		"delete":         func(e *envelope) { delete(e.Env, "A") },
		"cross-document": func(e *envelope) { e.Env["A"] = other.file.Env["A"] },
		"replay":         func(e *envelope) { e.Env["A"] = replay.Env["A"] },
	} {
		t.Run(name, func(t *testing.T) {
			e := *o.file
			e.Env = maps.Clone(e.Env)
			change(&e)
			data, err := e.marshal()
			if err != nil {
				t.Fatal(err)
			}
			if got, err := unlock(data, key); err == nil || got != nil {
				t.Fatal("accepted tampering or released plaintext")
			}
		})
	}
	for _, offset := range []int{0, 12, 18} {
		e := *o.file
		e.Env = maps.Clone(e.Env)
		b, _ := decodeValue(e.Env["B"])
		b[offset] ^= 1
		e.Env["B"] = "ENC[" + base64.StdEncoding.EncodeToString(b) + "]"
		for _, recompute := range []bool{false, true} {
			if recompute {
				e.MAC = base64.StdEncoding.EncodeToString(e.mac(o.keys.auth))
			}
			data, err := e.marshal()
			if err != nil {
				t.Fatal(err)
			}
			if got, err := unlock(data, key); !errors.Is(err, ErrAuthentication) || got != nil {
				t.Fatal("changed nonce, ciphertext or tag released plaintext")
			}
		}
	}
}

func TestWrappedStream(t *testing.T) {
	key := testKey(t)
	for _, n := range []int{0, 1, 31, 32, 33, 1000} {
		text, err := wrap(make([]byte, n), key.PublicKey())
		if err != nil {
			t.Fatal(err)
		}
		if got, err := unwrap(text, key); (err == nil) != (n == 32) || (err != nil && got != nil) {
			t.Fatalf("accepted wrong length or released partial key: %d", n)
		}
		b, _ := decode(text, maxWrappedSize)
		for _, bad := range [][]byte{b[:len(b)-1], append(bytes.Clone(b), 0)} {
			if got, err := unwrap(base64.StdEncoding.EncodeToString(bad), key); err == nil || got != nil {
				t.Fatal("bad stream")
			}
		}
	}
}

func TestAgeUnwrap(t *testing.T) {
	bin, err := exec.LookPath("age")
	if err != nil {
		t.Skip("age CLI not installed")
	}
	key := testKey(t)
	path := filepath.Join(t.TempDir(), "test.private")
	if err := key.WritePrivate(path, "demo"); err != nil {
		t.Fatal(err)
	}
	_, o := fixture(t, key, nil)
	b, _ := decode(o.file.Encryption.WrappedKey, maxWrappedSize)
	cmd := exec.CommandContext(t.Context(), bin, "-d", "-i", path) //nolint:gosec // G204: optional interoperability check with generated dummy material.
	cmd.Stdin = bytes.NewReader(b)
	master, err := cmd.Output()
	defer clear(master)
	if err != nil || len(master) != 32 {
		t.Fatal("age could not recover the master key")
	}
	keys, err := derive(master)
	if err != nil || !bytes.Equal(keys.auth, o.keys.auth) {
		t.Fatal("wrong recovered master key")
	}
}
