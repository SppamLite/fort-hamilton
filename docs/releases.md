# Releasing Fort

The [GitHub Actions workflow](../.github/workflows/build-release.yml) publishes a release when you push a version tag. A tag such as `v0.1.0-rc.1` marks a version for testing before general release. If you run the workflow manually, it does not publish a release.

## Build a local snapshot

A snapshot is a test build of your working tree. It can include uncommitted changes. It does not publish a release or need a GitHub token.

Use a Linux `amd64` checkout with the [source build tools](../README.md#build-from-source), `curl`, `tar`, `gzip`, `sha256sum`, and `file`. The first run downloads GoReleaser OSS from GitHub. Make compares the archive with the SHA-256 digest in the `Makefile` before it extracts the tool into `.tools/`.

Move any files you need out of `dist/` first. Each run clears that directory. It leaves `./fort` alone.

```sh
make release-snapshot
```

Make runs GoReleaser with the same [SOPS patch](../README.md#the-sops-patch) as `make build`. Do not run GoReleaser directly. Before packaging, the build checks the executable format, static linking, `--help`, and `--version`.

In `dist/`, look for a portable `.tar.gz` archive, a Debian `.deb` package, an RPM package, and `SHA256SUMS`. The version includes `snapshot` and the short Git commit ID. Make verifies the checksums for all three files. These local packages are unsigned. Do not distribute them.

Both native packages install `/usr/bin/fort`. On Debian, `fort-validator` owns the same path. The Debian package declares this conflict. Do not remove `fort-validator` to test Fort. Use the portable archive instead.

## Before the first signed release

A repository administrator must [enable release immutability](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/establish-provenance-and-integrity/prevent-release-changes) under **Settings → General → Releases**. This setting locks the tag and assets of future releases only. The workflow checks the result **after publication**. It cannot enable the setting or undo publication.

Restrict creation, updates, and deletion of `v*` tags to trusted maintainers. Review changes to the release workflow before tagging. GitHub grants the signing job a short-lived identity for the tagged workflow. Cosign records the signing event in the public Sigstore transparency log. No private signing key goes into repository secrets.

## Prepare and publish

1. Merge the workflow and release changes into `master`.
2. Make sure that CI passes on the commit you plan to release.
3. If the release is public, review the project license and third-party notices.
4. Run the [Podman launch smoke test](../examples/podman-secrets-smoke/) on a Linux `amd64` host that runs Podman without root. CI does not run this test.
5. From the repository root, create a tag with a message on the commit you tested. Push only that tag. For example:

   ```sh
   git tag -a v0.1.0-rc.1 -m 'Fort v0.1.0-rc.1'
   git push origin refs/tags/v0.1.0-rc.1
   ```

6. On [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases), make sure that the release shows `Immutable` and all four files listed below.
7. Follow the [Linux release download instructions](../README.md#linux-release-download) to test the published files.

## What the workflow builds and publishes

Only version tag pushes to `SppamLite/fort-hamilton` can sign and publish. Pull requests, branch pushes, and manual runs do not sign or publish. The signing job waits for the tests and build. It verifies both signed records before the publishing job starts.

| File | Contents |
| --- | --- |
| `fort-linux-amd64.tar.gz` | Static Linux `amd64` executable. `fort --version` shows the tag. |
| `SHA256SUMS` | SHA-256 digest of the archive |
| `SHA256SUMS.sigstore.json` | Cosign signature and certificate for `SHA256SUMS` |
| `provenance.json` | GitHub build attestation, a signed record that links the archive to its workflow and source commit |

The GitHub CLI uploads all four assets to a draft before it publishes the release. GitHub creates a separate release attestation for immutable releases. The workflow verifies the archive against that record. The local GoReleaser packages are not part of this workflow.

## Verify the signed checksum

Use [Cosign 3](https://docs.sigstore.dev/cosign/system_config/installation/) to verify the archive without a GitHub login. Download the archive, `SHA256SUMS`, and `SHA256SUMS.sigstore.json` from the same release into an empty directory. In Bash, enter the exact tag you chose:

```bash
read -r -p 'Fort release tag (including v): ' tag
workflow=https://github.com/SppamLite/fort-hamilton/.github/workflows/build-release.yml
[[ $tag == v[0-9]* ]] &&
  cosign verify-blob --bundle SHA256SUMS.sigstore.json \
    --certificate-identity "$workflow@refs/tags/$tag" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    SHA256SUMS &&
  sha256sum --strict -c SHA256SUMS
```

Expect `Verified OK` and `fort-linux-amd64.tar.gz: OK`. If either step fails, stop. Only after both succeed, extract and install `fort`:

```sh
tar -xzf fort-linux-amd64.tar.gz fort &&
  install -Dm755 fort "$HOME/.local/bin/fort"
```

Cosign authenticates the checksum. For the separate release and build records, follow the [GitHub CLI instructions](../README.md#linux-release-download).

## If publishing fails

If the workflow fails, first find out whether GitHub published the release. Inspect any incomplete draft before retrying. If the last step fails after publication, investigate the repository setting and run `gh release verify-asset` again. Do not replace published assets. To correct a bad release, fix the cause and publish a new tag.
