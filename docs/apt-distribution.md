# APT distribution plan

Fort is not available through APT yet. Use [verified GitHub release downloads](../README.md#linux-release-download) for now.

## Cloudsmith testing repository

[Cloudsmith](https://cloudsmith.com) provides free open-source hosting for `sppamlitte/fort-hamilton`. GitHub Pages serves only the homepage. GitHub Releases remains the source of the original packages and proofs, including the portable recovery download. Publishing a tag does not promote it to Cloudsmith.

Start with one public testing channel for Debian 13 `amd64`. Target `debian/trixie` and the `main` component. Testing describes Fort's release policy, **not** Debian's suite. A release candidate is permitted here, never in a future stable channel. Do not mix stable-only consumers into this repository.

Cloudsmith generates and [signs repository metadata](https://docs.cloudsmith.com/supply-chain-security/signing-keys) with its own key. The client trusts Cloudsmith for repository signing, not the GitHub build identity. Do not upload a private key, create a local APT identity, or give CI personal Cloudsmith credentials. Confirm the workspace retains the required features after the trial. Follow the [open-source hosting policy](https://docs.cloudsmith.com/resources/open-source-hosting-policy), including linked attribution.

## Before the first testing publication

- [ ] Review [licenses and source](releases.md#licenses-and-source), publish the MIT license and attribution with the project, and select a **new** immutable release containing the bundle. Do not promote `v0.4.0-rc.2` or repackage an existing release.
- [ ] Verify the release attestation, Cosign checksum and build provenance against the reviewed tag and source commit. Record the exact `.deb` name, version, architecture and SHA-256. Obtain explicit approval for the package and destination before any upload.
- [ ] Confirm the full signing fingerprint in the authenticated dashboard and record the public key independently. Decide on a freshness policy: the initial empty `trixie` index lacked `Valid-Until`. Confirm the provider's refresh cadence before relying on a client-side maximum age. The fallback's 90-day policy does not apply automatically.
- [ ] For the first approved upload, use the Cloudsmith web interface with only the verified `.deb`. Check synchronization and compare the served package against the original SHA-256. Keep generated local indexes, snapshots and disposable keys out of Cloudsmith.
- [ ] Before announcing the channel, verify `InRelease`, `Release.gpg`, index and package hashes. Test a repository-scoped `Signed-By` configuration on clean Debian 13 `amd64` over HTTPS, without SSH or Cloudsmith credentials. Authenticate the bootstrap independently. Confirm `apt policy fort-hamilton`, version and installed binary match the approved package. Avoid systems with `fort-validator`. Test upgrades with the next approved version.

Plan an authenticated client key update before rotating the hosted key or moving providers. Existing clients do not follow a new embedded key automatically. For future [Fedora distribution](https://docs.cloudsmith.com/formats/redhat-repository), Cloudsmith signs RPM files on upload, changing the package checksum. Verify the original before upload, then verify the hosted RPM signature and compare executable bytes.

## Self-hosted fallback only

**Everything below is an alternative to Cloudsmith, not a prerequisite for it.** Keep these procedures for recovery or a future migration. Never publish output from the [local package test](releases.md#test-a-local-apt-repository) or [promotion rehearsal](releases.md#rehearse-an-apt-release). Both use disposable keys.

If moving to Pages, give each channel its own URL and `.sources` file. Both channels use suite `trixie`. Complete these gates before switching:

- [ ] Complete the [offline rehearsal](apt-key-ceremony.md) with disposable keys and independent recovery media. The automated `make apt-check-keys` test is not a substitute. Record the sole maintainer's custody plan, both restore results, and the independent trust channel before approving permanent keys.
- [ ] After approval, verify the permanent backup and workstation signer. Record the trusted public keyring, signing fingerprint, and SHA-256 of the final HTTPS `.sources` file outside the candidate changes. Do not reuse the loopback bootstrap file.
- [ ] Review the selected immutable release, tag commit, proofs, and Debian package. Run the [Pages rehearsal](releases.md#rehearse-pages-delivery). [Prepare unsigned metadata](releases.md#prepare-unsigned-testing-metadata), then separately approve the exact `Release` digest before signing locally. Never promote a rehearsal signature.
- [ ] Retire the [homepage-only deployment](releases.md#publish-the-installation-homepage) before publishing APT. Review a replacement workflow that uses trusted verification code and independent pins, stages the complete site without private keys, and deploys only on approval. Confirm that a homepage edit preserves the repository.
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

[The draft](apt-pages.yml) lives outside `.github/workflows/` and cannot run on GitHub. The [homepage workflow](../.github/workflows/pages.yml) remains live. The draft supports only `testing` in `SppamLite/fort-hamilton`. There is no homepage-only fallback.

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
2. Only after the signed handoff, trust record, and [local rehearsal](releases.md#rehearse-pages-delivery) are ready, retire pending homepage-only deployments and replace `.github/workflows/pages.yml` with the reviewed draft in a separate, approved change. Do not add a second deploy workflow or rerun the old one.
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
