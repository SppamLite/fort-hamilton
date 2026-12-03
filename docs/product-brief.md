# Fort Hamilton: Product and implementation brief

Executable: `fort`. Tagline: Your secrets. Your machine.

This brief defines the intended product and its design constraints, not the current state of the code. Read the [README](../README.md) for current usage and the [roadmap and session handoff](roadmap.md) for what is implemented and what comes next.

## Purpose

Fort manages secrets for applications that read configuration from environment variables or mounted secret files. It works with any application language or framework. It manages the same key-value pairs that a `.env` file holds, but stores them as encrypted SOPS JSON instead of plaintext dotenv.

The core workflow is direct. You edit environment variables locally, save them as standard SOPS JSON, and open the project on another machine with an authorized age private key. From there, `fort up` starts Compose services with only the secrets that they opt into. The official SOPS CLI can open and decrypt the same file for the supported subset.

Fort is local-first. It requires no telemetry, cloud account, remote secret store, background daemon, or systemd unit. It ships as one executable with age and SOPS compiled in. Container commands target Podman with `podman-compose`, and editing secrets never requires either tool.

### Home-server deployment target

Deploy a project to a Debian stable home server in three steps:

1. Pull the trusted prebuilt image on the server with Cockpit or Podman. Run the pull and `fort up` as the same rootless (non-root) Linux user. Podman stores images and secrets per user and keeps them separate from rootful Podman. Fort must fail if an image is missing instead of pulling or building it.
2. Copy the trusted `compose.yaml` and one encrypted file (`*.sops.json` or `sops.json`) into a dedicated project directory on the server. Keep the age private key outside the project directory, and never pass it on the command line.
3. Open an interactive terminal in the project directory and run `fort up`. Review and approve the files, then paste the age key or enter `@` followed by the recovery-file path. Fort stages only opted-in values and starts the stack detached (in the background) through `podman-compose`.

The CLI workflow passed local tests on Fedora. The Debian deployment target still needs server-side testing. Cockpit is optional and sits outside the Fort runtime boundary.

## Product scope

### Project home

The home screen displays the current project directory, the selected encrypted file, the `compose.yaml` file, Podman status, and Compose provider status. Fort discovers `compose.yaml` and one `*.sops.json` or `sops.json` file in the current directory. It never guesses between multiple encrypted files. Testing provider availability must never start containers.

### Secrets editor

The editor creates, adds, edits, renames, searches, and removes entries in a flat key-value document. It enforces environment variable names (`^[A-Za-z_][A-Za-z0-9_]*$`) and rejects duplicates, reserved SOPS names, invalid UTF-8, and NUL bytes. It preserves empty strings, whitespace, and multiline values. It indicates unsaved edits and requires approval before removing a row or discarding changes.

### Identities

Fort generates native age X25519 key pairs and derives a public recipient from a private key. It unlocks files from a pasted private key or a recovery file. New documents support one or more public recipients. Exporting a private key requires an explicit user action and shows recovery guidance, because losing every authorized private key makes recovery impossible.

Ordinary edits must keep the existing recipient list unchanged. Any future recipient rotation feature must explain that removing a recipient does not revoke access to older ciphertext (encrypted data).

### Compose operations

Fort selects `podman-compose` explicitly and never relies on the default provider order in Podman. Users must review and approve the project and operation before execution. Launch disables implicit `.env` loading, prints sanitized status lines, and separates launch success from application health.

Status and Stop must work without unlocking secrets whenever the provider allows it. Fort must not force container removal or delete volumes by default.

Compose files [opt in to individual SOPS keys](compose-secrets.md). Fort passes external Podman secret references to Compose instead of interpolating decrypted values under `environment:`. Use mounted secret files when an application reads files, or use the `podman-compose` `type: env` extension when an image reads only environment variables.

## Terminal design

Fort uses Go with Charm Bubble Tea, Bubbles, and Lip Gloss. The interface is keyboard-first with a dark charcoal background, purple accents, and green, amber, and red status indicators. Every color indicator pairs with text or a symbol. Use [`internal/tui/view.go`](../internal/tui/view.go) as the visual reference, and keep spacing and focus clear on small terminals and after resize.

Secret values and pasted private keys start masked by default. Recovery-file paths stay visible as typed, and the `fort up` prompt detects them by the `@` prefix. Users can reveal hidden text on demand, only inside the active alternate terminal screen. Paste and horizontal cursor movement must work without printing secret input in errors. Keep shortcuts consistent across screens: `Ctrl+R` toggles visibility, `Ctrl+S` saves, and `Esc` goes back or cancels.

## Architecture

| Package | Responsibility |
| --- | --- |
| [`cmd/fort`](../cmd/fort) | Parses CLI arguments and connects discovery, encrypted storage, the TUI, and interactive `fort up`. |
| [`internal/tui`](../internal/tui) | Implements the project home, secrets editor, and standalone `fort up` unlock prompt with views, keys, and UI state. |
| [`internal/app`](../internal/app) | Implements editor workflows and session lifecycle without requiring a terminal. |
| [`internal/secrets`](../internal/secrets) | Enforces flat document rules and manages atomic encrypted file storage. |
| [`internal/secrets/sops`](../internal/secrets/sops) | Adapts upstream SOPS for the supported format and policy subset and keeps upstream SOPS types in this package. |
| [`internal/identity`](../internal/identity) | Manages native age identities and explicit recovery-file reads and writes. |
| [`internal/project`](../internal/project) | Discovers project files, probes `podman-compose`, rewrites opt-in Compose YAML in memory, and runs Podman subprocesses. |

Use the official `filippo.io/age` and `github.com/getsops/sops/v3` packages instead of writing custom cryptography or SOPS parsers. Only the SOPS decryption package offers a stable Go API, so pin the dependency, review upgrades carefully, and test two-way CLI compatibility. Read [the SOPS patch](../README.md#the-sops-patch) for the current build requirement.

Pass age identities directly into the SOPS adapter without changing process environment variables. If a future upstream API requires process-wide environment configuration, run a private helper subprocess of the `fort` binary. Give that helper a restricted environment instead of calling an external tool.

### Podman integration decision

For v0.1, call the local Podman CLI with `podman-compose`. Do not add Docker Compose, the Podman Go bindings, or a Podman API socket dependency. The [official Podman Go bindings](https://pkg.go.dev/go.podman.io/podman/v6/pkg/bindings) talk to the Podman API service. They do not parse Compose files or change how `podman-compose` passes arguments to Podman.

Reconsider the Go bindings only when a direct feature benefits from typed API calls. Examples include inspecting known project containers or managing Podman secrets directly. Keep any socket requirement limited to that feature. Secret editing must remain independent of Podman and its API service.

## Security contract

Fort is an encrypted configuration editor and launcher. It is not a runtime vault.

### Storage and SOPS integrity

Keep the canonical document in authenticated SOPS ciphertext. Write ciphertext to a `0600` temporary file in the same directory, flush it to disk, and replace the target atomically after testing for concurrent edits. Read [Compatibility and recovery](../README.md#compatibility-and-recovery) for storage and SOPS integrity limits.

Reject nested structures, non-string values, unsupported backends, explicit key groups or thresholds, and selective-encryption policies instead of weakening encryption. Keep the recipient policy unchanged on ordinary saves. Fail closed on every decryption, integrity, or rule failure.

### Memory, logs, and terminal handling

Never write decrypted values to temporary files during editing or launch. Never place keys or secret values in command-line arguments, logs, error messages, crash output, or telemetry. Never save a pasted private key.

Clear unlocked state when a session exits, locks, or cancels, and keep plaintext lifetime short. Do not promise memory zeroization in Go, because the Go runtime can copy memory. Warn users that screen sharing or recording tools can capture any revealed field.

### Subprocesses and Podman secrets

Run subprocesses with `exec.CommandContext`, explicit argument lists, and an allowlist of required runtime environment variables. Never pass an age identity to Podman or child processes, and never place decrypted values in the Compose provider environment. Block project values from overriding runtime controls such as `PATH`, `LD_PRELOAD`, `SOPS_AGE_KEY`, `CONTAINER_HOST`, `DOCKER_HOST`, and `COMPOSE_FILE`. Test secret handoff and cleanup behavior before adding support for a new provider version.

Never log raw provider output, rendered Compose YAML, or process environments. Emit sanitized status messages only. Support rootless Podman, and never elevate privileges or invoke `sudo`. Warn users before launching Compose files that can request host access.

Keep standard Compose environment interpolation disabled for SOPS values while it exposes values in command-line arguments. Stream native Podman secret values to `podman secret create <name> -` over stdin, and pass only generated names to Compose. The default Podman secret store is access-controlled, not encrypted. Authorized processes inside a container can read any secret mounted into it, and unlocking gates Fort decryption rather than later container restarts. Follow the [Compose secrets lifecycle rules](compose-secrets.md), and never overwrite or remove an unrelated user secret.

### User operational hygiene

Guide users to back up private keys outside project directories. Recommend separate encrypted files and identities for sandbox and production environments. Use only dummy credentials in tests, examples, and screenshots.

## Distribution

Target Linux `amd64` and `arm64` first, and evaluate macOS only after testing. Build static binaries with CGO disabled, and test actual linkage and runtime behavior on Debian and Alpine before claiming portability. Pin dependencies and use the Make targets for builds and tests. Publish checksums, license and dependency notices, and supported Compose provider versions with each release.

## Out of scope for v0.1

These items are out of scope for v0.1:

- Docker Engine, Docker Compose (including as a Podman provider), and Kubernetes.
- Cloud KMS (key management service), centralized secret servers, team accounts, remote management, and background daemons.
- Structured YAML editing, custom cryptography, automatic private-key storage, and deployment orchestration.

Future candidates include dotenv import and export without modifying the source file, explicit recipient rotation, profiles, additional headless CLI commands, and encrypted backups.

## References

Read these upstream references for the underlying libraries and tools:

- [age Go API](https://pkg.go.dev/filippo.io/age)
- [SOPS documentation](https://getsops.io/docs/) and [SOPS decryption API](https://pkg.go.dev/github.com/getsops/sops/v3/decrypt)
- [Podman Compose documentation](https://docs.podman.io/en/latest/markdown/podman-compose.1.html) and [Podman secret create documentation](https://docs.podman.io/en/latest/markdown/podman-secret-create.1.html)
- [Charm libraries](https://charm.land/)

Guiding principle: Fort Hamilton owns the user experience, not the encryption format or the container runtime.
