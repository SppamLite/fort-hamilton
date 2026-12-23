package acceptance

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func offlineEnv(tools, home string) []string {
	return []string{"PATH=" + tools, "HOME=" + home, "TERM=xterm-256color"}
}

func editAndReopen(t *testing.T, binary, dir string, env []string, name, keyPath, suffix string) {
	t.Helper()
	key := readPrivateLine(t, keyPath)
	prompt := "Enter the private key for " + name + ":"
	document := dir + "/" + name + ".fort.json"
	before := read(t, document)
	session(t, binary, dir, env, nil, []step{
		{"Edit secrets", "\r"},
		{prompt, paste("@" + keyPath)},
		{mask, "\r"},
		{keyPrefixError, paste(key)},
		{mask, "\r"},
		{"API_TOKEN", "\r"},
		{"[Done]", "\t\x05" + paste(suffix) + "\x1b[B\r"},
		{"Unsaved changes", "\x1b[Z\r"},
		{"Encrypted document saved", "\x03"},
	}, 48, 0)
	if read(t, document) == before {
		t.Fatal("edit did not change the encrypted document")
	}
	session(t, binary, dir, env, nil, []step{
		{"Edit secrets", "\r"}, {prompt, paste(key)}, {mask, "\r"}, {"API_TOKEN", "\x03"},
	}, 48, 0)
}

func runOffline(t *testing.T, binary string) {
	t.Helper()
	root := t.TempDir()
	dev, server, tools := root+"/sandbox", root+"/server", root+"/bin"
	for _, dir := range []string{dev, server, tools} {
		must(t, os.Mkdir(dir, 0o700))
	}
	const name = "bath-beach-sandbox"
	const initial = " dummy"
	const suffix = ` 'one' = $HOME "two" \next `
	env := offlineEnv(tools, root)
	session(t, binary, dev, env, nil, []step{
		{"Create secrets", "\r"},
		{"Key name", paste(name) + "\r"},
		{"Save private key to", "\r"},
		{"y Confirm", "y"},
		{"No rows.", "n"},
		{"[Done]", "API_TOKEN\t" + paste(initial)},
		{mask, "\x1b[B\r"},
		{"Unsaved changes", "\x1b[Z\r"},
		{"Encrypted document saved", "\x03"},
	}, 48, 0)
	keyPath := root + "/.config/fort/keys/" + name + ".private"
	editAndReopen(t, binary, dev, env, name, keyPath, suffix)

	// Transfer only the deployment files to a separate HOME.
	env = offlineEnv(tools, server)
	installFake(t, tools)
	write(t, tools+"/version", "podman version 6.2.1\npodman-compose version 1.6.0\n")
	write(t, tools+"/persistent", "")
	path, compose := server+"/"+name+".fort.json", server+"/compose.yaml"
	good := read(t, dev+"/"+name+".fort.json")
	original := read(t, "../project/testdata/api-token.yaml")
	write(t, path, good)
	write(t, compose, original)
	args := []string{"up"}
	reject := func(want string) {
		t.Helper()
		out := session(t, binary, server, env, args, nil, 48, 1)
		if !strings.Contains(out, want) || strings.Contains(out, "private-marker") || strings.Contains(out, "Confirm launch") || strings.Contains(out, "Enter the private key") || exists(tools+"/probe") || exists(tools+"/called") {
			t.Fatalf("expected %q rejection before review, unlock or Podman", want)
		}
	}
	legacy := server + "/.fort.json"
	write(t, legacy, good)
	reject("keep exactly one")
	must(t, os.Remove(legacy))
	mixed := strings.NewReplacer("type: mount", "type: env", "target: api-token", "target: API_TOKEN").Replace(original)
	for _, setting := range []string{"env_file: private-marker.env", "environment: [API_TOKEN=private-marker]"} {
		write(t, compose, strings.Replace(mixed, "    secrets:", "    "+setting+"\n    secrets:", 1))
		field, _, _ := strings.Cut(setting, ":")
		reject(field)
	}
	write(t, compose, original)
	var bad map[string]json.RawMessage
	must(t, json.Unmarshal([]byte(good), &bad))
	mac := bad["mac"]
	if len(mac) < 3 {
		t.Fatal("missing document MAC")
	}
	if mac[1] == 'A' {
		mac[1] = 'B'
	} else {
		mac[1] = 'A'
	}
	data, err := json.Marshal(bad)
	must(t, err)
	write(t, path, string(data))
	// Match footers: a partial redraw may emit only the changed page digit.
	steps := []step{{"↓ Next", "\x1b[B"}, {"y Confirm", "y"}, {"Enter the private key for " + name + ":", paste(readPrivateLine(t, keyPath))}, {mask, "\r"}}
	out := session(t, binary, server, env, args, steps, 15, 1)
	for _, want := range []string{"Confirm launch", "authenticate", "API_TOKEN", "/run/secrets/api-token", path, compose} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in launch review or rejection", want)
		}
	}
	if !exists(tools+"/probe") || exists(tools+"/called") {
		t.Fatal("expected only probes before MAC rejection")
	}
	write(t, path, good)
	write(t, tools+"/launch", "")
	out = session(t, binary, server, env, args, steps, 15, 0)
	if !strings.Contains(out, "started") || !exists(tools+"/started") {
		t.Fatal("stack did not start")
	}
	digest := sha256.Sum256([]byte(initial + suffix))
	if read(t, tools+"/digest") != string(digest[:]) {
		t.Fatal("secret stdin did not match the edited bytes")
	}
	entries, err := os.ReadDir(server)
	must(t, err)
	if len(entries) != 2 || read(t, path) != good || read(t, compose) != original || strings.Contains(good, "AGE-SECRET-KEY-") || strings.Contains(good, "dummy") {
		t.Fatal("server HOME must contain only the unchanged deployment files without plaintext credentials")
	}
}

func runSelfTest(t *testing.T, binary string) {
	t.Helper()
	root := t.TempDir()
	fixtures := makeFixtures(t, root)
	dir := root + "/project"
	must(t, os.Mkdir(dir, 0o700))
	must(t, os.Rename(fixtures+"/initial.json", dir+"/fort-smoke.fort.json"))
	env := offlineEnv(root, root)
	keyPath := fixtures + "/launch.private"
	editAndReopen(t, binary, dir, env, "fort-smoke", keyPath, "-edited")
	write(t, dir+"/compose.yaml", debianCompose("fort-offline"))
	installFake(t, root)
	const missing = "not available in the local Podman store"
	for _, v := range []struct{ provider, podman, want string }{
		{"1.2.9", "5.4.2", "needs podman-compose 1.3.0"},
		{"2.0.0", "6.2.1", "needs podman-compose 1.3.0"},
		{"1.3.0", "5.4.1", "needs Podman 5.4.2"},
		{"1.3.0", "5.4.2", ""},
		{"1.6.0", "6.2.1", ""},
	} {
		write(t, root+"/version", "podman-compose version "+v.provider+"\npodman version "+v.podman+"\n")
		if v.want != "" {
			up(t, binary, dir, env, "", v.want, false)
			continue
		}
		up(t, binary, dir, env, "", missing, false)
		write(t, root+"/image", "")
		up(t, binary, dir, env, readPrivateLine(t, fixtures+"/wrong.private"), "", true)
		if exists(root + "/called") {
			t.Fatal("preflight or wrong key invoked more than probes")
		}
		write(t, root+"/image", "")
		up(t, binary, dir, env, readPrivateLine(t, keyPath), missing, false)
		must(t, os.Remove(root+"/called"))
	}
}
