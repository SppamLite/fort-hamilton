package acceptance

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

var (
	mode    = flag.String("mode", "", "offline, self-test, live or debian13")
	fort    = flag.String("binary", "./fort", "Fort executable to test")
	sshHost = flag.String("ssh-host", "", "optional SSH host alias for the split-paste test (same user and filesystem)")
)

func TestAcceptance(t *testing.T) {
	if *mode == "" {
		t.Skip("use bb test-offline or explicitly select a live test")
	}
	binary, err := filepath.Abs(*fort)
	must(t, err)
	switch *mode {
	case "offline":
		t.Run("editor-and-launch", func(t *testing.T) { runOffline(t, binary) })
		t.Run("preflight", func(t *testing.T) { runSelfTest(t, binary) })
		t.Run("split-paste", func(t *testing.T) { runSplitPaste(t, binary, "") })
		if *sshHost != "" {
			t.Run("split-paste-ssh", func(t *testing.T) { runSplitPaste(t, binary, *sshHost) })
		}
	case "self-test":
		runSelfTest(t, binary)
	case "live", "debian13":
		runLive(t, binary, *mode == "debian13")
	default:
		t.Fatal("unknown acceptance mode")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

func readPrivateLine(t *testing.T, path string) string {
	t.Helper()
	lines := strings.SplitN(read(t, path), "\n", 4)
	if len(lines) != 4 {
		t.Fatal("generated key file is missing the key line")
	}
	return strings.TrimSuffix(lines[3], "\n")
}

func write(t *testing.T, path, data string) {
	t.Helper()
	must(t, os.WriteFile(path, []byte(data), 0o600))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

const (
	fileValue    = ` private-sample-first 'one' "two" \next `
	initialValue = "private-sample-env"
	rotatedValue = "private-sample-rotated"
	workerFile   = "private-sample-worker-file"
	sharedValue  = "private-sample-shared"
	unusedValue  = "private-sample-unselected"
)

func workerToken(token string) string {
	if token == initialValue {
		return "private-sample-worker-before"
	}
	return "private-sample-worker-after"
}

func TestLaunchFixtures(t *testing.T) {
	dir := makeFixtures(t, t.TempDir())
	key, err := identity.Parse(readPrivateLine(t, filepath.Join(dir, "launch.private")))
	must(t, err)
	for file, token := range map[string]string{"initial.json": initialValue, "rotated.json": rotatedValue} {
		got, _, err := (secrets.FileStore{}).Open(filepath.Join(dir, file), key)
		must(t, err)
		want := secrets.Document{
			{Key: "API_TOKEN", Value: token},
			{Key: "APP_ENV", Value: fileValue},
			{Key: "OPTIONAL_VALUE", Value: unusedValue},
			{Key: "SHARED", Value: sharedValue},
			{Key: "WORKER_FILE", Value: workerFile},
			{Key: "WORKER_TOKEN", Value: workerToken(token)},
		}
		if !slices.Equal(got, want) {
			t.Errorf("unexpected credentials in %s", file)
		}
	}
}

func makeFixtures(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "fixtures")
	must(t, os.Mkdir(dir, 0o700))
	const name = "fort-smoke"
	key, err := identity.Generate()
	must(t, err)
	must(t, key.WritePrivate(filepath.Join(dir, "launch.private"), name))
	wrong, err := identity.Generate()
	must(t, err)
	must(t, wrong.WritePrivate(filepath.Join(dir, "wrong.private"), name))
	for file, token := range map[string]string{"initial.json": initialValue, "rotated.json": rotatedValue} {
		doc := secrets.Document{
			{Key: "API_TOKEN", Value: token},
			{Key: "APP_ENV", Value: fileValue},
			{Key: "WORKER_FILE", Value: workerFile},
			{Key: "WORKER_TOKEN", Value: workerToken(token)},
			{Key: "SHARED", Value: sharedValue},
			{Key: "OPTIONAL_VALUE", Value: unusedValue},
		}
		_, err := (secrets.FileStore{}).Create(filepath.Join(dir, file), doc, name, key)
		must(t, err)
	}
	return dir
}
