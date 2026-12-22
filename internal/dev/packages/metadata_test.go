package packages

import (
	"archive/tar"
	"bytes"
	"strings"
	"testing"
)

func TestDebianControl(t *testing.T) {
	fixture(t)
	for _, tc := range []struct{ from, to, reason string }{
		{"Package: fort-hamilton", "Package: fort", "Package"},
		{"1.2.3", "1.2.4", "Version"},
		{"amd64", "arm64", "Architecture"},
		{"utils", "admin", "Section"},
		{"optional", "required", "Priority"},
		{"Maintainer:", "Old-Maintainer:", "Maintainer"},
		{"https:", "http:", "Homepage"},
		{"Description:", "Old-Description:", "Description"},
		{"Conflicts: fort-validator\n", "", "Conflicts"},
		{"fort-validator", "fort-validator-extra", "Conflicts"},
		{"fort-validator", "fort-validator (<< 1)", "Conflicts"},
		{"fort-validator", "fort-validator\nconflicts: other", "duplicate"},
		{"fort-validator", "fort-validator\nReplaces: fort-validator", "Replaces"},
		{"fort-validator", "fort-validator\n (<< 1)", "invalid control line"},
	} {
		t.Run(tc.to, func(t *testing.T) {
			control := strings.Replace(controlText, tc.from, tc.to, 1)
			write(t, "control.tar.gz", payload(t, true, member{"control", control}))
			reject(t, "v1.2.3", tc.reason)
		})
	}
	write(t, "control.tar.gz", payload(t, true, member{"md5sums", controlText}))
	reject(t, "", "missing or empty control")
	write(t, "control.tar.gz", payload(t, true, member{"control", controlText}, member{"./control", controlText}))
	reject(t, "", "one regular control")
}

func TestExecutableMetadata(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header tar.Header
		reason string
	}{
		{"portable builder", tar.Header{Name: "fort", Mode: 0o755, Uid: 1000, Gid: 1000}, ""},
		{"portable not executable", tar.Header{Name: "fort", Mode: 0o644}, "0755"},
		{"writable", tar.Header{Name: "usr/bin/fort", Mode: 0o775}, "0755"},
		{"setuid", tar.Header{Name: "usr/bin/fort", Mode: 0o4755}, "0755"},
		{"user", tar.Header{Name: "usr/bin/fort", Mode: 0o755, Uid: 1}, "root:root"},
		{"group", tar.Header{Name: "usr/bin/fort", Mode: 0o755, Gid: 1}, "root:root"},
		{"named owner", tar.Header{Name: "usr/bin/fort", Mode: 0o755, Uname: "user"}, "root:root"},
		{"named group", tar.Header{Name: "usr/bin/fort", Mode: 0o755, Gname: "users"}, "root:root"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			if err := tw.WriteHeader(&tc.header); err != nil {
				t.Fatal(err)
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			err := compareTar("test", &buf, map[string][]byte{tc.header.Name: nil})
			if tc.reason == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("expected %q, got %v", tc.reason, err)
			}
		})
	}
}

func TestChecksums(t *testing.T) {
	fixture(t)
	all := manifest(t, archivePath, debPath, rpmPath)
	for _, name := range []string{archivePath, debPath, rpmPath} {
		line := manifest(t, name)
		for _, bad := range []string{"", line + line, strings.Repeat("0", 64) + line[64:], strings.Replace(line, "  ", " *", 1)} {
			write(t, "dist/SHA256SUMS", []byte(strings.Replace(all, line, bad, 1)))
			reject(t, "", "SHA256SUMS")
		}
	}
	write(t, "dist/SHA256SUMS", []byte(all+manifest(t, "LICENSE")))
	reject(t, "v1.2.3", "unexpected entry")
}
