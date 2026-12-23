package acceptance

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	publicPages  = "https://sppamlite.github.io/fort-hamilton/"
	publicRepo   = "https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian"
	publicSource = "/etc/apt/sources.list.d/fort-hamilton.sources"
)

var (
	publicManual = flag.String("manual-ssh", "", "SSH alias of the disposable Debian 13 client for public manual APT installation")
	publicAuto   = flag.String("installer-ssh", "", "SSH alias of the disposable Debian 13 client for the public installer")
	publicDocs   = flag.String("reviewed-pages-dir", "../../docs", "directory holding audited install.sh and fort-hamilton.sources")
	finalVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

func TestDebianPublicAPT(t *testing.T) {
	if *publicManual == "" && *publicAuto == "" {
		t.Skip("requires -deb, -manual-ssh and -installer-ssh for public APT testing")
	}
	if *packageDeb == "" || !packageHostAlias.MatchString(*publicManual) || !packageHostAlias.MatchString(*publicAuto) || *publicManual == *publicAuto {
		t.Fatal("supply the approved -deb and two distinct, explicitly configured SSH host aliases")
	}
	info, err := os.Stat(*packageDeb)
	must(t, err)
	if filepath.Ext(*packageDeb) != ".deb" || !info.Mode().IsRegular() || info.Size() == 0 {
		t.Fatal("-deb must name a nonempty regular Debian package")
	}
	deb := read(t, *packageDeb)
	source := read(t, filepath.Join(*publicDocs, "fort-hamilton.sources"))
	installer := read(t, filepath.Join(*publicDocs, "install.sh"))
	if source == "" || installer == "" {
		t.Fatal("approved Pages files must be nonempty")
	}
	sourceDigest, installerDigest := liveDigest(source), liveDigest(installer)

	manual := packageGuest{host: *publicManual, config: *packageSSHConf}
	auto := packageGuest{host: *publicAuto, config: *packageSSHConf}
	if manual.preflight(t) == auto.preflight(t) {
		t.Fatal("manual and installer aliases must select different disposable guests")
	}
	checkPublicSources(t, manual, "", "")
	checkPublicSources(t, auto, "", "")
	manual = manual.workspace(t)
	auto = auto.workspace(t)
	approved := manual.prepareApproved(t, deb, liveDigest(deb))
	if !finalVersion.MatchString(approved.version) {
		t.Fatal("public APT delivery requires an approved final X.Y.Z package")
	}

	// Verify both served Pages files before the installer can run. Run the
	// downloaded copy we hashed, not a second download of the same URL.
	checkedInstaller := filepath.Join(auto.root, "install.sh")
	if _, err := publicGuestRun(t.Context(), auto, time.Minute, nil, "/usr/bin/curl", "--disable", "--fail", "--silent", "--show-error", "--location",
		"--proto", "=https", "--proto-redir", "=https", "--max-filesize", "1048576", "--max-time", "45",
		"--output", checkedInstaller, publicPages+"install.sh"); err != nil {
		t.Fatalf("download public installer: %v", err)
	}
	checkPublicDigest(t, auto, "served install.sh", checkedInstaller, installerDigest)
	fetchPublicSource(t, auto, sourceDigest)

	t.Run("manual", func(t *testing.T) {
		down := fetchPublicSource(t, manual, sourceDigest)
		checkPublicSources(t, manual, "", "")
		manual.mustRun(t, "add the reviewed APT source", "/usr/bin/sudo", "-n", "/usr/bin/install", "-m644", "--", down, publicSource)
		checkPublicSources(t, manual, publicSource, sourceDigest)
		if _, err := publicGuestRun(t.Context(), manual, 2*time.Minute, nil, "/usr/bin/sudo", "-n", "/usr/bin/env", "LC_ALL=C",
			"/usr/bin/timeout", "--kill-after=5s", "110s", "/usr/bin/apt-get", "update", "--error-on=any"); err != nil {
			t.Fatalf("refresh signed APT indexes: %v", err)
		}
		checkPublicCandidate(t, manual, approved.version)
		downloadPublicDeb(t, manual, "manual-download", approved)
		if _, err := publicGuestRun(t.Context(), manual, 2*time.Minute, nil, "/usr/bin/sudo", "-n", "/usr/bin/env", "DEBIAN_FRONTEND=noninteractive",
			"/usr/bin/timeout", "--kill-after=5s", "110s", "/usr/bin/apt-get", "install", "-y", "--no-remove", "fort-hamilton="+approved.version); err != nil {
			t.Fatalf("install approved Cloudsmith candidate: %v", err)
		}
		verifyPublicInstall(t, manual, approved, sourceDigest)
	})
	if t.Failed() {
		return // Do not run the automatic path until the public candidate matches.
	}
	t.Run("installer", func(t *testing.T) {
		checkPublicSources(t, auto, "", "")
		runPublicInstaller(t, auto, checkedInstaller, installerDigest, approved.version)
		verifyPublicInstall(t, auto, approved, sourceDigest)
		downloadPublicDeb(t, auto, "installer-download", approved)
		inode := auto.mustRun(t, "record installed source identity", "/usr/bin/stat", "-c", "%d:%i:%y", "--", publicSource)
		out := runPublicInstaller(t, auto, checkedInstaller, installerDigest, approved.version)
		if !strings.Contains(out, "Using "+publicSource) ||
			auto.mustRun(t, "compare reused source identity", "/usr/bin/stat", "-c", "%d:%i:%y", "--", publicSource) != inode {
			t.Fatal("installer did not reuse the existing source unchanged")
		}
		verifyPublicInstall(t, auto, approved, sourceDigest)
	})
}

func publicGuestRun(parent context.Context, g packageGuest, duration time.Duration, input io.Reader, argv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, duration)
	defer cancel()
	return g.run(ctx, input, argv...)
}

func checkPublicDigest(t *testing.T, g packageGuest, label, path, digest string) {
	t.Helper()
	g.mustRun(t, "require a regular file for "+label, "/bin/sh", "-eu", "-c", `test -f "$1" && test ! -L "$1"`, "check-file", path)
	sum := strings.Fields(g.mustRun(t, "hash "+label, "/usr/bin/sha256sum", "--", path))
	if len(sum) < 1 || sum[0] != digest {
		t.Fatalf("%s does not match the approved bytes", label)
	}
}

func fetchPublicSource(t *testing.T, g packageGuest, digest string) string {
	t.Helper()
	path := filepath.Join(g.root, "fort-hamilton.sources")
	if _, err := publicGuestRun(t.Context(), g, time.Minute, nil, "/usr/bin/timeout", "--kill-after=5s", "50s",
		"/usr/lib/apt/apt-helper", "download-file", publicPages+"fort-hamilton.sources", path, "SHA256:"+digest); err != nil {
		t.Fatalf("download public .sources with the reviewed digest: %v", err)
	}
	checkPublicDigest(t, g, "served fort-hamilton.sources", path, digest)
	return path
}

func checkPublicSources(t *testing.T, g packageGuest, want, digest string) {
	t.Helper()
	raw := g.mustRun(t, "find configured Fort APT sources", "/bin/sh", "-eu", "-c", `
		for file in /etc/apt/sources.list /etc/apt/sources.list.d/*.list /etc/apt/sources.list.d/*.sources; do
			if [ ! -e "$file" ] && [ ! -L "$file" ]; then continue; fi
			test -f "$file" && test -r "$file" || exit 1
			if grep -Fiq 'sppamlitte/fort-hamilton' "$file"; then
				printf '%s\n' "$file"
			else
				test "$?" = 1 || exit 1
			fi
		done`)
	if want == "" {
		if raw != "" {
			t.Fatal("use a fresh guest without an existing Fort APT source")
		}
		return
	}
	if raw != want+"\n" {
		t.Fatal("expected exactly one Fort APT source at the standard path")
	}
	checkPublicDigest(t, g, "installed Fort APT source", want, digest)
}

func publicCandidate(policy, madison, version string) error {
	if !finalVersion.MatchString(version) {
		return errors.New("expected a final X.Y.Z version")
	}
	var candidates, origins []string
	for line := range strings.SplitSeq(policy, "\n") {
		if candidate, ok := strings.CutPrefix(strings.TrimSpace(line), "Candidate:"); ok {
			candidates = append(candidates, strings.TrimSpace(candidate))
		}
	}
	if len(candidates) != 1 || candidates[0] != version {
		return fmt.Errorf("APT candidate is not the approved %s", version)
	}
	for row := range strings.SplitSeq(strings.TrimSpace(madison), "\n") {
		if strings.TrimSpace(row) == "" {
			continue
		}
		columns := strings.Split(row, "|")
		if len(columns) != 3 || strings.TrimSpace(columns[0]) != "fort-hamilton" {
			return errors.New("invalid output from apt-cache madison")
		}
		if strings.TrimSpace(columns[1]) == version {
			origins = append(origins, strings.Join(strings.Fields(columns[2]), " "))
		}
	}
	if len(origins) != 1 || origins[0] != publicRepo+" trixie/main amd64 Packages" {
		return errors.New("expected exactly one Cloudsmith trixie/main amd64 origin for the approved candidate")
	}
	return nil
}

func checkPublicCandidate(t *testing.T, g packageGuest, version string) {
	t.Helper()
	policy := g.mustRun(t, "read APT candidate", "/usr/bin/env", "LC_ALL=C", "/usr/bin/apt-cache", "policy", "fort-hamilton")
	versions := g.mustRun(t, "read APT version origins", "/usr/bin/env", "LC_ALL=C", "/usr/bin/apt-cache", "madison", "fort-hamilton")
	must(t, publicCandidate(policy, versions, version))
}

func downloadPublicDeb(t *testing.T, g packageGuest, dir string, approved approvedPackage) {
	t.Helper()
	path := filepath.Join(g.root, dir)
	g.mustRun(t, "create package download directory", "/usr/bin/mkdir", "-m", "700", "--", path)
	_, err := publicGuestRun(t.Context(), g, 2*time.Minute, nil, "/bin/sh", "-eu", "-c", `cd "$1"; exec /usr/bin/timeout --kill-after=5s 110s /usr/bin/apt-get download "$2"`,
		"apt-download", path, "fort-hamilton="+approved.version)
	if err != nil {
		t.Fatalf("download approved version from public APT: %v", err)
	}
	checkPublicDigest(t, g, "downloaded Cloudsmith package", filepath.Join(path, "fort-hamilton_"+approved.version+"_amd64.deb"), approved.digest)
}

func runPublicInstaller(t *testing.T, g packageGuest, path, digest, version string) string {
	t.Helper()
	checkPublicDigest(t, g, "reviewed installer before execution", path, digest)
	// util-linux script supplies a real terminal on the guest, including
	// /dev/tty for APT's confirmation, without changing the published script.
	out, err := publicGuestRun(t.Context(), g, 3*time.Minute, strings.NewReader("y\n"), "/usr/bin/timeout", "--kill-after=5s", "170s",
		"/usr/bin/script", "--quiet", "--return", "--command", shellWords("/bin/sh", path), "/dev/null")
	if err != nil {
		t.Fatalf("run the verified public installer: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Fort "+version+" is ready.") {
		t.Fatal("public installer did not report the approved version ready")
	}
	return out
}

func verifyPublicInstall(t *testing.T, g packageGuest, approved approvedPackage, digest string) {
	t.Helper()
	checkPublicSources(t, g, publicSource, digest)
	checkPublicCandidate(t, g, approved.version)
	if version := g.verifyInstalled(t, approved); version != "fort (v"+approved.version+")" {
		t.Fatal("installed Fort did not report the approved release tag")
	}
	t.Logf("%s: approved candidate %s comes only from %s trixie/main amd64", g.host, approved.version, publicRepo)
}

func TestPublicAPTCandidate(t *testing.T) {
	const version = "0.8.0"
	policy := "fort-hamilton:\n  Installed: (none)\n  Candidate: " + version + "\n"
	row := "fort-hamilton | " + version + " | " + publicRepo + " trixie/main amd64 Packages\n"
	old := "fort-hamilton | 0.7.0 | " + publicRepo + " trixie/main amd64 Packages\n"
	for _, tc := range []struct {
		name, policy, madison, want string
	}{
		{"approved", policy, row + old, ""},
		{"wrong candidate", strings.ReplaceAll(policy, version, "0.7.0"), row, "candidate"},
		{"duplicate candidates", policy + "Candidate: " + version, row, "candidate"},
		{"missing origin", policy, old, "origin"},
		{"extra origin", policy, row + strings.ReplaceAll(row, publicRepo, "https://example.org/fort"), "origin"},
		{"duplicate origin", policy, row + row, "origin"},
		{"wrong suite", policy, strings.ReplaceAll(row, "trixie/main", "stable/main"), "origin"},
		{"wrong architecture", policy, strings.ReplaceAll(row, "amd64", "arm64"), "origin"},
		{"malformed row", policy, "bad row", "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := publicCandidate(tc.policy, tc.madison, version)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("unexpected candidate result: %v", err)
			}
		})
	}
	if publicCandidate(strings.ReplaceAll(policy, version, "0.8.0~rc.2"), row, "0.8.0~rc.2") == nil {
		t.Fatal("public test accepted a release candidate")
	}
}
