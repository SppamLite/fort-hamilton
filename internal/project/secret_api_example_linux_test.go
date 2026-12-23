package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestSecretAPIExample(t *testing.T) {
	const inputCount = 12
	dir := filepath.Join("..", "..", "examples", "secret-api")
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	lines := strings.Split(string(read("secret-api-staging.private")), "\n")
	lines = slices.DeleteFunc(lines, func(line string) bool {
		return line == "" || strings.HasPrefix(line, "#")
	})
	key, err := identity.Parse(strings.Join(lines, "\n"))
	if err != nil {
		t.Fatalf("parse public demo key: %v", err)
	}
	doc, _, err := (secrets.FileStore{}).Open(filepath.Join(dir, "secret-api-staging.fort.json"), key)
	if err != nil {
		t.Fatalf("open demo document: %v", err)
	}
	dotenv, _, err := ReadDotenv(dir, ".env.staging")
	if err != nil {
		t.Fatalf("read demo dotenv: %v", err)
	}
	if len(doc) != inputCount || len(dotenv) != inputCount {
		t.Fatalf("encrypted document has %d entries and dotenv has %d, want %d each", len(doc), len(dotenv), inputCount)
	}

	wantTargets := map[string]string{"API_TOKEN": "api-token"}
	for _, name := range []string{
		"APP_ENV", "LOG_LEVEL", "HTTP_HOST", "HTTP_PORT", "HTTP_READ_TIMEOUT", "HTTP_WRITE_TIMEOUT",
		"HTTP_MAX_BODY_BYTES", "CORS_ALLOWED_ORIGIN", "SQLITE_PATH", "SQLITE_BUSY_TIMEOUT_MS", "SQLITE_JOURNAL_MODE",
	} {
		wantTargets[name] = name
	}
	wantValues := make(map[string]string, len(dotenv))
	for _, entry := range dotenv {
		if _, ok := wantTargets[entry.Key]; !ok {
			t.Errorf("unexpected dotenv setting %q", entry.Key)
		}
		wantValues[entry.Key] = entry.Value
	}

	cfg, err := rewriteCompose(read("compose.yaml"), "fort-sample", "gen")
	if err != nil {
		t.Fatal(err)
	}
	api := cfg.services["api"]
	if len(api.secrets) != inputCount || len(cfg.bindings) != inputCount {
		t.Fatalf("api selects %d secrets and the project binds %d, want %d each", len(api.secrets), len(cfg.bindings), inputCount)
	}
	for _, selected := range api.secrets {
		target, ok := wantTargets[selected.Key]
		if !ok {
			t.Errorf("unexpected or repeated api selector %q", selected.Key)
			continue
		}
		mode := "env"
		if selected.Key == "API_TOKEN" {
			mode = "mount"
		}
		if selected.Type != mode || selected.Target != target {
			t.Errorf("api selector %q has type %q and target %q, want %q and %q", selected.Key, selected.Type, selected.Target, mode, target)
		}
		delete(wantTargets, selected.Key)
	}

	// Compare the values Fort would stage, without running Podman.
	values, err := (&LaunchPlan{config: cfg}).selectValues(doc)
	if err != nil {
		t.Fatalf("select demo values: %v", err)
	}
	for i, binding := range cfg.bindings {
		want, ok := wantValues[binding.key]
		if !ok {
			t.Errorf("unexpected or repeated Compose binding for %q", binding.key)
		} else if values[i] != want {
			t.Errorf("decrypted value for %q does not match dotenv", binding.key)
		}
		delete(wantValues, binding.key)
	}
}
