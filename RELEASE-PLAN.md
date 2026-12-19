# Release Fort from a local build and install it with APT

**Status** — Implementation plan. The current workflow still publishes on version tag pushes. Do not push a test tag, publish a release, or change hosted settings while implementing this plan.

## Goal

Fort is primarily for the maintainer, with the same workflow available to anyone who wants it. One local build on Linux `amd64` should be both the version tested locally and the bytes installed on the Debian stable server.

Offer [automatic installation](docs/debian-install.md#automatic-installation) alongside the same three manual steps:

```sh
# 1. Download and verify the Pages .sources file (its SHA-256 is published in the install guide)
# 2. Refresh APT
sudo apt update --error-on=any
# 3. Install
sudo apt install --no-remove fort-hamilton
```

That experience already works with the [existing Cloudsmith repository](docs/apt-distribution.md#cloudsmith-repository) and the Pages `.sources` bootstrap in [debian-install.md](docs/debian-install.md#install-today). Reuse that repository for stable releases; future release candidates stay on GitHub. Getting `fort-hamilton` into Debian's own archive is out of scope; the goal is to be one click away from it, not to run a Debian packaging project.

## Decisions

- **Build once, locally.** From a clean checkout of the reviewed commit, `make release-build` already produces the portable archive, the `.deb`, the RPM and `SHA256SUMS`, and `scripts/check-packages.sh` already checks them. The `.deb` from that build is promoted unchanged to the APT feed. Nothing is rebuilt between GitHub and APT.
- **Keep the existing build tooling.** `.goreleaser.yaml`, `make release-build`, `scripts/check-snapshot.sh`, `scripts/release-notices.py` and `scripts/check-packages.sh` stay as they are. Preserve static linking, the exact version, license/notice checks, filenames and the Debian `fort-validator` conflict. A container builder, pinned builder image and offline two-stage build are not needed for a personal tool; the existing `CGO_ENABLED=0`, `-mod=readonly`, `GOWORK=off` build plus the pinned GoReleaser digest in the `Makefile` are enough.
- **No new signing infrastructure.** Do not add a maintainer Cosign key, a `build-info.json`, a manifest approval digest or a six-asset contract. For direct downloads, the immutable GitHub release and `SHA256SUMS` are the verification. For APT, the trust anchors are the Cloudsmith-signed repository metadata and the SHA-256 of the `.sources` file pinned in the install guide.
- **GitHub Releases keep hosting the original files.** Publish the three downloads plus `SHA256SUMS`. Release immutability stays enabled. Historical releases keep their existing cosign/provenance assets untouched; new releases simply do not create them.
- **GitHub Pages is the installation entry point.** It serves the homepage, `install.sh` and the `.sources` file, and links to the manual guide. Cloudsmith continues to serve and sign the APT repository. A project-owned hostname for the package repository itself is optional and can wait.
- **CI has no production role.** GitHub Actions keeps running tests, lint, module verification and unsigned package comparison. It does not sign, attest, publish releases or promote packages.

## Maintainer flow

For each release, after the reviewed commit is on `master` and its CI checks pass:

```sh
# In a clean checkout of the reviewed commit
git tag -a vX.Y.Z -m 'Fort vX.Y.Z'      # or vX.Y.Z-rc.N
make release-build
bash scripts/check-packages.sh vX.Y.Z
# Run the rootless Podman launch smoke test if the launcher changed
git push origin refs/tags/vX.Y.Z
gh release create vX.Y.Z --draft --verify-tag --generate-notes \
  dist/fort-linux-amd64.tar.gz dist/fort-hamilton_*_amd64.deb \
  dist/fort-hamilton-*.x86_64.rpm dist/SHA256SUMS
```

Add `--prerelease` for `-rc.N` tags. Review the draft asset list, tag and checksums, then publish it in the GitHub UI. For final tags only, manually upload the exact `dist/fort-hamilton_*_amd64.deb` from the same build using the [local Cloudsmith CLI](docs/releases.md#upload-with-the-cloudsmith-cli) or the authenticated dashboard (**Upload → Debian**, distribution `debian/trixie`, component `main`, no replacement). Verify its SHA-256 against the immutable GitHub release before upload. No Pages deployment is needed unless the `.sources` file or homepage content changed.

## Step 1 — Cut over CI first

Do this before any local release, because a tag push can still invoke the old production jobs until the workflow is merged.

- Remove the `tags` trigger and the `sign`, `release` jobs and production artifact upload from `.github/workflows/build-release.yml`. Keep `check` and `build` read-only, including the unsigned package comparison.
- Keep `.github/workflows/pages.yml` and its separate Pages permissions. Keep the manual homepage deployment workflow.
- Leave `.tools/` download and GoReleaser version pinning in the `Makefile` unchanged; local builds use it.

## Step 2 — Publish locally and update verification docs

- Add a small optional `make release` (or a short script) only if the commands above need a single wrapper. It may validate the version/tag, require a clean checkout at that tag, run `release-build` and `check-packages.sh`, and stop. It must not push, sign or publish. Manual commands remain the primary path.
- Keep the release asset set at four files: the archive, `.deb`, RPM and `SHA256SUMS`.
- Update `README.md`, `docs/releases.md`, `docs/index.html` and the verification steps in `docs/debian-install.md` to verify new downloads with `sha256sum -c` / `awk ... | sha256sum -c`, not `gh attestation verify`, `gh release verify-asset` or Cosign. Keep a short historical note if old releases still carry those proof files.
- Update `scripts/check-apt-release.sh` and related promotion checks so they no longer require the removed GitHub attestation, Cosign signature or `provenance.json`. Compare the local `dist/` build, the release download and the Cloudsmith package by SHA-256 instead. Keep the local APT and Pages rehearsals for the fallback, but drop only the proof-format assumptions.
- Do not rebuild packages to create a release. Do not execute downloaded binaries on the upload machine; the local build is the one you already tested.

## Step 3 — Offer automatic and manual APT installation

Use one Cloudsmith repository for stable releases:

- Keep `sppamlitte/fort-hamilton`, suite `trixie`, component `main`, architecture `amd64`. Promote only final tags. Future release candidates stay on GitHub; there is no separate testing feed.
- Rename the Pages bootstrap to `docs/fort-hamilton.sources` without changing the URL inside it, signing key or digest. Existing clients keep their configured source and must not add a duplicate.
- Verify the first final version is preferred over `0.4.0~rc.4` on a clean client and during upgrade before advertising stable installs. Keep the verified manual `.sources` download and APT steps alongside the optional installer.
- Keep the Cloudsmith promotion manual and separate from the GitHub draft publication. A tag or release does not automatically reach APT.
- On a clean Debian 13 `amd64` client, after first install and after upgrades, compare `/usr/bin/fort --version` with the release tag and compare the installed package/executable with the local build. Cloudsmith serves the uploaded `.deb`, so its SHA-256 should match the local and GitHub copies.

`make promote-apt VERSION=vX.Y.Z` verifies the original `.deb` against GitHub, reports its path and SHA-256 and previews the Cloudsmith upload. After review, repeat the command with `CONFIRM=vX.Y.Z` to publish without replacement. Keep promotion manual and local; never publish from CI.

## Out of scope

- Official Debian archive packaging and Debian maintainer review.
- A rootless Podman builder, reproducible builds, or containerized builds.
- A maintainer signing key, key rotation/recovery ceremony, hardware key support or a new provenance format.
- Serving the complete APT repository from GitHub Pages. The existing self-hosted fallback remains available but is not on the routine path.

## Acceptance

- Pushing a version tag on the migrated revision runs only read-only CI and creates no release.
- A clean checkout of the tag produces the archive, `.deb`, RPM and `SHA256SUMS`; `check-packages.sh "$VERSION"` passes; `SHA256SUMS` passes; the executable reports the expected version.
- The GitHub draft contains exactly those four files; after publication the release is immutable and its digests match `dist/`.
- The exact `.deb` uploaded to Cloudsmith has the same SHA-256 as `dist/` and the GitHub release asset.
- On separate clean Debian 13 `amd64` clients, the automatic and manual installs both complete, `apt policy fort-hamilton` shows the intended channel/version, and `/usr/bin/fort --version` matches the release. An upgrade from the previous version works.
- The published install and verification instructions match the new flow; historical release instructions still make sense or are marked historical.
