# APT distribution plan

Fort does not publish an APT repository yet. Use the [verified release downloads](../README.md#linux-release-download) to install Fort. The [local APT tests](releases.md#test-a-local-apt-repository) use disposable keys and seven-day metadata. Never publish their output.

## One site, two release channels

Use GitHub Pages in `SppamLite/fort-hamilton` for a minimal homepage, public keys, and Debian packages. Start with a testing channel for Debian 13 (`trixie`) on `amd64`. Keep release candidates out of the future stable channel. Each channel needs its own repository URL and `.sources` file.

GitHub Releases remains the source of the packages. Keep the verified portable archive available even when Pages or APT is unavailable.

## From a release to APT

Promotion means selecting an existing release for a channel. Publishing a GitHub release does not automatically promote it.

1. On the maintainer workstation, download the `.deb` and its proofs from the immutable release. Verify the release attestation, Cosign signature, and package checksum. Match the build provenance to the expected workflow, tag, and commit.
2. Generate the package indexes from those exact bytes. Review the package name, version, architecture, and channel before signing. Sign `Release` locally to produce `InRelease` and `Release.gpg`.
3. The Pages workflow must verify the signatures against a previously trusted public key. It must match the indexes and packages to the signed hashes. Stop deployment on any mismatch or expired metadata.
4. Deploy the complete site together. A homepage edit must preserve the signed repository files without regenerating or signing them. Keep package binaries out of Git history.

The workflow needs a durable copy of the signed metadata and a record of which release supplies each package. Decide how to transfer and retain these files before enabling Pages. Never send private keys to GitHub.

## Proposed signing policy

Use a dedicated Ed25519 OpenPGP identity. Keep it separate from personal Git signing keys and application age identities.

| Item | Proposed lifetime | Responsibility |
|---|---|---|
| Primary key | 5 years | Keep offline. Use it to certify and revoke signing subkeys. |
| Signing subkey | 1 year | Keep on the maintainer workstation. Use it to sign APT metadata. |
| Signed metadata | 90 days | Review and renew by day 60, even without a new Fort release. |

A renewal updates the dates and signatures, not the package bytes. Schedule a reminder for each channel. Allow time to replace keys before they expire. If metadata expires, publish fresh signed metadata. Do not disable APT freshness checks.

## Client trust and key replacement

Embed the public key in `Signed-By` in the deb822 `.sources` file. Before installing it, compare the entire file against a digest from an independently trusted recovery record. A fingerprint on the same site alone cannot protect a first install if the site is compromised.

APT does not refresh an embedded key when the website changes. Before switching subkeys, distribute an authenticated `.sources` update that includes both signing subkeys. Test the transition on an existing client and a fresh client. Document recovery for clients that miss the update.

## Recovery

Keep encrypted offline backups of the primary key and signing subkey. Store the revocation certificate separately. Record the full fingerprints and recovery instructions outside the workstation. Test restoration without Fort before signing the first public repository.

If a signing subkey might be compromised, stop promotion. Use the offline primary key to revoke the subkey and certify its replacement. Distribute the updated public key through an independently trusted channel. If the primary key is compromised, establish a new trust root. Do not rely on the compromised key to authenticate its replacement.
