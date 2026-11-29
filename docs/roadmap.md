# Roadmap and session handoff

Start here when resuming work. The [README](../README.md) describes what users can do today; the [product brief](product-brief.md) records the longer-lived scope, architecture, and security decisions. Update this roadmap when the next task changes, and update the README when user-facing behavior changes.

## Current state

| Area | Status | Where to look |
| --- | --- | --- |
| Crypto and storage | Implemented: native age X25519, authenticated flat SOPS JSON, recipient-preserving edits, atomic ciphertext saves, and checks for concurrent external changes. | [`internal/secrets`](../internal/secrets), [`internal/identity`](../internal/identity) |
| TUI and recovery | Implemented: create, unlock, search, edit, and save; generate a recovery file or unlock with a file or pasted key; inspect a public recipient; reveal pasted keys and individual values on request. Creating with existing public recipients is available through `fort init --recipient`, not through the TUI. | [`internal/tui`](../internal/tui), [`internal/app`](../internal/app), [`cmd/fort`](../cmd/fort) |
| Podman Compose | Discovery and an opt-in provider probe are implemented. Launch, Status, and Stop are still placeholders. | [`internal/project`](../internal/project), [`internal/tui/model.go`](../internal/tui/model.go) |
| Build and distribution | Local Linux builds and a GitHub Actions workflow for amd64 and arm64 builds, tag-based publishing, and SHA-256 checksums. The hosted publication path still needs its first run. | [`Makefile`](../Makefile), [`build-release.yml`](../.github/workflows/build-release.yml), [release process](releases.md) |

Local baseline: `make check`, `make test-interop`, and `make build` passed. The Linux amd64 binary was verified to be statically linked. The TUI and both `fort init` paths have been smoke-tested locally. This is not a CI result, an arm64 runtime check, or a rootless Podman integration test.

## Distribution follow-up

- [ ] Confirm the first hosted workflow run and verify tagged assets on GitHub by following the [release process](releases.md). Review the project license and dependency notices before the first public tag.
- [ ] Run the binaries on Debian and Alpine, including native arm64. Add `make vuln` to CI with a pinned `govulncheck` as a separate check.

## Next product milestone: Podman Compose launch

Implement **Launch** end to end before enabling Status or Stop. It should stay independent of the secrets editor: the launch path needs to decrypt once, not open an editing session.

- [ ] Confirm the project directory, selected encrypted file, and Compose file before unlocking or running anything. Use the existing provider probe and make clear that Compose definitions can grant host access.
- [ ] Reuse the masked-by-default unlock interaction. Authenticate the SOPS document and validate its environment entries before starting a process. Build the child environment from an explicit allowlist of inherited runtime settings plus validated project variables; reject control variables and collisions. Never pass the private identity to the container runtime.
- [ ] Run the resolved Podman executable with explicit arguments `compose -f <path> up -d` and the project directory as its working directory. No shell, no automatic elevation, and no raw provider output in the TUI or logs. Handle cancellation, including the delegated provider process, and drop plaintext references when done.
- [ ] Test argv, working directory, scoped environment, failure and cancellation with a fake executable. Smoke-test with dummy credentials under rootless Podman. Show launch success separately from app health, and document that injected values can remain visible in runtime metadata.

Then add **Status** and **Stop**. Prefer operations that don’t need an identity. If a provider requires secrets for Compose interpolation, explain why before asking for the key. Never request volume deletion or forced removal by default.

## After launch

- Release prep: test terminal sizes and keyboard flows, record supported provider versions, and smoke-test the launcher on target environments.
- Leave dotenv import/export, recipient rotation, mounted Podman secrets, and other [post-MVP ideas](product-brief.md#out-of-scope-for-v01) out of the first launch slice.
