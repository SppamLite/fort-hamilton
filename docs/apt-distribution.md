# APT distribution

[Install Fort on Debian 13 via APT](../README.md#debian-13-via-apt) or use a [verified GitHub download](../README.md#linux-release-download) without adding a repository.

## Cloudsmith testing repository

[Cloudsmith](https://cloudsmith.com) provides free open-source hosting for `sppamlitte/fort-hamilton`. GitHub Pages serves the homepage and a small [APT bootstrap file](fort-hamilton-testing.sources), not packages or indexes. GitHub Releases remains the source of the original packages and proofs, including the portable recovery download. Publishing a tag does not promote it to Cloudsmith.

The public **testing** channel serves Debian 13 `amd64` at `https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian`. The suite is `trixie`, not `testing`, and the component is `main`. This repository accepts release candidates. Keep any future stable channel separate.

Cloudsmith [signs repository metadata](https://docs.cloudsmith.com/supply-chain-security/signing-keys) with its own key. APT verifies that signature, not the GitHub build identity. We checked the fingerprint of the [public key](https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key) against **Public Keys** in the authenticated Cloudsmith dashboard.

- OpenPGP fingerprint: `0672 B63D 3C2C EC48 0997 E5E3 C645 7CE2 6755 3125`
- SHA-256 of the ASCII-armored key file: `68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330`

The [README](../README.md#debian-13-via-apt) pins the SHA-256 of the entire `.sources` file, not just the key above. For a first install, obtain that digest from trusted instructions rather than treating a checksum served with the file as independent verification.

If the Cloudsmith key changes, stop. Confirm the new fingerprint against the authenticated Cloudsmith dashboard before updating the embedded key and README pins together. APT does not fetch a new key when the Pages file changes. Plan an authenticated update for existing clients before rotating the key or moving providers. Do not upload private keys or give CI personal Cloudsmith credentials. Retain [linked attribution](https://docs.cloudsmith.com/resources/open-source-hosting-policy).

### Manual setup without GitHub Pages

Use this only if you have not already installed the `.sources` file. Download and verify the public key as your normal user, then install the key and add the source. Stop if any command fails.

```sh
/usr/lib/apt/apt-helper download-file https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key "$HOME/fort-hamilton.asc" SHA256:68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330
```

```sh
sudo install -Dm644 "$HOME/fort-hamilton.asc" /etc/apt/keyrings/fort-hamilton.asc
```

```sh
printf '%s\n' 'deb [arch=amd64 signed-by=/etc/apt/keyrings/fort-hamilton.asc] https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian trixie main' | sudo tee /etc/apt/sources.list.d/fort-hamilton.list
```

Continue at step 2 of the [Debian install](../README.md#debian-13-via-apt). If you already have the `.list` entry on a server, no change is needed to receive updates.

## Current testing publication

[GitHub release `v0.4.0-rc.4`](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.4.0-rc.4) is the first native-encryption package in the feed. The public APT index offers `0.4.0~rc.4` only. The Cloudsmith download matches the approved GitHub `.deb` (SHA-256 `fcb992e9addee4267bab91d6541e1c1a59b4946d4a938c62b5a45deb8256f98f`). On Debian 13 `amd64`, both a clean install and an upgrade from an installed `rc.3` passed through the public feed.

`rc.3` was removed from Cloudsmith. Its immutable GitHub release remains available for legacy recovery, not new installs. Updating the package does not convert old SOPS files; follow the [secrets migration](../README.md#upgrading-to-native-encryption) first.

**Still open:** Cloudsmith’s signed metadata does not include `Valid-Until`. Confirm its refresh cadence before setting a client-side maximum age. The fallback’s 90-day policy does not apply here. See the [roadmap](roadmap.md#package-distribution).

## First testing publication

On 2026-12-16, [GitHub release `v0.4.0-rc.3`](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.4.0-rc.3) became the first Cloudsmith package. This is a historical record. Use the [promotion procedure](releases.md#promote-a-debian-package-to-cloudsmith) for subsequent releases.

| Verified item | Value |
| --- | --- |
| Source commit | `873841fa549ea7b5ac07f148a0aebf90b0ccaace` |
| Debian package | `fort-hamilton_0.4.0.rc.3_amd64.deb` |
| Version and architecture | `0.4.0~rc.3`, `amd64` |
| Package SHA-256 | `a496559244eb17e3a8a928acdab07f52f7039faf018331ae6c06632bd9619708` |
| `/usr/bin/fort` SHA-256 | `5978bde861a8edae8f4077008ba23c7a54ea10432ab73e44b9b153831359e4fd` |

- [x] Reviewed the license notices and MPL sources. Verified the immutable release, signed checksums and build provenance against the approved tag and commit.
- [x] Obtained separate approval for the package and destination. Uploaded only the verified `.deb` through the web interface. The public download matched GitHub byte for byte.
- [x] Verified both `InRelease` and `Release.gpg`, the signed hashes of `Packages` and `Packages.gz`, and the package hash in the index.
- [x] Installed over public HTTPS in a clean Debian 13 `amd64` container with a repository-scoped key, no credentials and no SSH. APT selected `0.4.0~rc.3`. The executable matched the release and reported `fort (v0.4.0-rc.3)`.


## Self-hosted fallback only

**Everything below is an alternative to Cloudsmith, not a prerequisite for it.** Keep these procedures for recovery or a future migration. Never publish output from the [local package test](releases.md#test-a-local-apt-repository) or [promotion rehearsal](releases.md#rehearse-an-apt-release). Both use disposable keys.

If moving to Pages, give each channel its own URL and `.sources` file. Both channels use suite `trixie`. Complete these gates before switching:

- [ ] Complete the [offline rehearsal](apt-key-ceremony.md) with disposable keys and independent recovery media. The automated `make apt-check-keys` test is not a substitute. Record the sole maintainer's custody plan, both restore results, and the independent trust channel before approving permanent keys.
- [ ] After approval, verify the permanent backup and workstation signer. Record the trusted public keyring, signing fingerprint, and SHA-256 of the final HTTPS `.sources` file outside the candidate changes. Do not reuse the loopback bootstrap file.
- [ ] Review the selected immutable release, tag commit, proofs, and Debian package. Run the [Pages rehearsal](releases.md#rehearse-pages-delivery). [Prepare unsigned metadata](releases.md#prepare-unsigned-testing-metadata), then separately approve the exact `Release` digest before signing locally. Never promote a rehearsal signature.
- [ ] Retire the [Cloudsmith-backed Pages deployment](releases.md#publish-the-installation-homepage) before publishing APT. Review a replacement workflow that uses trusted verification code and independent pins, stages the complete site without private keys, and deploys only on approval. Confirm that a homepage edit preserves the repository.
- [ ] Assign a renewal owner and schedule the day-60 reminder. Before announcing the channel, verify the live HTTPS bootstrap digest and test installation on a clean Debian 13 `amd64` client.

### From a release to APT

Promotion means selecting an existing release for a channel. Publishing a GitHub release does not automatically promote it.

1. On the maintainer workstation, download the `.deb` and its proofs from the immutable release. Verify the release attestation, Cosign signature, and package checksum. Match the build provenance to the expected workflow, tag, and commit.
2. Generate the package indexes from those exact bytes. Review the package name, version, architecture, and channel before signing. Sign `Release` locally to produce `InRelease` and `Release.gpg`.
3. The Pages workflow must verify the signatures against a previously trusted public key. It must match the indexes and packages to the signed hashes. Stop deployment on any mismatch or expired metadata.
4. Deploy the complete site together. A homepage edit must preserve the signed repository files without regenerating or signing them. Keep package binaries out of Git history.

### Signed metadata in Git

For the first testing channel, keep one release at a time. Review the exact `dists/trixie/` files in Git: `Release`, `InRelease`, `Release.gpg`, `main/binary-amd64/Packages`, and `Packages.gz`. Do not recompress the index during deployment. A different gzip header changes the signed hash.

Include `X-Fort-Tag`, `X-Fort-Commit`, and `X-Fort-Channel` in `Release` before signing. `Packages` identifies the package path and SHA-256 digest. A site rebuild can download the `.deb` from the named release and restore `pool/` without a private key. Keep the trusted public key separate from the metadata under review.

The [local promotion rehearsal](releases.md#rehearse-an-apt-release) stages these five files under `metadata/<channel>/dists/trixie/` in a temporary directory. It keeps the public keyring and signing fingerprint outside that tree. The [public verifier](../scripts/verify-apt-promotion.sh) compares both signatures with the same `Release` and checks the expected tag, commit, channel, dates, and index hashes. It returns the validated asset name for download. A second pass checks the package size and SHA-256 digest against `Packages`.

The [Pages staging script](../scripts/stage-apt-pages.sh) assembles a single channel from this public handoff. It checks the signed metadata before using the package name, verifies the staged `.sources` against a separate digest, and checks both signatures, indexes, and package again on the copied files. It does not download, sign, or deploy anything. The rehearsal uses the same script with disposable inputs.

Never send private keys to GitHub.

### Replacement Pages workflow design

[The draft](apt-pages.yml) lives outside `.github/workflows/` and cannot run on GitHub. The [homepage workflow](../.github/workflows/pages.yml) remains live. The draft supports only `testing` in `SppamLite/fort-hamilton`. There is no separate homepage deployment once the draft is activated.

#### Independent trust record

The draft reads these **repository Actions variables**, not dispatch inputs, GitHub secrets, or files from the candidate. They are public integrity checks. Restrict who can change them and compare them to the offline approval record. Do not configure them from rehearsal output.

| Variable | Approved value |
|---|---|
| `FORT_APT_VERIFIER_SHA` | Full commit of a separately reviewed checkout containing `scripts/` and the binary public keyring `apt-trust/testing.gpg` |
| `FORT_APT_KEYRING_SHA256` | SHA-256 of that exact public keyring |
| `FORT_APT_SIGNER` | Full 40-character uppercase signing subkey fingerprint, not the primary |
| `FORT_APT_SOURCES_SHA256` | SHA-256 of the complete HTTPS `fort-hamilton-testing.sources` with the reviewed embedded key |
| `FORT_APT_TAG` | Immutable GitHub release tag |
| `FORT_APT_COMMIT` | Full source commit of that tag, not the annotated tag object or the site revision |
| `FORT_APT_RELEASE_SHA256` | SHA-256 of the approved `Release` bytes, including dates and index hashes |

Use lowercase hex for commits and SHA-256 values. Update the `Release` pin on **every renewal**: signatures and freshness alone cannot prevent replay of older, still-valid metadata. Cancel pending runs before changing pins; a queued run may retain earlier values. The workflow definition and permission to change these variables remain trusted. A compromised GitHub administrator is not isolated by repository variables.

The **site commit** supplies only the three homepage assets under `docs/`, `metadata/testing/fort-hamilton-testing.sources`, and the five files under `metadata/testing/dists/trixie/`. No package or private key belongs in that checkout. [Assembly](../scripts/assemble-apt-pages.sh) runs from the pinned verifier checkout. It rejects symlinks and checks the pins and both signatures before fetching the one expected `.deb` from the immutable release. It verifies the staged copy before uploading the complete site as one artifact. The read-only staging job needs no signing credentials.

#### Activation and approval gates

1. After separate approval, protect the workflow and trust configuration. Restrict `github-pages` deployments to `master`, configure a required reviewer, and check the bypass policy. For a sole maintainer, allow that maintainer to review their own dispatch. This is a deliberate second step, not independent human review.
2. Only after the signed handoff, trust record, and [local rehearsal](releases.md#rehearse-pages-delivery) are ready, retire pending Cloudsmith-backed homepage deployments and replace `.github/workflows/pages.yml` with the reviewed draft in a separate, approved change. Do not add a second deploy workflow or rerun the old one.
3. Dispatch manually on `master` with `site_commit` equal to the full reviewed site SHA. Check the run summary, staged artifact, and trust record before approving the environment, including for a homepage edit. Reject an unexpected revision, missing channel or stale approval. Start a new dispatch after a failure; the draft excludes reruns.
4. The deploy job checks the run's `github-pages` approval history, current `master`, and metadata expiry again after waiting. It alone has `pages: write` and `id-token: write`. It deploys the run-specific artifact without checkout or rebuilding. Verify the live HTTPS files and clean-client install before announcing the channel. Local rehearsals do not exercise GitHub environment rules, artifact transport, or public HTTPS.

### Local Pages rehearsal

The [Pages test](releases.md#rehearse-pages-delivery) simulates the GitHub project path `/fort-hamilton/` on a local HTTP server. It serves only `index.html`, `fort.css`, and `fort-editor.png` from `docs/` at the project root. It stages one channel under `/fort-hamilton/apt/<channel>/` with these files:

- `fort-hamilton-<channel>.sources` with the embedded public key and channel URL.
- The five signed metadata and index files under `dists/trixie/`.
- The verified `.deb` under `pool/main/f/fort-hamilton/`.

The test verifies the staged metadata and package again before starting the server. The client receives the expected `.sources` digest separately from the HTTP response. This simulates an independent trust record. It does not establish a trusted channel for public users.

### Proposed signing policy

Use a dedicated Ed25519 OpenPGP identity. Keep it separate from personal Git signing keys and application age identities. Before generating permanent keys, review the [key ceremony and recovery procedure](apt-key-ceremony.md) and complete the disposable offline rehearsal.

| Item | Proposed lifetime | Responsibility |
|---|---|---|
| Primary key | 5 years | Keep offline. Use it to certify and revoke signing subkeys. |
| Signing subkey | 1 year | Keep on the maintainer workstation. Use it to sign APT metadata. |
| Signed metadata | 90 days | Review and renew by day 60, even without a new Fort release. |

A renewal updates the dates and signatures, not the package bytes. Schedule a reminder for each channel. Allow time to replace keys before they expire. If metadata expires, publish fresh signed metadata. Do not disable APT freshness checks.

### Client trust and key replacement

For the first clean Debian 13 `amd64` client, download `https://sppamlite.github.io/fort-hamilton/apt/testing/fort-hamilton-testing.sources` as a normal user. The repository URI must be `https://sppamlite.github.io/fort-hamilton/apt/testing/` with suite `trixie`, component `main`, and architecture `amd64`. Test the public path without SSH, GitHub credentials, or preinstalled Fort keys.

Embed the public key in `Signed-By` in the deb822 `.sources` file. Before installing it, compare the entire file against a digest from an independently trusted recovery record. A fingerprint on the same site alone cannot protect a first install if the site is compromised.

Only after the digest matches, install the file with mode `0644` in `/etc/apt/sources.list.d/`. Confirm `fort-validator` is not installed before running `sudo apt update && sudo apt install fort-hamilton`. Check `apt policy fort-hamilton` and `fort --version` against the approved release.

APT does not refresh an embedded key when the website changes. Before switching subkeys, distribute an authenticated `.sources` update that includes both signing subkeys. Test the transition on an existing client and a fresh client. Document recovery for clients that miss the update.

### Recovery

Keep encrypted offline backups of the primary key and signing subkey. Store the revocation certificate separately. Record the full fingerprints and recovery instructions outside the workstation. Test restoration without Fort before signing the first public repository.

If a signing subkey might be compromised, stop promotion. Use the offline primary key to revoke the subkey and certify its replacement. Distribute the updated public key through an independently trusted channel. If the primary key is compromised, establish a new trust root. Do not rely on the compromised key to authenticate its replacement.
