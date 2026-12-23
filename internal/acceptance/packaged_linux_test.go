package acceptance

import (
	"crypto/rand"
	"encoding/json/v2"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

const apiKeyName = "secret-api-staging"

var (
	packageDeb                = flag.String("deb", "", "approved fort-hamilton amd64 .deb for Debian package acceptance tests")
	packageEditor             = flag.String("editor-ssh", "", "SSH alias of the disposable Debian 13 editor without Podman")
	packageDeploy             = flag.String("deployment-ssh", "", "SSH alias of the disposable Debian 13 deployment guest with rootless Podman")
	packageDeployPreinstalled = flag.Bool("deployment-preinstalled", false, "verify an existing Fort installation instead of installing the .deb on the deployment guest")
	packageSSHConf            = flag.String("ssh-config", "", "optional OpenSSH client configuration for the package test")
	packageExample            = flag.String("example-dir", "../../examples/secret-api", "Secret API example directory from the release tag")
)

func TestDebianPackageSecretAPI(t *testing.T) {
	if *packageEditor == "" && *packageDeploy == "" {
		t.Skip("requires -deb, -editor-ssh and -deployment-ssh for disposable Debian guests")
	}
	if *packageDeb == "" || !packageHostAlias.MatchString(*packageEditor) || !packageHostAlias.MatchString(*packageDeploy) || *packageEditor == *packageDeploy {
		t.Fatal("supply -deb and two distinct, explicitly configured SSH host aliases")
	}
	info, err := os.Stat(*packageDeb)
	must(t, err)
	if filepath.Ext(*packageDeb) != ".deb" || !info.Mode().IsRegular() || info.Size() == 0 {
		t.Fatal("-deb must name a nonempty regular Debian package")
	}
	deb := read(t, *packageDeb)
	digest := liveDigest(deb)
	dotenv := read(t, filepath.Join(*packageExample, ".env.staging"))
	compose := read(t, filepath.Join(*packageExample, "compose.yaml"))
	_, err = packagedFixtureImage(compose)
	must(t, err)
	rows, err := secrets.ParseDotenv(strings.NewReader(dotenv))
	if err != nil {
		t.Fatal("could not parse the tagged Secret API dotenv fixture")
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	oldToken := values["API_TOKEN"]
	if len(values) != packagedAPISecretSize || oldToken != "fort-public-demo-only" {
		t.Fatal("use the public 12-entry Secret API dotenv fixture, not real credentials")
	}
	delete(values, "API_TOKEN")
	if len(values) != len(packagedAPIKeys) {
		t.Fatal("expected 11 public settings")
	}
	for _, key := range packagedAPIKeys {
		if values[key] == "" {
			t.Fatalf("missing public setting %s", key)
		}
	}

	editor := packageGuest{host: *packageEditor, config: *packageSSHConf}
	deploy := packageGuest{host: *packageDeploy, config: *packageSSHConf}
	editorID := editor.preflight(t)
	var deployID string
	if *packageDeployPreinstalled {
		deployID = deploy.checkGuest(t)
	} else {
		deployID = deploy.preflight(t)
	}
	if editorID == deployID {
		t.Fatal("editor and deployment aliases must select different disposable guests")
	}
	editor.mustRun(t, "require no Podman on editor", "/bin/sh", "-c", `! command -v podman >/dev/null && test ! -x /usr/bin/podman`)
	editor = editor.workspace(t)
	deploy = deploy.workspace(t)
	editorVersion := editor.install(t, deb, digest)
	var deployVersion string
	if *packageDeployPreinstalled {
		approved := deploy.prepareApproved(t, deb, digest)
		deployVersion = deploy.verifyInstalled(t, approved)
	} else {
		deployVersion = deploy.install(t, deb, digest)
	}
	if editorVersion != deployVersion {
		t.Fatal("guests reported different Fort versions for the same approved package")
	}

	project := filepath.Join(editor.root, "edit")
	manual := filepath.Join(editor.root, "create")
	remote := filepath.Join(deploy.root, "api")
	editor.mustRun(t, "create editor test directories", "/usr/bin/mkdir", "-m", "700", project, manual)
	deploy.mustRun(t, "create deployment directory", "/usr/bin/mkdir", "-m", "700", remote)
	deploy.upload(t, filepath.Join(remote, "compose.yaml"), strings.NewReader(compose))
	env := []string{"XDG_CONFIG_HOME=" + filepath.Join(editor.root, "config")}
	key, initial := importPackagedAPI(t, editor, project, env, dotenv, oldToken, values)
	wrongKey := createPackagedDocument(t, editor, manual, env, oldToken)
	if key == wrongKey {
		t.Fatal("manual setup did not generate a different key")
	}
	editor.mustRun(t, "require editor still has no Podman", "/bin/sh", "-c", `! command -v podman >/dev/null && test ! -x /usr/bin/podman`)
	t.Log("import, manual creation, save, reopen and discard passed without Podman")

	api := preparePackagedAPI(t, deploy, remote, compose, values)
	name := apiKeyName + ".fort.json"
	deploy.upload(t, filepath.Join(remote, name), strings.NewReader(initial))
	api.launch(wrongKey, true, oldToken)
	api.launch(key, false, oldToken)
	oldIDs := api.verify(oldToken, "wrong-demo-token", values["LOG_LEVEL"])
	t.Log("wrong-key cancellation and the initial Secret API responses passed")

	newToken := "fort-test-" + rand.Text()
	level := "debug"
	if values["LOG_LEVEL"] == level {
		level = "info"
	}
	editPackagedAPI(t, editor, project, env, key, level, newToken, oldToken)
	changed := editor.mustRun(t, "read updated encrypted document", "/usr/bin/cat", filepath.Join(project, name))
	if strings.Contains(changed, newToken) || strings.Contains(changed, oldToken) {
		t.Fatal("updated document contains a plaintext token")
	}
	before, after := packagedEncryptedEntries(t, initial), packagedEncryptedEntries(t, changed)
	if !maps.EqualFunc(before, after, func(string, string) bool { return true }) {
		t.Fatal("edit changed the set of variable names")
	}
	for k, entry := range before {
		wantChange := k == "API_TOKEN" || k == "LOG_LEVEL"
		if (entry != after[k]) != wantChange {
			t.Fatalf("unexpected change status for encrypted entry %s", k)
		}
	}
	next := filepath.Join(deploy.root, "replacement.fort.json")
	deploy.upload(t, next, strings.NewReader(changed))
	deploy.mustRun(t, "replace only the deployment document", "/usr/bin/mv", "-T", "--", next, filepath.Join(remote, name))
	api.launch(key, false, oldToken, newToken)
	api.checkPruned(oldIDs, api.verify(newToken, oldToken, level))
	deploy.mustRun(t, "require no Fort keys on deployment guest", "/bin/sh", "-c", `test ! -e "${XDG_CONFIG_HOME:-$HOME/.config}/fort/keys"`)
	t.Log("redeployment passed: updated LOG_LEVEL, old token rejected, replacement accepted and exactly 12 fresh project secrets")
}

func packagedEncryptedEntries(t *testing.T, document string) map[string]string {
	t.Helper()
	var file struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal([]byte(document), &file); err != nil || len(file.Env) != packagedAPISecretSize {
		t.Fatal("expected 12 encrypted entries in the saved document")
	}
	for _, entry := range file.Env {
		if !strings.HasPrefix(entry, "ENC[") || !strings.HasSuffix(entry, "]") {
			t.Fatal("saved file contains an entry outside the encrypted value format")
		}
	}
	return file.Env
}

func packagedPrivateKey(t *testing.T, g packageGuest, name string) string {
	t.Helper()
	file := filepath.Join(g.root, "config/fort/keys", name+".private")
	if strings.TrimSpace(g.mustRun(t, "check private key file mode", "/usr/bin/stat", "-c", "%a", "--", file)) != "600" {
		t.Fatal("private key must be outside the project and have mode 0600")
	}
	key := ""
	for line := range strings.SplitSeq(g.mustRun(t, "load disposable private key for masked input", "/usr/bin/cat", file), "\n") {
		if strings.HasPrefix(line, "AGE-SECRET-KEY-PQ-1") {
			if key != "" {
				t.Fatal("private key file has more than one key line")
			}
			key = line
		}
	}
	if key == "" {
		t.Fatal("private key file has no key line")
	}
	return key
}

func packagedUnlock(name, key string) []step {
	return []step{{"Edit secrets", "\r"}, {"Enter the private key for " + name + ":", paste(key)}, {mask, "\r"}}
}

func importPackagedAPI(t *testing.T, g packageGuest, dir string, env []string, dotenv, token string, expected map[string]string) (string, string) {
	t.Helper()
	source := filepath.Join(dir, ".env")
	g.upload(t, source, strings.NewReader(dotenv))
	g.terminal(t, dir, env, nil, []step{
		{"Import .env", "\r"},
		{"Key name", paste(apiKeyName) + "\r"},
		{"Save private key to", "\r"},
		{"y Confirm", "y"},
		{"Imported 12 variables", "\x03"},
	}, 0, token)
	if g.mustRun(t, "read original dotenv", "/usr/bin/cat", source) != dotenv {
		t.Fatal("Fort changed the original dotenv file")
	}
	doc := g.mustRun(t, "read imported encrypted file", "/usr/bin/cat", filepath.Join(dir, apiKeyName+".fort.json"))
	entries := packagedEncryptedEntries(t, doc)
	if _, ok := entries["API_TOKEN"]; !ok || strings.Contains(doc, token) {
		t.Fatal("missing encrypted API_TOKEN or plaintext token in the document")
	}
	for name := range expected {
		if _, ok := entries[name]; !ok {
			t.Fatalf("missing encrypted entry %s", name)
		}
	}
	return packagedPrivateKey(t, g, apiKeyName), doc
}

func createPackagedDocument(t *testing.T, g packageGuest, dir string, env []string, token string) string {
	t.Helper()
	const name, variable, value = "fort-create-test", "DUMMY_VALUE", "fort-created-test-value"
	g.terminal(t, dir, env, nil, []step{
		{"Create secrets", "\r"},
		{"Key name", paste(name) + "\r"},
		{"Save private key to", "\r"},
		{"y Confirm", "y"},
		{"No rows.", "n"},
		{"[Done]", variable + "\t" + paste(value)},
		{mask, "\x1b[B\r"},
		{"Unsaved changes", "\x1b[Z\r"},
		{"Encrypted document saved", "\x03"},
	}, 0, token)
	key := packagedPrivateKey(t, g, name)
	path := filepath.Join(dir, name+".fort.json")
	before := g.mustRun(t, "read manually created file", "/usr/bin/cat", path)
	g.terminal(t, dir, env, nil, append(packagedUnlock(name, key), step{variable, "\t\x1b[C\x1b[C\r"}, step{value, "\x03"}), 0, token, key)
	g.terminal(t, dir, env, nil, append(packagedUnlock(name, key),
		step{variable, "\r"}, step{"[Done]", "\t\x05" + paste("-discard") + "\x1b[B\r"},
		step{"Unsaved changes", "\x1b"}, step{"Discard this draft?", "\x1b[C\r"}, step{"Edit secrets", "q"}), 0, token, key)
	if g.mustRun(t, "check saved file after discard", "/usr/bin/cat", path) != before {
		t.Fatal("discarding a draft changed the saved file")
	}
	return key
}

func editPackagedAPI(t *testing.T, g packageGuest, dir string, env []string, key, level, token, oldToken string) {
	t.Helper()
	// A reopened document sorts names. Select by name rather than assuming
	// the table has the same row order as the imported dotenv file.
	for _, e := range []secrets.Entry{{Key: "LOG_LEVEL", Value: level}, {Key: "API_TOKEN", Value: token}} {
		replace := "\t\x05\x15" + paste(e.Value) + "\x1b[B\r\x1b[Z\r"
		g.terminal(t, dir, env, nil, append(packagedUnlock(apiKeyName, key),
			step{"SQLITE_JOURNAL_MODE", "/"}, step{"Find secrets", paste(e.Key) + "\r"},
			step{"Find: " + e.Key, "\r"}, step{"[Done]", replace}, step{"Encrypted document saved", "\x03"}), 0, key, token, oldToken)
	}
	g.terminal(t, dir, env, nil, append(packagedUnlock(apiKeyName, key), step{"SQLITE_JOURNAL_MODE", "\x03"}), 0, key, token, oldToken)
}
