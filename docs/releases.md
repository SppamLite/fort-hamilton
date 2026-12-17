# Releasing Fort

The routine path is to [publish a GitHub Release](#prepare-and-publish), [promote its original Debian package to Cloudsmith](#promote-a-debian-package-to-cloudsmith), and [update the homepage](#publish-the-installation-homepage) as needed. The local APT signing and Pages delivery rehearsals are only for the self-hosted fallback.

The [GitHub Actions workflow](../.github/workflows/build-release.yml) publishes a release when you push a version tag. A tag such as `v0.1.0-rc.1` marks a version for testing before general release. If you run the workflow manually, it does not publish a release.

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

Retain the license and notices when redistributing Fort. The native encryption build has no MPL dependencies and needs no separate source archive. For older releases, retain any required source bundle with the matching artifacts. Releases through `v0.4.0-rc.2` lack the required bundle and must not be promoted.

Before tagging, run `make release-snapshot` and `bash scripts/check-packages.sh`. Review `dist/licenses/THIRD-PARTY-NOTICES.txt` against dependency changes. Check for embedded code, nonstandard license names, additional source obligations and changes to the package license expression. File discovery is not a substitute for this review.

## Test a tagged build without publishing

Use a clean checkout of the exact version tag with the full Git history. Move any files you need out of `dist/` first. Run these commands on Linux `amd64` with Bash, `ar`, `cmp`, `rpm2cpio`, `cpio`, and the snapshot tools:

```bash
make release-build &&
  bash scripts/check-packages.sh "$(git describe --tags --exact-match)"
```

GoReleaser creates the release filenames and versions without signing or publishing. The script compares the executable, licenses and notices in each download against the local build outputs. Do not upload these local files.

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
make apt-check APT_DEB=./fort-hamilton_0.4.0.rc.2_amd64.deb
```

`make apt-repo` copies the package into `dist/apt/` and builds unsigned indexes for `trixie/main`. The metadata expires after seven days. Move an existing `dist/apt/` aside before running this target again. Do not publish the output or disable APT signature checks to install from it.

`make apt-check` works independently of `dist/apt/`. It builds a temporary repository and signs it with a disposable key. Only the public key goes into the Debian clients. Each client starts with an empty APT cache, no network, and only the local file repository configured.

The test installs `fort-hamilton` by name, compares `/usr/bin/fort` with the packaged executable, and runs it as an unprivileged user. It checks both signature formats. It also requires APT to reject a wrong key, altered signed metadata, expired metadata, a changed index, and a changed package. The test removes its temporary repository and key on exit.

## Rehearse an APT release

Use `make apt-promote-check` to rehearse promotion of an existing GitHub release. `make apt-check-release` runs the same check. Neither command builds a package, changes `dist/`, commits files, or publishes anything.

In addition to the [local APT test tools](#test-a-local-apt-repository), use `gpgv`, `awk`, `gzip`, `cmp`, Git, a current authenticated GitHub CLI, and Cosign 3. If `cosign` is not on `PATH`, set `COSIGN` to the executable path.

Choose a trusted local tag and confirm its commit before running the test. Use `vX.Y.Z` or `vX.Y.Z-rc.N`. Do not set `APT_DEB`.

```sh
git rev-parse --verify 'refs/tags/v0.4.0-rc.3^{commit}'
make apt-promote-check VERSION=v0.4.0-rc.3 CHANNEL=testing
```

`CHANNEL` defaults to `testing`. Use `CHANNEL=stable` only for final releases. The test rejects release candidates for `stable` before any download. The GitHub prerelease flag must match the tag.

1. The test downloads the `.deb` and proofs from the immutable release. It checks the release attestation, Cosign signature on `SHA256SUMS`, package checksum, and build provenance. The provenance must match the release workflow, tag, and local commit.
2. Review the printed channel, tag, commit, package, version, architecture, filename, and SHA-256 digest. The rehearsal prepares the same unsigned metadata as the [review step](#prepare-unsigned-testing-metadata), verifies that the publication verifier rejects it without signatures, and continues automatically with a disposable signing subkey. It does not request production approval.
3. The test simulates a [90-day release](apt-distribution.md#proposed-signing-policy) issued 60 days ago. It verifies the original signatures and renews only the dates and signatures. The indexes and package bytes stay unchanged.
4. The test removes the private keys and package pool. It verifies the [metadata handoff](apt-distribution.md#signed-metadata-in-git) and downloads the package again. The new download must match both the signed index and the original bytes.
5. The test requires rejection of a wrong signer or channel, mismatched signed files, expired metadata, an altered index, and a substituted package. The offline Debian client tests then run against the reconstructed repository.

To test delivery over local HTTP, run the [Pages rehearsal](#rehearse-pages-delivery).

### Investigate a failed rehearsal

If a release rehearsal fails during or after download, it prints the path to a private `fort-apt.*` directory. Treat the files as untrusted. Do not install or publish them. The directory can contain release downloads, `integrity.log`, and copies of the pool and Pages packages. The scripts remove the separate signing directory and test containers. A successful run removes the diagnostic directory too.

1. Save the terminal error and the diagnostic directory before temporary storage clears. Do not share credentials or raw terminal logs.
2. Read `integrity.log` in order. Compare the download, signed checksum, builder, index, second download, and client digests. Only compare package digests with other package digests.
3. For each client, compare the extracted executable digest with the installed executable digest. `cmp` reports the first byte that differs.
4. If the log contains cleanup hashes, compare them with the earlier values. A later match does not cancel a failure.
5. After the investigation, remove the diagnostic directory.

The deliberate substitution test changes the first byte of a separate package copy. The scripts do not save that copy as evidence. A `package SHA256 mismatch` from the public verifier during a normal comparison stops the rehearsal.

## Prepare unsigned testing metadata

This is a local review step for the self-hosted fallback, **not approval to sign or publish**. Cloudsmith generates its own indexes; skip this step for hosted packages. Use a trusted checkout and the [promotion tools](#rehearse-an-apt-release) under the normal development account, without a signing key. Review the immutable release and its source commit independently. Supply the full 40-character commit, not the annotated tag object ID. Do not automatically derive the expected value from the checkout.

For example, after reviewing `v0.4.0-rc.3`:

```sh
make apt-prepare VERSION=v0.4.0-rc.3 CHANNEL=testing APT_COMMIT=873841fa549ea7b5ac07f148a0aebf90b0ccaace
```

The target rejects another channel, a missing or mismatched commit, `APT_DEB`, and an existing `dist/apt-review` path. It checks the immutable release, release attestation, Cosign signature, exact checksum and build provenance as in the rehearsal. Rootless Podman builds the indexes. The [preparation script](../scripts/prepare-apt-metadata.sh) checks the 90-day metadata against the package and verified digest before exposing only these unsigned files under `dist/apt-review/dists/trixie/`:

- `Release`
- `main/binary-amd64/Packages`
- `main/binary-amd64/Packages.gz`

The target does not invoke GnuPG, create a `.sources` file, stage Pages, or deploy. A successful run removes the temporary downloads. For failures with an `integrity.log`, follow the [diagnostic procedure](#investigate-a-failed-rehearsal). Move the review directory aside before preparing again or running a release build that clears `dist/`.

**Stop for review.** Check the tag, commit, channel, suite, component, architecture, dates, package name, version, path, size and SHA-256 against the selected release. Review the two index hashes and record the printed `Release` SHA-256 outside the candidate tree. Changing even the dates requires new approval. The [metadata checks](../scripts/verify-apt-metadata.sh) do not authenticate a signature.

After the [key ceremony](apt-key-ceremony.md) and separate signing approval, compare the exact `Release` digest again in the isolated signing account. Use only the approved signing subkey for `InRelease` and `Release.gpg`. Never sign a rehearsal tree. Verify both signatures and the approved release package with [the public verifier](../scripts/verify-apt-promotion.sh) before [staging the public handoff](#stage-a-public-handoff-without-signing). Deployment needs its own approval.

## Publish the installation homepage

The [Publish homepage workflow](../.github/workflows/pages.yml) runs manually on `master` in `SppamLite/fort-hamilton`. It publishes the homepage, its assets, and `fort-hamilton-testing.sources`. Pushes, tags, and release builds do not deploy the site. Cloudsmith serves and signs the APT repository; the Pages file only configures it. No private signing keys or personal tokens are needed.

**Pages replaces the whole site.** Keep this workflow while Cloudsmith hosts the packages. If migrating the repository itself to Pages, replace this workflow; every subsequent deployment would need to include the repository.

1. Review [index.html](index.html) in a browser. When featuring a new release, update its status, tag, asset links, filenames, sizes, and verification commands together. To inspect the exact files locally, run `mkdir -p dist && bash scripts/stage-homepage.sh dist/homepage --with-cloudsmith` from the repository root. The script requires a new output directory.
2. Under **Settings → Pages → Build and deployment**, choose **GitHub Actions** as the source. Do not select the `docs/` folder or generate another workflow.
3. Under **Settings → Environments**, create or edit `github-pages`. Restrict deployments to the `master` branch under **Selected branches and tags**. Add a required reviewer if you want a separate approval step.
4. Once the workflow is on `master`, open **Actions → Publish homepage → Run workflow**, select `master`, and run it. Approve the deployment if prompted.
5. Open the deployment URL. Check the homepage links and verify the live `fort-hamilton-testing.sources` using the [Debian install instructions](../README.md#debian-13-via-apt). With the default domain, the project URL is `https://sppamlite.github.io/fort-hamilton/`.

## Rehearse Pages delivery

The local rehearsal uses the same [homepage staging script](../scripts/stage-homepage.sh), without the Cloudsmith bootstrap. It adds a disposable APT channel for testing only.

For the full delivery test, use `diff` and the [promotion tools and trusted tag](#rehearse-an-apt-release) above. Podman pulls the pinned BusyBox image if it is missing.

```sh
make apt-pages-check VERSION=v0.4.0-rc.3 CHANNEL=testing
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

A repository administrator must [enable release immutability](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/establish-provenance-and-integrity/prevent-release-changes) under **Settings → General → Releases**. This setting locks the tag and assets of future releases only. The workflow checks the result **after publication**. It cannot enable the setting or undo publication.

Restrict creation, updates, and deletion of `v*` tags to trusted maintainers. Review changes to the release workflow before tagging. GitHub grants the signing job a short-lived identity for the tagged workflow. Cosign records the signing event in the public Sigstore transparency log. No private signing key goes into repository secrets.

## Prepare and publish

1. Merge the workflow and release changes into `master`.
2. Make sure **Build and release** passes on the commit you plan to release. If path filters skipped it, run the workflow manually on that revision before tagging.
3. Review [licenses and source](#licenses-and-source) for all release artifacts. [Cloudsmith promotion](#promote-a-debian-package-to-cloudsmith) requires separate approval and is not part of the tag workflow.
4. Run the [Podman launch smoke test](../examples/podman-secrets-smoke/) on a Linux `amd64` host that runs Podman without root. CI does not run this test.
5. Obtain explicit approval for the tag and full tested commit. From the repository root, create an annotated tag on that commit. Push only that tag. For example:

   ```sh
   git tag -a v0.1.0-rc.1 -m 'Fort v0.1.0-rc.1'
   git push origin refs/tags/v0.1.0-rc.1
   ```

6. On [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases), make sure that the release shows `Immutable` and all six files listed below.
7. Follow the [Linux release download instructions](../README.md#linux-release-download) to test the published files.

## Promote a Debian package to Cloudsmith

This manual step publishes to the [public testing channel](apt-distribution.md#cloudsmith-testing-repository). It does not require a Pages deployment or a local signing key. See the [first verified publication](apt-distribution.md#first-testing-publication) for an example.

1. Confirm the immutable release tag resolves to the approved source commit. Download the original `amd64` `.deb`, `SHA256SUMS`, `SHA256SUMS.sigstore.json` and `provenance.json` into an empty directory. Never promote a snapshot, a rebuilt package or a release missing [licenses, notices or required source](#licenses-and-source).
2. Verify the [signed checksum](#verify-the-signed-checksum) and run `gh release verify-asset` for the package. Verify `provenance.json` with `gh attestation verify --bundle` against the GitHub-hosted release workflow, exact tag and approved source commit. Inspect the package name, version, architecture and contents. Stop on any mismatch.
3. **Obtain separate upload approval** for the filename, version, architecture, SHA-256 and destination. In the authenticated [Cloudsmith repository](https://cloudsmith.io/~sppamlitte/repos/fort-hamilton/), compare **Public Keys** with the [recorded fingerprint](apt-distribution.md#cloudsmith-testing-repository).
4. Choose **Upload → Debian**. Select only the verified `.deb`, distribution `debian/trixie`, component `main`. Leave the optional source and changes files empty and **Replace Packages w/ Same Version** unchecked. Wait for synchronization.
5. Follow the [README installation steps](../README.md#debian-13-via-apt) on clean Debian 13 `amd64` over HTTPS without credentials or `fort-validator`. A successful `apt update` validates the signed indexes with the pinned key. Check `apt policy fort-hamilton`, then use `apt-get download fort-hamilton` and compare the downloaded `.deb` with the approved SHA-256 before installing. Check `/usr/bin/fort --version` after installation.
6. When a previous package exists, test the upgrade on a separate Debian client that already has it installed. Check the candidate, installed version, and a representative launch. For the first native-encryption release, warn testing users before upload and test the [secrets migration](../README.md#upgrading-to-native-encryption) separately; upgrading the binary does not convert their files.

## What the workflow builds and publishes

On pull requests and pushes to `master`, [Build and release](../.github/workflows/build-release.yml) runs the Go checks and compares all three unsigned snapshot packages without uploading them. It skips changes confined to the root README and design documents, `.impeccable/`, `docs/`, and the Pages and APT scripts and workflows. Changes to the Makefile, build workflow, or application still run the full checks, even alongside documentation edits.

[Check Pages and APT](../.github/workflows/check-distribution.yml) checks Bash syntax and stages the homepage when distribution scripts, homepage assets, or Pages workflows change. It neither deploys nor runs the full [APT rehearsal](#rehearse-an-apt-release). Publishing the homepage remains [manual](#publish-the-installation-homepage).

To download an unsigned snapshot, run **Actions → Build and release → Run workflow**. The `fort-linux-amd64` artifact is available for three days. A manual run never signs or publishes, even when you select a tag.

Only pushes to `master` save the compiled linter. Pull requests can reuse an exact match. Tag pushes bypass path filters and install the pinned linter afresh. Only version tag pushes to `SppamLite/fort-hamilton` can sign and publish. The release artifacts use the repository's default retention. The signing job waits for the tests and package comparisons, then calculates the checksums from the files it receives. It verifies the Cosign signature and the build record for each download before publication.

| File | Contents |
| --- | --- |
| `fort-linux-amd64.tar.gz` | Static Linux `amd64` executable. `fort --version` shows the tag. |
| `fort-hamilton_*_amd64.deb` | Debian package for `amd64` |
| `fort-hamilton-*.x86_64.rpm` | RPM package for `x86_64` |
| `SHA256SUMS` | SHA-256 digests of all three downloads |
| `SHA256SUMS.sigstore.json` | Cosign signature and certificate for `SHA256SUMS` |
| `provenance.json` | GitHub build attestation, a signed record that links all three downloads to their workflow and source commit |

The GitHub CLI uploads all six assets to a draft before it publishes the release. GitHub creates a separate release attestation for immutable releases. The workflow verifies all three downloads against that record.

The signature covers the checksum file, not the package manager metadata in a repository. Neither package contains a native package signature. Verify the download before you install it.

## Verify the signed checksum

Use [Cosign 3](https://docs.sigstore.dev/cosign/system_config/installation/) to verify one download without a GitHub login. Download the archive or one package into an empty directory. Get `SHA256SUMS` and `SHA256SUMS.sigstore.json` from the same release. In Bash, enter the tag and the exact filename:

```bash
unset verified
read -r -p 'Fort release tag (including v): ' tag
read -r -p 'Downloaded filename: ' file
workflow=https://github.com/SppamLite/fort-hamilton/.github/workflows/build-release.yml
[[ $tag == v[0-9]* && -f ./$file ]] &&
  cosign verify-blob --bundle SHA256SUMS.sigstore.json \
    --certificate-identity "$workflow@refs/tags/$tag" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    SHA256SUMS &&
  awk -v file="$file" '$2 == file' SHA256SUMS | sha256sum --strict -c - &&
  verified=$file
```

Expect `Verified OK` and your exact filename followed by `: OK`. If either step fails, stop. Otherwise, follow the [installation instructions](../README.md#install-the-verified-file) in the same Bash session.

## If publishing fails

If the workflow fails, first find out whether GitHub published the release. Inspect any incomplete draft before retrying. If the last step fails after publication, investigate the repository setting and run `gh release verify-asset` again. Do not replace published assets. To correct a bad release, fix the cause and publish a new tag.
