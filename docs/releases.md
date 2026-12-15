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

6. When the workflow finishes, make sure that both files appear on [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases).
7. Follow the [Linux release download instructions](../README.md#linux-release-download) to test the published files.

## What the workflow builds and publishes

The workflow publishes `fort-linux-amd64.tar.gz` and `SHA256SUMS`. The archive contains the statically linked Linux `amd64` binary. `fort --version` shows the release tag.

`SHA256SUMS` contains the checksum for the archive. A checksum detects changes in a download. It does not prove who published the file.

## If publishing fails

If publishing fails and leaves an incomplete draft release, inspect that draft before retrying. Do not replace assets on a published release to fix a bad binary. Tag and publish a new version instead.
