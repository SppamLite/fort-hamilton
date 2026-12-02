# Roadmap and session handoff

Start here when resuming work. The [README](../README.md) describes what users can do today; the [product brief](product-brief.md) records the longer-lived scope, architecture, and security decisions. Update this roadmap when the next task changes, and update the README when user-facing behavior changes.

## Current state

| Area | Status | Where to look |
| --- | --- | --- |
| Crypto and storage | Implemented: native age X25519, authenticated flat SOPS JSON, recipient-preserving edits, atomic ciphertext saves, and checks for concurrent external changes. | [`internal/secrets`](../internal/secrets), [`internal/identity`](../internal/identity) |
| TUI and recovery | Implemented: create, unlock, search, edit, and save; generate a recovery file or unlock with a file or pasted key; inspect a public recipient; reveal pasted keys and individual values on request. Creating with existing public recipients is available through `fort init --recipient`, not through the TUI. | [`internal/tui`](../internal/tui), [`internal/app`](../internal/app), [`cmd/fort`](../cmd/fort) |
| Podman Compose | `fort up` discovers `compose.yaml` and a single SOPS file, confirms the launch, and starts services detached with native Podman secrets. The unlock prompt shows recovery-file paths, masks pasted keys by default, and toggles visibility with `Ctrl+R`. The TUI only probes provider availability; Status and Stop are not implemented. | [`cmd/fort/up_linux.go`](../cmd/fort/up_linux.go), [`internal/project`](../internal/project), [`internal/tui/unlock_prompt.go`](../internal/tui/unlock_prompt.go) |
| Examples | The self-contained Go [Secret API](../examples/secret-api/) builds a local image, mounts a public demo token, and shows health, authentication, and token rotation. Go 1.27.4 is the minimum for Fort and the sample. | [`examples`](../examples) |
| Build and distribution | Local Linux builds and a GitHub Actions workflow for amd64 and arm64 builds, tag-based publishing, and SHA-256 checksums. Hosted branch builds have run; tagged binary publication still needs verification. | [`Makefile`](../Makefile), [`build-release.yml`](../.github/workflows/build-release.yml), [release process](releases.md) |

Local baseline: `make check`, `make test-interop`, and `make build` passed. The Linux amd64 binary was verified to be statically linked. The TUI and both `fort init` paths have been smoke-tested locally. This is not a CI result or an arm64 runtime check.

## Distribution follow-up

- [ ] Verify tagged assets on GitHub by following the [release process](releases.md). Review the project license and dependency notices before the first public tag.
- [ ] Run the binaries on Debian and Alpine, including native arm64. Add `make vuln` to CI with a pinned `govulncheck` as a separate check.

## Podman Compose launch and follow-up

**Ordinary Compose interpolation is blocked.** `make test-compose-argv` confirmed argv exposure for both `${VAR}` mappings and name-only entries in `podman-compose` 1.6.0 and upstream commit [`8063dae`](https://github.com/containers/podman-compose/commit/8063daedbddaab033002f018b3226c7b84a36258). It uses a stub Podman, so no images are pulled or containers started. Keep this check separate from the runtime-secrets experiment.

**Native secrets path:** The [Compose opt-in and lifecycle](compose-secrets.md) are implemented by `fort up`. `make test-fort-up` exercises the built command on Fedora with rootless Podman 6.2.1, `podman-compose` 1.6.0, and a pre-pulled BusyBox image. It covers missing and ambiguous project files, both unlock methods, mounted and environment delivery, no values in delegated Podman argv or environment, preflight failure without disruption, rotation, pruning, and restart without an age key. No Docker Compose fallback or Podman Go bindings for v0.1; see the [integration decision](product-brief.md#podman-integration-decision).

The Secret API was also exercised through Fort with Podman: the public health route returned `200`; the protected route returned `401` without the correct token and `200` with it; rotation invalidated the old token. The readable container name survived a relaunch after a live rename. The CLI unlock prompt was checked in a PTY for masked paste, visible paths, `Ctrl+R` reveal and re-hide, and terminal restoration on cancel.

Continue development against the verified Fedora setup. Debian’s packaged runtime has not been tested, but a Debian smoke test is not a development prerequisite. Any later server-side verification should use a built `fort` binary and deployment files, not a repository checkout.

Next: implement **Status** and **Stop** using the Fort project name, without requiring an identity where possible. Never request volume deletion or forced removal by default. If launch is exposed in the TUI later, reuse the same runtime and unlock behavior.

## Release prep

- Release prep: test terminal sizes and keyboard flows, record supported provider versions, and smoke-test the launcher on target environments.
- Leave dotenv import/export, recipient rotation, and other [post-MVP ideas](product-brief.md#out-of-scope-for-v01) out of the first launch slice.
