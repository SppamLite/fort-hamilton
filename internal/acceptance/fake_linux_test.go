package acceptance

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func installFake(t *testing.T, root string) {
	t.Helper()
	installRecorder(t, root, "")
	must(t, os.Symlink("podman", root+"/podman-compose"))
	t.Cleanup(func() {
		if exists(root + "/violation") {
			t.Error("unsafe or unexpected Podman invocation")
		}
	})
}

func fakePodman(root *os.Root, args []string) int {
	mark := func(name string) {
		if err := root.WriteFile(name, nil, 0o600); err != nil {
			panic(err)
		}
	}
	reject := func() int {
		mark("violation")
		return 125
	}
	if len(args) < 3 || args[0] != "--remote=false" {
		return reject()
	}
	args = args[1:]
	op := strings.Join(args[:2], " ")
	switch op {
	case "compose version":
		mark("probe")
		version, err := root.ReadFile("version")
		if err != nil || len(args) != 2 {
			return reject()
		}
		fmt.Print(string(version))
		return 0
	case "image inspect":
		mark("probe")
		if len(args) != 5 || args[2] != "--format" || args[3] != "{{.Id}} {{.Digest}}" {
			return reject()
		}
		// The kit supplies a single inspection; the image disappears before recheck.
		if !marker(root, "persistent") && root.Remove("image") != nil {
			return 1
		}
		fmt.Println(strings.Repeat("a", 64) + " sha256:" + strings.Repeat("b", 64))
		return 0
	}

	mark("called")
	switch strings.Join(args, " ") {
	case "info --format {{.Host.Security.Rootless}}":
		fmt.Println("true")
		return 0
	case "ps --all --no-trunc --format json":
		if !marker(root, "started") {
			fmt.Println("[]")
			return 0
		}
		data, err := root.ReadFile("containers")
		if err != nil {
			return reject()
		}
		fmt.Print(string(data))
		return 0
	}
	if !marker(root, "launch") {
		return reject()
	}
	switch op {
	case "secret create":
		if len(args) != 8 || args[7] != "-" || marker(root, "digest") {
			return reject()
		}
		scope, ok := strings.CutPrefix(args[3], "io.fort-hamilton.scope=")
		generation, found := strings.CutPrefix(args[5], "io.fort-hamilton.generation=")
		if !ok || !found || !strings.HasPrefix(args[6], scope+"-"+generation+"-") {
			return reject()
		}
		hash := sha256.New()
		if _, err := io.Copy(hash, os.Stdin); err != nil || root.WriteFile("digest", hash.Sum(nil), 0o600) != nil {
			return reject()
		}
		rows := fmt.Sprintf(`[{"Id":%q,"Names":["fort-secret-api"],"State":"running","Labels":{
			"io.podman.compose.project":%q,"com.docker.compose.project":%q,"com.docker.compose.service":"api",
			"com.docker.compose.container-number":"1","io.fort-hamilton.scope":%q,"io.fort-hamilton.generation":%q}}]`, strings.Repeat("a", 64), "server", "server", scope, generation)
		if root.WriteFile("containers", []byte(rows), 0o600) != nil {
			return reject()
		}
	case "compose --podman-path":
		data, err := io.ReadAll(os.Stdin)
		if err != nil || strings.Contains(string(data), "dummy") || !marker(root, "digest") {
			return reject()
		}
		mark("started")
	case "secret ls":
	default:
		return reject()
	}
	return 0
}
