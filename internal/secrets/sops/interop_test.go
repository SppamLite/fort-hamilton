package sops_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestCLIInterop(t *testing.T) {
	cli, err := exec.LookPath("sops")
	if err != nil {
		if os.Getenv("FORT_REQUIRE_SOPS") == "1" {
			t.Fatal("the official SOPS CLI is required for this test")
		}
		t.Skip("official SOPS CLI not found; use make test-interop to require it")
	}
	dir := t.TempDir()
	first, second := newIdentity(t), newIdentity(t)
	run := func(input []byte, privateIdentity string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), cli, args...) //nolint:gosec // G204: interop runs the configured SOPS CLI on dummy inputs only.
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "SOPS_DISABLE_VERSION_CHECK=true"}
		if privateIdentity != "" {
			cmd.Env = append(cmd.Env, "SOPS_AGE_KEY="+privateIdentity)
		}
		cmd.Stdin = bytes.NewReader(input)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("sops %s failed: %v", args[0], err)
		}
		return out
	}
	decryptCLI := func(data []byte, key string, want map[string]any) {
		t.Helper()
		got := unpack(t, run(data, key, "decrypt", "--input-type", "json", "--output-type", "json", "--filename-override", "dummy.json"))
		if !reflect.DeepEqual(got, want) {
			t.Fatal("official SOPS decrypted a different document")
		}
	}

	doc := secrets.Document{{Key: "DEMO", Value: " dummy\nvalue "}, {Key: "EMPTY", Value: ""}}
	want := map[string]any{"DEMO": doc[0].Value, "EMPTY": doc[1].Value}
	encrypted := encrypt(t, doc, first.Recipient(), second.Recipient())
	decryptCLI(encrypted, second.ExportPrivate(), want)

	plain, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	fromCLI := run(plain, "", "encrypt", "--age", first.Recipient()+","+second.Recipient(), "--input-type", "json", "--output-type", "json", "--filename-override", "dummy.json")
	// The CLI emits the keys in the order received on stdin.
	wantDocument(t, fromCLI, first, doc)
	updated, err := codec.Reencrypt(fromCLI, doc[:1], first)
	if err != nil {
		t.Fatal(err)
	}
	decryptCLI(updated, second.ExportPrivate(), map[string]any{"DEMO": doc[0].Value})

	exampleCiphertext, exampleID, exampleDoc := readExample(t)
	exampleWant := make(map[string]any, len(exampleDoc))
	for _, entry := range exampleDoc {
		exampleWant[entry.Key] = entry.Value
	}
	decryptCLI(exampleCiphertext, exampleID.ExportPrivate(), exampleWant)
}
