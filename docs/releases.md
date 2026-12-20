# Releasing Fort

[Publish a GitHub Release](#prepare-and-publish) for each tag. For final releases only, [promote the original Debian package to Cloudsmith](#promote-a-debian-package-to-cloudsmith). [Update the homepage](#publish-the-installation-homepage) as needed. The local APT signing and Pages delivery rehearsals are only for the self-hosted fallback.

**Build once on Linux `amd64`.** The tested local files are the release. [CI](#what-ci-checks) checks unsigned snapshots only. Merge the workflow cutover before pushing a tag: older revisions can still run the former publishing workflow.

## Build a local snapshot

A snapshot is a test build of your working tree. It can include uncommitted changes. It does not publish a release or need a GitHub token.

Use a Linux `amd64` checkout with the [source build tools](../README.md#build-from-source), Python 3.9 or newer (standard library only), `curl`, `tar`, `gzip`, `sha256sum`, and `file`. The first run downloads GoReleaser OSS from GitHub. Make compares the archive with the SHA-256 digest in the `Makefile` before it extracts the tool into `.tools/`.

Move any files you need out of `dist/` first. Each run clears that directory. It leaves `./fort` alone.

```sh
make release-snapshot
```

Make runs the pinned GoReleaser with the same Go toolchain and read-only module settings as `make build`. Before packaging, the build checks the executable format, static linking, `--help`, and `--version`.

In `dist/`, look for a portable `.tar.gz` archive, a Debian `.deb` package, an RPM package, and `SHA256SUMS`. The version includes `snapshot` and the short Git commit ID. Make verifies the checksums for all three files. These local packages are unsigned. Do not distribute them.

Both native packages install `/usr/bin/fort`. On Debian, `fort-validator` owns the same path. The Debian package declares this conflict. Do not remove `fort-validator` to test Fort. Use the portable archive instead.

## Licenses and source

[GoReleaser](../.goreleaser.yaml) runs the [notice collector](../scripts/release-notices.py) after building the Linux binary. It uses `go list -deps` for the release target, checks the module versions embedded in the executable, and collects license, notice and attribution files from the Go toolchain, modules and nested package directories. It also collects inline MIT, BSD and SunPro grants in `//` comments in the selected Go, assembly and header files. Identical notices are listed once with all their origins. Missing module licenses, replaced dependencies, and detected MPL terms stop the build for review.

| Download | Fort MIT license and third-party notices |
|---|---|
| Portable archive | `LICENSE` and `THIRD-PARTY-NOTICES.txt` at the top level |
| Debian | `/usr/share/doc/fort-hamilton/copyright` combines both |
| RPM | `LICENSE` and `THIRD-PARTY-NOTICES.txt` under `/usr/share/licenses/fort-hamilton/` |

Retain the license and notices when redistributing Fort. The current release has no MPL dependencies and does not require a separate source archive.

Before publishing, review `dist/licenses/THIRD-PARTY-NOTICES.txt` from the tagged build against dependency changes. Check for embedded code, nonstandard license names, additional source obligations and changes to the package license expression. File discovery is not a substitute for this review.

## Test a tagged build without publishing

Use a clean checkout of the exact version tag with the full Git history. Move any files you need out of `dist/` first. Run these commands on Linux `amd64` with Bash, `ar`, `cmp`, `rpm2cpio`, `cpio`, and the snapshot tools:

```bash
make release-build &&
  bash scripts/check-packages.sh "$(git describe --tags --exact-match)"
```

GoReleaser creates the release filenames and versions without signing or publishing. The script compares the executable, licenses and notices in each download against the local build outputs. Keep that `dist/` intact for publication, verification and APT promotion. Don’t run another build between these steps.

## Test a local APT repository

These targets are local tests of the [self-hosted fallback](apt-distribution.md#self-hosted-fallback-only). They do not prepare or upload a Cloudsmith release. For hosted distribution, follow the [Cloudsmith promotion procedure](#promote-a-debian-package-to-cloudsmith).

To rehearse signing key recovery without a package, Podman, or network access, run [`make apt-check-keys`](apt-key-ceremony.md#run-the-disposable-software-rehearsal). This test is separate from the repository and release tests below.

Use Linux `amd64`, Bash, GNU coreutils, and local rootless Podman. For `make apt-check`, also install GnuPG (`gpg` and `gpgconf`). Podman downloads the pinned Debian 13 image if it is missing. Each build installs `apt-utils` from Debian in a temporary container. Neither target installs packages on the host or publishes files.

Use a trusted local build or a [verified release download](../README.md#linux-release-download). `make apt-repo` and `make apt-check` do not verify the origin of the input package. By default, they look for exactly one `dist/fort-hamilton_*_amd64.deb`, such as the output of `make release-snapshot`.

```sh
make apt-repo
make apt-check
```

To use a different package, pass its path to either target. For example:

```sh
make apt-check APT_DEB=./fort-hamilton_0.7.0_amd64.deb
```

`make apt-repo` copies the package into `dist/apt/` and builds unsigned indexes for `trixie/main`. The metadata expires after seven days. Move an existing `dist/apt/` aside before running this target again. Do not publish the output or disable APT signature checks to install from it.

`make apt-check` works independently of `dist/apt/`. It builds a temporary repository and signs it with a disposable key. Only the public key goes into the Debian clients. Each client starts with an empty APT cache, no network, and only the local file repository configured.

The test installs `fort-hamilton` by name, compares `/usr/bin/fort` with the packaged executable, and runs it as an unprivileged user. It checks both signature formats. It also requires APT to reject a wrong key, altered signed metadata, expired metadata, a changed index, and a changed package. The test removes its temporary repository and key on exit.

## Rehearse an APT release

Use `make apt-promote-check` to rehearse promotion of an existing GitHub release. `make apt-check-release` runs the same check. Neither command builds a package, changes `dist/`, commits files, or publishes anything.

In addition to the [local APT test tools](#test-a-local-apt-repository), use `gpgv`, `awk`, `gzip`, `cmp`, Git and a current authenticated GitHub CLI. Keep the original `.deb` and `SHA256SUMS` in `dist/`. Don’t set `APT_DEB` or rebuild a historical release to supply these files.

Use the reviewed tag. The fallback’s `testing` channel is a local simulation, not a Cloudsmith destination:

```sh
git rev-parse --verify "refs/tags/$tag^{commit}"
make apt-promote-check VERSION="$tag" CHANNEL=testing
```

`CHANNEL` defaults to `testing`. Use `CHANNEL=stable` only for final releases. The test rejects release candidates for `stable` before any download. The GitHub prerelease flag must match the tag.

1. The test checks the immutable GitHub release and tag commit against the local tag. It downloads only the `.deb` and `SHA256SUMS`, compares the checksum files byte for byte and verifies both packages against the same SHA-256.
2. Review the printed channel, tag, commit, package, version, architecture, filename, and SHA-256 digest. The rehearsal prepares the same unsigned metadata as the [review step](#prepare-unsigned-testing-metadata), verifies that the publication verifier rejects it without signatures, and continues automatically with a disposable signing subkey. It does not request production approval.
3. The test simulates a [90-day release](apt-distribution.md#proposed-signing-policy) issued 60 days ago. It verifies the original signatures and renews only the dates and signatures. The indexes and package bytes stay unchanged.
4. The test removes the private keys and package pool. It verifies the [metadata handoff](apt-distribution.md#signed-metadata-in-git) and downloads the package again. The new download must match both the signed index and the original bytes.
5. The test requires rejection of a wrong signer or channel, mismatched signed files, expired metadata, an altered index, and a substituted package. The offline Debian client tests then run against the reconstructed repository.

To test delivery over local HTTP, run the [Pages rehearsal](#rehearse-pages-delivery).

### Investigate a failed rehearsal

If a release rehearsal fails during or after download, it prints the path to a private `fort-apt.*` directory. Treat the files as untrusted. Do not install or publish them. The directory can contain release downloads, `integrity.log`, and copies of the pool and Pages packages. The scripts remove the separate signing directory and test containers. A successful run removes the diagnostic directory too.

1. Save the terminal error and the diagnostic directory before temporary storage clears. Do not share credentials or raw terminal logs.
2. Read `integrity.log` in order. Compare the local build, GitHub download, builder, index, second download and client digests. Only compare package digests with other package digests.
3. For each client, compare the extracted executable digest with the installed executable digest. `cmp` reports the first byte that differs.
4. If the log contains cleanup hashes, compare them with the earlier values. A later match does not cancel a failure.
5. After the investigation, remove the diagnostic directory.

The deliberate substitution test changes the first byte of a separate package copy. The scripts do not save that copy as evidence. A `package SHA256 mismatch` from the public verifier during a normal comparison stops the rehearsal.

## Prepare unsigned testing metadata

This is a local review step for the self-hosted fallback, **not approval to sign or publish**. Cloudsmith generates its own indexes; skip this step for hosted packages. Use a trusted checkout and the [promotion tools](#rehearse-an-apt-release) under the normal development account, without a signing key. Review the immutable release and its source commit independently. Supply the full 40-character commit, not the annotated tag object ID. Do not automatically derive the expected value from the checkout.

With `reviewed_commit` set to that independent value:

```sh
make apt-prepare VERSION="$tag" CHANNEL=testing APT_COMMIT="$reviewed_commit"
```

The target rejects another channel, a missing or mismatched commit, `APT_DEB`, and an existing `dist/apt-review` path. It performs the same tag, immutable release and local build comparisons as the rehearsal. Rootless Podman builds the indexes. The [preparation script](../scripts/prepare-apt-metadata.sh) checks the 90-day metadata against the package and verified digest before exposing only these unsigned files under `dist/apt-review/dists/trixie/`:

- `Release`
- `main/binary-amd64/Packages`
- `main/binary-amd64/Packages.gz`

The target does not invoke GnuPG, create a `.sources` file, stage Pages, or deploy. A successful run removes the temporary downloads. For failures with an `integrity.log`, follow the [diagnostic procedure](#investigate-a-failed-rehearsal). Move the review directory aside before preparing again or running a release build that clears `dist/`.

**Stop for review.** Check the tag, commit, channel, suite, component, architecture, dates, package name, version, path, size and SHA-256 against the selected release. Review the two index hashes and record the printed `Release` SHA-256 outside the candidate tree. Changing even the dates requires new approval. The [metadata checks](../scripts/verify-apt-metadata.sh) do not authenticate a signature.

After the [key ceremony](apt-key-ceremony.md) and separate signing approval, compare the exact `Release` digest again in the isolated signing account. Use only the approved signing subkey for `InRelease` and `Release.gpg`. Never sign a rehearsal tree. Verify both signatures and the approved release package with [the public verifier](../scripts/verify-apt-promotion.sh) before [staging the public handoff](#stage-a-public-handoff-without-signing). Deployment needs its own approval.

## Publish the installation homepage

The [Publish homepage workflow](../.github/workflows/pages.yml) runs manually on `master` in `SppamLite/fort-hamilton`. It publishes the homepage, its assets, `install.sh` and `fort-hamilton.sources`. Pushes, tags, and release builds do not deploy the site. Cloudsmith serves and signs the APT repository. Treat changes to the installer as executable code delivered directly to users. No private signing keys or personal tokens are needed.

**Pages replaces the whole site.** Keep this workflow while Cloudsmith hosts the packages. If migrating the repository itself to Pages, replace this workflow; every subsequent deployment would need to include the repository.

1. Review [index.html](index.html) in a browser and inspect [install.sh](install.sh). Run `make apt-check-installer` with local rootless Podman. When featuring a new release, update its status, tag, asset links, filenames, sizes, and verification commands together. To inspect the exact files locally, run `mkdir -p dist && bash scripts/stage-homepage.sh dist/homepage --with-cloudsmith` from the repository root. The script requires a new output directory.
2. Under **Settings → Pages → Build and deployment**, choose **GitHub Actions** as the source. Do not select the `docs/` folder or generate another workflow.
3. Under **Settings → Environments**, create or edit `github-pages`. Restrict deployments to the `master` branch under **Selected branches and tags**. Add a required reviewer if you want a separate approval step.
4. Once the workflow is on `master`, open **Actions → Publish homepage → Run workflow**, select `master`, and run it. Approve the deployment if prompted.
5. Open `https://sppamlite.github.io/fort-hamilton/`. Check the copy button and manual steps. Download `install.sh` and `fort-hamilton.sources` without executing them and compare both byte for byte with the reviewed files in `docs/`. Test the published one-line command in a fresh Debian 13 terminal. Verify the installed version and executable hash, then repeat the command and confirm that it reuses the source.

## Rehearse Pages delivery

The local rehearsal uses the same [homepage staging script](../scripts/stage-homepage.sh), without the Cloudsmith bootstrap. It adds a disposable APT channel for testing only.

For the full delivery test, use `diff` and the [promotion tools and trusted tag](#rehearse-an-apt-release) above. Podman pulls the pinned BusyBox image if it is missing.

```sh
make apt-pages-check VERSION="$tag" CHANNEL=testing
```

This runs the promotion and offline APT checks plus an HTTP installation. The test stages the [public files](apt-distribution.md#local-pages-rehearsal) after removing the private key. A read-only BusyBox server and a fresh Debian 13 client share an isolated loopback network. The client has no mount of the repository. Neither container has external network access. The test publishes no host port.

For `testing`, the [deployment check](../scripts/check-apt-deployment.sh) also exercises the [inactive workflow's](apt-pages.yml) actual [assembly script](../scripts/assemble-apt-pages.sh) with a separate candidate checkout and disposable HTTPS bootstrap. It requires rejection of a still-valid previous `Release`, missing or wrong pins, a loopback bootstrap, a symlinked index directory, and an existing output. The successful assembly downloads the immutable package for the subsequent client tests. The HTTP test uses a different, loopback-only `.sources` file. Neither bootstrap is suitable for publication. See the [trust record and activation gates](apt-distribution.md#replacement-pages-workflow-design).

Before starting the server, the rehearsal checks that an incorrect `.sources` digest prevents staging and leaves no site at the output path. It edits a temporary copy of the homepage, stages a second site, and compares the complete `apt/` trees byte for byte. The client compares the served homepage, stylesheet, and screenshot with the original files by SHA-256. It rejects the `.sources` download with an incorrect SHA-256 digest. It then authenticates the download with the digest from outside the site. APT fetches the signed indexes and package over HTTP. The test compares the installed binary with the downloaded package, checks the version, and runs Fort without root.

The test removes the site and containers on exit. It does not change the host APT configuration, deploy to GitHub Pages, or test public DNS or HTTPS.

### Stage a public handoff without signing

Run [the staging script](../scripts/stage-apt-pages.sh) from a trusted checkout, using an existing parent directory and a new output path. It needs no GitHub token, network, or private key. Arguments four through ten follow [the promotion verifier](../scripts/verify-apt-promotion.sh). An optional eleventh argument selects a different checkout for the three homepage assets only; the scripts still come from the trusted working directory. Use the approved tag, commit, channel, public keyring, signing subkey fingerprint, and full `.sources` SHA-256 from outside the candidate handoff.

```bash
bash scripts/stage-apt-pages.sh "$out" "$sources" "$sources_sha256" \
  "$dist" "$keyring" "$signer" "$tag" "$commit" "$channel" "$deb"
```

`dist` is the signed `dists/trixie` directory. `deb` is the verified release package. The output is the project site root (`index.html` and `apt/` are siblings), not the parent of `fort-hamilton/`. Stage only one channel until multi-channel assembly is supported. Never deploy a partial replacement for a live site. See the [self-hosted fallback checklist](apt-distribution.md#self-hosted-fallback-only).

## Repository settings

Keep [release immutability](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/establish-provenance-and-integrity/prevent-release-changes) enabled under **Settings → General → Releases**. It locks the tag and assets at publication, not while drafting. Restrict `v*` tags to trusted maintainers. CI needs no publishing credentials.

## Prepare and publish

Start with a clean checkout of the approved commit on `master` and a passing **Build and check** run for that commit. If path filters skipped it, dispatch it manually first. Check `git status --short` and `git rev-parse HEAD`. Use the [tagged build tools](#test-a-tagged-build-without-publishing) and an authenticated GitHub CLI. Move anything you need out of `dist/` before the build. Stop on any failure.

In Bash, set `tag` to the approved `vX.Y.Z` or `vX.Y.Z-rc.N` and build once:

```bash
git tag -a "$tag" -m "Fort $tag"
make release-build
bash scripts/check-packages.sh "$tag"
sha256sum dist/fort_linux_amd64_v1/fort dist/fort-hamilton_*_amd64.deb
```

Record the executable and package hashes for the Debian client. Review [licenses and notices](#licenses-and-source). If the launcher changed, follow the [rootless Podman prerequisites](../examples/podman-secrets-smoke/#live-runtime-prerequisites) and run the driver against the tagged executable before pushing. Start with no `./fort` in this checkout; `make test-fort-up` would build a different binary.

```bash
(ln -sT dist/fort_linux_amd64_v1/fort ./fort || exit 1
 trap 'rm -f ./fort' EXIT
 python3 examples/podman-secrets-smoke/fort-up.py)
```

Push just the reviewed tag, then create a **draft** with the four files below:

```bash
flags=()
if [[ $tag == *-rc.* ]]; then flags+=(--prerelease); fi
git push origin "refs/tags/$tag" &&
  gh release create "$tag" --draft --verify-tag --generate-notes "${flags[@]}" \
    dist/fort-linux-amd64.tar.gz dist/fort-hamilton_*_amd64.deb \
    dist/fort-hamilton-*.x86_64.rpm dist/SHA256SUMS
```

Review the draft tag, target commit, prerelease flag, notes and exactly four assets on [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases). Compare their displayed digests with `sha256sum dist/fort-linux-amd64.tar.gz dist/*.deb dist/*.rpm dist/SHA256SUMS`. Only then publish in the GitHub UI. Confirm the release shows **Immutable** and [verify the downloads](#verify-the-downloads) before considering APT.

## Promote a Debian package to Cloudsmith

**Final tags only.** Release candidates stay on GitHub. The [existing Cloudsmith repository](apt-distribution.md#cloudsmith-repository) is the only APT destination. Promotion requires separate approval. The [first stable release](apt-distribution.md#first-stable-release) records the verified upgrade from the initial RC. Subsequent package-only changes need no Pages deployment.

1. From the original checkout, run `make promote-apt VERSION="$tag"` to [preview with the CLI](#upload-with-the-cloudsmith-cli), or `VERSION="$tag" bash scripts/check-apt-release.sh --verify-only` for dashboard uploads. Check the commit, filename and SHA-256 against the approved build. Both paths compare the local `.deb` and `SHA256SUMS` with the immutable GitHub release without executing the download.
2. In the authenticated Cloudsmith dashboard, confirm `sppamlitte/fort-hamilton` and the [**Public Keys** fingerprint](apt-distribution.md#cloudsmith-repository). Upload once, using either the [local CLI](#upload-with-the-cloudsmith-cli) or **Upload → Debian** in the dashboard. For the dashboard, select the original `dist/fort-hamilton_*_amd64.deb`, distribution `debian/trixie`, component `main`. Leave source and changes files empty and **Replace Packages w/ Same Version** unchecked. Wait for synchronization.
3. On clean Debian 13 `amd64`, follow the [install guide](debian-install.md#install-today) through `apt update`. Before the renamed file is live on Pages, use the verified `docs/fort-hamilton.sources` from the reviewed checkout instead. Check `apt policy fort-hamilton` for the expected Cloudsmith URL and final version. In an empty directory, run `apt-get download fort-hamilton` and `sha256sum ./*.deb`. Compare with the recorded package hash. To check all three copies together, transfer that file to the workstation and run `VERSION="$tag" bash scripts/check-apt-release.sh --verify-only "$cloudsmith_deb"` with its path.
4. Install with `sudo apt install --no-remove fort-hamilton`. Check `apt policy fort-hamilton`, `/usr/bin/fort --version` and `sha256sum /usr/bin/fort` against the approved version, tag and local executable hash. Repeat the candidate, download and installed-file checks on an upgrade from the previous version.

### Upload with the Cloudsmith CLI

Run the [promotion helper](../scripts/promote-apt-release.sh) manually from the original checkout. Use authenticated GitHub and Cloudsmith CLIs (Cloudsmith options checked with 1.32.3). If `cloudsmith` is not on `PATH`, export `CLOUDSMITH` with the full executable path. Keep credentials out of command arguments, Git and CI.

**Preview only:** replace `vX.Y.Z` with the approved final tag. Check the reported SHA-256, `whoami` account, package path and destination. The default runs `cloudsmith push deb --dry-run`, which may contact Cloudsmith but does not upload the package.

```sh
make promote-apt VERSION=vX.Y.Z
```

**Publish only after review:** repeat that exact tag as `CONFIRM` on the Make command line. An inherited `CONFIRM` does not authorize an upload. The helper repeats verification, then uploads only the original `dist/fort-hamilton_X.Y.Z_amd64.deb` to `sppamlitte/fort-hamilton/debian/trixie` with `--component main --no-republish`. It never builds a package. Publication is disabled in CI.

```sh
make promote-apt VERSION=vX.Y.Z CONFIRM=vX.Y.Z
```

Wait for synchronization, then continue with the Debian client checks in step 3 above. If Cloudsmith reports a duplicate or synchronization fails, inspect the existing upload before retrying. Never switch to `--republish`.

## What CI checks

[Build and check](../.github/workflows/build-release.yml) runs tests, lint, module verification, a stub launch and unsigned snapshot package comparisons on relevant pull requests, pushes to `master` and manual runs. Tag pushes don’t trigger it. It has read-only repository access and never signs, attests, uploads release assets or promotes packages.

[Check Pages and APT](../.github/workflows/check-distribution.yml) tests release comparisons offline and stages the homepage, checking the installer syntax and the bootstrap pins in the script, guide and homepage. `make apt-check-installer` uses the pinned Debian 13 image (Docker in CI, Podman locally) with networking disabled after the image pull. It exercises the piped installer with a local fixture repository, real APT and simulated `sudo`. This checks installation, reruns, upgrades and refusal cases, not the live Pages endpoint or Cloudsmith signatures. It neither deploys nor runs the full [APT rehearsal](#rehearse-an-apt-release). Publishing the homepage remains [manual](#publish-the-installation-homepage).

## Verify the downloads

| File | Contents |
| --- | --- |
| `fort-linux-amd64.tar.gz` | Static Linux `amd64` executable. `fort --version` shows the tag. |
| `fort-hamilton_*_amd64.deb` | Debian package for `amd64` |
| `fort-hamilton-*.x86_64.rpm` | RPM package for `x86_64` |
| `SHA256SUMS` | SHA-256 digests of all three downloads |

For one file, follow the [Linux release download instructions](../README.md#linux-release-download). For a published release, download into a fresh directory and compare with the **local** checksum file before checking all three downloads:

```bash
downloads=$(mktemp -d) &&
  gh release download "$tag" --dir "$downloads" &&
  cmp dist/SHA256SUMS "$downloads/SHA256SUMS" &&
  (cd "$downloads" && sha256sum --strict -c SHA256SUMS)
```

Expect three `OK` results. Never run downloaded binaries on the upload machine. Checksums verify bytes against the release, not who built them. Historical releases may also contain a Cosign bundle and `provenance.json`; leave those assets untouched. New releases do not produce them.

## If publishing fails

Stop promotion. Inspect any incomplete draft before retrying with the same tested files. If the published release is mutable or a digest differs, investigate before proceeding. Never replace published assets. To correct a bad release, fix the cause and publish a new tag.
