# Releasing Fort

Build once on Linux `amd64`. Publish the files you tested, not a rebuild or a CI snapshot. Keep the original `dist/` directory intact until you finish the release and any APT promotion.

1. [Create and publish a GitHub draft](#prepare-and-publish) for a final tag or a release candidate.
2. [Compare the downloads](#verify-the-downloads) with the local build. For a release candidate, stop here.
3. For a final tag, get separate approval to [upload the same `.deb` to Cloudsmith](#promote-a-debian-package-to-cloudsmith).

[Publish the homepage](#publish-the-installation-homepage) only when the site, installer or APT source file changes. For a build without publication, use a [snapshot](#build-a-local-snapshot) or an [existing tag](#test-a-tagged-build-without-publishing). The [self-hosted APT rehearsals](#self-hosted-apt-rehearsals) are not part of a Cloudsmith release.

## Repository settings

Keep [release immutability](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/establish-provenance-and-integrity/prevent-release-changes) enabled under Settings → General → Releases. GitHub locks the tag and assets at publication, not while you edit the draft. Restrict `v*` tags to trusted maintainers. Do not give CI publishing credentials.

## Build tools

For all builds, use Linux `amd64` with the [source build tools](../README.md#build-from-source), Python 3.9 or newer (standard library only), `curl`, `tar`, `gzip`, `sha256sum` and `file`. For tagged builds, also use Bash, `ar`, `cmp`, `rpm2cpio` and `cpio`. For publication, authenticate the GitHub CLI.

## Prepare and publish

Do not push a test tag. Older revisions can still run the former publishing workflow. Make sure that the approved commit on `master` contains the [read-only build workflow](../.github/workflows/build-release.yml) and that Build and check passed for that commit. If the path filters skipped it, start it manually first.

Use the [build tools](#build-tools) in a clean checkout with the full Git history. Make sure that `git status --short` prints nothing and `git rev-parse HEAD` prints the approved commit. Move any files you need out of `dist/` before the build. Both release targets clear that directory.

Stop on any failure. In Bash, set `tag` to the approved `vX.Y.Z` or `vX.Y.Z-rc.N`. Create the local tag and build once:

```bash
git tag -a "$tag" -m "Fort $tag"
make release-build
bash scripts/check-packages.sh "$tag"
sha256sum dist/fort_linux_amd64_v1/fort dist/fort-hamilton_*_amd64.deb
```

Record the executable and package hashes separately for the Debian client tests. Review the [licenses and notices](#licenses-and-source) from this build.

If the launcher changed, follow the [rootless Podman prerequisites](../examples/podman-secrets-smoke/#prepare-for-either-live-test) before you push. Start with no `./fort` in this checkout. Do not use `make test-fort-up` here. It builds a different binary. Run the driver against the tagged executable instead:

```bash
(ln -sT dist/fort_linux_amd64_v1/fort ./fort || exit 1
 trap 'rm -f ./fort' EXIT
 python3 examples/podman-secrets-smoke/fort-up.py)
```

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

Choose either the [CLI](#upload-with-the-cloudsmith-cli) or the [dashboard](#upload-with-the-dashboard-instead), not both. Both use [the release comparison script](../scripts/check-apt-release.sh). It requires matching local and GitHub tag commits, an immutable published release, the correct prerelease flag and exactly one expected `.deb`.

The script downloads only the `.deb` and `SHA256SUMS`. The checksum files must match byte for byte, and both packages must match the same SHA-256. Before you upload, compare the reported commit, filename and digest with the approved build.

### Upload with the Cloudsmith CLI

Run the [promotion helper](../scripts/promote-apt-release.sh) locally with an authenticated Cloudsmith CLI. We tested the CLI options with 1.32.3. If `cloudsmith` is not on `PATH`, export `CLOUDSMITH` with the full executable path. Keep credentials out of command arguments, Git and CI.

For a preview, run `make promote-apt VERSION="$tag"` or replace `vX.Y.Z` below with the approved final tag. The helper runs `cloudsmith push deb --dry-run`. It may contact Cloudsmith but does not upload the package.

```sh
make promote-apt VERSION=vX.Y.Z
```

Review the `whoami` account, package path, SHA-256 and destination. Only after approval, supply the same tag as `CONFIRM` on the Make command line. An inherited `CONFIRM` does not authorize an upload. The helper refuses publication in CI.

With confirmation, the helper repeats the comparison and uploads only `dist/fort-hamilton_X.Y.Z_amd64.deb` to `sppamlitte/fort-hamilton/debian/trixie` with `--component main --no-republish`. It never builds a package.

```sh
make promote-apt VERSION=vX.Y.Z CONFIRM=vX.Y.Z
```

Continue with the [Debian client tests](#test-the-cloudsmith-package).

### Upload with the dashboard instead

Before you upload, run `VERSION="$tag" bash scripts/check-apt-release.sh --verify-only` in the original checkout. If the comparison passes and the upload has approval, choose Upload → Debian in the authenticated dashboard. Select the original `dist/fort-hamilton_*_amd64.deb`, distribution `debian/trixie` and component `main`. Leave the source and changes files empty. Leave Replace Packages w/ Same Version unchecked.

### Test the Cloudsmith package

Wait for synchronization. If Cloudsmith reports a duplicate or synchronization fails, inspect the existing upload before you retry. Never switch to `--republish`.

Test the [manual installation](debian-install.md#manual-installation) and the [automatic installation](debian-install.md#automatic-installation) on separate clean Debian 13 `amd64` clients. Do not add a second source on an existing client. If Pages does not yet serve the renamed file, use the verified `docs/fort-hamilton.sources` from the reviewed checkout for the manual test. Wait for the [homepage deployment](#publish-the-installation-homepage) before you test the public installer.

For the manual installation and upgrade:

1. If the client has no Fort source, add it as the guide describes.
2. Run `sudo apt update --error-on=any`.
3. Run `apt policy fort-hamilton`. Make sure that the candidate is the expected final version from the Cloudsmith URL under `trixie/main`. If it is missing, comes from elsewhere or contains `~rc`, stop.
4. In an empty directory, run `apt-get download fort-hamilton`.
5. Compare `sha256sum ./*.deb` with the recorded package hash.
6. To compare all three package copies together, transfer the file to the workstation. Set `cloudsmith_deb` to its path. Run `VERSION="$tag" bash scripts/check-apt-release.sh --verify-only "$cloudsmith_deb"`.
7. On the Debian client, run `sudo apt install --no-remove fort-hamilton`.

On the other clean client, run the automatic installer from the guide. After each installation and upgrade from the previous version, compare `apt policy fort-hamilton`, `/usr/bin/fort --version` and `sha256sum /usr/bin/fort` with the approved package version, tag and local executable hash. See the [first stable upgrade record](apt-distribution.md#first-stable-release).

## Publish the installation homepage

The [Publish homepage workflow](../.github/workflows/pages.yml) runs only on manual request on `master` in `SppamLite/fort-hamilton`. It publishes the homepage, stylesheet, screenshot, `install.sh` and `fort-hamilton.sources`. Pushes, tags and release builds do not deploy the site. The workflow needs no private signing keys or personal tokens.

Use this workflow only while Cloudsmith hosts the repository. Pages replaces the entire site. If the repository moves to Pages, [replace this workflow](apt-distribution.md#activation-and-approval-gates) so that every deployment includes the repository.

Before deployment:

1. Review [index.html](index.html) in a browser. If the page features a new release, update its status, tag, asset links, filenames, sizes and verification commands together.
2. Inspect [install.sh](install.sh) as executable code that users run directly from Pages.
3. Run `make apt-check-installer` with local rootless Podman.
4. To inspect the exact files locally, run `mkdir -p dist && bash scripts/stage-homepage.sh dist/homepage --with-cloudsmith` from the repository root. The output directory `dist/homepage` must not exist.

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
make release-snapshot
```

On the first run, Make downloads GoReleaser OSS from GitHub. It compares the archive with the SHA-256 in the [Makefile](../Makefile) before it extracts the tool into `.tools/`. Both release targets use the same Go toolchain as `make build`, with `CGO_ENABLED=0`, `-mod=readonly` and `GOWORK=off`. Before packaging, [the build script](../scripts/check-snapshot.sh) tests the executable format, static linking, `--help` and the exact `--version` output.

Look in `dist/` for a portable `.tar.gz` archive, a Debian `.deb` package, an RPM package and `SHA256SUMS`. The snapshot version includes `snapshot` and the short Git commit ID. Make compares all three files with their checksums. Do not distribute these unsigned snapshots.

Both native packages install `/usr/bin/fort`. On Debian, `fort-validator` owns the same path, so the Debian package declares a conflict. Do not remove `fort-validator` to test Fort. Use the portable archive instead.

## Test a tagged build without publishing

Use the [tagged build tools](#build-tools). Start from a clean checkout of the exact version tag with the full Git history. Move any files you need out of `dist/` first.

```bash
make release-build &&
  bash scripts/check-packages.sh "$(git describe --tags --exact-match)"
```

GoReleaser creates the release filenames and versions without signing or publishing. [The package test](../scripts/check-packages.sh) compares the executable, licenses and notices in each download with the local build outputs. If you use this build for a release, keep `dist/` intact. Do not rebuild or tag it again.

## Licenses and source

Before publication, compare `dist/licenses/THIRD-PARTY-NOTICES.txt` from the tagged build with the dependency changes. Look for embedded code, nonstandard license names, additional source obligations and changes to the package license expression. Automated file discovery cannot replace this review.

[GoReleaser](../.goreleaser.yaml) runs the [notice collector](../scripts/release-notices.py) after it builds the Linux executable. The collector uses `go list -deps` for the release target and compares module versions with those in the executable.

It gathers licenses, notices and attributions from the Go toolchain, modules and nested package directories. It also collects inline MIT, BSD and SunPro grants in `//` comments in selected Go, assembly and header files. It lists identical notices once with all their origins. Missing module licenses, replaced dependencies and detected MPL terms stop the build for review.

| Download | Fort MIT license and third-party notices |
|---|---|
| Portable archive | `LICENSE` and `THIRD-PARTY-NOTICES.txt` at the top level |
| Debian | `/usr/share/doc/fort-hamilton/copyright` combines both |
| RPM | `LICENSE` and `THIRD-PARTY-NOTICES.txt` under `/usr/share/licenses/fort-hamilton/` |

When you redistribute Fort, retain the license and notices. The current release has no MPL dependencies and does not require a separate source archive.

## What CI checks

[Build and check](../.github/workflows/build-release.yml) runs on relevant pull requests, pushes to `master` and manual requests. It runs tests, lint, module verification, a launch with a stub runtime and comparisons of unsigned snapshot packages. Tag pushes do not trigger it. It has read-only repository access and never signs, attests, uploads release assets or promotes packages.

[Check Pages and APT](../.github/workflows/check-distribution.yml) runs on relevant pull requests and pushes to `master`. It tests release comparisons and the Cloudsmith helper offline. It stages the homepage, tests shell syntax and compares the `.sources` digest with the pins in the installer, guide and homepage.

`make apt-check-installer` uses the pinned Debian 13 image with Docker in CI and Podman locally. After the image pull, the container runs without a network. It tests the piped installer with a local test repository, real APT and simulated `sudo`. It covers installation, reruns, upgrades and refusal cases, not live Pages, Cloudsmith signatures or the full APT rehearsal. [Homepage deployment](#publish-the-installation-homepage) stays manual.

## Self-hosted APT rehearsals

The rest of this guide applies only to the [inactive alternative to Cloudsmith](apt-distribution.md#self-hosted-fallback-only). Never publish rehearsal output or use a rehearsal key for a release. To test key recovery without a package, Podman or network access, run the separate [disposable key rehearsal](apt-key-ceremony.md#run-the-disposable-software-rehearsal) with `make apt-check-keys`.

### Test a local APT repository

Use Linux `amd64`, Bash, GNU coreutils, `cmp` and local rootless Podman. For `make apt-check`, also install GnuPG (`gpg` and `gpgconf`) and `awk`. Podman downloads the pinned Debian 13 image if it is missing. Each build installs `apt-utils` from Debian in a temporary container. Neither target installs packages on the host or publishes files.

Use a trusted local build or a [verified release download](../README.md#linux-release-download). Neither target authenticates the input package. By default, each expects exactly one `dist/fort-hamilton_*_amd64.deb`, such as the output of `make release-snapshot`.

If `dist/apt/` exists, move it aside before `make apt-repo`. The two targets run independently:

```sh
make apt-repo
make apt-check
```

To use a different package, pass its path to either target. For example, to test the `0.7.0` package in the current directory, run:

```sh
make apt-check APT_DEB=./fort-hamilton_0.7.0_amd64.deb
```

`make apt-repo` copies the package into `dist/apt/` and builds unsigned indexes for `trixie/main`. The metadata expires after seven days. Do not publish the output or disable APT signature checks to install from it.

`make apt-check` builds a temporary repository and signs it with a disposable key. Only the public key goes into the Debian clients. Each client starts with an empty APT cache, no network and only the local file repository configured.

The test installs `fort-hamilton` by name, compares `/usr/bin/fort` with the packaged executable and runs it as an unprivileged user. It tests both signature formats. APT must reject a wrong key, altered signed metadata, expired metadata, a changed index and a changed package. The test removes the temporary repository and key on exit.

### Rehearse an APT release

Use `make apt-promote-check` or its alias `make apt-check-release` for an existing GitHub release. Neither command builds a package, changes `dist/`, commits files or publishes anything.

Use the [local APT tools](#test-a-local-apt-repository) plus `gpgv`, `awk`, `gzip`, `cmp`, Git and a current authenticated GitHub CLI. Keep the original `.deb` and `SHA256SUMS` in `dist/`. Do not set `APT_DEB` or rebuild a historical release to supply these files.

Set `tag` to the reviewed tag. Compare the first command's output with the reviewed commit before you run the second:

```sh
git rev-parse --verify "refs/tags/$tag^{commit}"
make apt-promote-check VERSION="$tag" CHANNEL=testing
```

`CHANNEL` defaults to `testing` for this simulation. It is not a Cloudsmith destination. Use `CHANNEL=stable` only for final releases. The test rejects release candidates for `stable` before any download.

Review the printed channel, tag, commit, package, version, architecture, filename and SHA-256. The rehearsal runs without production approval:

1. It compares the immutable GitHub release, prerelease flag, tag commit, `.deb` and `SHA256SUMS` with the local tag and build.
2. It [prepares unsigned metadata](#prepare-unsigned-testing-metadata). The public verifier must reject it without signatures. The rehearsal then signs with a disposable subkey.
3. It simulates a [90-day release](apt-distribution.md#proposed-signing-policy) from 60 days ago. It tests the original signatures and renews only the dates and signatures. The indexes and package bytes stay unchanged.
4. It removes the private keys and package pool. It authenticates the [signed metadata](apt-distribution.md#signed-metadata-in-git) and downloads the package again. The new download must match both the signed index and the original bytes.
5. It requires rejection of a wrong signer or channel, mismatched signed files, expired metadata, an altered index and a substituted package. The offline Debian clients then test the reconstructed repository.

#### Investigate a failed rehearsal

If the script prints a private `fort-apt.*` directory, treat its files as untrusted. Do not install or publish them. A failure during or after download can leave `integrity.log`, release downloads and copies of the pool and Pages packages there. The scripts remove the separate signing directory and test containers. A successful run also removes the diagnostic directory.

1. Save the terminal error and the diagnostic directory before temporary storage clears. Do not share credentials or raw terminal logs.
2. Read `integrity.log` in order. Compare the package digests from the local build, GitHub download, builder, index, second download and clients. Do not compare a package digest with an executable digest.
3. For each client, compare the extracted executable digest with the installed executable digest. `cmp` reports the first byte that differs.
4. If the log contains cleanup hashes, compare them with the earlier values. A later match does not cancel a failure.
5. After the investigation, remove the diagnostic directory.

The deliberate substitution test changes the first byte of a separate package copy. The scripts do not save that copy as evidence. During a normal comparison, `package SHA256 mismatch` from the public verifier stops the rehearsal.

### Rehearse Pages delivery

Use `diff` and the [promotion tools and reviewed tag](#rehearse-an-apt-release). Podman pulls the pinned BusyBox image if it is missing. This test adds an HTTP installation to the promotion and offline APT tests:

```sh
make apt-pages-check VERSION="$tag" CHANNEL=testing
```

After it removes the private key, the test stages the [public files](apt-distribution.md#local-pages-rehearsal) with the [homepage script](../scripts/stage-homepage.sh) but without the Cloudsmith installer or source. A read-only BusyBox server and a fresh Debian 13 client share an isolated loopback network. The client has no mount of the repository. Neither container has external network access. The test publishes no host port.

For `testing`, the [deployment test](../scripts/check-apt-deployment.sh) also runs the [assembly script](../scripts/assemble-apt-pages.sh) from the [inactive workflow](apt-pages.yml). It uses a separate candidate checkout and a disposable HTTPS `.sources` file. Assembly must reject a previous but still valid `Release`, missing or incorrect pins, a loopback source, a symlinked index directory and an existing output. Successful assembly downloads the immutable package for the client tests. The HTTP test uses a different, loopback-only `.sources` file. Never publish either file.

Before the server starts, the test makes sure that an incorrect `.sources` digest prevents staging and leaves no site at the output path. It edits a temporary copy of the homepage, stages a second site and compares the complete `apt/` trees byte for byte.

The client compares the served homepage, stylesheet and screenshot with the originals by SHA-256. It rejects the `.sources` download with an incorrect digest, then authenticates it with the digest from outside the site. APT fetches the signed indexes and package over HTTP. The test compares the installed binary with the downloaded package, tests the version and runs Fort without root.

The test removes the site and containers on exit. It does not change host APT configuration, deploy to Pages or test public DNS or HTTPS.

### Prepare unsigned testing metadata

This step prepares files for review only. It does not authorize signing or publication. Cloudsmith generates its own indexes.

Use a trusted checkout and the [promotion tools](#rehearse-an-apt-release) under the normal development account, without a signing key. Review the immutable release and its source commit independently. Set `reviewed_commit` to the full 40-character lowercase commit ID, not the annotated tag object ID. Do not derive the expected value automatically from the checkout.

```sh
make apt-prepare VERSION="$tag" CHANNEL=testing APT_COMMIT="$reviewed_commit"
```

The target rejects another channel, a missing or mismatched commit, `APT_DEB` and an existing `dist/apt-review` path. It repeats the rehearsal's tag, release and local build comparisons. Rootless Podman builds the indexes. The [preparation script](../scripts/prepare-apt-metadata.sh) compares the 90-day metadata with the package and verified digest. It writes only these unsigned files under `dist/apt-review/dists/trixie/`:

- `Release`
- `main/binary-amd64/Packages`
- `main/binary-amd64/Packages.gz`

The target does not invoke GnuPG, create a `.sources` file, stage Pages or deploy. A successful run removes the temporary downloads. If a failure leaves `integrity.log`, follow the [diagnostic procedure](#investigate-a-failed-rehearsal). Move the review directory aside before you prepare another candidate or run a build that clears `dist/`.

Stop for review. Compare the tag, commit, channel, suite, component, architecture, dates, package name, version, path, size and SHA-256 with the selected release. Review both index hashes. Record the printed `Release` SHA-256 outside the candidate tree. Even a date change requires new approval. [The metadata script](../scripts/verify-apt-metadata.sh) does not authenticate signatures.

Never sign a rehearsal tree. For a future migration, follow the [separate signing and deployment approvals](apt-distribution.md#from-a-release-to-apt).

#### Stage a public handoff without signing

Run [the staging script](../scripts/stage-apt-pages.sh) from a trusted checkout. It needs no GitHub token, network or private key. Use a new output path under an existing directory. Obtain the approved tag, commit, channel, public keyring, signing subkey fingerprint and full `.sources` SHA-256 from outside the candidate files.

Set `dist` to the `dists/trixie` directory with `InRelease` and `Release.gpg`. Set `deb` to the verified release package. Arguments four through ten follow [the promotion verifier](../scripts/verify-apt-promotion.sh). An optional eleventh argument selects a different checkout for the three homepage assets only. The scripts still come from the trusted working directory.

```bash
bash scripts/stage-apt-pages.sh "$out" "$sources" "$sources_sha256" \
  "$dist" "$keyring" "$signer" "$tag" "$commit" "$channel" "$deb"
```

The output is the project site root, where `index.html` and `apt/` are siblings, not the parent of `fort-hamilton/`. Stage only one channel until assembly supports multiple channels. Never deploy a partial replacement for a live site. See the [migration requirements](apt-distribution.md#self-hosted-fallback-only).
