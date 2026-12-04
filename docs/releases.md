# Releasing Fort

The [GitHub Actions workflow](../.github/workflows/build-release.yml) publishes a release when you push a version tag. A tag such as `v0.1.0-rc.1` marks a version for testing before general release. If you run the workflow manually, it does not publish a release.

## Prepare and publish

1. Merge the workflow and release changes into `master`.
2. Make sure that CI passes on the commit you plan to release.
3. If the release is public, review the project license and third-party notices.
4. Run the [Podman launch smoke test](../examples/podman-secrets-smoke/) on a supported Linux host that runs Podman without root. CI does not run this test.
5. From the repository root, create a tag with a message on the commit you tested. Push only that tag. For example:

   ```sh
   git tag -a v0.1.0-rc.1 -m 'Fort v0.1.0-rc.1'
   git push origin refs/tags/v0.1.0-rc.1
   ```

6. When the workflow finishes, make sure that all three files appear on [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases).
7. Follow the [Linux release download instructions](../README.md#linux-release-download) to test the published files.

## What the workflow builds and publishes

The release job publishes three files:

- `fort-linux-amd64.tar.gz`: Contains the statically linked Linux `amd64` `fort` binary with the tag embedded in `fort --version`.
- `fort-linux-arm64.tar.gz`: Contains the statically linked Linux `arm64` `fort` binary with the tag embedded in `fort --version`.
- `SHA256SUMS`: Lists the SHA-256 digests of the two release archives.

A SHA-256 checksum detects download corruption or mismatches against the published archives. It does not independently authenticate the publisher.

The workflow builds the `arm64` binary on an `amd64` machine. Test it on an `arm64` machine.

## If publishing fails

If publishing fails and leaves an incomplete draft release, inspect that draft before retrying. Do not replace assets on a published release to fix a bad binary. Tag and publish a new version instead.
