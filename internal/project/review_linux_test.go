package project

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestReviewMappingsAndImages(t *testing.T) {
	fixture := launchFixture(t)
	otherID := strings.Repeat("b", 64)
	otherDigest := strings.Repeat("c", 64)
	writeLauncher(t, fixture, `test "$*" = 'image inspect --format {{.Id}} {{.Digest}} localhost/worker:2'
echo 'sha256:`+otherID+` sha256:`+otherDigest+`'
`)
	compose := strings.Replace(launchYAML, "services:\n", `services:
  worker:
    image: localhost/worker:2
    environment: {PUBLIC: private-sample-yaml}
    secrets:
      - {source: env-token, type: mount, target: token.txt}
      - {source: env-token, type: env, target: WORKER_TOKEN}
`, 1)
	writeTestFile(t, fixture.source, compose, 0o600)
	local, err := Discover(fixture.dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PrepareLaunch(t.Context(), local)
	if err != nil {
		t.Fatal(err)
	}
	want := []ServiceReview{
		{Name: "app", Image: "localhost/app:1", ImageID: fixtureID, Digest: fixtureID, Secrets: []SecretReview{
			{Key: "FILE_TOKEN", Alias: "file-token", Type: "mount", Target: "app-token"},
			{Key: "ENV_TOKEN", Alias: "env-token", Type: "env", Target: "APP_TOKEN"},
		}},
		{Name: "helper", Image: "localhost/app:1", ImageID: fixtureID, Digest: fixtureID},
		{Name: "worker", Image: "localhost/worker:2", ImageID: otherID, Digest: otherDigest, Secrets: []SecretReview{
			{Key: "ENV_TOKEN", Alias: "env-token", Type: "mount", Target: "token.txt"},
			{Key: "ENV_TOKEN", Alias: "env-token", Type: "env", Target: "WORKER_TOKEN"},
		}},
	}
	got := plan.Review()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("review = %#v, want %#v", got, want)
	}
	got[0].Name = "changed"
	got[2].Secrets[0].Target = "changed"
	if !reflect.DeepEqual(plan.Review(), want) {
		t.Fatal("mutating the review changed subsequent results")
	}
}

func TestReviewExcludesLaunchInputs(t *testing.T) {
	plan := launchFixture(t)
	plan.env = append(plan.env, "PRIVATE=private-sample-env")
	plan.config.yaml = []byte("private-sample-yaml")
	plan.config.services["app"].options[0] = "private-sample-option"
	got := plan.Review()
	if len(got) != 2 || len(got[0].Secrets) != 2 || got[0].Secrets[0].Target != "app-token" {
		t.Fatal("review did not preserve the validated mappings")
	}
	text := fmt.Sprintf("%#v", got)
	for _, excluded := range []string{"private-sample", plan.generation, "NOT_IN_DOCUMENT", "preexisting"} {
		if strings.Contains(text, excluded) {
			t.Fatal("review exposed data outside the managed service metadata")
		}
	}
}
