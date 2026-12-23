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

Do not push a test tag. Older revisions can still run the former publishing workflow. Make sure that the approved commit on `master` contains the [read-only build workflow](../.github/workflows/build-release.yml). Require both Build and check and Check Pages and APT to pass on that exact commit. If path filters skip either workflow, run it manually and make sure that its run shows the approved commit.

Use the [build tools](#build-tools) in a clean checkout with the full Git history. Make sure that `git status --short` prints nothing and `git rev-parse HEAD` prints the approved commit. Move any files you need out of `dist/` before the build. Both `bb release-build` and `bb release-snapshot` clear that directory.

Stop on any failure. In Bash, set `tag` to the approved `vX.Y.Z` or `vX.Y.Z-rc.N`. Create the local tag and build once:

```bash
git tag -a "$tag" -m "Fort $tag"
bb release-build
bb check-packages --tag "$tag"
sha256sum dist/fort_linux_amd64_v1/fort dist/fort-hamilton_*_amd64.deb
```

Record the executable and package hashes separately for the Debian client tests. Review the [licenses and notices](#licenses-and-source) from this build.

Before you push, complete [live release acceptance](#live-release-acceptance). For the Debian kit, run `bb debian-acceptance --binary dist/fort_linux_amd64_v1/fort` to copy the tagged executable without rebuilding it. Compare the bundled `fort` digest with the approved executable digest. Follow the [Debian kit procedure](../internal/acceptance/#debian-13-acceptance-kit) on the disposable guest. A development build or offline test alone does not qualify a release.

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

Use the exact tagged Debian package for this test. A snapshot, a candidate or an offline test does not qualify a final release. Follow the [end-to-end test plan](roadmap.md#end-to-end-test-plan) to decide which tests to rerun. The [independent review](roadmap.md#before-production-use) is a separate requirement.

Use disposable non-root accounts and dummy credentials. Never run failure tests on production. Record the revision, package and executable hashes, runtime versions, image IDs, results and interruption timings with the release. Do not record credentials or terminal transcripts.

1. Install the tagged Debian package on a clean Debian 13 `amd64` guest. Compare `/usr/bin/fort --version` and `sha256sum /usr/bin/fort` with the approved build. Keep the tested package and recovery instructions offline.
2. Run the [Debian kit](../internal/acceptance/README.md#debian-13-acceptance-kit) with `-binary /usr/bin/fort`, Podman 5.4.2 and `podman-compose` 1.3.0. Review service isolation, rotation, cancellation, retry and cleanup results. The kit needs an empty Podman store.
3. Run the [packaged Secret API test](../internal/acceptance/README.md#two-file-api-deployment) with the same `.deb` and the release tag’s example. Use fresh editing and deployment guests where the test can install the package itself. The Debian kit does not replace this run.

For extra coverage, run the [workstation test](../internal/acceptance/README.md#test-fort-launch-rotation-and-logs) with Podman 6.2.1 and `podman-compose` 1.6.0. Pass `-binary ../../dist/fort_linux_amd64_v1/fort` to test the tagged executable instead of rebuilding.

You can also run the API deployment in Cockpit or test the [logout warning](compose-secrets.md#keep-containers-running-after-logout) with lingering off and on. For the logout test, close the last deployment session and test the endpoint from another account after the user manager’s stop delay. Fort must not change lingering or the Compose restart policy.

### Deployment test record

These runs used Debian 13.8 `amd64` and both runtime pairs listed above. Each row applies only to the executable listed. These earlier runs do not replace the 12-input release test. The BusyBox tests used `1.38.0`, image ID `62fb3ecf4ae7be92598fb8f9baabdfe99be22799b3785ae9eb8e84969982ecc8`.

| Build | What passed | Executable SHA-256 |
| --- | --- | --- |
| [`v0.8.0-rc.1`](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.8.0-rc.1) | Both live tests, the API response matrix over SSH and automated Cockpit launch and logs. The guest package SHA-256 was `ceb0bc24c272f3baccc4c11637beb837b7d24cf1665d377c426de78be5635f7b`. | `97aa125cc538bd49f2198c286d66ddebc72f570af564aeb05d030b4020565e2c` |
| Development, `87f0cf0` | Both runtime pairs isolated private values and shared one mount. UID 1000 could read the worker’s `0:0` mount with mode `0444`. | `e72988a31f7a3b9eee2c34d8f58c61369f9b8241d142ffd1428e5e8b240bc375` |
| Development, `01f117b` | Staging cancellation left the original services intact. From launch through verified retry, `Esc` took 32.781 s, `Ctrl+C` 32.885 s and direct `SIGHUP` 32.515 s. These are upper bounds on downtime. | `361962f1ff83d5a2618f73938d6e99535bda432acde5e0a242de2c6a82a1af2e` |

In a separate development run with systemd 257.13, the API stopped after logout with lingering disabled. With lingering enabled, the same process still returned HTTP 200 after 20 seconds. The user manager’s stop delay was 10 seconds. This was not a reboot test.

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

Promote final `vX.Y.Z` tags only. Release candidates stay on GitHub. Neither a tag nor a GitHub release uploads a package to [Cloudsmith](debian-install.md#cloudsmith-repository). Get separate approval for the upload.

Use the original checkout, the local tag and a current authenticated GitHub CLI. Leave `APT_DEB` unset. Omit `CHANNEL` or set it to `stable`. In the authenticated Cloudsmith dashboard, make sure that the repository is `sppamlitte/fort-hamilton` and that Public Keys shows the [recorded fingerprint](debian-install.md#cloudsmith-repository).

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

Use separate clean Debian 13 `amd64` clients. Never add a second repository entry.

1. Follow the [manual guide](debian-install.md#manual-installation) through the APT candidate comparison. Stop unless the candidate matches the approved final version. Before installation, run `apt-get download fort-hamilton` in an empty directory and compare `sha256sum ./*.deb` with the original package hash.
2. Transfer the downloaded package to the workstation. Set `cloudsmith_deb` to its path and run `bb verify-apt --version "$tag" --cloudsmith-deb "$cloudsmith_deb"` to compare all three copies. Finish the manual installation.
3. Once [Pages](#publish-the-installation-homepage) serves the reviewed files, use the [automatic installer](debian-install.md#automatic-installation) on the other client. Repeat the command to test source reuse.
4. On both clients, compare `apt policy fort-hamilton`, `/usr/bin/fort --version` and `sha256sum /usr/bin/fort` with the approved package version, tag and executable hash. Follow the roadmap’s [public delivery requirements](roadmap.md#release-test-on-real-debian-stable) for when to run the API test on the automatic client.

## Monitor the signed index

The Cloudsmith metadata we inspected lacked `Valid-Until`. [Monitor signed APT index](../.github/workflows/monitor-apt.yml) runs daily at 08:23 UTC and on manual request on `master` in `SppamLite/fort-hamilton`. It downloads `dists/trixie/InRelease` and uses `gpgv` with the key in [the source file](fort-hamilton.sources). Only after the signature passes does it read the signed `Date` and report the age in the run log.

The job fails if it cannot download the index or verify the signature. It also fails if the signed `Date` is missing, repeated, invalid, lacks a time zone, is more than five minutes in the future or is more than seven days old. The seven-day threshold alerts maintainers. It does not change APT settings or block Pages deployment.

To repeat the check, install [Babashka](../README.md#development), `curl`, `gpg` and `gpgv`. Run `bb monitor-apt` from the repository root. This command contacts Cloudsmith. If the date is too old, compare it with earlier runs and the last approved upload. Check the clock and contact Cloudsmith if the index did not refresh.

## Publish the installation homepage

The [Publish homepage workflow](../.github/workflows/pages.yml) runs only on manual request on `master` in `SppamLite/fort-hamilton`. It publishes the homepage, stylesheet, screenshot, `install.sh` and `fort-hamilton.sources`. Each manual run calls [Check Pages and APT](../.github/workflows/check-distribution.yml) on the same commit. Staging and deployment require that run to pass. Pushes, tags and release builds do not deploy the site. The workflow needs no private signing keys or personal tokens.

Pages replaces the entire site. Always stage all five files together. Cloudsmith serves the packages and indexes.

Before deployment:

1. Review [index.html](index.html) in a browser. If the page features a new release, update the status, tag, asset links, filenames, verification commands and launch instructions in the page and README together. Use a screenshot from that build with dummy values hidden.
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

| Workflow | Coverage | Limits |
| --- | --- | --- |
| [Build and check](../.github/workflows/build-release.yml) | `bb check`, race and vulnerability scans, offline CLI tests (including split paste), Debian kit self-test and snapshot package comparisons | No live Podman launch, tag trigger or publication. Run it manually if path filters skip the approved commit. |
| [Check Pages and APT](../.github/workflows/check-distribution.yml) | Shell checks, maintenance tests, homepage staging and installer tests in a Debian container | The installer uses real APT with a local repository and simulated `curl` and `sudo`. It does not test live Pages or Cloudsmith. |
| [Signed APT index monitor](#monitor-the-signed-index) | Cloudsmith signature and index age | An alert does not block deployment or change APT settings. |

[Homepage staging](../dev/tasks/homepage.clj) checks shell syntax and compares the source file digest with the pins in the installer, Debian guide and homepage.

If you add distribution inputs, include them in the workflow’s path filters. Before and after distribution changes, run `bb test-dev` and `bb apt-check-installer`. For Docker, use `CONTAINER_ENGINE=docker bb apt-check-installer`. Run `bb stage-homepage --site PATH` with a new path each time. Compare the five staged files and their permissions. The directory mode is `0755` and each file mode is `0644`.
