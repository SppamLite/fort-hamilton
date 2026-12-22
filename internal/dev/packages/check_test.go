package packages

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	archivePath   = "dist/fort-linux-amd64.tar.gz"
	debPath       = "dist/fort-hamilton_1.2.3_amd64.deb"
	rpmPath       = "dist/fort-hamilton-1.2.3-1.x86_64.rpm"
	program       = "#!/bin/sh\n[ \"$1\" = --version ] || exit 1\necho 'fort (v1.2.3)'\n"
	licenseText   = "MIT\n"
	noticeText    = "filippo.io/age v1\nThe age Authors\nKirill Simonov\nLucent Technologies Inc.\nDeveloped at SunSoft\nTakatoshi Nakagawa\nthe fiat-crypto authors\n"
	copyrightText = licenseText + "\n" + noticeText
	controlText   = `Package: fort-hamilton
Version: 1.2.3
Section: utils
Priority: optional
Architecture: amd64
Maintainer: SppamLite <116047754+SppamLite@users.noreply.github.com>
Installed-Size: 9789
Conflicts: fort-validator
Homepage: https://github.com/SppamLite/fort-hamilton
Description: Local terminal editor for encrypted environments and launcher for rootless Podman applications
`
)

type member struct{ name, data string }

func payload(t *testing.T, compressed bool, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Mode: 0o644, Size: int64(len(m.data))}
		if filepath.Base(m.name) == "fort" {
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(m.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if !compressed {
		return buf.Bytes()
	}
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	if _, err := gz.Write(buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func write(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func manifest(t *testing.T, names ...string) string {
	t.Helper()
	var sums strings.Builder
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), filepath.Base(name))
	}
	return sums.String()
}

func fixture(t *testing.T) {
	t.Helper()
	versionFixture(t, "1.2.3", "1.2.3", debPath)
}

func versionFixture(t *testing.T, version, debVersion, deb string) {
	t.Helper()
	executable := strings.Replace(program, "1.2.3", version, 1)
	control := strings.Replace(controlText, "1.2.3", debVersion, 1)
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	// Stand in for the outer package formats. The real tar and gzip readers
	// still see the same paths and bytes that the two commands must return.
	write(t, "ar", []byte(`#!/bin/sh
[ -f "$2" ] || exit 1
case "$1:$3" in
    t:) echo debian-binary; echo control.tar.gz; echo data.tar.gz ;;
    p:control.tar.gz) /bin/cat control.tar.gz ;;
    p:data.tar.gz) /bin/cat "$2" ;;
    *) exit 1 ;;
esac
`))
	write(t, "rpm2archive", []byte("#!/bin/sh\n[ \"$*\" = '-n -' ] && /bin/cat\n"))
	write(t, binary, []byte(executable))
	for _, name := range []string{"ar", "rpm2archive", "dist/fort_linux_amd64_v1/fort"} {
		if err := os.Chmod(name, 0o700); err != nil { //nolint:gosec // G302: the owner must execute these private test stubs.
			t.Fatal(err)
		}
	}
	write(t, "LICENSE", []byte(licenseText))
	write(t, "dist/licenses/THIRD-PARTY-NOTICES.txt", []byte(noticeText))
	write(t, "dist/licenses/copyright", []byte(copyrightText))
	write(t, archivePath, payload(t, true,
		member{"fort", executable},
		member{"LICENSE", licenseText},
		member{"THIRD-PARTY-NOTICES.txt", noticeText},
	))
	write(t, "control.tar.gz", payload(t, true, member{"./control", control}))
	write(t, deb, payload(t, true,
		member{"./usr/bin/fort", executable},
		member{"./usr/share/doc/fort-hamilton/copyright", copyrightText},
	))
	write(t, rpmPath, payload(t, false,
		member{"./usr/bin/fort", executable},
		member{"./usr/share/licenses/fort-hamilton/LICENSE", licenseText},
		member{"./usr/share/licenses/fort-hamilton/THIRD-PARTY-NOTICES.txt", noticeText},
	))
	write(t, "dist/SHA256SUMS", []byte(manifest(t, rpmPath, deb, archivePath)))
}

func reject(t *testing.T, tag, reason string) {
	t.Helper()
	if err := Check(t.Context(), tag); err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("expected error containing %q, got %v", reason, err)
	}
}

func TestTaggedAndSnapshot(t *testing.T) {
	fixture(t)
	if err := Check(t.Context(), "v1.2.3"); err != nil {
		t.Fatal(err)
	}
	reject(t, "v1.2.4", "expected fort (v1.2.4)")
	if err := os.Rename(archivePath, "dist/snapshot.tar.gz"); err != nil {
		t.Fatal(err)
	}
	reject(t, "v1.2.3", "fort-linux-amd64.tar.gz")
	write(t, "dist/SHA256SUMS", []byte(manifest(t, "dist/snapshot.tar.gz", debPath, rpmPath)))
	if err := Check(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
}

func TestDebianPrereleaseVersions(t *testing.T) {
	for _, tc := range []struct{ version, debVersion, tag string }{
		{"1.2.3-rc.1", "1.2.3~rc.1", "v1.2.3-rc.1"},
		{"1.2.3-snapshot.abcdef0", "1.2.3~snapshot.abcdef0", ""},
		{"1.2.3-rc.1-snapshot.abcdef0", "1.2.3~rc.1-snapshot.abcdef0", ""},
	} {
		t.Run(tc.version, func(t *testing.T) {
			deb := strings.Replace(debPath, "1.2.3", strings.Replace(tc.debVersion, "~", ".", 1), 1)
			versionFixture(t, tc.version, tc.debVersion, deb)
			if err := Check(t.Context(), tc.tag); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(deb, debPath); err != nil {
				t.Fatal(err)
			}
			reject(t, tc.tag, "expected dist/fort-hamilton_")
		})
	}
}

func TestArtifactCount(t *testing.T) {
	for _, name := range []string{archivePath, debPath, rpmPath} {
		t.Run(name, func(t *testing.T) {
			fixture(t)
			other := strings.Replace(name, "1.2.3", "1.2.4", 1)
			if name == archivePath {
				other = "dist/other.tar.gz"
			}
			write(t, other, []byte("extra"))
			reject(t, "", "found 2")
			for _, path := range []string{name, other} {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			reject(t, "", "found 0")
		})
	}
}

func TestBadPackageContents(t *testing.T) {
	for _, tc := range []struct {
		name, path, reason string
		members            []member
	}{
		{"missing license", archivePath, "missing LICENSE", []member{{"fort", program}, {"THIRD-PARTY-NOTICES.txt", noticeText}}},
		{"duplicate binary", debPath, "duplicate usr/bin/fort", []member{{"./usr/bin/fort", program}, {"usr/bin/fort", program}}},
		{"changed binary", rpmPath, "differs", []member{{"./usr/bin/fort", strings.Replace(program, "1.2.3", "1.2.4", 1)}}},
		{"wrong copyright", debPath, "wrong type or size", []member{{"./usr/share/doc/fort-hamilton/copyright", noticeText}}},
		{"wrong notices", rpmPath, "wrong type or size", []member{{"./usr/share/licenses/fort-hamilton/THIRD-PARTY-NOTICES.txt", "incorrect"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture(t)
			write(t, tc.path, payload(t, tc.path != rpmPath, tc.members...))
			reject(t, "", tc.reason)
		})
	}
}

func TestOriginalNoticesAndCopyright(t *testing.T) {
	fixture(t)
	write(t, "dist/licenses/copyright", []byte(licenseText+noticeText))
	reject(t, "", "copyright does not match")
	write(t, "dist/licenses/THIRD-PARTY-NOTICES.txt", []byte(strings.Replace(noticeText, "Kirill Simonov", "", 1)))
	reject(t, "", "missing third-party notice: Kirill Simonov")
}

func TestExtractorFailures(t *testing.T) {
	fixture(t)
	write(t, "rpm2archive", []byte("#!/bin/sh\n/bin/cat\nexit 1\n"))
	reject(t, "", "rpm2archive")
	write(t, "ar", []byte("#!/bin/sh\necho data.tar.gz\necho data.tar.gz\n"))
	reject(t, "", "exactly one debian-binary")
}

func TestCorruptTrailer(t *testing.T) {
	data := payload(t, true, member{"fort", program})
	data[len(data)-1] ^= 1
	if err := compareGzip("archive", data, map[string][]byte{"fort": []byte(program)}); err == nil {
		t.Fatal("accepted a corrupt gzip trailer")
	}
}
