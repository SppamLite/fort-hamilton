package release

import (
	"strings"
	"testing"
)

const (
	tag   = "v1.2.3"
	asset = "fort-hamilton_1.2.3_amd64.deb"
)

func TestPackageName(t *testing.T) {
	if got, err := packageName(tag, "stable", ""); err != nil || got != asset {
		t.Fatalf("packageName = %q, %v", got, err)
	}
	for _, version := range []string{"", "1.2.3", "v1.2", "v1.2.3-rc.1", "v1.2.3+build", "v1.2.3\n", "v1.2.3/other"} {
		if _, err := packageName(version, "stable", ""); err == nil {
			t.Errorf("accepted tag %q", version)
		}
	}
	for _, channel := range []string{"", "testing", "other"} {
		if _, err := packageName(tag, channel, ""); err == nil {
			t.Errorf("accepted channel %q", channel)
		}
	}
	if _, err := packageName(tag, "stable", "replacement.deb"); err == nil {
		t.Fatal("accepted APT_DEB")
	}
}

func TestConfirmation(t *testing.T) {
	match, other, empty := tag, "v1.2.4", ""
	for _, tc := range []struct {
		confirm *string
		ci      bool
		allowed bool
	}{
		{nil, false, true},
		{nil, true, true},
		{&match, false, true},
		{&match, true, false},
		{&other, false, false},
		{&empty, false, false},
	} {
		if err := authorize(tag, tc.confirm, tc.ci); (err == nil) != tc.allowed {
			t.Errorf("confirmation %v, CI %v: %v", tc.confirm, tc.ci, err)
		}
	}
}

func TestReleaseMetadata(t *testing.T) {
	const published = `{"tag_name":"v1.2.3","published_at":"2026-01-01T00:00:00Z","immutable":true,"draft":false,"prerelease":false,"assets":[{"name":"fort-hamilton_1.2.3_amd64.deb"},{"name":"SHA256SUMS"},{"name":"other.rpm"}]}`
	if err := checkRelease([]byte(published), tag, asset); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, from, to string }{
		{"malformed", published, "{"},
		{"missing tag", `"tag_name":"v1.2.3",`, ""},
		{"wrong tag", tag, "v1.2.4"},
		{"unpublished", `"2026-01-01T00:00:00Z"`, "null"},
		{"missing publication time", `"published_at":"2026-01-01T00:00:00Z",`, ""},
		{"mutable", `"immutable":true`, `"immutable":false`},
		{"missing immutable", `"immutable":true,`, ""},
		{"draft", `"draft":false`, `"draft":true`},
		{"missing draft", `"draft":false,`, ""},
		{"null draft", `"draft":false`, `"draft":null`},
		{"prerelease", `"prerelease":false`, `"prerelease":true`},
		{"missing prerelease", `"prerelease":false,`, ""},
		{"null prerelease", `"prerelease":false`, `"prerelease":null`},
		{"missing assets", `"assets"`, `"other"`},
		{"missing name", `{"name":"other.rpm"}`, `{}`},
		{"missing package", asset, "other.zip"},
		{"wrong package", asset, "other.deb"},
		{"duplicate package", "other.rpm", asset},
		{"second package", "other.rpm", "other.deb"},
		{"missing checksums", "SHA256SUMS", "checksums"},
		{"duplicate checksums", "other.rpm", "SHA256SUMS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := strings.Replace(published, tc.from, tc.to, 1)
			if err := checkRelease([]byte(data), tag, asset); err == nil {
				t.Fatalf("accepted %s", data)
			}
		})
	}
}

func TestTagCommit(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	if err := checkCommit([]byte(`{"sha":"`+sha+`"}`), sha); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{`{}`, `{"sha":null}`, `{"sha":"wrong"}`, `{"sha":"` + strings.Repeat("c", 40) + `"}`} {
		if err := checkCommit([]byte(data), sha); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
	if err := checkCommit([]byte(`{}`), ""); err == nil {
		t.Fatal("accepted two missing commits")
	}
}

func TestManifest(t *testing.T) {
	hash := strings.Repeat("a", 64)
	line := hash + "  " + asset + "\n"
	if err := checkManifest([]byte(hash+"  other.rpm\n"+line), asset, hash); err != nil {
		t.Fatal(err)
	}
	for _, sums := range []string{
		"", line + line, line + "wrong  " + asset, "wrong  " + asset,
		hash + " " + asset, hash + "  ../" + asset, hash + "  " + asset + " extra",
		line + hash + " *" + asset, strings.ToUpper(hash) + "  " + asset,
	} {
		if err := checkManifest([]byte(sums), asset, hash); err == nil {
			t.Errorf("accepted %q", sums)
		}
	}
}
