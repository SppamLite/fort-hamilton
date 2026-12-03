# Roadmap and session handoff

Read this document first when resuming work on Fort Hamilton. The [README](../README.md) documents current user behavior, and the [product brief](product-brief.md) records long-term scope, architecture, and security decisions. Update this roadmap when the active task changes, and update the README when user-facing behavior changes.

## Current state

| Area | Status | Where to look |
| --- | --- | --- |
| Crypto and storage | Implemented. Supports native age X25519, authenticated flat SOPS JSON, recipient-preserving edits, atomic ciphertext saves, and concurrent change detection. | [`internal/secrets`](../internal/secrets), [`internal/identity`](../internal/identity) |
| TUI and recovery | Implemented. Supports secret creation, unlock, search, edits, and saves, plus recovery-key export, public-recipient inspection, and optional value display. Creating files for existing public recipients works only through `fort init --recipient`. | [`internal/tui`](../internal/tui), [`internal/app`](../internal/app), [`cmd/fort`](../cmd/fort) |
| Podman Compose | Implemented for CLI launch. `fort up` discovers `compose.yaml` and one SOPS file, asks for approval, and starts services detached with native Podman secrets. The TUI only probes provider status, and Status and Stop are not implemented yet. | [`cmd/fort/up_linux.go`](../cmd/fort/up_linux.go), [`internal/project`](../internal/project), [`internal/tui/unlock_prompt.go`](../internal/tui/unlock_prompt.go) |
| Examples | Implemented. The Go [Secret API](../examples/secret-api/) builds a local image, mounts a public demo token, and shows health, authentication, and token rotation. Fort and this example require Go 1.27.4 or newer. | [`examples`](../examples) |
| Build and distribution | Implemented in CI. Local Linux builds and a GitHub Actions workflow build `amd64` and `arm64` binaries, publish on version tags, and generate SHA-256 checksums. Hosted branch builds ran, and tagged binary publication still needs testing. | [`Makefile`](../Makefile), [`build-release.yml`](../.github/workflows/build-release.yml), [release process](releases.md) |

Local baseline: `make check`, `make test-interop`, and `make build` passed on Linux `amd64`. The `amd64` binary is statically linked, and the TUI plus both `fort init` modes passed local smoke tests. These results do not cover CI or native `arm64` execution.

## Distribution follow-up

Complete these distribution tasks next:

- [ ] Test tagged release assets on GitHub by following the [release process](releases.md).
- [ ] Review the project license and dependency notices before publishing the first public release tag.
- [ ] Run the built binaries on Debian and Alpine on both `amd64` and native `arm64`.
- [ ] Add `make vuln` to CI as a separate job with a pinned `govulncheck` version.

## Podman Compose launch and follow-up

### Blocked interpolation path

Ordinary Compose environment interpolation remains disabled. The test `make test-compose-argv` proved that `${VAR}` mappings and name-only entries leak values into command-line arguments. This leak occurs in `podman-compose` 1.6.0 and upstream commit [`8063dae`](https://github.com/containers/podman-compose/commit/8063daedbddaab033002f018b3226c7b84a36258). That test uses a stub Podman executable, so it pulls no images and starts no containers. Keep it separate from the runtime secrets tests.

### Tested native secrets path

The command `fort up` implements the [Compose secrets opt-in and lifecycle](compose-secrets.md). The test `make test-fort-up` runs the built binary on Fedora with rootless Podman 6.2.1, `podman-compose` 1.6.0, and a pre-pulled BusyBox image. It tests these behaviors:

- Rejection of missing or ambiguous project files.
- Unlock with a masked pasted key or a visible recovery-file path.
- Delivery of only the selected mounted and environment values, with no values in delegated Podman arguments or environment variables.
- Preflight failure on a missing image without disrupting a running stack.
- Secret rotation, old-generation pruning, and container restart without an age key.

No Docker Compose fallback or Podman Go bindings are planned for v0.1. Read the [Podman integration decision](product-brief.md#podman-integration-decision) for the reasoning.

The [Secret API](../examples/secret-api/) also passed end-to-end testing with Fort and Podman. The public health route returned `200`. The protected route returned `401` without the right token and `200` with it. Token rotation invalidated the old token. The container name stayed intact across a relaunch after a live rename. The CLI unlock prompt also passed PTY (pseudoterminal) tests for masked paste, visible `@` paths, `Ctrl+R` display toggling, and terminal restoration on cancel.

Continue development on the tested Fedora environment. The Debian packaged runtime still needs testing, though it does not block local development. Run future server tests with a built `fort` binary and deployment files, not a full repository checkout.

### Next tasks

Implement Status and Stop next with the generated Fort project name. Both commands must work without unlocking secrets whenever the provider allows it. Neither command can request volume deletion or forced container removal by default. If you add container launch to the TUI later, reuse the same runtime planner and unlock prompt.

## Release preparation

Complete these steps before the first public release:

- Test different terminal sizes and keyboard flows across the TUI.
- Record the tested `podman-compose` and Podman versions in the release notes.
- Smoke-test `fort up` on target Linux distributions.
- Keep dotenv import and export, recipient rotation, and other [post-v0.1 ideas](product-brief.md#out-of-scope-for-v01) out of this release.
