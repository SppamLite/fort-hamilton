package acceptance

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"go.yaml.in/yaml/v4"
)

const (
	packagedAPIMount      = "/run/secrets/api-token"
	packagedAPIPort       = "127.0.0.1:8080"
	packagedAPISecretSize = 12
)

var (
	packagedAPIImage = regexp.MustCompile(`^ghcr\.io/sppamlite/fort-secret-api@sha256:[0-9a-f]{64}$`)
	packagedSecretID = regexp.MustCompile(`^[0-9a-f]{25}$`)
	packagedAPIKeys  = []string{
		"APP_ENV", "LOG_LEVEL", "HTTP_HOST", "HTTP_PORT", "HTTP_READ_TIMEOUT", "HTTP_WRITE_TIMEOUT",
		"HTTP_MAX_BODY_BYTES", "CORS_ALLOWED_ORIGIN", "SQLITE_PATH", "SQLITE_BUSY_TIMEOUT_MS", "SQLITE_JOURNAL_MODE",
	}
)

// The test accepts the tagged demo's shape, not arbitrary Compose options such
// as host networking, service overrides, custom volumes, or extra services.
func packagedFixtureImage(compose string) (string, error) {
	var fixture struct {
		Services map[string]struct {
			Image       string
			PullPolicy  string `yaml:"pull_policy"`
			Ports       []string
			ReadOnly    bool     `yaml:"read_only"`
			CapDrop     []string `yaml:"cap_drop"`
			SecurityOpt []string `yaml:"security_opt"`
			Secrets     []struct{ Source, Type, Target string }
		}
		Secrets map[string]struct {
			Variable string `yaml:"x-fort-sops"`
		}
	}
	if err := yaml.Load([]byte(compose), &fixture, yaml.WithKnownFields()); err != nil {
		return "", errors.New("expected one valid Secret API demo Compose document")
	}
	api, ok := fixture.Services["api"]
	if !ok || len(fixture.Services) != 1 || !packagedAPIImage.MatchString(api.Image) ||
		api.PullPolicy != "never" || !slices.Equal(api.Ports, []string{packagedAPIPort + ":8080"}) {
		return "", errors.New("expected one api service with a pinned Secret API image and only 127.0.0.1:8080 published")
	}
	if !api.ReadOnly || !slices.Equal(api.CapDrop, []string{"ALL"}) || !slices.Equal(api.SecurityOpt, []string{"no-new-privileges:true"}) {
		return "", errors.New("expected the demo's read-only service and restricted privileges")
	}
	if len(fixture.Secrets) != packagedAPISecretSize || len(api.Secrets) != packagedAPISecretSize {
		return "", errors.New("expected exactly 12 Secret API secret bindings")
	}
	seen := make(map[string]bool)
	for _, ref := range api.Secrets {
		key := fixture.Secrets[ref.Source].Variable
		valid := ref.Type == "env" && slices.Contains(packagedAPIKeys, key) && ref.Target == key ||
			ref.Type == "mount" && key == "API_TOKEN" && ref.Target == "api-token"
		if !valid || seen[key] {
			return "", errors.New("expected 11 environment targets and the API token mount without duplicates")
		}
		seen[key] = true
	}
	return api.Image, nil
}

type packagedAPI struct {
	t                                   *testing.T
	g                                   packageGuest
	dir, compose, image, scope, project string
	expected                            map[string]string
	volumes                             []string
}

// compose is the approved fixture's contents, already copied to dir/compose.yaml.
func preparePackagedAPI(t *testing.T, g packageGuest, dir, compose string, expected map[string]string) *packagedAPI {
	t.Helper()
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		t.Fatal("deployment directory must be an absolute, clean path")
	}
	if len(expected) != len(packagedAPIKeys) {
		t.Fatal("expected exactly 11 public Secret API settings")
	}
	for _, key := range packagedAPIKeys {
		if expected[key] == "" {
			t.Fatalf("missing public setting %s", key)
		}
	}
	image, err := packagedFixtureImage(compose)
	must(t, err)
	p := &packagedAPI{
		t: t, g: g, dir: dir, compose: compose, image: image, expected: maps.Clone(expected),
		project: filepath.Base(dir), scope: "fort-" + liveDigest(filepath.Join(dir, "compose.yaml"))[:32],
	}
	p.checkCompose()
	p.checkRuntime()
	p.checkEmpty()
	p.registerCleanup()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute+10*time.Second)
	defer cancel()
	if _, err := g.run(ctx, nil, "/usr/bin/timeout", "--kill-after=5s", "180s", "/usr/bin/podman", "--remote=false",
		"pull", "--quiet", "--tls-verify=true", image); err != nil {
		t.Fatalf("pull pinned Secret API image: %v", err)
	}
	t.Logf("Debian 13 amd64, rootless Podman 5.4.2, podman-compose 1.3.0; Secret API image %s", image)
	return p
}

func (p *packagedAPI) checkCompose() {
	p.t.Helper()
	path := filepath.Join(p.dir, "compose.yaml")
	resolved := p.g.mustRun(p.t, "resolve deployment Compose file", "/usr/bin/realpath", "-e", "--", path)
	if strings.TrimSpace(resolved) != path {
		p.t.Fatal("deployment Compose path must not traverse symlinks")
	}
	p.g.mustRun(p.t, "require regular deployment Compose file", "/usr/bin/test", "-f", path)
	ctx, cancel := context.WithTimeout(p.t.Context(), 30*time.Second)
	defer cancel()
	actual, err := p.g.run(ctx, nil, "/usr/bin/head", "-c", strconv.Itoa(len(p.compose)+1), "--", path)
	must(p.t, err)
	if actual != p.compose {
		p.t.Fatal("guest compose.yaml differs from the approved fixture")
	}
}

func (p *packagedAPI) checkRuntime() {
	p.t.Helper()

	if p.podman("check local rootless Podman", "info", "--format", "{{.Host.Security.Rootless}}") != "true" ||
		p.podman("read Podman version", "--version") != "podman version 5.4.2" {
		p.t.Fatal("deployment guest needs local rootless Podman 5.4.2 at /usr/bin/podman")
	}
	out := p.g.mustRun(p.t, "read Debian Compose provider version", "/usr/bin/env", "PATH=/usr/bin:/bin",
		"PODMAN_COMPOSE_PROVIDER=/usr/bin/podman-compose", "/usr/bin/podman", "--remote=false", "compose", "version")
	if !slices.Contains(strings.Split(strings.TrimSpace(out), "\n"), "podman-compose version 1.3.0") {
		p.t.Fatal("deployment guest needs podman-compose 1.3.0 at /usr/bin/podman-compose")
	}
}

func (p *packagedAPI) podmanCommand(args ...string) (string, error) {
	// A test's context is canceled before its cleanup callbacks run.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := p.g.run(ctx, nil, append([]string{"/usr/bin/podman", "--remote=false"}, args...)...)
	return strings.TrimSpace(out), err
}

func (p *packagedAPI) podman(label string, args ...string) string {
	p.t.Helper()
	out, err := p.podmanCommand(args...)
	if err != nil {
		p.t.Fatalf("%s: %v", label, err)
	}
	return out
}

// checkEmpty allows the built-in network and cached images, including the test
// image after the explicit pull. It never removes anything from the store.
func (p *packagedAPI) checkEmpty() {
	p.t.Helper()
	for _, argv := range [][]string{{"ps", "-aq"}, {"pod", "ps", "-q"}, {"secret", "ls", "-q"}, {"volume", "ls", "-q"}} {
		if p.podman("check empty deployment store", argv...) != "" {
			p.t.Fatalf("expected no resources from podman %s", strings.Join(argv, " "))
		}
	}
	for _, name := range strings.Fields(p.podman("list local networks", "network", "ls", "--format", "{{.Name}}")) {
		if name != "podman" {
			p.t.Fatal("expected no networks except Podman's default network")
		}
	}
}

func (p *packagedAPI) projectSecretIDs() []string {
	p.t.Helper()
	ids := strings.Fields(p.podman("list project secrets", "secret", "ls", "-q", "--filter", "name=^"+p.scope+"-"))
	slices.Sort(ids)
	if slices.ContainsFunc(ids, func(id string) bool { return !packagedSecretID.MatchString(id) }) || len(slices.Compact(slices.Clone(ids))) != len(ids) {
		p.t.Fatal("invalid or repeated project secret ID")
	}
	return ids
}

func (p *packagedAPI) projectContainers() []string {
	p.t.Helper()
	ids := strings.Fields(p.podman("list project containers", "ps", "-aq", "--no-trunc", "--filter", "label=io.podman.compose.project="+p.project))
	if slices.ContainsFunc(ids, func(id string) bool { return !liveFullID.MatchString(id) }) {
		p.t.Fatal("invalid project container ID")
	}
	return ids
}

func (p *packagedAPI) registerCleanup() {
	// Keep each resource class in a separate callback so a listing failure
	// cannot prevent the other classes from being cleaned up.
	remove := func(label string, args ...string) {
		p.t.Helper()
		if _, err := p.podmanCommand(args...); err != nil {
			p.t.Errorf("%s: %v", label, err)
		}
	}
	p.t.Cleanup(p.checkEmpty)
	p.t.Cleanup(func() {
		name := p.project + "_default"
		names := strings.Fields(p.podman("list project network", "network", "ls", "--format", "{{.Name}}", "--filter", "label=io.podman.compose.project="+p.project))
		if slices.Contains(names, name) {
			remove("remove project network", "network", "rm", name)
		}
	})
	p.t.Cleanup(func() {
		for _, id := range p.projectSecretIDs() {
			out, err := p.podmanCommand("secret", "inspect", "--format", `{{.Spec.Name}} {{index .Spec.Labels "io.fort-hamilton.scope"}} {{index .Spec.Labels "io.fort-hamilton.generation"}}`, id)
			fields := strings.Fields(out)
			if err != nil || len(fields) != 3 || fields[1] != p.scope || !strings.HasPrefix(fields[0], p.scope+"-"+fields[2]+"-") {
				p.t.Error("could not confirm ownership of a candidate project secret; left it untouched")
				continue
			}
			remove("remove project secret", "secret", "rm", id)
		}
	})
	p.t.Cleanup(func() {
		ids := strings.Fields(p.podman("list project pod", "pod", "ps", "-q", "--no-trunc", "--filter", "name=^pod_"+p.project+"$"))
		for _, id := range ids {
			if !liveFullID.MatchString(id) {
				p.t.Error("invalid project pod ID; left it untouched")
				continue
			}
			remove("remove project pod", "pod", "rm", id)
		}
	})
	p.t.Cleanup(func() {
		// Compose can remove an earlier container without removing the image's
		// anonymous volumes. Remove only volumes seen on project containers.
		for _, name := range p.volumes {
			remove("remove project anonymous volume", "volume", "rm", "--ignore", name)
		}
	})
	p.t.Cleanup(func() {
		for _, id := range p.projectContainers() {
			remove("remove project container", "rm", "-f", "--time", "2", "--volumes", id)
		}
	})
}

func (p *packagedAPI) launch(key string, wrong bool, forbidden ...string) {
	p.t.Helper()
	if key == "" {
		p.t.Fatal("launch needs a private key line")
	}
	if wrong {
		p.checkEmpty()
	}
	p.checkCompose()
	entries := strings.Split(p.g.mustRun(p.t, "list launch files", "/usr/bin/find", p.dir,
		"-mindepth", "1", "-maxdepth", "1", "-printf", "%y %f\\0"), "\x00")
	slices.Sort(entries)
	if !slices.Equal(entries, []string{"", "f compose.yaml", "f " + apiKeyName + ".fort.json"}) {
		p.t.Fatal("deployment directory must contain only the two regular launch files")
	}
	unlock := "Enter the private key for " + apiKeyName + ":"
	steps := []step{{"y Confirm", "y"}, {unlock, paste(key)}, {mask, "\r"}}
	status := 0
	if wrong {
		steps = append(steps, step{"match " + apiKeyName, "\x1b"})
		status = 1
	}
	out := ansi.Strip(p.g.terminal(p.t, p.dir, []string{"PATH=/usr/bin:/bin", "PODMAN_COMPOSE_PROVIDER=/usr/bin/podman-compose"}, []string{"up"}, steps, status, append(slices.Clone(forbidden), key)...))
	start, end := strings.Index(out, "Confirm launch"), strings.Index(out, unlock)
	if start < 0 || end <= start {
		p.t.Fatal("expected launch review before unlock")
	}
	review := out[start:end]
	for _, row := range []string{"Project: " + p.project, "Key name: " + apiKeyName, "Selected secrets: 12", "Service: api", "Image: " + p.image, "Variable: API_TOKEN", "File: " + packagedAPIMount} {
		if !strings.Contains(review, row) {
			p.t.Fatalf("launch review is missing %q", row)
		}
	}
	for _, key := range packagedAPIKeys {
		if !strings.Contains(review, "Env: "+key) {
			p.t.Fatalf("launch review is missing environment target %s", key)
		}
	}
	if wrong {
		if !strings.Contains(out[end:], "fort up: canceled") || strings.Contains(out[end:], "health was not checked") {
			p.t.Fatal("wrong key did not lead to a canceled launch")
		}
		p.checkEmpty()
	} else if !strings.Contains(out[end:], "Compose project "+p.project+" started.") ||
		!strings.Contains(out[end:], "health was not checked") || strings.Contains(out[end:], "Warning:") {
		p.t.Fatal("expected a successful launch without warnings")
	}
}

func (p *packagedAPI) request(ctx context.Context, path, token string) (int, string, error) {
	args := []string{
		"/usr/bin/curl", "--disable", "--silent", "--show-error", "--noproxy", "*", "--proto", "=http",
		"--connect-timeout", "2", "--max-time", "4", "--max-filesize", "65536", "--write-out", "\n%{http_code}",
	}
	var stdin io.Reader
	if token != "" {
		stdin = strings.NewReader("Authorization: Bearer " + token + "\n")
		args = append(args, "--header", "@-")
	}
	out, err := p.g.run(ctx, stdin, append(args, "http://"+packagedAPIPort+path)...)
	if err != nil {
		return 0, out, err
	}
	end := strings.LastIndexByte(out, '\n')
	if end < 0 || len(out)-end != 4 {
		return 0, out, errors.New("missing curl HTTP status")
	}
	status, err := strconv.Atoi(out[end+1:])
	if err != nil || status < 100 || status > 599 {
		return 0, out, errors.New("invalid curl HTTP status")
	}
	return status, out[:end], nil
}

func packagedAPIJSONMatches(body string, want map[string]string) bool {
	var got map[string]string
	return json.Unmarshal([]byte(body), &got) == nil && maps.Equal(got, want)
}

func (p *packagedAPI) verify(token, rejected, logLevel string) []string {
	p.t.Helper()
	validToken := func(value string) bool {
		return value != "" && strings.TrimSpace(value) == value && strings.IndexFunc(value, func(r rune) bool { return r < ' ' || r > '~' }) < 0
	}
	if !validToken(token) || !validToken(rejected) || rejected == token || logLevel == "" {
		p.t.Fatal("API verification needs two distinct printable tokens and a log level")
	}
	checkOutput := func(label, data string) {
		p.t.Helper()
		for _, value := range []string{token, rejected, "AGE-SECRET-KEY-"} {
			quoted := strconv.Quote(value)
			if strings.Contains(data, value) || strings.Contains(data, quoted[1:len(quoted)-1]) {
				p.t.Fatalf("credential in %s", label)
			}
		}
	}
	ids := p.projectContainers()
	if len(ids) != 1 || p.podman("check api container port", "port", ids[0], "8080/tcp") != packagedAPIPort {
		p.t.Fatal("expected one project container with port 8080 published only on loopback")
	}
	id := ids[0]
	mounts := p.podman("list api container volumes", "container", "inspect", "--format", `{{range .Mounts}}{{if eq .Type "volume"}}{{println .Name}}{{end}}{{end}}`, id)
	for _, name := range strings.Fields(mounts) {
		if !liveFullID.MatchString(name) {
			p.t.Fatal("expected only anonymous volumes on the api container")
		}
		if !slices.Contains(p.volumes, name) {
			p.volumes = append(p.volumes, name)
		}
	}
	ctx, cancel := context.WithTimeout(p.t.Context(), 25*time.Second)
	defer cancel()
	for {
		status, body, err := p.request(ctx, "/healthz", "")
		checkOutput("health response", body)
		if err == nil && status == 200 {
			if !packagedAPIJSONMatches(body, map[string]string{"status": "ok"}) {
				p.t.Fatal("health response does not match the documented status body")
			}
			break
		}
		select {
		case <-ctx.Done():
			p.t.Fatal("Secret API did not return HTTP 200 from /healthz within 25 seconds")
		case <-time.After(250 * time.Millisecond):
		}
	}
	for _, request := range []struct {
		label, bearer string
		want          int
	}{
		{"missing authorization", "", 401},
		{"rejected authorization", rejected, 401},
		{"accepted authorization", token, 200},
	} {
		ctx, cancel := context.WithTimeout(p.t.Context(), 8*time.Second)
		status, body, err := p.request(ctx, "/api/env-variables", request.bearer)
		cancel()
		checkOutput(request.label+" response", body)
		if err != nil {
			p.t.Fatalf("%s: API request failed: %v", request.label, err)
		}
		if status != request.want {
			p.t.Fatalf("%s: got HTTP %d, want %d", request.label, status, request.want)
		}
		if request.want == 200 {
			want := maps.Clone(p.expected)
			want["LOG_LEVEL"], want["API_TOKEN_SOURCE"] = logLevel, packagedAPIMount
			if !packagedAPIJSONMatches(body, want) {
				p.t.Fatal("authenticated reply did not contain exactly the expected settings and token mount path")
			}
		}
	}
	// Capture both log streams without letting SSH errors or test output print them.
	logs := p.g.mustRun(p.t, "read Secret API logs", "/bin/sh", "-c", `exec /usr/bin/podman --remote=false logs "$1" 2>&1`, "podman-logs", id)
	checkOutput("Secret API logs", logs)
	secrets := p.projectSecretIDs()
	if len(secrets) != packagedAPISecretSize {
		p.t.Fatalf("got %d project secrets, want %d", len(secrets), packagedAPISecretSize)
	}
	return secrets
}

func (p *packagedAPI) checkPruned(old, current []string) {
	p.t.Helper()
	if len(old) != packagedAPISecretSize || len(current) != packagedAPISecretSize ||
		slices.ContainsFunc(current, func(id string) bool { return slices.Contains(old, id) }) {
		p.t.Fatal("expected 12 fresh project secrets and no IDs from the previous generation")
	}
}

func TestPackagedAPIFixture(t *testing.T) {
	if *mode == "self-test" || *mode == "debian13" {
		t.Skip("the standalone Debian kit does not include the source checkout's Secret API example")
	}
	compose := read(t, "../../examples/secret-api/compose.yaml")
	image, err := packagedFixtureImage(compose)
	must(t, err)
	for _, tc := range []struct{ name, compose string }{
		{"tag", strings.Replace(compose, image, "ghcr.io/sppamlite/fort-secret-api:latest", 1)},
		{"other repository", strings.Replace(compose, "ghcr.io/sppamlite/", "ghcr.io/other/", 1)},
		{"all interfaces", strings.Replace(compose, "127.0.0.1:8080:8080", "0.0.0.0:8080:8080", 1)},
		{"host networking", strings.Replace(compose, "    ports:", "    network_mode: host\n    ports:", 1)},
		{"another service", strings.Replace(compose, "  api:", "  extra: {}\n  api:", 1)},
		{"another document", compose + "\n---\n{}\n"},
		{"wrong target", strings.Replace(compose, "target: LOG_LEVEL", "target: LOG_LEVEL_WRONG", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := packagedFixtureImage(tc.compose); err == nil {
				t.Fatal("unexpected approval of changed fixture")
			}
		})
	}
}

func TestPackagedAPIExactJSON(t *testing.T) {
	want := map[string]string{"status": "ok"}
	if !packagedAPIJSONMatches("{\"status\":\"ok\"}\n", want) {
		t.Fatal("rejected expected JSON")
	}
	for _, body := range []string{`{"status":"ok","extra":"x"}`, `{"status":"no","status":"ok"}`, `{"status":true}`, `{"status":"ok"}{}`} {
		if packagedAPIJSONMatches(body, want) {
			t.Fatal("unexpected acceptance of a changed JSON response")
		}
	}
}
