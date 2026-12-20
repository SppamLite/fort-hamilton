# APT distribution

Cloudsmith hosts the live APT repository. To install Fort, use the [Debian 13 guide](debian-install.md#install-today) or a [verified GitHub download](../README.md#linux-release-download) without a repository. To publish a package, follow the [Cloudsmith release procedure](releases.md#promote-a-debian-package-to-cloudsmith). The [self-hosted fallback](#self-hosted-fallback-only) is inactive.

## Cloudsmith repository

[Cloudsmith](https://cloudsmith.com) provides free open-source hosting for `sppamlitte/fort-hamilton`. The public repository is `https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian` for Debian 13 `amd64`, suite `trixie`, component `main`. This is not Debian's own archive. We upload only final `vX.Y.Z` releases. The suite stays `trixie`, not `stable`. APT does not generally exclude release candidates, so keep future candidates on GitHub.

GitHub Releases hosts the original files and `SHA256SUMS`. The maintainer uploads the same local `.deb` to Cloudsmith by hand. GitHub Pages serves the homepage, [optional installer](install.sh) and [APT source file](fort-hamilton.sources), not the packages or indexes.

Cloudsmith [signs the repository metadata](https://docs.cloudsmith.com/supply-chain-security/signing-keys) with its own key. APT authenticates that signature, not the identity of the GitHub build. We compared the fingerprint of the [public key](https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key) with Public Keys in the authenticated Cloudsmith dashboard:

| Cloudsmith key record | Value |
| --- | --- |
| OpenPGP fingerprint | `0672 B63D 3C2C EC48 0997 E5E3 C645 7CE2 6755 3125` |
| SHA-256 of the ASCII-armored key file | `68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330` |

The [manual installation](debian-install.md#manual-installation) uses the SHA-256 of the entire `.sources` file, not the key digest above. For a first install, take that digest from an independently trusted copy of the guide. A checksum from the same site as the file is not independent evidence. The [automatic installer](debian-install.md#automatic-installation) uses the same digest, but you must trust Pages to deliver the script itself.

If the Cloudsmith key changes, stop. Compare the new fingerprint with the authenticated dashboard before you update the embedded key and the digest in `install.sh`, `debian-install.md` and `index.html` together. Before you rotate keys or move providers, plan an authenticated update for existing clients. APT does not fetch a new embedded key when Pages changes. Never upload private keys or give CI personal Cloudsmith credentials. Retain [linked attribution](https://docs.cloudsmith.com/resources/open-source-hosting-policy).

Cloudsmith's signed metadata lacks `Valid-Until`. Before you set a maximum age on clients, find out how often Cloudsmith refreshes the metadata. The fallback's 90-day limit does not apply here. See [open distribution work](roadmap.md#package-distribution).

### Manual setup without GitHub Pages

If you already configured this repository, skip to [refreshing APT](debian-install.md#2-refresh-apt-and-check-the-candidate). Do not add a second entry. If Pages is unavailable and you have no entry, use the Cloudsmith key and source below. Stop if any command fails.

As your normal user, download the key with its recorded SHA-256:

```sh
/usr/lib/apt/apt-helper download-file https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key "$HOME/fort-hamilton.asc" SHA256:68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330
```

Only if the digest matches, install the key:

```sh
sudo install -Dm644 "$HOME/fort-hamilton.asc" /etc/apt/keyrings/fort-hamilton.asc
```

Use the key only for this source:

```sh
printf '%s\n' 'deb [arch=amd64 signed-by=/etc/apt/keyrings/fort-hamilton.asc] https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian trixie main' | sudo tee /etc/apt/sources.list.d/fort-hamilton.list
```

Continue with [the APT refresh and candidate comparison](debian-install.md#2-refresh-apt-and-check-the-candidate).

## First stable release

The original `fort-hamilton-testing.sources` and the renamed `fort-hamilton.sources` contain identical bytes. Existing clients need no change. Do not create a second repository, change the key or configure both files.

We promoted [v0.7.0](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.7.0) to the existing Cloudsmith repository without replacing the release candidate. Debian 13 `amd64` selected `0.7.0` on a clean client and on an upgrade from `0.4.0~rc.4`. The automatic installer passed with the tagged `.sources` file and reused the source on a second run.

| Files that matched | SHA-256 |
| --- | --- |
| `fort-hamilton_0.7.0_amd64.deb` in the local build, immutable GitHub release and Cloudsmith | `b034873dfcca4ecdc6518e3db041217abacf1aad63c79413e3734133e78648c5` |
| Local executable and installed `/usr/bin/fort` | `b9701c9d24cc8124e418f99f01bbcfda21243550d41fbeb497f0ce3c408435d2` |

### Historical testing publication

The first Cloudsmith package was [`v0.4.0-rc.4`](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.4.0-rc.4), Debian version `0.4.0~rc.4`. The Cloudsmith `.deb` and immutable GitHub asset matched (SHA-256 `fcb992e9addee4267bab91d6541e1c1a59b4946d4a938c62b5a45deb8256f98f`). A clean installation from the live repository passed on Debian 13 `amd64` with the Pages `.sources` file. There is no separate Cloudsmith testing feed.

## Self-hosted fallback only

Everything below describes a possible migration, not the live service. Never publish the output of a [local package test](releases.md#test-a-local-apt-repository), [promotion rehearsal](releases.md#rehearse-an-apt-release) or [Pages rehearsal](releases.md#rehearse-pages-delivery). Never send private keys to GitHub.

Before a switch to Pages:

1. Complete the [offline key rehearsal](apt-key-ceremony.md) with disposable keys and independent recovery media. `make apt-check-keys` alone cannot test recovery. Record the sole maintainer's custody plan, both restore results and the independent channel for trust updates before you approve permanent keys.
2. After separate approval, test the permanent backup and workstation signer. Record the [independent trust values](#independent-trust-record) outside the candidate changes as you approve them. Never use the loopback `.sources` file.
3. Run the [Pages rehearsal](releases.md#rehearse-pages-delivery). Make sure that a homepage edit preserves the repository.
4. [Prepare and sign a separate release](#from-a-release-to-apt). Never reuse a rehearsal signature.
5. Assign an owner for [renewals](#proposed-signing-policy) and schedule the day-60 reminder for each channel.
6. Follow the [workflow approval procedure](#activation-and-approval-gates) to replace the homepage deployment. Before you announce the channel, [test the public source and installation](#client-trust-and-key-replacement).

### From a release to APT

For each channel, use a separate URL and `.sources` file with suite `trixie`. The draft supports only `testing`. A GitHub release alone does not select a package for a channel.

1. On the maintainer workstation, compare the immutable release tag with the reviewed commit. Compare the downloaded `.deb` and `SHA256SUMS` with the original local build as in the [promotion rehearsal](releases.md#rehearse-an-apt-release).
2. [Prepare unsigned metadata](releases.md#prepare-unsigned-testing-metadata) from those exact package bytes. Review the package, indexes and dates before you request separate approval for the exact `Release` SHA-256.
3. Only after the key ceremony and signing approval, compare that digest again in the isolated signing account. Use only the approved signing subkey to sign `Release` locally as `InRelease` and `Release.gpg`.
4. Before you [stage the public files](releases.md#stage-a-public-handoff-without-signing), use the [public verifier](../scripts/verify-apt-promotion.sh) to authenticate both signatures and the approved package against the previously trusted key and signed hashes. If any value differs or the metadata expires, stop.
5. Require separate approval for deployment of the complete site. A homepage edit must preserve all signed repository files without regenerating or signing them. Keep package binaries out of Git history.

### Signed metadata in Git

Keep one release at a time for the first testing channel. Review five files under `metadata/<channel>/dists/trixie/` in Git: `Release`, `InRelease`, `Release.gpg`, `main/binary-amd64/Packages` and `main/binary-amd64/Packages.gz`. Do not recompress the index during deployment. A different gzip header changes the signed hash.

Before signing, include `X-Fort-Tag`, `X-Fort-Commit` and `X-Fort-Channel` in `Release`. `Packages` identifies the package path and SHA-256. These records let a site build restore `pool/` from the named GitHub release without a private key.

The local rehearsal stages the same five files in a temporary directory. It keeps the trusted public keyring and signing fingerprint outside that tree. The verifier authenticates both signatures over the same `Release` and compares the tag, commit, channel, dates and index hashes with the expected values. It returns the expected asset name for download. A second pass compares the package size and SHA-256 with `Packages`.

The [staging script](../scripts/stage-apt-pages.sh) authenticates the signed metadata before it uses the package name. It compares the staged `.sources` with a separate digest and tests both signatures, indexes and package again on the copies. It does not download, sign or deploy anything.

### Replacement Pages workflow design

The [draft workflow](apt-pages.yml) sits outside `.github/workflows/`, so GitHub cannot run it. The [live workflow](../.github/workflows/pages.yml) publishes only the homepage and Cloudsmith installation files. If approved, the draft must replace the live workflow. It supports only `testing` in `SppamLite/fort-hamilton`.

#### Independent trust record

The draft reads these public values from repository Actions variables, not dispatch inputs, GitHub secrets or candidate files. Restrict who can change them. Compare them with the offline approval record. Never use rehearsal output for these values.

| Variable | Approved value |
|---|---|
| `FORT_APT_VERIFIER_SHA` | Full commit of a separately reviewed checkout with `scripts/` and the binary public keyring `apt-trust/testing.gpg` |
| `FORT_APT_KEYRING_SHA256` | SHA-256 of that exact public keyring |
| `FORT_APT_SIGNER` | Full 40-character uppercase fingerprint of the signing subkey, not the primary |
| `FORT_APT_SOURCES_SHA256` | SHA-256 of the complete HTTPS `fort-hamilton-testing.sources` with the reviewed embedded key |
| `FORT_APT_TAG` | Immutable GitHub release tag |
| `FORT_APT_COMMIT` | Full source commit of that tag, not the annotated tag object or site revision |
| `FORT_APT_RELEASE_SHA256` | SHA-256 of the approved `Release` bytes, including dates and index hashes |

Use lowercase hex for commits and SHA-256 values. Before you change any pin, cancel pending runs. A queued run may retain earlier values. Update the `Release` pin on every renewal. A previous signed release can still pass the expiry test. These variables cannot protect against a compromised GitHub administrator who can change them or the workflow.

The site commit supplies only the three homepage assets in `docs/`, `metadata/testing/fort-hamilton-testing.sources` and the five files in `metadata/testing/dists/trixie/`. Keep packages and private keys out of that checkout.

The read-only staging job runs [assembly](../scripts/assemble-apt-pages.sh) from the pinned verifier checkout without signing credentials. It rejects symlinks and compares the pins and both signatures before it fetches the one expected `.deb` from the immutable release. It tests the staged copy before it uploads the complete site as one artifact.

#### Activation and approval gates

Do not add a second deployment workflow or rerun the old one. Pages replaces the whole site. A homepage-only deployment can remove the repository.

1. After separate approval, protect the workflow and trust configuration. Restrict `github-pages` deployments to `master`. Require a reviewer and review the bypass policy. For a sole maintainer, allow that maintainer to approve their own dispatch. This adds a second step, not independent human review.
2. Once the signed files, trust record and local rehearsal are ready, retire pending [homepage deployments](releases.md#publish-the-installation-homepage). Replace `.github/workflows/pages.yml` with the reviewed draft in a separate approved change.
3. Start the workflow manually on `master` with `site_commit` set to the full reviewed site SHA. If a run fails, start a new dispatch. The draft excludes reruns.
4. Before you approve the environment, compare the run summary and staged artifact with the trust record, even for a homepage edit. Reject an unexpected revision, missing channel or stale approval.
5. After deployment, test the live HTTPS files and a clean installation. Local rehearsals do not test GitHub environment rules, artifact transport or public HTTPS.

After the wait, the deploy job looks for `github-pages` approval in the run history. It also makes sure that `master` still points to the reviewed revision and that the metadata is still valid. Only this job has `pages: write` and `id-token: write`. It deploys the artifact from that run without a checkout or rebuild.

### Local Pages rehearsal

The [Pages test](releases.md#rehearse-pages-delivery) simulates `/fort-hamilton/` on a local HTTP server. At the project root, it serves only `index.html`, `fort.css` and `fort-editor.png` from `docs/` alongside `apt/`. It stages one channel under `/fort-hamilton/apt/<channel>/` with these files:

- `fort-hamilton-<channel>.sources` with the embedded public key and channel URL.
- The five metadata and index files under `dists/trixie/`.
- The verified `.deb` under `pool/main/f/fort-hamilton/`.

The test authenticates the staged metadata and package again before it starts the server. The client receives the expected `.sources` digest separately from the HTTP response. This simulates an independent trust record, not a trusted channel for public users.

### Proposed signing policy

Use a dedicated Ed25519 OpenPGP identity, separate from personal Git signing keys and application age identities. The [key ceremony](apt-key-ceremony.md#decisions-before-permanent-key-generation) proposes a five-year offline primary for certification and revocation and a one-year signing subkey on the maintainer workstation. Allow time to replace keys before they expire.

Signed metadata lasts 90 days. Review and renew it by day 60, even without a new Fort release. A renewal changes the dates and signatures, not the package bytes. If metadata expires, publish fresh signed metadata. Do not disable APT freshness checks.

### Client trust and key replacement

Use a clean Debian 13 `amd64` client without SSH, GitHub credentials or preinstalled Fort keys. Test the public path only after the replacement deployment:

1. As a normal user, download `https://sppamlite.github.io/fort-hamilton/apt/testing/fort-hamilton-testing.sources`.
2. Make sure that the deb822 file embeds the public key in `Signed-By` and uses `https://sppamlite.github.io/fort-hamilton/apt/testing/`, suite `trixie`, component `main` and architecture `amd64`.
3. Compare the entire file with a SHA-256 from an independently trusted recovery record. A fingerprint on the same site cannot protect a first install if someone compromises the site.
4. Only if the digest matches, install the file with mode `0644` in `/etc/apt/sources.list.d/`.
5. Make sure that `fort-validator` is not installed. Both packages own `/usr/bin/fort`. Only then run `sudo apt update && sudo apt install fort-hamilton`.
6. Compare `apt policy fort-hamilton` and `fort --version` with the approved release.

APT does not refresh embedded keys when a website changes. Before you switch signers, distribute an authenticated `.sources` update with both signing subkeys. Test the transition on an existing client and a fresh client. Document how clients that miss the update can recover.

### Recovery

Keep encrypted offline backups of the primary key and signing subkey. Store the revocation certificate separately. Record full fingerprints and recovery instructions outside the workstation. Before the first public signing, test recovery without Fort.

If you suspect exposure, stop promotion. Follow the [recovery and publication rules](apt-key-ceremony.md#recovery-and-publication-rules) to revoke a signing subkey offline or establish a new primary. Never rely on a compromised key to authenticate its replacement.
