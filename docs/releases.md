# Releasing Fort

Push a version tag to publish a release with the [GitHub Actions workflow](../.github/workflows/build-release.yml). A tag such as `v0.1.0-rc.1` publishes a prerelease. Manual workflow runs do not publish.

## Before tagging

Complete these steps from the repository root before you push a release tag:

1. Merge the workflow and release changes into `master`, and make sure that CI passes on the target commit.
2. Review the project license and third-party dependency notices before a public release.
3. Run the [Podman launch smoke test](../examples/podman-secrets-smoke/) on a supported rootless Linux host, because CI does not run it.
4. Create an annotated tag on the target commit and push only that tag. For example, for a release candidate:

   ```sh
   git tag -a v0.1.0-rc.1 -m 'Fort v0.1.0-rc.1'
   git push origin refs/tags/v0.1.0-rc.1
   ```

5. Open the GitHub Actions run and make sure that all three release assets appear on [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases).
6. Test the published files by following the [Linux release download instructions](../README.md#linux-release-download).

## What the workflow builds and publishes

The release job publishes three files:

- `fort-linux-amd64.tar.gz`: Contains the statically linked Linux `amd64` `fort` binary with the tag embedded in `fort --version`.
- `fort-linux-arm64.tar.gz`: Contains the statically linked Linux `arm64` `fort` binary with the tag embedded in `fort --version`.
- `SHA256SUMS`: Lists the SHA-256 digests of the two release archives.

A SHA-256 checksum detects download corruption or mismatches against the published archives. It does not independently authenticate the publisher.

The workflow cross-compiles `arm64` on `amd64`. Test the `arm64` binary on a native host.

## If publishing fails

If publishing fails and leaves an incomplete draft release, inspect that draft before retrying. Do not replace assets on a published release to fix a bad binary. Tag and publish a new version instead.
