# Fort Hamilton

**Your secrets. Your machine.**

Fort Hamilton (`fort`) is a local-first terminal editor for secrets used by applications that read configuration from environment variables, regardless of language or framework. It stores the key–value pairs you’d normally keep in a `.env` file as standard [SOPS](https://getsops.io/) JSON encrypted for [age](https://age-encryption.org/) recipients. You can open supported files with either Fort or the official SOPS CLI.

![Fort’s secrets editor showing three example environment variables with their values hidden](docs/fort-editor.png)

> **Current status:** Fort edits SOPS secrets, manages age recovery keys, and launches opted-in Compose projects with `fort up`. Launch is CLI-only, and Fort does not yet manage status or shutdown.

## Installation

### Linux release download

On [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases), choose a version and download its `SHA256SUMS` and the archive for your machine: `fort-linux-amd64.tar.gz` for `x86_64`, or `fort-linux-arm64.tar.gz` for `aarch64`.

From the download directory, verify the archive before extracting it (set `archive` to the file you downloaded):

```sh
archive=fort-linux-amd64.tar.gz
awk -v archive="$archive" '$2 == archive' SHA256SUMS | sha256sum --strict -c - &&
  tar -xzf "$archive" &&
  install -Dm755 fort "$HOME/.local/bin/fort"
```

Use the checksum file from the same release. It verifies the download against the published SHA-256 digest; it is not a signature. Make sure `$HOME/.local/bin` is on your `PATH` to run `fort` from any project. If no release is available yet, build from source.

### Build from source

Build from a Linux checkout with Go 1.27.4 or newer, Make, and Git:

```sh
make build
./fort --help
```

Fort has age and SOPS built in. You don’t need `age`, `sops`, or Podman installed to edit secrets. To install your local build:

```sh
install -Dm755 ./fort "$HOME/.local/bin/fort"
```

Use `make build` rather than plain `go build`; Fort requires a [small patch to its pinned SOPS dependency](#the-sops-patch).

## Try the examples

- [Secrets demo](examples/secrets/): edit dummy SOPS data in Fort or decrypt it with the official SOPS CLI. The example’s private key is intentionally public; never use it for real secrets.
- [Podman Compose smoke fixture](examples/compose-smoke/): check a provider for argument leaks without starting containers.
- [Secret API](examples/secret-api/): build and launch a small Go web service with a mounted SOPS token. The example includes its own public demo recovery file. Try a health check, a protected endpoint, and token rotation.
- [Podman runtime secrets smoke tests](examples/podman-secrets-smoke/): exercise `fort up`, rotation, and cleanup with a pre-pulled BusyBox image and dummy values.

## One directory per project

```text
projects/
├── bath-beach/
│   ├── compose.yaml
│   └── sandbox.sops.json
└── north-forest/
    ├── compose.yaml
    └── production.sops.json
```

Run `fort` or `fort up` from the project directory. Fort looks only in that directory for `compose.yaml` and exactly one `*.sops.json` or `sops.json`. If more than one filename matches, Fort won't choose between them. Keep different environments in separate directories. Rename older Compose filenames such as `compose.yml` to `compose.yaml`.

## The TUI

Run `fort` to edit the project's secrets. The editor also works without `compose.yaml` or Podman.

- **Create secrets** if there’s no encrypted file yet. Choose a path for the private recovery key outside the project, then add entries and save with `Ctrl+S`. Keep a separate backup of the recovery key.
- **Edit secrets** to unlock an existing file. Paste the private age key, or press `Ctrl+O` to open a recovery file. A key file from `age-keygen` works if it contains a single native X25519 identity.
- **Manage identities** to derive the public recipient from a pasted private key without saving the key.

Pasted private keys and secret values start hidden. Press `Ctrl+R` to reveal or hide them, and use `Home` or `End` to see either end of a long key. Avoid revealing keys or values while sharing or recording your terminal.

| In the editor | Key |
| --- | --- |
| Move between rows | `↑` / `↓` |
| Edit the selected row, including its name | `Enter` |
| Add a row | `Ctrl+N` |
| Find by variable name | `/` |
| Remove the selected row | `d` |
| Show or hide the selected value | `Ctrl+R` |
| Save changes | `Ctrl+S` |
| Go back | `Esc` |

For multiline values, paste the text as-is, or type `\n` for a newline.

### Check Podman Compose

[`podman compose`](https://docs.podman.io/en/latest/markdown/podman-compose.1.html) delegates to a separate provider. Install `podman-compose` if your Podman package does not include it. Press `r` to refresh discovery and check it. Fort runs `podman compose version` from outside the project with `podman-compose` explicitly selected; it never starts containers or falls back to Docker Compose. Neither package is needed to edit secrets.

The TUI check only reports provider availability. Use `fort up` to launch. Fort does not pass decrypted values into ordinary Compose interpolation, which can expose them in subprocess arguments.

## The CLI

Create an empty encrypted file without opening the TUI. Choose one of these commands per project directory:

```sh
# Generate a new age key pair and save the private recovery key.
fort init --save-key "$HOME/my-project.agekey"

# Or encrypt for an existing public age recipient instead.
fort init --file staging.sops.json --recipient "$AGE_RECIPIENT"
```

Set `AGE_RECIPIENT` to an existing **public** age recipient and repeat `--recipient` to authorize more than one. `init` never overwrites either output. `--file` names the new output; use the `.sops.json` suffix so `fort` and `fort up` can discover it in its directory.

### Launch with `fort up`

In a trusted Compose file, give each Fort-managed top-level secret an `x-fort-sops: KEY_NAME` declaration. A service opts in by referencing that alias under `secrets:` with an explicit target. The [Compose secrets guide](docs/compose-secrets.md) has a full example and explains naming, replacement, and cleanup.

```sh
cd projects/bath-beach
fort up
```

Review the discovered files and confirm. At the unlock prompt, type `@/path/to/project.agekey` to see the recovery-file path as you enter it, or paste your private age key. Keys start hidden; press `Ctrl+R` to reveal or hide the input, `Enter` to unlock, or `Esc` to cancel. Fort does not save the input. Revealed text stays in the temporary terminal view, but can still appear in screen recordings.

Services always start detached; `-d` is no longer needed. Launch targets local rootless Podman with `podman-compose` 1.6.0 and images that have already been built or pulled. It can recreate containers; it does not check application health. Podman keeps runtime secrets in its access-controlled, unencrypted store so containers can restart without the age identity.

## Compatibility and recovery

- **Supported SOPS files:** A flat JSON object of environment variable names and string values, with one or more native age X25519 recipients in the default key group. Fort preserves empty strings, whitespace, and multiline values. It rejects nested data, non-string values, selective encryption, active non-age backends, explicit key groups or thresholds, and unknown policy fields. The default `_unencrypted` rule is supported only when no key matches it. Encrypted files must be regular files, not symlinks, and at most 16 MiB.
- **Encrypted saves:** Fort checks the SOPS MAC when opening a file and preserves its recipient policy on ordinary edits. It writes only ciphertext to a `0600` temporary file and replaces the destination atomically. Fort checks for concurrent changes, but an external writer can still race the final replacement. If syncing the directory fails after replacement, the new file is visible but may not survive a crash.
- **Recovery keys:** Fort never saves a pasted key. It writes a generated private key only when you confirm a recovery path, and it won’t overwrite an existing file. That recovery file is plaintext with mode `0600`. Keep it outside the project, back it up separately, and never pass a private key on the command line. Discarding a draft doesn’t delete an exported key. If you lose every authorized private key, you can’t recover the secrets.
- **What’s visible:** SOPS leaves variable names readable. The MAC is not a signature over the whole file; it doesn’t authenticate recipient labels or the presence of empty-string entries. Treat project files as trusted configuration, not as signed manifests.

## Development

Run these commands from the repository root. Use `golangci-lint` v2.15.0
(the CI version): `make install-lint` installs it to `GOBIN`, or to `$(go env GOPATH)/bin`
by default. Put that directory on `PATH` or set `GOLANGCI_LINT` to the executable path.

| Command | What it does |
| --- | --- |
| `make check` | Runs Go tests, lint (including `govet` and formatting checks), and module verification |
| `make lint` | Checks production and test code against `.golangci.yml` using the patched SOPS module |
| `make fmt` | Applies the configured `gofumpt` and `goimports` formatters |
| `make test-interop` | Interoperability in both directions, including decryption of the committed demo; requires the official `sops` CLI on `PATH` |
| `make test-compose-argv` | Opt-in check of `podman-compose` with a stub Podman; fails if dummy values reach Podman’s argv (including on `podman-compose` 1.6.0) |
| `make test-fort-up` | [Smoke-tests discovery, unlock, launch, and rotation](examples/podman-secrets-smoke/); requires rootless Podman, `podman-compose` 1.6.0, Python 3, `sops`, and pre-pulled BusyBox |
| `make test-sops-patch` | Audit isolation and interoperability; requires `bwrap` with mount and network namespace support |
| `make vuln` | Vulnerability scan; requires `govulncheck` on `PATH` |

Lint runs across the whole module, not just changed files. Keep upstream SOPS and age imports in their designated packages, keep subprocesses in the runtime boundary (currently `internal/project`), and pass configuration explicitly rather than mutating the process environment. Use `//exhaustive:enforce` on switches that must handle every state. Keep any lint suppression narrowly scoped and explain why it is safe. Static analysis does not replace the interoperability tests or security review.

### The SOPS patch

Stock SOPS v3.13.3 reads `/etc/sops/audit.yaml` during package initialization, with no supported opt-out. Fort’s Make targets [patch the pinned SOPS module](patches/sops-v3.13.3-cli-audit.patch) so the official SOPS CLI still loads and validates the audit config, but embedding SOPS in Fort does not. The patch is applied to a temporary module copy; it does not modify `go.mod`, the module cache source, or host configuration.

If `/etc/sops/audit.yaml` exists, `make test` and `make test-interop` refuse to run with the host’s SOPS CLI. Use `make test-sops-patch` to exercise the patched CLI in isolation with fixture configuration and no network access during the tests.

## Project docs

- [Compose secrets guide](docs/compose-secrets.md) — opt-in syntax, runtime secret ownership, and cleanup.
- [Roadmap and session handoff](docs/roadmap.md) — what’s implemented and what to pick up next.
- [Release process](docs/releases.md) — how tags build and publish downloads.
- [Product and implementation brief](docs/product-brief.md) — project scope, architecture, and security decisions.
