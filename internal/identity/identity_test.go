package identity

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"filippo.io/age"
)

// Public dummy example from age-keygen 1.3.2 --help. Never use for secrets.
const exampleKey = "AGE-SECRET-KEY-PQ-1XXC4XS9DXHZ6TREKQTT3XECY8VNNU7GJ83C3Y49D0GZ3ZUME4JWS6QC3EF"

func newKey(t *testing.T) *PrivateKey {
	t.Helper()
	key, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestFingerprintVector(t *testing.T) {
	// Independently obtained with age-keygen -y | tr -d '\n' | sha256sum.
	const want = "564771996f98c86d4938e20c04616f13ad51ec87705ed9e9f1e891812b78d57a"
	key, err := Parse(exampleKey)
	if err != nil {
		t.Fatal(err)
	}
	if got := Fingerprint(key.PublicKey()); got != want {
		t.Fatalf("fingerprint = %s, want %s", got, want)
	}
}

func TestAgeInterop(t *testing.T) {
	key, wrong := newKey(t), newKey(t)
	recipient, err := age.ParseHybridRecipient(key.PublicKey())
	if err != nil || recipient.String() != key.PublicKey() {
		t.Fatal("generated public key is not canonical")
	}
	exported, err := age.ParseHybridIdentity(key.ExportPrivate())
	if err != nil || exported.Recipient().String() != key.PublicKey() {
		t.Fatal("export did not round-trip through age")
	}
	var encrypted bytes.Buffer
	writer, err := age.Encrypt(&encrypted, recipient)
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x42}, 32)
	if _, err := writer.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(key.ExportPrivate())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []age.Identity{key, parsed, exported} {
		r, err := age.Decrypt(bytes.NewReader(encrypted.Bytes()), id)
		if err != nil {
			t.Fatal("could not unwrap with matching private key")
		}
		if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, payload) {
			t.Fatal("decrypted payload mismatch")
		}
	}
	if r, err := age.Decrypt(bytes.NewReader(encrypted.Bytes()), wrong); err == nil || r != nil {
		t.Fatal("wrong private key accepted")
	}
	second, err := age.ParseHybridRecipient(wrong.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	encrypted.Reset()
	writer, err = age.Encrypt(&encrypted, recipient, second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if r, err := age.Decrypt(bytes.NewReader(encrypted.Bytes()), key); err == nil || r != nil {
		t.Fatal("multiple public keys accepted in a single envelope")
	}
}

func TestRedaction(t *testing.T) {
	key := newKey(t)
	for _, value := range []any{key, *key} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
			if fmt.Sprintf(format, value) != "[private key redacted]" {
				t.Fatal("private key formatting was not redacted")
			}
		}
	}
	bad := &age.Stanza{Type: "mlkem768x25519", Args: []string{"do-not-echo"}}
	if data, err := key.Unwrap([]*age.Stanza{bad}); data != nil || err == nil || err.Error() != "invalid encrypted key" {
		t.Fatal("invalid stanza was accepted or its error was not sanitized")
	}
	for _, empty := range []*PrivateKey{nil, {}} {
		if empty.PublicKey() != "" || empty.ExportPrivate() != "" {
			t.Fatal("empty key exported data")
		}
		if data, err := empty.Unwrap(nil); data != nil || !errors.Is(err, age.ErrIncorrectIdentity) {
			t.Fatal("empty key did not fail closed")
		}
	}
}

func TestParsePrivateFile(t *testing.T) {
	key := newKey(t)
	encoded := key.ExportPrivate()
	for _, eol := range []string{"\n", "\r\n", "\r"} {
		input := strings.Join([]string{"", "# key name: ../ignored", "# public key: not trusted", "", "\t" + encoded + " ", "# trailing comment", ""}, eol)
		got, err := parsePrivateFile(input)
		if err != nil || got.PublicKey() != key.PublicKey() || got.ExportPrivate() != encoded {
			t.Fatal("failed to parse a key file with comments")
		}
	}
	atLimit := "#" + strings.Repeat("x", maxPrivateSize-len(encoded)-2) + "\n" + encoded
	if _, err := parsePrivateFile(atLimit); err != nil {
		t.Fatal(err)
	}
}

const prefixError = "start with AGE-SECRET-KEY-PQ-1"

func TestParsePaste(t *testing.T) {
	key := newKey(t)
	for _, ending := range []string{"", "\n", "\r", "\r\n", "\t \r\n"} {
		got, err := Parse(key.ExportPrivate() + ending)
		if err != nil || got.PublicKey() != key.PublicKey() {
			t.Fatal("failed to parse the private key line")
		}
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	legacy, err := age.GenerateX25519Identity() //nolint:staticcheck // Generate a deprecated key only to test rejection.
	if err != nil {
		t.Fatal("could not generate test key")
	}
	key := newKey(t)
	secret := key.ExportPrivate()
	for _, tc := range []struct{ name, input, want string }{
		{"empty", "", prefixError},
		{"whole file", "# do-not-echo\n" + secret, prefixError},
		{"leading space", " " + secret, prefixError},
		{"leading newline", "\r\n" + secret, prefixError},
		{"public key", key.PublicKey(), prefixError},
		{"classical key", legacy.String(), prefixError},
		{"plugin key", "AGE-PLUGIN-EXAMPLE-1do-not-echo", prefixError},
		{"lowercase", strings.ToLower(secret), prefixError},
		{"truncated", secret[:len(secret)-1], "invalid private key; use the complete key line"},
		{"bad checksum", secret + "Q", "invalid private key; use the complete key line"},
		{"inline comment", secret + " # do-not-echo", "invalid private key; use the complete key line"},
		{"invalid UTF-8", secret + "\xff", "invalid private key; use the complete key line"},
		{"multiple keys", secret + "\n" + secret, "enter exactly one private key line"},
		{"trailing comment", secret + "\ndo-not-echo", "enter exactly one private key line"},
		{"oversize", secret + strings.Repeat(" ", maxPrivateSize), errTooLarge.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.input)
			if got != nil || err == nil || err.Error() != tc.want {
				t.Fatal("expected a safe private key error")
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "\xff", "AGE-SECRET-KEY-1", exampleKey, "# comment\r\n" + exampleKey + "\n", exampleKey + "\n" + exampleKey} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		key, err := Parse(text)
		if err != nil {
			if key != nil || (err.Error() != prefixError && strings.Contains(err.Error(), "AGE-")) {
				t.Fatal("partial result or key material in an error")
			}
			return
		}
		if len(text) > maxPrivateSize || key == nil || key.ExportPrivate() == "" {
			t.Fatal("invalid success result")
		}
		native, err := age.ParseHybridIdentity(key.ExportPrivate())
		if err != nil || native.Recipient().String() != key.PublicKey() {
			t.Fatal("parsed key did not round-trip")
		}
	})
}

func BenchmarkGenerate(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Generate(); err != nil {
			b.Fatal(err)
		}
	}
}
