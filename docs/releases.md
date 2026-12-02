# Releasing Fort

The [GitHub Actions workflow](../.github/workflows/build-release.yml) runs checks and builds on pull requests, pushes to `master`, and manual runs. Pushing a version tag such as `v0.1.0` also publishes a GitHub Release if all checks and both builds pass. Tags with a suffix such as `v0.1.0-rc.1` are published as prereleases. A manual workflow run does not publish.

## Before tagging

1. Land the workflow and the release changes on `master`, and confirm that the checks pass on the commit you intend to tag.
2. Review the project license and dependency redistribution notices before making a public release. Run the [Podman launch smoke test](../examples/podman-secrets-smoke/) separately on a supported rootless host; the release workflow does not run it.
3. Tag the intended commit and push just that tag. For example, for a release candidate:

   ```sh
   git tag -a v0.1.0-rc.1 -m 'Fort v0.1.0-rc.1'
   git push origin refs/tags/v0.1.0-rc.1
   ```

4. Check the Actions run and confirm the three assets are visible on [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases). Follow the [download instructions](../README.md#linux-release-download) against the published artifacts.

## What the workflow publishes

- `fort-linux-amd64.tar.gz` and `fort-linux-arm64.tar.gz`, each containing one `fort` executable with the tag in `fort --version`.
- `SHA256SUMS`, calculated over the exact archives attached to the release. A checksum detects mismatches with the published archive; it does not independently authenticate the publisher.

The workflow reads the Go version from the root [`go.mod`](../go.mod). Both architectures use `make build`, which applies Fort’s pinned SOPS patch and disables CGO. CI checks both ELF architectures and static linkage and runs the amd64 binary’s help and version commands. Arm64 is cross-built; native runtime testing is separate. CI runs `make check`, including the version of `golangci-lint` pinned in `Makefile` and the official SOPS CLI interoperability test using the SOPS version pinned in `go.mod`.

Only the publishing job can write releases, using GitHub’s automatic token; no custom secret is needed. The job requires the tag to exist and does not overwrite assets on a published release. If publishing fails and leaves an incomplete draft, inspect it before retrying. For corrections to an already published binary, use a new version rather than replacing the download.
