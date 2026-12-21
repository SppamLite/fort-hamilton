package project

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestLinuxProcessBudget(t *testing.T) {
	for _, tc := range []struct {
		stack uint64
		want  int
	}{
		{0, 128 << 10},
		{8 << 20, 2 << 20},
		{unix.RLIM_INFINITY, 6 << 20},
	} {
		if got := processBudget(tc.stack) + os.Getpagesize(); got != tc.want {
			t.Errorf("stack %d: got %d bytes before reserve, want %d", tc.stack, got, tc.want)
		}
	}
}

func TestLaunchEnvironmentEntryLimit(t *testing.T) {
	plan := launchFixture(t)
	doc := launchDoc()
	// A mount and an unselected value do not consume environment space.
	doc[0].Value = strings.Repeat("m", secretLimit-1)
	doc[2].Value = strings.Repeat("u", secretLimit)
	limit := 32*os.Getpagesize() - len("APP_TOKEN=") - 1
	doc[1].Value = strings.Repeat("é", limit/2) + strings.Repeat("x", limit%2)
	if _, err := plan.selectValues(doc); err != nil {
		t.Fatalf("rejected the largest valid target: %v", err)
	}
	doc[1].Value += "x"
	assertProcessRejection(t, plan, doc, "per-entry limit")
}

func TestLaunchEnvironmentTotalPerService(t *testing.T) {
	var stack unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_STACK, &stack); err != nil {
		t.Fatal(err)
	}
	budget := processBudget(stack.Cur)
	plan := launchFixture(t)
	// Reuse the same staged secret at multiple destinations. Each service
	// fits exactly on its own, but the two services together exceed the limit.
	const name = "TOKEN_000"
	count := budget/(100<<10) + 1
	valueSize := budget/count - len(name) - 2 - pointerBytes
	var refs strings.Builder
	for i := range count {
		fmt.Fprintf(&refs, "      - {source: token, target: TOKEN_%03d, type: env}\n", i)
	}
	// Put the remainder in one target name so one extra byte crosses the limit.
	entries := strings.Replace(refs.String(), name, name+strings.Repeat("X", budget%count), 1)
	service := "    image: localhost/app:1\n    secrets:\n" + entries
	data := "services:\n  app:\n" + service + "  helper:\n" + service + "secrets:\n  token: {" + secretSelector + ": ENV_TOKEN}\n"
	cfg, err := rewriteCompose([]byte(data), plan.scope, plan.generation)
	if err != nil {
		t.Fatal(err)
	}
	plan.config = cfg
	doc := launchDoc()
	doc[1].Value = strings.Repeat("v", valueSize)
	if _, err := plan.selectValues(doc); err != nil {
		t.Fatalf("independent service budgets rejected: %v", err)
	}
	doc[1].Value += "x"
	assertProcessRejection(t, plan, doc, "argument and environment budget")
}

func TestComposeProcessSizeAccounting(t *testing.T) {
	for _, setting := range []string{"environment: {MODE: test}", "environment: [MODE=test]"} {
		data := strings.Replace(launchYAML, "pull_policy: always", setting+"\n    command: [run, test]", 1)
		cfg, err := rewriteCompose([]byte(data), "fort", "gen")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := cfg.services["app"].fixedBytes, len("MODE=test\x00run\x00test\x00")+3*pointerBytes; got != want {
			t.Fatalf("Compose process inputs cost %d bytes, want %d", got, want)
		}
		data = strings.Replace(data, "test", "private-marker"+strings.Repeat("x", maxEntryBytes()), 1)
		_, err = rewriteCompose([]byte(data), "fort", "gen")
		if err == nil || !strings.Contains(err.Error(), "per-entry limit") || strings.Contains(err.Error(), "private-marker") {
			t.Fatal("missing or unsafe Compose size error")
		}
	}
}

func assertProcessRejection(t *testing.T, plan *LaunchPlan, doc secrets.Document, want string) {
	t.Helper()
	writeTestFile(t, plan.podman, "#!/bin/sh\n: > \"$0.called\"\nexit 99\n", 0o700)
	launched, err := plan.Run(t.Context(), doc)
	if launched || err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), doc[1].Value[:16]) {
		t.Fatal("missing or unsafe environment size error")
	}
	if _, err := os.Stat(plan.podman + ".called"); !os.IsNotExist(err) {
		t.Fatal("oversized environment reached Podman")
	}
}
