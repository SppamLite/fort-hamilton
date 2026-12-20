package packages

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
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
)

type member struct{ name, data string }

func payload(t *testing.T, compressed bool, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Mode: 0o644, Size: int64(len(m.data))}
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

func fixture(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	// Stand in for the outer package formats. The real tar and gzip readers
	// still see the same paths and bytes that the two commands must return.
	write(t, "ar", []byte(`#!/bin/sh
[ "$2" = dist/fort-hamilton_1.2.3_amd64.deb ] || exit 1
case "$1" in
    t) echo data.tar.gz ;;
    p) [ "$3" = data.tar.gz ] && /bin/cat "$2" ;;
    *) exit 1 ;;
esac
`))
	write(t, "rpm2archive", []byte("#!/bin/sh\n[ \"$*\" = '-n -' ] && /bin/cat\n"))
	write(t, "dist/fort_linux_amd64_v1/fort", []byte(program))
	for _, name := range []string{"ar", "rpm2archive", "dist/fort_linux_amd64_v1/fort"} {
		if err := os.Chmod(name, 0o700); err != nil { //nolint:gosec // G302: the owner must execute these private test stubs.
			t.Fatal(err)
		}
	}
	write(t, "LICENSE", []byte(licenseText))
	write(t, "dist/licenses/THIRD-PARTY-NOTICES.txt", []byte(noticeText))
	write(t, "dist/licenses/copyright", []byte(copyrightText))
	write(t, archivePath, payload(t, true,
		member{"fort", program},
		member{"LICENSE", licenseText},
		member{"THIRD-PARTY-NOTICES.txt", noticeText},
	))
	write(t, debPath, payload(t, true,
		member{"./usr/bin/fort", program},
		member{"./usr/share/doc/fort-hamilton/copyright", copyrightText},
	))
	write(t, rpmPath, payload(t, false,
		member{"./usr/bin/fort", program},
		member{"./usr/share/licenses/fort-hamilton/LICENSE", licenseText},
		member{"./usr/share/licenses/fort-hamilton/THIRD-PARTY-NOTICES.txt", noticeText},
	))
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
	if err := Check(t.Context(), ""); err != nil {
		t.Fatal(err)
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
	reject(t, "", "exactly one data.tar.gz")
}

func TestCorruptTrailer(t *testing.T) {
	data := payload(t, true, member{"fort", program})
	data[len(data)-1] ^= 1
	if err := compareGzip("archive", data, map[string][]byte{"fort": []byte(program)}); err == nil {
		t.Fatal("accepted a corrupt gzip trailer")
	}
}
