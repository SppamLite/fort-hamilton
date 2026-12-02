# Fort Hamilton — Product and implementation brief

**Executable:** `fort` · **Tagline:** Your secrets. Your machine.

This brief defines the intended product and its design constraints, not the state of the code. See the [README](../README.md) for usage and the [roadmap and session handoff](roadmap.md) for what’s implemented and what’s next.

## Purpose

Fort is for applications that read configuration from environment variables or mounted secret files. It doesn’t depend on a particular application language or framework. It manages the same kind of key–value pairs you’d keep in a `.env` file, but stores them as encrypted SOPS JSON rather than dotenv.

The intended workflow is to edit a collection of environment variables, save it as standard SOPS-encrypted JSON, then open the project on another machine and unlock it with an authorized age private key. From there, `fort up` starts the project’s Compose services with only the secrets they opt into. The same encrypted file should work with the official SOPS CLI for the supported subset.

Fort is local-first: no telemetry, cloud account, remote secret storage, daemon, or systemd dependency. It ships as one executable with age and SOPS built in. Container operations target Podman with `podman-compose` as its provider, but editing secrets must not require either.

### Home-server deployment target

1. On the Debian stable server, pull the trusted prebuilt image with Cockpit or Podman. Pull and launch as the same rootless Linux user: Podman image and secret stores are separate per user and from rootful Podman. Fort should fail if the selected image is missing instead of building or pulling it implicitly.
2. Copy the trusted `compose.yaml` and one encrypted file (`*.sops.json` or `sops.json`) to a dedicated project directory on the server. Keep the age identity separate; do not put it in the project or on the command line.
3. In an interactive server terminal, change to the project directory and run `fort up`. Review and confirm the files, then paste the age key (hidden by default) or enter a visible recovery-file path prefixed with `@`. Use `Ctrl+R` to reveal or hide the input. Fort stages only the values the services opt in to and starts the stack detached through `podman-compose`.

The CLI workflow is verified locally on Fedora; the Debian deployment target still needs verification. Cockpit is optional and is not part of Fort’s runtime boundary.

## Product scope

- **Project home:** Show the current project, selected encrypted and Compose files, Podman availability, and provider status. Discover `compose.yaml` and exactly one `*.sops.json` or `sops.json` in the current directory; do not guess between encrypted files. Checking provider availability must not start containers.
- **Secrets editor:** Create, add, edit, rename, search, and remove entries in a flat key–value document. Enforce environment-variable names (`^[A-Za-z_][A-Za-z0-9_]*$`); reject duplicates, reserved SOPS names, and NUL bytes. Preserve empty strings, whitespace, and multiline values. Show unsaved changes and confirm removal or discard.
- **Identities:** Generate native age X25519 key pairs, accept a pasted private key or a recovery file to unlock, and derive a public recipient from a private key. Support one or more public recipients for new documents. Private key export requires an explicit action and recovery guidance; losing all authorized identities makes recovery impossible. Ordinary edits must not rotate recipients. Future rotation must explain that removing a recipient does not revoke access to historical ciphertext.
- **Compose:** Select `podman-compose` explicitly, without relying on Podman's default provider order. Confirm the project and operation before running it. For Launch, suppress implicit `.env` loading, show sanitized progress, and distinguish a successful launch from application health. Status and Stop should work without unlocking where the provider allows it. No forced removal or volume deletion by default.

Compose definitions [opt in to individual keys](compose-secrets.md). Fort uses external Podman secret references instead of interpolating decrypted values in `environment:`. A mounted file suits apps that can read one; use the `podman-compose`-specific `type: env` option for images that only read environment variables.

## Terminal design

Use Go with Charm’s Bubble Tea, Bubbles, and Lip Gloss. Keep the UI keyboard-first, with a dark charcoal base, purple accents, and semantic green, amber, and red. Pair color with text or symbols. Use the existing [TUI styles](../internal/tui/view.go) as the reference; preserve readable spacing and clear focus on small terminals and after resize.

Keep values and pasted private keys masked by default. Recovery-file paths are visible as typed; the `fort up` prompt recognizes them by the `@` prefix. Let users reveal hidden inputs explicitly, only in the active alternate-screen view. Handle paste and horizontal navigation without echoing the input in errors. Consistent shortcuts matter more than adding new controls: `Ctrl+R` reveals, `Ctrl+S` saves, and `Esc` backs out or cancels.

## Architecture

| Boundary | Responsibility |
| --- | --- |
| [`cmd/fort`](../cmd/fort) | Parse CLI arguments and wire discovery, the store, and interactive `fort up`. |
| [`internal/tui`](../internal/tui) | Editor and project home, plus the standalone `fort up` unlock prompt. Owns views, keyboard handling, and UI state. |
| [`internal/app`](../internal/app) | Editor use cases and session lifecycle, testable without a terminal. |
| [`internal/secrets`](../internal/secrets) | Flat string document validation and encrypted file storage. |
| [`internal/secrets/sops`](../internal/secrets/sops) | SOPS adapter and supported format/policy checks. Keep upstream types at this boundary. |
| [`internal/identity`](../internal/identity) | Native age identities and explicit recovery-file handling. |
| [`internal/project`](../internal/project) | Project discovery, the opt-in provider probe, and Compose operations over subprocesses. Fort validates and rewrites the opt-in secret references in memory; `podman-compose` interprets the resulting Compose definition and orchestrates services. |

Use the official `filippo.io/age` and `github.com/getsops/sops/v3` packages rather than reimplementing formats or cryptography. Only SOPS’s decryption package has a stable API; pin and review the dependency used for editing and verify interoperability in both directions. See [the SOPS patch](../README.md#the-sops-patch) for the current build constraint.

Pass the identity directly to the adapter without changing process-wide environment variables. If a future upstream API cannot avoid process-wide configuration, use a private helper subprocess of the same binary with a narrowly scoped environment, not an external encryption tool.

### Podman integration decision

For v0.1, use the local Podman CLI with `podman-compose`. Do not add Docker Compose, the Podman Go bindings, or a Podman API socket requirement. The [official Go bindings](https://pkg.go.dev/go.podman.io/podman/v6/pkg/bindings) are a client for the Podman API service; they do not interpret Compose files or change how `podman-compose` passes values to Podman.

Revisit the bindings only when a specific direct operation benefits from typed API access, such as inspecting known project containers or managing mounted Podman secrets. Keep any local rootless socket requirement scoped to that feature. Editing secrets must remain independent of Podman and its API service.

## Security contract

Fort is an encrypted configuration editor and launcher, **not** a runtime vault.

- Keep the canonical document in authenticated SOPS ciphertext. Write ciphertext to a restricted temporary file in the same directory, sync it, and replace atomically; check for concurrent changes. The [README](../README.md#compatibility-and-recovery) documents the storage and SOPS integrity limits.
- Reject unsupported nested data, non-string values, backends, key groups or thresholds, and selective-encryption policies instead of flattening them or weakening encryption. Preserve recipient policy on normal saves. Fail closed on decryption, integrity, or validation errors.
- Do not write decrypted secret values to temporary files for ordinary editing or launch. Do not put keys or values in argv, logs, errors, crash reports, or telemetry. Never persist pasted keys. Clear unlocked state on exit, lock, or cancellation and minimize plaintext lifetime; do not promise memory zeroization in Go. Screen sharing or recording can still capture an explicitly revealed field.
- Run subprocesses with `exec.CommandContext`, explicit argv, and an allowlist of necessary inherited runtime settings. Never pass the age identity to Podman or its descendants, or decrypted values to the provider’s environment. Prevent project values from overriding runtime controls such as `PATH`, `LD_PRELOAD`, `SOPS_AGE_KEY`, `CONTAINER_HOST`, `DOCKER_HOST`, and `COMPOSE_FILE`. Verify the handoff and secret lifecycle before supporting another provider version.
- Do not log raw provider output, rendered Compose configuration, or process environments. Use sanitized diagnostics, support rootless Podman, and never auto-elevate or invoke `sudo`. Make users aware when they are about to run Compose definitions that can grant host access.
- Ordinary Compose environment interpolation of decrypted values stays disabled while it leaks into argv. For native Podman secrets, stream values to `podman secret create <name> -` and pass names only to Compose. Podman’s default runtime secret store is access-controlled, not encrypted. A value exposed to a container may be read by authorized processes; unlocking gates Fort’s decryption, not future restarts. Follow the [ownership, replacement, and cleanup rules](compose-secrets.md); never overwrite or delete an unrelated user secret.
- Recommend protected private-key backups, keeping recovery files out of the project, and distinct files and identities for sandbox and production where appropriate. Use only dummy credentials in tests, examples, and screenshots.

## Distribution

Target Linux amd64 and arm64 first; consider macOS after testing. Aim for a CGO-disabled binary and verify actual linkage and runtime behavior on Debian and Alpine before claiming portability. Keep dependencies pinned and use the Make targets for builds and verification. Ship checksums, dependency/license notices, and supported Compose provider information with releases.

## Out of scope for v0.1

Docker Engine, Docker Compose (including as a Podman provider), Kubernetes, cloud KMS, centralized secrets or team accounts, remote management, a daemon, structured YAML editing, custom cryptography, automatic private-key persistence, and deployment orchestration.

Later candidates include dotenv import/export (never silently modify the source), explicit recipient rotation, profiles, more headless commands, and encrypted backups.

## References

- [age Go API](https://pkg.go.dev/filippo.io/age)
- [SOPS documentation](https://getsops.io/docs/) and [decryption API](https://pkg.go.dev/github.com/getsops/sops/v3/decrypt)
- [Podman Compose](https://docs.podman.io/en/latest/markdown/podman-compose.1.html) and [Podman secrets](https://docs.podman.io/en/latest/markdown/podman-secret-create.1.html)
- [Charm](https://charm.land/)

**Guiding principle:** Fort Hamilton owns the user experience, not the encryption format or container runtime.
