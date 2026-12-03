# Releasing Fort

The [GitHub Actions workflow](../.github/workflows/build-release.yml) runs tests, lint, and Linux builds on pull requests, pushes to `master`, pushes of `v[0-9]*` tags, and manual runs. When you push a matching version tag such as `v0.1.0`, the workflow also publishes a GitHub Release after all tests, lint, and both builds pass.

Tags with a hyphen suffix such as `v0.1.0-rc.1` are published as prereleases. Manual workflow runs do not publish a release.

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

### Build and CI details

The workflow reads the Go version from [`go.mod`](../go.mod). Both architectures build with `make build`, which disables CGO (C interoperability) and applies the pinned SOPS patch.

The build job tests that each binary is a statically linked ELF executable for its target architecture (`x86-64` or `ARM aarch64`). On `amd64`, CI also runs `./fort --help` and tests that `./fort --version` prints `fort (<tag>)`. The `arm64` binary is cross-compiled on `amd64`, so native `arm64` runtime testing happens separately.

The `check` job installs the pinned `golangci-lint` version from `Makefile` and the pinned `sops` CLI version from `go.mod`. It then runs `FORT_REQUIRE_SOPS=1 make check` to execute Go tests, linters, module verification, and two-way SOPS CLI compatibility tests.

### Publishing safeguards

Only the `release` job has write permission for releases, and it uses the built-in `GITHUB_TOKEN` with no custom secrets. The workflow passes `--verify-tag` so the tag must exist before publishing, and `gh release create` does not overwrite assets on an existing release.

If publishing fails and leaves an incomplete draft release, inspect that draft before retrying. Do not replace assets on a published release to fix a bad binary. Tag and publish a new version instead.
