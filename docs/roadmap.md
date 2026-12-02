# Roadmap and session handoff

Start here when resuming work. The [README](../README.md) describes what users can do today; the [product brief](product-brief.md) records the longer-lived scope, architecture, and security decisions. Update this roadmap when the next task changes, and update the README when user-facing behavior changes.

## Current state

| Area | Status | Where to look |
| --- | --- | --- |
| Crypto and storage | Implemented: native age X25519, authenticated flat SOPS JSON, recipient-preserving edits, atomic ciphertext saves, and checks for concurrent external changes. | [`internal/secrets`](../internal/secrets), [`internal/identity`](../internal/identity) |
| TUI and recovery | Implemented: create, unlock, search, edit, and save; generate a recovery file or unlock with a file or pasted key; inspect a public recipient; reveal pasted keys and individual values on request. Creating with existing public recipients is available through `fort init --recipient`, not through the TUI. | [`internal/tui`](../internal/tui), [`internal/app`](../internal/app), [`cmd/fort`](../cmd/fort) |
| Podman Compose | Discovery and an opt-in `podman-compose` probe are implemented. Launch, Status, and Stop are unavailable. Launch confirmation, one-shot unlock, and subprocess handling are covered by tests with fakes. | [`internal/project`](../internal/project), [`internal/tui/launch.go`](../internal/tui/launch.go) |
| Build and distribution | Local Linux builds and a GitHub Actions workflow for amd64 and arm64 builds, tag-based publishing, and SHA-256 checksums. Hosted branch builds have run; tagged binary publication still needs verification. | [`Makefile`](../Makefile), [`build-release.yml`](../.github/workflows/build-release.yml), [release process](releases.md) |

Local baseline: `make check`, `make test-interop`, and `make build` passed. The Linux amd64 binary was verified to be statically linked. The TUI and both `fort init` paths have been smoke-tested locally. This is not a CI result or an arm64 runtime check.

## Distribution follow-up

- [ ] Confirm the first hosted workflow run and verify tagged assets on GitHub by following the [release process](releases.md). Review the project license and dependency notices before the first public tag.
- [ ] Run the binaries on Debian and Alpine, including native arm64. Add `make vuln` to CI with a pinned `govulncheck` as a separate check.

## Next product milestone: safe Podman Compose Launch

**Ordinary Compose interpolation is blocked.** `make test-compose-argv` confirmed argv exposure for both `${VAR}` mappings and name-only entries in `podman-compose` 1.6.0 and upstream commit [`8063dae`](https://github.com/containers/podman-compose/commit/8063daedbddaab033002f018b3226c7b84a36258). It uses a stub Podman, so no images are pulled or containers started. Keep this check separate from the runtime-secrets experiment.

**Promising path:** The [Podman runtime secrets fixture](../examples/podman-secrets-smoke/) passed on rootless Podman 6.2.1 with `podman-compose` 1.6.0. It used a pre-pulled BusyBox image and streamed dummy values into the Podman secret store. BusyBox received both a mounted secret and a `type: env` secret without either value appearing in delegated Podman argv. The fixture is not wired into Fort. No Docker Compose fallback or Podman Go bindings for v0.1; see the [integration decision](product-brief.md#podman-integration-decision).

1. **Next: repeat on Debian stable.** Record `podman --version` and `podman-compose version`, pre-pull the image in the same rootless store Fort will use, and run `sh examples/podman-secrets-smoke/smoke.sh`. Confirm both delivery modes and cleanup. Do not assume Fedora's result applies to Debian's packaged provider.
2. **Design the opt-in mapping and secret lifecycle.** Specify how the trusted Compose file maps SOPS keys to Podman secret names and container targets. Handle collisions without overwriting unrelated secrets; define how updates, cancellation, cleanup, and container recreation work before introducing real values.
3. **Wire up the planned [`fort up -d` workflow](product-brief.md#home-server-deployment-target).** Reuse confirmation and one-shot unlock, keep the identity and values out of Compose’s environment, require pre-pulled images, and test the end-to-end launch and failure paths. Until then, Launch remains disabled.

After Launch, implement **Status** and **Stop** over the same provider boundary. Prefer operations that don’t need an identity. If the provider requires secrets for Compose interpolation, explain why before asking for the key. Never request volume deletion or forced removal by default.

## Release prep

- Release prep: test terminal sizes and keyboard flows, record supported provider versions, and smoke-test the launcher on target environments.
- Leave dotenv import/export, recipient rotation, and other [post-MVP ideas](product-brief.md#out-of-scope-for-v01) out of the first launch slice.
