package acceptance

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func debianCompose(network string) string {
	app := strings.Replace(liveCompose, "    network_mode: none\n", "", 1)
	app = strings.Replace(app, "        seq 101", `        set -e
        mkdir -p /tmp/www
        (cat /run/secrets/app-token; printenv FORT_SMOKE_TOKEN) | sha256sum > /tmp/www/proof
        httpd -p 8080 -h /tmp/www
        seq 101`, 1)
	return strings.Replace(app, "\nsecrets:\n", `
  observer:
    image: `+liveImage+`
    depends_on: [check]
    command: ["sleep", "86400"]
networks:
  default:
    name: `+network+`
    external: true
secrets:
`, 1)
}

func checkDebianHost(t *testing.T, podman, provider string) {
	t.Helper()
	path := "/etc/os-release"
	if !exists(path) {
		path = "/usr/lib/os-release"
	}
	release := make(map[string]string)
	for line := range strings.SplitSeq(read(t, path), "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			release[key] = strings.Trim(value, `"'`)
		}
	}
	if runtime.GOARCH != "amd64" || release["ID"] != "debian" || release["VERSION_ID"] != "13" {
		t.Fatal("this test requires Debian 13 amd64")
	}
	if podman != "/usr/bin/podman" || provider != "/usr/bin/podman-compose" {
		t.Fatal("use the Debian packaged tools on PATH")
	}
}

func (p livePodman) checkBaseline(binary string) {
	p.t.Helper()
	if p.run("--version") != "podman version 5.4.2" {
		p.t.Fatal("expected Podman 5.4.2")
	}
	if !slices.Contains(strings.Split(p.run("compose", "version"), "\n"), "podman-compose version 1.3.0") {
		p.t.Fatal("expected podman-compose 1.3.0")
	}
	if p.run("ps", "-aq") != "" || p.run("pod", "ps", "-q") != "" || p.run("secret", "ls", "-q") != "" {
		p.t.Fatal("use a disposable account with no containers, pods or secrets")
	}
	version, err := liveCommand(binary, p.env, 10*time.Second, false, "--version")
	must(p.t, err)
	p.t.Logf("Debian 13 amd64, rootless Podman 5.4.2, podman-compose 1.3.0, %s", version)
	p.t.Log("Fort SHA256:", liveDigest(read(p.t, binary)))
	p.t.Log("BusyBox image ID:", p.run("images", "--no-trunc", "-q", liveImage))
}

func (p livePodman) checkApplication(app, expected string) {
	p.t.Helper()
	observer := p.container("observer")
	all := p.containers("")
	if len(all) != 2 || app == observer || !slices.Contains(all, app) || !slices.Contains(all, observer) {
		p.t.Fatalf("expected only check and observer, got %v", all)
	}
	p.run("exec", observer, "sh", "-ec", `test ! -e /run/secrets/app-token && test -z "${FORT_SMOKE_TOKEN+x}"`)
	proof := liveDigest(fileValue + expected + "\n")
	for attempt := range 15 {
		out := p.run("exec", observer, "sh", "-c", "wget -q -T 1 -O - http://check:8080/proof || :")
		if digest, _, _ := strings.Cut(out, " "); digest == proof {
			break
		}
		if attempt == 14 {
			p.t.Fatal("observer did not receive proof of the expected application credentials")
		}
		time.Sleep(250 * time.Millisecond)
	}
	for _, id := range []string{observer, app} {
		logs, err := liveCommand(p.path, p.env, 10*time.Second, true, "--remote=false", "logs", id)
		must(p.t, err)
		checkLivePlaintext(p.t, logs, "container logs")
	}
}

func (p livePodman) checkCollision(launch func(string)) {
	p.t.Helper()
	reserved := p.scope + "-reserved"
	foreign := p.run("create", "--pull=never", "--network=none", "--name", reserved, liveImage, "sleep", "300")
	if !liveFullID.MatchString(foreign) {
		p.t.Fatal("expected a full ID for the reserved container")
	}
	defer p.remove("rm", foreign)
	launch(reserved)
	if p.run("ps", "-aq", "--no-trunc", "--filter", "name=^"+reserved+"$") != foreign ||
		p.run("inspect", "--format", "{{.State.Running}}", foreign) != "false" {
		p.t.Fatal("launch replaced or started the reserved container")
	}
}

func (p livePodman) checkPartial(root, original string, old []string) []string {
	p.t.Helper()
	if !exists(filepath.Join(root, "injected")) {
		p.t.Fatal("observer failure was not exercised")
	}
	if p.container("check") == original || len(p.containers("observer")) != 0 || len(p.containers("")) != 1 {
		p.t.Fatal("expected only the updated application after observer failure")
	}
	retained := p.secrets()
	if len(retained) != 4 || !slices.Contains(retained, old[0]) || !slices.Contains(retained, old[1]) {
		p.t.Fatal("failed launch did not retain both generations")
	}
	return retained
}
