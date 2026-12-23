package project

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func deploymentFixture(p *LaunchPlan) []containerRow {
	var rows []containerRow
	for i, service := range []string{"app", "helper"} {
		rows = append(rows, containerRow{
			ID: strings.Repeat([]string{"a", "b"}[i], 64), Names: []string{p.Name() + "_" + service + "_1"}, State: "running",
			Labels: map[string]string{
				composeProjectLabel: p.Name(), dockerProjectLabel: p.Name(),
				scopeLabel: p.scope, serviceLabel: service, replicaLabel: "1", generationLabel: p.generation,
			},
		})
	}
	return rows
}

func writeDeployment(t *testing.T, p *LaunchPlan, file string, rows []containerRow) {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(p.dir, file), string(data), 0o600)
}

func TestLaunchRefusesNameCollisionBeforeStaging(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		p := launchFixture(t)
		rows := deploymentFixture(p)
		if fixed {
			data := strings.Replace(launchYAML, "  app:", "  app:\n    container_name: shared", 1)
			cfg, err := rewriteCompose([]byte(data), p.Name(), p.generation)
			if err != nil {
				t.Fatal(err)
			}
			p.config = cfg
			rows[0].Names = []string{"shared"}
		}
		rows[0].Labels = nil
		rows[0].State = "exited"
		writeDeployment(t, p, "before-launch", rows)
		writeLauncher(t, p, ": > unexpected\nexit 1\n")
		launched, err := p.Run(t.Context(), launchDoc())
		if launched || err == nil || !strings.Contains(err.Error(), "not uniquely owned") || errors.Is(err, ErrLaunchPartial) {
			t.Fatalf("collision fixed=%t: %t, %v", fixed, launched, err)
		}
		assertNoLaunchFile(t, p, "unexpected")
	}
}

func TestExistingComposeProject(t *testing.T) {
	p := launchFixture(t)
	rows := deploymentFixture(p)
	for _, row := range rows {
		delete(row.Labels, scopeLabel)
		delete(row.Labels, generationLabel)
		row.Labels[workingDirLabel] = p.dir
	}
	writeDeployment(t, p, "before-launch", rows)
	if err := p.checkDeployment(t.Context(), false); err != nil {
		t.Fatalf("existing Compose deployment: %v", err)
	}
	for label, value := range map[string]string{workingDirLabel: t.TempDir(), scopeLabel: "fort-other"} {
		rows[0].Labels[label] = value
		writeDeployment(t, p, "before-launch", rows)
		if err := p.checkDeployment(t.Context(), false); err == nil {
			t.Errorf("accepted conflicting %s", label)
		}
		delete(rows[0].Labels, label)
	}
}

func TestUnverifiedLaunchNeverCleansUp(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func([]containerRow) []containerRow
	}{
		{"old generation", func(r []containerRow) []containerRow { r[0].Labels[generationLabel] = "old"; return r }},
		{"helper stopped", func(r []containerRow) []containerRow { r[1].State = "exited"; return r }},
		{"missing service", func(r []containerRow) []containerRow { return r[:1] }},
		{"wrong project", func(r []containerRow) []containerRow { r[0].Labels[composeProjectLabel] = "other"; return r }},
		{"wrong service", func(r []containerRow) []containerRow { r[0].Labels[serviceLabel] = "helper"; return r }},
		{"wrong ordinal", func(r []containerRow) []containerRow { r[0].Labels[replicaLabel] = "2"; return r }},
		{"extra replica", func(r []containerRow) []containerRow {
			extra := r[0]
			extra.Names = []string{"unexpected"}
			return append(r, extra)
		}},
		{"duplicate ID", func(r []containerRow) []containerRow { r[1].ID = r[0].ID; return r }},
		{"invalid list", func([]containerRow) []containerRow { return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := launchFixture(t)
			before := deploymentFixture(p)
			before[0].Labels[generationLabel] = "old"
			writeDeployment(t, p, "before-launch", before)
			writeDeployment(t, p, "expected", tc.change(deploymentFixture(p)))
			writeLauncher(t, p, `
case "$1:$2" in
  secret:create) /bin/cat >/dev/null;;
  compose:--podman-path) /bin/cat >/dev/null; /bin/mv expected after-launch;;
  *) : > unexpected; exit 93;;
esac
`)
			if launched, err := p.Run(t.Context(), launchDoc()); launched || !errors.Is(err, ErrLaunchPartial) {
				t.Fatalf("expected partial failure: %t, %v", launched, err)
			}
			readLaunchTest(t, p, "after-launch")
			assertNoLaunchFile(t, p, "unexpected")
		})
	}
}

func TestDeploymentReplicaPlan(t *testing.T) {
	for _, spec := range []string{"scale: 2", "deploy: {replicas: 2}", "scale: 2\n    deploy: {mode: replicated, replicas: 2}"} {
		p := launchFixture(t)
		data := strings.Replace(launchYAML, "  app:", "  app:\n    "+spec, 1)
		cfg, err := rewriteCompose([]byte(data), p.Name(), p.generation)
		if err != nil {
			t.Fatal(err)
		}
		p.config = cfg
		writeLauncher(t, p, "exit 99\n")
		rows := deploymentFixture(p)
		writeDeployment(t, p, "before-launch", rows)
		if err := p.checkDeployment(t.Context(), true); err == nil {
			t.Fatal("missing replica passed verification")
		}
		extra := deploymentFixture(p)[0]
		extra.ID, extra.Names, extra.Labels[replicaLabel] = strings.Repeat("c", 64), []string{p.Name() + "_app_2"}, "2"
		writeDeployment(t, p, "before-launch", append(rows, extra))
		if err := p.checkDeployment(t.Context(), true); err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(cfg.yaml), generationLabel) != 2 || !strings.Contains(string(cfg.yaml), "replicated") {
			t.Fatal("missing generation label or replicated mode")
		}
	}
}

func TestInvalidDeploymentPlan(t *testing.T) {
	for _, spec := range []string{
		"scale: 0", "scale: 999999999", "scale: ${COUNT}", "deploy: {mode: global}",
		"scale: 2\n    deploy: {replicas: 3}", "scale: 2\n    container_name: fixed", "container_name: ${NAME}",
		"container_name: fort_helper_1", "name: hidden", "labels: {com.docker.compose.container-number: '1'}",
	} {
		data := strings.Replace(launchYAML, "    labels: [example=keep]", "    "+spec, 1)
		if _, err := rewriteCompose([]byte(data), "fort", "gen"); err == nil {
			t.Errorf("accepted %q", spec)
		}
	}
}

func TestDeploymentListFailure(t *testing.T) {
	p := launchFixture(t)
	writeTestFile(t, p.podman, "#!/bin/sh\necho sensitive-diagnostic >&2\nexit 125\n", 0o700)
	if err := p.checkDeployment(t.Context(), false); err == nil || strings.Contains(err.Error(), "sensitive-diagnostic") {
		t.Fatalf("expected safe verification failure, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(p.dir, "before-launch"), []byte("not JSON"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeLauncher(t, p, "exit 99\n")
	if err := p.checkDeployment(t.Context(), false); err == nil {
		t.Fatal("accepted invalid container list")
	}
}
