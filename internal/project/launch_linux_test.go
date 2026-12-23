package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"

	"fort-hamilton.sppamlitte.us/internal/identity"
	"fort-hamilton.sppamlitte.us/internal/secrets"
)

const launchYAML = `services:
  app:
    image: localhost/app:1
    pull_policy: always
    labels: [example=keep]
    secrets:
      - source: file-token
        target: app-token
      - source: env-token
        target: APP_TOKEN
        type: env
      - preexisting
  helper:
    image: localhost/app:1
secrets:
  file-token: {` + secretSelector + `: FILE_TOKEN}
  env-token: {` + secretSelector + `: ENV_TOKEN}
  unused: {` + secretSelector + `: NOT_IN_DOCUMENT}
  preexisting: {external: true}
`

const fixtureID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func launchFixture(t *testing.T) *LaunchPlan {
	t.Helper()
	dir, podman := t.TempDir(), stubPodmanPath(t)
	writeLauncher(t, &LaunchPlan{podman: podman}, "exit 88\n")
	key, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (secrets.FileStore{}).Create(filepath.Join(dir, ".fort.json"), launchDoc(), "sandbox", key); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "compose.yaml"), launchYAML, 0o600)
	p, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PrepareLaunch(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func writeLauncher(t *testing.T, plan *LaunchPlan, script string) {
	t.Helper()
	writeTestFile(t, plan.podman, `#!/bin/sh
set -eu
for arg do
  case "$arg" in *private-sample*) exit 90;; esac
done
if /usr/bin/env | /bin/grep -Fq private-sample; then exit 90; fi
test -z "${PRIVATE_KEY+x}${AMBIENT_SECRET+x}${FILE_TOKEN+x}${ENV_TOKEN+x}${DOCKER_HOST+x}${CONTAINER_HOST+x}${COMPOSE_FILE+x}${LD_PRELOAD+x}"
test "$1" = --remote=false
shift
case "$*" in
  'compose version') test "${PWD%/*}" = /tmp; echo 'podman-compose version 1.3.0'; echo 'podman version 5.4.2'; exit;;
  'info --format {{.Host.Security.Rootless}}') echo true; exit;;
  'image inspect --format {{.Id}} {{.Digest}} localhost/app:1')
    if test -f changed-image; then /bin/cat changed-image
    else echo '`+fixtureID+` sha256:`+fixtureID+`'; fi
    exit;;
  'ps --all --no-trunc --format json')
    if test -f after-launch; then /bin/cat after-launch
    elif test -f before-launch; then /bin/cat before-launch
    else echo '[]'; fi
    exit;;
esac
`+script, 0o700)
}

func launchDoc() secrets.Document {
	return secrets.Document{
		{Key: "FILE_TOKEN", Value: " first=private-sample-file 'snow' \"${HOME}\" \\  "},
		{Key: "ENV_TOKEN", Value: " private-sample-env=a=b '$PATH' \"$$\" more text "},
		{Key: "IGNORED", Value: "private-sample-unused"},
		{Key: "EMPTY", Value: ""},
	}
}

func TestComposeProjectNames(t *testing.T) {
	for _, tc := range []struct{ directory, environment, header, want string }{
		{"My.App-2", "", "", "myapp-2"},
		{"app", "", "name: existing_db\n", "existing_db"},
		{"app", "production", "", "production"},
		{"app", "production", "name: production\n", "production"},
		{"app", "production", "name: staging\n", ""},
		{"app", "", "name: ${PROJECT}\n", ""},
		{"app", "", "name: []\n", ""},
		{"...", "", "", ""},
	} {
		cfg, err := rewriteWithImages([]byte(tc.header+launchYAML), "fort-scope", "gen", composeNames{directory: tc.directory, environment: tc.environment}, nil)
		if tc.want == "" {
			if err == nil {
				t.Errorf("accepted ambiguous name: %+v", tc)
			}
			continue
		}
		if err != nil || cfg.project != tc.want || cfg.containers[tc.want+"_app_1"].service != "app" || cfg.bindings[0].name != "fort-scope-gen-1" {
			t.Errorf("project for %+v = %q, %v", tc, cfg.project, err)
		}
	}
}

func TestLaunchSnapshotsComposeProjectName(t *testing.T) {
	t.Setenv("COMPOSE_PROJECT_NAME", "existing")
	plan := launchFixture(t)
	t.Setenv("COMPOSE_PROJECT_NAME", "other")
	cmd := plan.composeUp(t.Context(), "delegate")
	if plan.Name() != "existing" || !slices.Contains(cmd.Env, "COMPOSE_PROJECT_NAME=existing") || slices.Contains(cmd.Args, "-p") {
		t.Fatal("launch did not preserve the reviewed Compose project")
	}
}

func TestLaunchScopeUsesCanonicalComposePath(t *testing.T) {
	original := launchFixture(t)
	aliasDir := t.TempDir()
	writeTestFile(t, filepath.Join(aliasDir, ".fort.json"), readLaunchTest(t, original, ".fort.json"), 0o600)
	if err := os.Symlink(filepath.Join(original.dir, "compose.yaml"), filepath.Join(aliasDir, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	local, err := Discover(aliasDir)
	if err != nil {
		t.Fatal(err)
	}
	alias, err := PrepareLaunch(t.Context(), local)
	if err != nil {
		t.Fatal(err)
	}
	if alias.scope != original.scope || alias.Name() != original.Name() || alias.dir != original.dir {
		t.Fatalf("same Compose file resolved to distinct project names or directories: %q/%q vs %q/%q", alias.Name(), alias.dir, original.Name(), original.dir)
	}
	if err := os.Remove(local.Compose.Path); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, local.Compose.Path, launchYAML, 0o600)
	writeLauncher(t, alias, ": > unexpected\nexit 93\n")
	if launched, err := alias.Run(t.Context(), launchDoc()); launched || !errors.Is(err, ErrLaunchChanged) {
		t.Fatalf("redirected Compose path: %t, %v", launched, err)
	}
	assertNoLaunchFile(t, alias, "unexpected")
	distinct, err := PrepareLaunch(t.Context(), local)
	if err != nil {
		t.Fatal(err)
	}
	if distinct.scope == original.scope {
		t.Fatal("distinct Compose paths with identical content share a scope")
	}
}

func TestLaunchRejectsChangedInputsBeforeStaging(t *testing.T) {
	for _, change := range []string{"compose edit", "compose replacement", "document", "image ID", "image digest"} {
		t.Run(change, func(t *testing.T) {
			plan := launchFixture(t)
			writeLauncher(t, plan, ": > unexpected\nexit 93\n")
			other := strings.Repeat("b", 64)
			switch change {
			case "compose edit":
				writeTestFile(t, plan.source, strings.Replace(launchYAML, "app-token", "new-token", 1), 0o600)
				stamp := plan.compose.info.ModTime()
				if err := os.Chtimes(plan.source, stamp, stamp); err != nil {
					t.Fatal(err)
				}
			case "compose replacement":
				writeTestFile(t, plan.source+".new", launchYAML, 0o600)
				if err := os.Rename(plan.source+".new", plan.source); err != nil {
					t.Fatal(err)
				}
			case "document":
				writeTestFile(t, plan.document, "changed after unlock", 0o600)
			case "image ID":
				writeTestFile(t, filepath.Join(plan.dir, "changed-image"), other+" sha256:"+fixtureID, 0o600)
			case "image digest":
				writeTestFile(t, filepath.Join(plan.dir, "changed-image"), fixtureID+" sha256:"+other, 0o600)
			}
			if launched, err := plan.Run(t.Context(), launchDoc()); launched || !errors.Is(err, ErrLaunchChanged) {
				t.Fatalf("stale approval: %t, %v", launched, err)
			}
			assertNoLaunchFile(t, plan, "unexpected")
		})
	}
}

func TestLaunchPreflightDoesNotStageOrStart(t *testing.T) {
	for _, tc := range []struct{ name, version, rootless, imageCode, want string }{
		{"unsupported provider", "2.0.0", "true", "0", "podman-compose 1.3.0"},
		{"rootful store", "1.6.0", "false", "0", "local rootless Podman"},
		{"missing image", "1.6.0", "true", "1", "not available in the local Podman store"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := launchFixture(t)
			writeTestFile(t, plan.podman, fmt.Sprintf(`#!/bin/sh
case "$*" in
  '--remote=false compose version') echo 'podman-compose version %s'; echo 'podman version 6.2.1';;
  '--remote=false info --format {{.Host.Security.Rootless}}') echo '%s';;
  '--remote=false image inspect --format {{.Id}} {{.Digest}} localhost/app:1') exit %s;;
  '--remote=false ps --all --no-trunc --format json') echo '[]';;
  *) : > unexpected; exit 93;;
esac
`, tc.version, tc.rootless, tc.imageCode), 0o700)
			if launched, err := plan.Run(t.Context(), launchDoc()); launched || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("preflight result = %t, %v; want %q", launched, err, tc.want)
			}
			assertNoLaunchFile(t, plan, "unexpected")
		})
	}
}

func TestLaunchStreamsOnlySelectedSecretsAndPrunesOwnedOldIDs(t *testing.T) {
	for _, name := range []string{"PRIVATE_KEY", "AMBIENT_SECRET", "DOCKER_HOST", "CONTAINER_HOST", "COMPOSE_FILE", "LD_PRELOAD", "PODMAN_COMPOSE_PROVIDER"} {
		t.Setenv(name, "not forwarded")
	}
	plan := launchFixture(t)
	doc := launchDoc()
	if plan.SecretCount() != 2 {
		t.Fatal("expected only the two referenced secrets")
	}
	writeDeployment(t, plan, "expected", deploymentFixture(plan))
	const unusedGen = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	const stoppedGen = "bbbbbbbbbbbbbbbbbbbbbbbbbb"
	const unusedID = "1111111111111111111111111"
	const stoppedID = "2222222222222222222222222"
	const unownedID = "3333333333333333333333333"
	writeLauncher(t, plan, fmt.Sprintf(`
case "$1:$2" in
  secret:create)
    test "$3 $4 $5 $6" = '--label %s=%s --label %s=%s'
    test "$#" -eq 8
    test "$8" = -
    case "$7" in
      %s) /bin/cat > staged-file; echo file >> staged;;
      %s) /bin/cat > staged-env; echo env >> staged;;
      *) exit 91;;
    esac;;
  compose:--podman-path)
    test "$FORT_LOCAL_PODMAN" = '%s'
    test -x "$3"
    printf '%%s' "$3" > delegate-path
    shift 3
    test "$*" = '--in-pod=false --env-file /dev/null -f - up -d --no-build'
    /bin/cat > received
    /bin/mv expected after-launch;;
  secret:ls)
    echo '%s %s-%s-1'
    echo '%s %s-%s-1'
    echo '%s %s-%s-2';;
  secret:inspect)
    case "$5" in
      %s) echo '{"%s":"%s","%s":"%s"}';;
      %s) echo '{"%s":"%s","%s":"%s"}';;
      %s) echo null;;
      *) exit 92;;
    esac;;
  ps:-aq)
    case "$4" in
      label=%s=%s) echo stopped-container;;
      label=%s=%s) :;;
      *) exit 93;;
    esac;;
  secret:rm) test "$3" = --ignore; echo "$4" >> removed;;
  *) exit 94;;
esac
`, scopeLabel, plan.scope, generationLabel, plan.generation, plan.config.bindings[0].name, plan.config.bindings[1].name,
		plan.podman, unusedID, plan.scope, unusedGen, stoppedID, plan.scope, stoppedGen, unownedID, plan.scope, unusedGen,
		unusedID, scopeLabel, plan.scope, generationLabel, unusedGen, stoppedID, scopeLabel, plan.scope, generationLabel, stoppedGen,
		unownedID, generationLabel, stoppedGen, generationLabel, unusedGen))
	if launched, err := plan.Run(t.Context(), doc); !launched || err != nil {
		t.Fatalf("launch result = %t, %v", launched, err)
	}
	if got := readLaunchTest(t, plan, "staged"); got != "file\nenv\n" {
		t.Fatal("wrong staged secrets")
	}
	if readLaunchTest(t, plan, "staged-file") != doc[0].Value || readLaunchTest(t, plan, "staged-env") != doc[1].Value {
		t.Fatal("secret create stdin did not match the selected values byte for byte")
	}
	if got := readLaunchTest(t, plan, "removed"); got != unusedID+"\n" {
		t.Fatalf("removed unexpected IDs: %q", got)
	}
	if _, err := os.Stat(readLaunchTest(t, plan, "delegate-path")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary delegate was not removed: %v", err)
	}
	got := readLaunchTest(t, plan, "received")
	for _, unwanted := range []string{"private-sample", secretSelector, "NOT_IN_DOCUMENT", "always", "localhost/app:1", "app-token", "APP_TOKEN", plan.config.bindings[0].name, plan.config.bindings[1].name} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("rewritten Compose contains %q", unwanted)
		}
	}
	for _, needed := range []string{fixtureID, "preexisting", "never", "example=keep", plan.generation} {
		if !strings.Contains(got, needed) {
			t.Errorf("rewritten Compose is missing %q", needed)
		}
	}
}

func TestLaunchRejectsBadSelectionBeforePodman(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry secrets.Entry
		want  string
	}{
		{"missing", secrets.Entry{Key: "OTHER", Value: "unused"}, `missing selected variable "ENV_TOKEN"`},
		{"empty", secrets.Entry{Key: "ENV_TOKEN"}, `"ENV_TOKEN" is empty`},
		{"too many bytes", secrets.Entry{Key: "ENV_TOKEN", Value: strings.Repeat("x", secretLimit)}, "511,999 bytes"},
		{"duplicate", secrets.Entry{Key: "FILE_TOKEN", Value: "private-sample-duplicate"}, "not valid for launch"},
		{"NUL", secrets.Entry{Key: "ENV_TOKEN", Value: "private-sample-\x00"}, "not valid for launch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := launchFixture(t)
			// Record even the version probe, which runs outside the project directory.
			writeTestFile(t, plan.podman, "#!/bin/sh\n: > \"$0.called\"\nexit 99\n", 0o700)
			doc := launchDoc()
			doc[1] = tc.entry // The first selection is valid but must never be staged.
			launched, err := plan.Run(t.Context(), doc)
			if launched || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-sample") {
				t.Errorf("expected a safe launch failure containing %q", tc.want)
			}
			if _, err := os.Stat(plan.podman + ".called"); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid selection reached Podman: %v", err)
			}
		})
	}
}

func TestLaunchDiscardsSecretCreateDiagnostics(t *testing.T) {
	plan := launchFixture(t)
	writeLauncher(t, plan, `
case "$1:$2" in
  secret:create) /bin/cat >&2; exit 1;;
  secret:ls) exit 0;;
  *) : > unexpected; exit 93;;
esac
`)
	launched, err := plan.Run(t.Context(), launchDoc())
	if launched || err == nil || !strings.Contains(err.Error(), "could not stage") || strings.Contains(err.Error(), "private-sample") {
		t.Fatal("expected a staging error without subprocess diagnostics")
	}
	assertNoLaunchFile(t, plan, "unexpected")
}

func TestLaunchPhaseTimeouts(t *testing.T) {
	for _, phase := range []string{"staging", "compose"} {
		t.Run(phase, func(t *testing.T) {
			plan := launchFixture(t)
			stageLimit, composeLimit := stagingTimeout, composeTimeout
			if phase == "staging" {
				stageLimit = 250 * time.Millisecond
			} else {
				composeLimit = 250 * time.Millisecond
			}
			writeLauncher(t, plan, fmt.Sprintf(`
case "$1:$2" in
  secret:create)
    if test -f staged && test '%s' = staging; then
      : > stalled
      exec /bin/sleep 60
    fi
    /bin/cat >/dev/null
    : > staged;;
  compose:--podman-path)
    : > compose-started
    : > stalled
    /bin/sleep 60;;
  secret:ls)
    test "$5" = 'name=^%s-%s-'
    : > cleanup;;
  *) : > unexpected; exit 93;;
esac
`, phase, plan.scope, plan.generation))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			result := make(chan error, 1)
			go func() {
				_, err := plan.run(ctx, launchDoc(), stageLimit, composeLimit)
				result <- err
			}()
			err := waitForLaunchResult(t, result)
			if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrLaunchCleanup) || errors.Is(err, ErrLaunchPartial) != (phase == "compose") {
				t.Fatalf("unexpected %s timeout: %v", phase, err)
			}
			readLaunchTest(t, plan, "stalled")
			if phase == "staging" {
				assertNoLaunchFile(t, plan, "compose-started")
				readLaunchTest(t, plan, "cleanup")
			} else {
				assertNoLaunchFile(t, plan, "cleanup")
				readLaunchTest(t, plan, "compose-started")
			}
			assertNoLaunchFile(t, plan, "unexpected")
		})
	}
}

func TestLaunchHandlesStagingCancellation(t *testing.T) {
	plan := launchFixture(t)
	const id = "1111111111111111111111111"
	const collisionID = "2222222222222222222222222"
	writeLauncher(t, plan, fmt.Sprintf(`
case "$1:$2" in
  secret:create) : > staging; /bin/sleep 60;;
  secret:ls)
    test "$5" = 'name=^%s-%s-'
    echo '%s %s'; echo '%s %s';;
  secret:inspect)
    case "$5" in
      %s) echo '{"%s":"%s","%s":"%s"}';;
      %s) echo null;;
      *) exit 92;;
    esac;;
  secret:rm) echo "$4" >> removed;;
  *) : > unexpected; exit 93;;
esac
`, plan.scope, plan.generation, id, plan.config.bindings[0].name, collisionID, plan.config.bindings[1].name,
		id, scopeLabel, plan.scope, generationLabel, plan.generation, collisionID))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := startLaunchTest(ctx, plan)
	waitForLaunchTest(t, "staging to start", func() bool {
		_, err := os.Stat(filepath.Join(plan.dir, "staging"))
		return err == nil
	})
	cancel()
	if err := waitForLaunchResult(t, result); !errors.Is(err, context.Canceled) || errors.Is(err, ErrLaunchCleanup) {
		t.Fatalf("staging cancellation = %v", err)
	}
	if got := readLaunchTest(t, plan, "removed"); got != id+"\n" {
		t.Fatalf("unexpected rollback IDs: %q", got)
	}
	assertNoLaunchFile(t, plan, "unexpected")
}

func TestLaunchCancelsDelegatedProviderAndRetainsSecrets(t *testing.T) {
	plan := launchFixture(t)
	writeLauncher(t, plan, `
case "$1:$2" in
  secret:create) /bin/cat >/dev/null;;
  compose:--podman-path)
    /bin/sh -c 'echo "$$" > provider-pid; exec /bin/sleep 60' &
    wait;;
  *) : > unexpected; exit 93;;
esac
`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := startLaunchTest(ctx, plan)
	pidFile := filepath.Join(plan.dir, "provider-pid")
	var pid int
	waitForLaunchTest(t, "provider to start", func() bool {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return false
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(data)))
		return err == nil && pid > 0
	})
	cancel()
	if err := waitForLaunchResult(t, result); !errors.Is(err, context.Canceled) || !errors.Is(err, ErrLaunchPartial) {
		t.Fatalf("launch cancellation = %v", err)
	}
	assertNoLaunchFile(t, plan, "unexpected")
	waitForLaunchTest(t, "delegated provider to exit", func() bool {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if errors.Is(err, os.ErrNotExist) {
			return true
		}
		stat := string(data)
		i := strings.LastIndex(stat, ") ")
		return i >= 0 && strings.HasPrefix(stat[i+2:], "Z ")
	})
}

func TestComposePreservesRestartPolicy(t *testing.T) {
	for _, policy := range []string{"always", "unless-stopped", "on-failure", "no"} {
		data := strings.Replace(launchYAML, "  app:\n", "  app:\n    restart: "+strconv.Quote(policy)+"\n", 1)
		cfg, err := rewriteCompose([]byte(data), "fort-sample", "gen")
		if err != nil {
			t.Fatal(err)
		}
		var root yaml.Node
		if err := yaml.Load(cfg.yaml, &root); err != nil {
			t.Fatal(err)
		}
		services := field(root.Content[0], "services")
		if got := text(field(field(services, "app"), "restart")); got != policy {
			t.Fatalf("app restart policy = %q, want %q", got, policy)
		}
		if field(field(services, "helper"), "restart") != nil {
			t.Fatal("Fort added a restart policy to helper")
		}
	}
}

func TestComposeSecretAPISelection(t *testing.T) {
	token := SecretReview{Key: "API_TOKEN", Alias: "api-token", Type: "mount", Target: "api-token"}
	appEnv := SecretReview{Key: "APP_ENV", Alias: "app-env", Type: "env", Target: "APP_ENV"}
	for _, tc := range []struct {
		fixture string
		want    []SecretReview
	}{
		{"api-token.yaml", []SecretReview{token}},
		{"secret-api.yaml", []SecretReview{appEnv, token}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tc.fixture))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := rewriteCompose(data, "fort-sample", "gen")
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.services["api"].secrets; !slices.Equal(got, tc.want) {
				t.Errorf("api secrets = %+v, want %+v", got, tc.want)
			}
			if len(cfg.bindings) != len(tc.want) {
				t.Fatalf("got %d bindings, want %d", len(cfg.bindings), len(tc.want))
			}
			for i, want := range tc.want {
				if got := cfg.bindings[i].key; got != want.Key {
					t.Errorf("binding %d = %q, want %q", i, got, want.Key)
				}
			}
		})
	}
}

func TestComposeOptInValidation(t *testing.T) {
	for _, tc := range []struct{ old, replacement, want string }{
		{secretSelector + ": FILE_TOKEN", secretSelector + ": FILE_TOKEN, external: true", "only a variable selector"},
		{"target: app-token", "target: ${APP_TOKEN}", "literal filename"},
		{"target: APP_TOKEN", "target: APP_TOKEN,other=value", "env variable"},
		{"image: localhost/app:1", "image: ${IMAGE}", "literal pre-pulled image"},
		{"pull_policy: always", "build: .", "without build"},
		{"target: app-token", "source: other", "unique mapping keys"},
		{"labels: [example=keep]", "labels: [io.fort-hamilton.generation=bad]", "generation label"},
		{"labels: [example=keep]", "labels: [io.fort-hamilton.scope=bad]", "reserved"},
		{"labels: [example=keep]", "labels: [com.docker.compose.service=other]", "service label"},
		{"services:", "x-podman:\n  in_pod: true\nservices:", "shared pod"},
		{"  app:", "  ../app:", "literal name"},
		{"secrets:\n  file-token:", "include: [others.yaml]\nsecrets:\n  file-token:", "does not support Compose include"},
		{"secrets:\n  file-token:", "secrets:\n  file-token: &anchor", "without aliases"},
		{"preexisting: {external: true}\n", "preexisting: {external: true}\n---\n{}\n", "expected one valid Compose YAML document"},
	} {
		if _, err := rewriteCompose([]byte(strings.Replace(launchYAML, tc.old, tc.replacement, 1)), "fort-sample", "gen"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("replacement %q = %v; want %q", tc.replacement, err, tc.want)
		}
	}
}

func TestComposeRefusesMixedSecretSources(t *testing.T) {
	for _, tc := range []struct{ setting, want string }{
		{"env_file: private-marker.env", "env_file"},
		{"env_file: [private-marker.env]", "env_file"},
		{"env_file: [{path: private-marker.env, required: false}]", "env_file"},
		{"env_file: null", "env_file"},
		{"environment: {APP_TOKEN: private-marker}", "environment"},
		{"environment: {APP_TOKEN: null}", "environment"},
		{"environment: [APP_TOKEN]", "environment"},
		{"environment: ['APP_TOKEN=private-marker=more']", "environment"},
		{"environment: ['${KEY}=private-marker']", "literal"},
		{"environment: {'APP_TOKEN=private-marker': null}", "literal"},
		{"environment: APP_TOKEN=private-marker", "environment"},
	} {
		data := strings.Replace(launchYAML, "pull_policy: always", tc.setting, 1)
		_, err := rewriteCompose([]byte(data), "fort", "gen")
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-marker") {
			t.Errorf("expected safe %s error, got %v", tc.want, err)
		}
	}
	data := strings.Replace(launchYAML, "  helper:", "  helper:\n    env_file: private-marker.env", 1)
	if _, err := rewriteCompose([]byte(data), "fort", "gen"); err == nil || !strings.Contains(err.Error(), `service "helper"`) {
		t.Fatalf("env_file on a service without secrets: %v", err)
	}
}

func TestComposeRefusesOverlappingUnmanagedSecrets(t *testing.T) {
	for _, ref := range []string{
		"app-token",
		"{source: preexisting, target: /run/secrets/app-token}",
		"{source: preexisting, target: app-token, type: mount}",
		"{source: preexisting, target: APP_TOKEN, type: env}",
		"{source: APP_TOKEN, type: env}",
		"{source: preexisting, target: '${TARGET}'}",
	} {
		data := strings.Replace(launchYAML, "      - preexisting\n", "", 1)
		data = strings.Replace(data, "    secrets:\n", "    secrets:\n      - "+ref+"\n", 1)
		if _, err := rewriteCompose([]byte(data), "fort", "gen"); err == nil || !strings.Contains(err.Error(), "target") {
			t.Errorf("expected target error for %q, got %v", ref, err)
		}
	}
}

func TestComposeAllowsDistinctEnvironmentTargets(t *testing.T) {
	for _, setting := range []string{
		"environment: {LOG_LEVEL: info, PUBLIC_URL: '${URL}', app_token: lower}",
		"environment: [LOG_LEVEL=info, 'PUBLIC_URL=${URL}', 'MESSAGE=APP_TOKEN=public', LANG]",
	} {
		data := strings.Replace(launchYAML, "pull_policy: always", setting, 1)
		data = strings.Replace(data, "  helper:", "  helper:\n    environment: {APP_TOKEN: unrelated}", 1)
		data = strings.Replace(data, "- preexisting", "- {source: preexisting, target: APP_TOKEN, type: mount}", 1)
		cfg, err := rewriteCompose([]byte(data), "fort", "gen")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(cfg.yaml), "LOG_LEVEL") || !strings.Contains(string(cfg.yaml), "unrelated") || len(cfg.services["app"].options) != 2 {
			t.Fatal("unrelated settings or secret options changed")
		}
	}
}

func startLaunchTest(ctx context.Context, plan *LaunchPlan) <-chan error {
	result := make(chan error, 1)
	go func() { _, err := plan.Run(ctx, launchDoc()); result <- err }()
	return result
}

func waitForLaunchResult(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("launch did not return after cancellation")
		return nil
	}
}

func readLaunchTest(t *testing.T, plan *LaunchPlan, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(plan.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertNoLaunchFile(t *testing.T, plan *LaunchPlan, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(plan.dir, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected file %s: %v", name, err)
	}
}

func waitForLaunchTest(t *testing.T, goal string, ready func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if ready() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", goal)
}
