# Releasing Fort

Build once on Linux `amd64`. Publish the files you tested, not a rebuild or a CI snapshot. Keep the original `dist/` directory intact until you finish the release and any APT promotion.

1. [Create and publish a GitHub draft](#prepare-and-publish) for a final tag or a release candidate.
2. [Compare the downloads](#verify-the-downloads) with the local build. For a release candidate, stop here.
3. For a final tag, get separate approval to [upload the same `.deb` to Cloudsmith](#promote-a-debian-package-to-cloudsmith).

[Publish the homepage](#publish-the-installation-homepage) only when the site, installer or APT source file changes. For a build without publication, use a [snapshot](#build-a-local-snapshot) or an [existing tag](#test-a-tagged-build-without-publishing).

## Repository settings

Keep [release immutability](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/establish-provenance-and-integrity/prevent-release-changes) enabled under Settings → General → Releases. GitHub locks the tag and assets at publication, not while you edit the draft. Restrict `v*` tags to trusted maintainers. Do not give CI publishing credentials.

## Build tools

For all builds, use Linux `amd64` with the [source build tools](../README.md#build-from-source), [Babashka](../README.md#development), Git, `curl`, `tar`, `gzip`, `sha256sum` and `file`. For `bb check-packages`, install `ar` and `rpm2archive`. On Ubuntu 24.04, the packages are `binutils` and `rpm2cpio`. For publication, also use Bash and `cmp` and authenticate the GitHub CLI.

## Prepare and publish

Do not push a test tag. Older revisions can still run the former publishing workflow. Make sure that the approved commit on `master` contains the [read-only build workflow](../.github/workflows/build-release.yml) and that Build and check passed for that commit. If the path filters skipped it, start it manually first.

Use the [build tools](#build-tools) in a clean checkout with the full Git history. Make sure that `git status --short` prints nothing and `git rev-parse HEAD` prints the approved commit. Move any files you need out of `dist/` before the build. Both `bb release-build` and `bb release-snapshot` clear that directory.

Stop on any failure. In Bash, set `tag` to the approved `vX.Y.Z` or `vX.Y.Z-rc.N`. Create the local tag and build once:

```bash
git tag -a "$tag" -m "Fort $tag"
bb release-build
bb check-packages --tag "$tag"
sha256sum dist/fort_linux_amd64_v1/fort dist/fort-hamilton_*_amd64.deb
```

Record the executable and package hashes separately for the Debian client tests. Review the [licenses and notices](#licenses-and-source) from this build.

If the launcher changed, follow the [rootless Podman prerequisites](../internal/acceptance/#live-test-prerequisites) before you push. Do not use `bb test-fort-up` here. It builds a different binary. Run the driver against the tagged executable instead:

```bash
go test -mod=readonly -count=1 -v ./internal/acceptance -args -mode live -binary ../../dist/fort_linux_amd64_v1/fort
```

For [live Debian 13 acceptance](#live-release-acceptance), run `bb debian-acceptance --binary dist/fort_linux_amd64_v1/fort` to copy the tagged executable without rebuilding it. Compare the bundled `fort` digest with the approved executable digest. Follow the [Debian kit procedure](../internal/acceptance/#debian-13-acceptance-kit) on the disposable guest. A development build or offline test alone does not qualify a release.

Push only the reviewed tag. Create a draft with the four files below. The Bash array adds `--prerelease` only for a release candidate:

```bash
flags=()
if [[ $tag == *-rc.* ]]; then flags+=(--prerelease); fi
git push origin "refs/tags/$tag" &&
  gh release create "$tag" --draft --verify-tag --generate-notes "${flags[@]}" \
    dist/fort-linux-amd64.tar.gz dist/fort-hamilton_*_amd64.deb \
    dist/fort-hamilton-*.x86_64.rpm dist/SHA256SUMS
```

Before you publish:

1. On [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases), review the draft tag, target commit, prerelease flag and notes.
2. Make sure that the draft lists exactly the four [release files](#verify-the-downloads).
3. Compare their displayed digests with `sha256sum dist/fort-linux-amd64.tar.gz dist/*.deb dist/*.rpm dist/SHA256SUMS`.
4. Only if all four match, publish the draft in the GitHub interface.
5. Make sure that GitHub marks the release `Immutable` before you compare the downloads.

## Live release acceptance

Before production use, complete the [security review and recovery rehearsals](roadmap.md#review-native-encryption-before-production) and the tests below. Use a disposable non-root account and dummy credentials only. Do not run failure tests on production.

Use the same approved Fort executable for both runtime pairs. Record the source revision, executable digest, runtime versions, image IDs, results and downtime. Do not record keys, values or terminal transcripts.

1. Run the [Debian 13 acceptance kit](../internal/acceptance/README.md#debian-13-acceptance-kit) with rootless Podman 5.4.2 and `podman-compose` 1.3.0. The offline self-test does not count as a live run.
2. Run the [general launch test](../internal/acceptance/README.md#test-fort-launch-rotation-and-logs) with rootless Podman 6.2.1 and `podman-compose` 1.6.0. Pass the approved executable with `-binary` as in [Prepare and publish](#prepare-and-publish). The Go test runs from `internal/acceptance/`.
3. Test application access after rotation. Use distinct dummy values for each service and leave one value unselected. Make sure that only the intended services receive the selected values and that no value appears in arguments or logs. Test which container users can read each mount.
4. Review the Debian kit’s [interruption tests](../internal/acceptance/interruption_linux_test.go). Make sure that cancellation stops the launch and preserves secrets that containers may still use. Record the retry times and [cleanup results](compose-secrets.md#automatic-cleanup).
5. On a systemd host, test the [lingering status](compose-secrets.md#keep-containers-running-after-logout) and launch warning with lingering disabled and enabled. Make sure that Fort leaves the account setting and each service’s `restart` policy unchanged. The host controls startup after reboot.
6. Install the tagged Debian package in a clean guest. Compare the installed version and executable digest with the approved build. Keep the tested package and recovery instructions offline.

### Candidate results: `v0.8.0-rc.1` (2026-12-22)

The [candidate](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.8.0-rc.1) at `5719b991aec82cabc5bef0edf7e2c903000cf510` passed both live Go tests. Both used the executable with SHA-256 `97aa125cc538bd49f2198c286d66ddebc72f570af564aeb05d030b4020565e2c`. These results apply to the candidate only. Repeat the checklist with the final tagged build before claiming acceptance for `v0.8.0`.

| Test | Candidate evidence | Still needed |
| --- | --- | --- |
| 1. Debian 13 kit | The installed package passed on Debian 13.8 `amd64` with the stock runtime pair. | None for this candidate. |
| 2. General launch | The workstation passed launch, rotation, restart and log tests with the second runtime pair. | None for this candidate. |
| 3. Application access | The observer received neither secret. The API accepted only the active token after rotation and restart. | Repeat the [multi-service tests](#multi-service-tests-with-the-development-build) with the final build. |
| 4. Interrupted launch | The kit forced the observer creation to fail. Fort retained both generations and recovered on retry. | Repeat the [interruption tests](#interruption-tests-with-the-development-build) with the final build. |
| 5. Logout warning | The candidate predates the lingering warning. | Repeat the [development build rehearsal](#logout-rehearsal-with-the-development-build) with the final build. |
| 6. Clean Debian install | The installed version and executable digest matched the candidate build. The API rehearsal over SSH and the Cockpit launch and log tests passed. | None for this candidate. |

The [release roadmap](roadmap.md#prepare-releases) also calls for a review of packaged notices and CI results. Test the [public installer](#test-the-cloudsmith-package) separately after stable publication.

### Multi-service tests with the development build

Both [live tests](../internal/acceptance/README.md#test-fort-launch-rotation-and-logs) passed on the runtime pairs above with the development executable from `87f0cf0` (SHA-256 `e72988a31f7a3b9eee2c34d8f58c61369f9b8241d142ffd1428e5e8b240bc375`). The tests used BusyBox `1.38.0` (image ID `62fb3ecf4ae7be92598fb8f9baabdfe99be22799b3785ae9eb8e84969982ecc8`).

The services ran as container UIDs 0 and 1000. Each read its own file and environment token and the same shared file before rotation, after rotation and after restart. Fort staged five selected secrets and left the sixth value out. Both runtimes reported owner `0:0` and mode `0444` for the worker’s private mount. The file was private to the service, not to one user inside it. The Debian observer received neither mount nor the token.

### Interruption tests with the development build

The Debian 13.8 `amd64` kit passed with rootless Podman 5.4.2, `podman-compose` 1.3.0 and the same BusyBox image as the multi-service tests. The Fort executable from `01f117b` had SHA-256 `361962f1ff83d5a2618f73938d6e99535bda432acde5e0a242de2c6a82a1af2e`.

During secret staging, `Esc` left the original containers and secrets intact. During observer creation, `Esc`, `Ctrl+C` and a direct `SIGHUP` each stopped the blocked subprocess. Fort retained both generations. A separate `fort up` restored all three services and removed the unused generations. The test did not simulate network loss.

From launch through retry and verified application access, the runs took 32.781 seconds for `Esc`, 32.885 seconds for `Ctrl+C` and 32.515 seconds for `SIGHUP`. These intervals bound the possible downtime in this test. They do not measure the outage itself.

### Logout rehearsal with the development build

On Debian 13.8 `amd64` with systemd 257.13, Podman 5.4.2 and `podman-compose` 1.3.0, the [Secret API demo](../examples/secret-api/) returned HTTP 200 before logout in both runs. A separate administrator account tested `/healthz` 20 seconds after the last deployment session closed. The user manager’s stop delay was 10 seconds.

With [lingering](compose-secrets.md#keep-containers-running-after-logout) disabled, Fort warned before unlock. The container stopped and the connection failed. With lingering enabled, Fort showed no logout warning. The same container process still served HTTP 200. This test did not cover a cold boot or the tagged candidate.

## Verify the downloads

| File | Contents |
| --- | --- |
| `fort-linux-amd64.tar.gz` | Static Linux `amd64` executable. `fort --version` shows the tag. |
| `fort-hamilton_*_amd64.deb` | Debian package for `amd64` |
| `fort-hamilton-*.x86_64.rpm` | RPM package for `x86_64` |
| `SHA256SUMS` | SHA-256 digests of all three downloads |

Never run downloaded binaries on the upload machine. For a single file, follow the [Linux release download instructions](../README.md#linux-release-download). For a published release, use the original checkout and the same `tag`. Download into a fresh directory and compare `SHA256SUMS` with the local copy before you use it:

```bash
downloads=$(mktemp -d) &&
  gh release download "$tag" --dir "$downloads" &&
  cmp dist/SHA256SUMS "$downloads/SHA256SUMS" &&
  (cd "$downloads" && sha256sum --strict -c SHA256SUMS)
```

Expect three `OK` results. The checksums show that the bytes match, not who built them. New releases do not use `gh attestation verify`, `gh release verify-asset` or Cosign for this comparison. Leave any historical Cosign bundles and `provenance.json` files untouched.

## If publishing fails

Stop promotion. If a draft is incomplete, inspect it before you retry with the same tested files. If the published release is mutable or a digest differs, investigate before you proceed. Never replace published assets. To correct a bad release, fix the cause and publish a new tag.

## Promote a Debian package to Cloudsmith

Promote final `vX.Y.Z` tags only. Release candidates stay on GitHub. Neither a tag nor a GitHub release uploads a package to [Cloudsmith](apt-distribution.md#cloudsmith-repository). Get separate approval for the upload.

Use the original checkout, the local tag and a current authenticated GitHub CLI. Leave `APT_DEB` unset. Omit `CHANNEL` or set it to `stable`. In the authenticated Cloudsmith dashboard, make sure that the repository is `sppamlitte/fort-hamilton` and that Public Keys shows the [recorded fingerprint](apt-distribution.md#cloudsmith-repository).

Choose either the [CLI](#upload-with-the-cloudsmith-cli) or the [dashboard](#upload-with-the-dashboard-instead), not both. Both use the [Babashka release verifier](../dev/tasks/apt.clj). It compares the release tag and the local and GitHub tag commits. It requires a publication date, explicit flags for an immutable final release, exactly one expected `.deb` and one `SHA256SUMS` file. Missing release metadata stops verification.

The verifier downloads only the `.deb` and `SHA256SUMS`. The checksum files must match byte for byte, and both packages must match the same SHA-256. Before you upload, compare the reported commit, filename and digest with the approved build.

If a failed comparison leaves a `fort-apt.*` directory, use `integrity.log` to compare the package digests. Do not install or upload files from that directory. Remove it after the investigation.

### Upload with the Cloudsmith CLI

Run `bb promote-apt --version "$tag"` locally with an authenticated Cloudsmith CLI. We tested the CLI options with 1.32.3. If `cloudsmith` is not on `PATH`, export `CLOUDSMITH` with the full executable path. Keep credentials out of command arguments, Git and CI.

For a preview, replace `vX.Y.Z` below with the approved final tag. The task contacts GitHub, runs `cloudsmith whoami` and then runs `cloudsmith push deb --dry-run`. It contacts Cloudsmith but does not upload the package.

```sh
bb promote-apt --version vX.Y.Z
```

Review the `whoami` account, package path, SHA-256 and destination. Only after approval, supply the same tag once with `--confirm`. The task rejects empty, repeated or mismatched confirmations. The `CONFIRM` environment variable cannot authorize an upload. The task refuses publication in CI.

With confirmation, the helper repeats the comparison. After `whoami`, it checks the local `.deb` and `SHA256SUMS` again. It uploads only `dist/fort-hamilton_X.Y.Z_amd64.deb` to `sppamlitte/fort-hamilton/debian/trixie` with `--component main --no-republish`. It never builds a package.

```sh
bb promote-apt --version vX.Y.Z --confirm vX.Y.Z
```

Continue with the [Debian client tests](#test-the-cloudsmith-package).

### Upload with the dashboard instead

Before you upload, run `bb verify-apt --version "$tag"` in the original checkout. This command uses Git and the GitHub CLI. It does not run the Cloudsmith CLI or upload anything.

If the comparison passes and the upload has approval, choose Upload → Debian in the authenticated dashboard. Select the original `dist/fort-hamilton_*_amd64.deb`, distribution `debian/trixie` and component `main`. Leave the source and changes files empty. Leave Replace Packages w/ Same Version unchecked.

### Test the Cloudsmith package

Wait for synchronization. If Cloudsmith reports a duplicate or synchronization fails, inspect the existing upload before you retry. Never switch to `--republish`.

Test the [manual installation](debian-install.md#manual-installation) and the [automatic installation](debian-install.md#automatic-installation) on separate clean Debian 13 `amd64` clients. Do not add a second source on an existing client. If Pages does not yet serve the renamed file, use the verified `docs/fort-hamilton.sources` from the reviewed checkout for the manual test. Wait for the [homepage deployment](#publish-the-installation-homepage) before you test the public installer.

For the manual installation:

1. If the client has no Fort source, add it as the guide describes.
2. Run `sudo apt update --error-on=any`.
3. Run `apt policy fort-hamilton`. Make sure that the candidate is the expected final version from the Cloudsmith URL under `trixie/main`. If it is missing, comes from elsewhere or contains `~rc`, stop.
4. In an empty directory, run `apt-get download fort-hamilton`.
5. Compare `sha256sum ./*.deb` with the recorded package hash.
6. To compare all three package copies together, transfer the file to the workstation. Set `cloudsmith_deb` to its path. Run `bb verify-apt --version "$tag" --cloudsmith-deb "$cloudsmith_deb"`.
7. On the Debian client, run `sudo apt install --no-remove fort-hamilton`.

On the other clean client, run the automatic installer from the guide. After each installation, compare `apt policy fort-hamilton`, `/usr/bin/fort --version` and `sha256sum /usr/bin/fort` with the approved package version, tag and local executable hash.

## Publish the installation homepage

The [Publish homepage workflow](../.github/workflows/pages.yml) runs only on manual request on `master` in `SppamLite/fort-hamilton`. It publishes the homepage, stylesheet, screenshot, `install.sh` and `fort-hamilton.sources`. Each manual run calls [Check Pages and APT](../.github/workflows/check-distribution.yml) on the same commit. Staging and deployment require that run to pass. Pushes, tags and release builds do not deploy the site. The workflow needs no private signing keys or personal tokens.

Pages replaces the entire site. Always stage all five files together. Cloudsmith serves the packages and indexes.

Before deployment:

1. Review [index.html](index.html) in a browser. If the page features a new release, update its status, tag, asset links, filenames, sizes and verification commands together.
2. Inspect [install.sh](install.sh) as executable code that users run directly from Pages.
3. With [Babashka](../README.md#development) and rootless Podman, run `bb apt-check-installer`.
4. To inspect the exact files locally, run `mkdir -p dist && bb stage-homepage --site dist/homepage` from the repository root. Set `--site` to a new directory under an existing parent. Staging refuses to overwrite an existing path.

To deploy the reviewed site:

1. Under Settings → Pages → Build and deployment, choose GitHub Actions as the source. Do not select the `docs/` folder or generate another workflow.
2. Under Settings → Environments, create or edit `github-pages`. Under Selected branches and tags, restrict deployments to `master`. If you want a separate approval step, add a required reviewer.
3. Once the workflow is on `master`, open Actions → Publish homepage → Run workflow. Select `master` and run the workflow. If GitHub requests approval, approve the reviewed deployment.
4. Open `https://sppamlite.github.io/fort-hamilton/`. Test the copy button and manual steps.
5. Download `install.sh` and `fort-hamilton.sources` without executing them. Compare both byte for byte with the reviewed files in `docs/`.
6. If both match, test the published one-line command in a fresh Debian 13 terminal. Compare the installed version and executable hash with the local build. Repeat the command to make sure that it reuses the source.

## Build a local snapshot

A snapshot tests your working tree, including any uncommitted changes. It needs the [build tools](#build-tools) but no GitHub token. It publishes nothing.

Move any files you need out of `dist/` first. Each run clears that directory but leaves `./fort` alone.

```sh
bb release-snapshot
```

On the first run, [the tool installer](../dev/tasks/tools.clj) downloads GoReleaser OSS from GitHub. It compares the archive with the SHA-256 in `dev/tasks/tools.clj` before it extracts the tool into `.tools/`. Both release tasks use the same Go toolchain as `bb build`, with `CGO_ENABLED=0`, `-mod=readonly` and `GOWORK=off`. Before packaging, [the snapshot check](../dev/tasks/release.clj) tests the executable format, static linking, `--help` and the exact `--version` output.

Look in `dist/` for a portable `.tar.gz` archive, a Debian `.deb` package, an RPM package and `SHA256SUMS`. The snapshot version includes `snapshot` and the short Git commit ID. Babashka compares all three files with their checksums. Run `bb check-packages` without a tag. Do not distribute these unsigned snapshots.

For snapshots and tagged builds, `bb check-packages` runs the original executable with `--version` and compares the packaged files with the build. It requires mode `0755` for each copy of `fort` and `root:root` ownership in both native packages. It also checks the Debian control fields, including the version and the `fort-validator` conflict. `SHA256SUMS` must contain one correct entry for each of the three files and no other entries.

Both native packages install `/usr/bin/fort`. On Debian, `fort-validator` owns the same path, so the Debian package declares a conflict. Do not remove `fort-validator` to test Fort. Use the portable archive instead.

## Test a tagged build without publishing

Use the [tagged build tools](#build-tools). Start from a clean checkout of the exact version tag with the full Git history. Move any files you need out of `dist/` first.

```bash
tag=$(git describe --tags --exact-match) &&
  bb release-build &&
  bb check-packages --tag "$tag"
```

GoReleaser creates the release filenames and versions without signing or publishing. [The package test](../dev/packages) compares the executable, licenses and notices in each package with the local build outputs. With `--tag TAG`, it also requires `fort-linux-amd64.tar.gz` and compares the original executable’s `--version` output with the tag. If you use this build for a release, keep `dist/` intact. Do not rebuild or tag it again.

## Licenses and source

Before publication, compare `dist/licenses/THIRD-PARTY-NOTICES.txt` from the tagged build with the dependency changes. Look for embedded code, nonstandard license names, additional source obligations and changes to the package license expression. Automated file discovery cannot replace this review.

[GoReleaser](../.goreleaser.yaml) runs the [notice collector](../dev/tasks/notices.clj) after it builds the Linux executable. The collector uses `go list -deps` for the release target and compares module versions with those in the executable.

It gathers licenses, notices and attributions from the Go toolchain, modules and nested package directories. It also collects inline MIT, BSD and SunPro grants in `//` comments in selected Go, assembly and header files. It lists identical notices once with all their origins. Missing module licenses, replaced dependencies and detected MPL terms stop the build for review.

| Download | Fort MIT license and third-party notices |
|---|---|
| Portable archive | `LICENSE` and `THIRD-PARTY-NOTICES.txt` at the top level |
| Debian | `/usr/share/doc/fort-hamilton/copyright` combines both |
| RPM | `LICENSE` and `THIRD-PARTY-NOTICES.txt` under `/usr/share/licenses/fort-hamilton/` |

When you redistribute Fort, retain the license and notices. The current release has no MPL dependencies and does not require a separate source archive.

## What CI checks

[Build and check](../.github/workflows/build-release.yml) runs on relevant pull requests, pushes to `master` and manual requests. It runs tests, lint, module verification and comparisons of unsigned snapshot packages. It runs `bb test-offline` with a stub runtime, then packages that executable with `bb debian-acceptance`. It compares the two executables, verifies the kit checksums and runs the kit’s offline self-test. Tag pushes do not trigger it. It has read-only repository access and never signs, attests, uploads release assets or promotes packages.

Two independent jobs run `bb race` and `bb vuln`. The first runs the tests with Go’s race detector. The second scans Fort and its tests with the `govulncheck` version in `dev/tasks/go.clj`. Neither job runs a live Podman launch. The offline installer test does not replace [live Debian acceptance](#live-release-acceptance).

[Check Pages and APT](../.github/workflows/check-distribution.yml) runs on relevant pull requests and pushes to `master`. It runs [`bb check-shell`](../README.md#build-and-release-tasks) and `bb test-dev`. The [offline APT tests](../dev/test/apt_test.clj) use substitutes for Git, the GitHub CLI and the Cloudsmith CLI.

The workflow also tests the [staging code](../dev/tasks/homepage.clj) and runs `bb stage-homepage --site PATH`. Staging tests the installer syntax with `sh -n` and compares the `.sources` digest with the pins in the installer, guide and homepage.

`bb apt-check-installer` uses the pinned Debian 13 image with Docker in CI and Podman locally. After the image pull, the container runs without a network. It tests the homepage command with a local repository, real APT and simulated `curl` and `sudo`. It covers installation, reruns, upgrades, failed downloads and a different `fort` earlier on `PATH`. It does not test live Pages or Cloudsmith signatures. [Homepage deployment](#publish-the-installation-homepage) stays manual.

The [signed APT index monitor](apt-distribution.md#monitor-the-signed-index) runs `bb monitor-apt` against the live Cloudsmith repository. The [offline monitor tests](../dev/test/apt_index_test.clj) run under `bb test-dev` with substitutes for `curl`, `gpg` and `gpgv`.

If you add distribution inputs, include them in the workflow’s path filters. Before and after distribution changes, run `bb test-dev` and `bb apt-check-installer`. For Docker, use `CONTAINER_ENGINE=docker bb apt-check-installer`. Run `bb stage-homepage --site PATH` with a new path each time. Compare the five staged files and their permissions. The directory mode is `0755` and each file mode is `0644`.
