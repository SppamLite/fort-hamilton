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

**Start here: add a provider compatibility test, not another launcher.** The existing tests use fakes and verify only what Fort sends to the provider. `podman-compose` 1.6.0 puts resolved values in Podman’s argv for both `${VAR}` mappings and name-only service environment entries. Fort’s argument filtering can’t prevent that.

1. **Reproduce the blocker.** Run the real `podman-compose` against a disposable Compose fixture and a stub Podman executable that records argv. Use distinct dummy values for an explicit `${VAR}` mapping and a name-only entry. Record the provider version and confirm that the current provider fails the no-secrets-in-argv check. This step must not start containers.
2. **Verify a supported path.** Run the same check against a candidate `podman-compose` version or upstream fix. Pass only if no dummy value appears in any captured subprocess arguments. If no candidate passes, leave Launch disabled and track the provider fix. No Docker Compose fallback or Podman Go bindings for v0.1; see the [integration decision](product-brief.md#podman-integration-decision).
3. **Smoke-test before enabling Launch.** With the verified provider, run a disposable rootless stack and check that the expected dummy values reach the service without the age identity, ambient secrets, or the default `.env`. Confirm cancellation stops the delegated process, then wire up the existing confirmation and one-shot unlock flow. Document exactly which provider versions were verified.

After Launch, implement **Status** and **Stop** over the same provider boundary. Prefer operations that don’t need an identity. If the provider requires secrets for Compose interpolation, explain why before asking for the key. Never request volume deletion or forced removal by default.

## Release prep

- Release prep: test terminal sizes and keyboard flows, record supported provider versions, and smoke-test the launcher on target environments.
- Leave dotenv import/export, recipient rotation, mounted Podman secrets, and other [post-MVP ideas](product-brief.md#out-of-scope-for-v01) out of the first launch slice.
