# Fort Hamilton

**Your secrets. Your machine.**

Fort Hamilton (`fort`) is a local-first terminal editor for secrets used by applications that read configuration from environment variables, regardless of language or framework. It stores the key–value pairs you’d normally keep in a `.env` file as standard [SOPS](https://getsops.io/) JSON encrypted for [age](https://age-encryption.org/) recipients. You can open supported files with either Fort or the official SOPS CLI.

![Fort’s secrets editor showing three example environment variables with their values hidden](docs/fort-editor.png)

> **Current status:** Fort edits SOPS secrets, manages age recovery keys, and launches Compose projects through Podman. Container Status and Stop are not implemented yet.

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

## Try the example

The [secrets demo](examples/secrets/) shows dummy variables side by side as plaintext and SOPS JSON. Copy it to try editing in Fort or decrypting with the official SOPS CLI. Its private key is intentionally public; never use it for real secrets.

## The TUI

Run `fort` from the directory where you keep your project. Fort looks for `sops.json` there by default.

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

Fort also looks for `compose.yaml`, `compose.yml`, `docker-compose.yaml`, or `docker-compose.yml`. Press `r` on the home screen to refresh discovery and run `podman compose version` from outside the project. This check does not start containers. Use `--file` and `--compose` to override the detected paths.

## Launch a Compose project

Install Podman and put Docker Compose v2 or newer on `PATH` as `docker-compose`. Make the local Podman API socket available to your user (on a systemd setup, `systemctl --user start podman.socket`). Fort uses Podman, not Docker Engine. The home-screen provider check reports the default provider; Launch explicitly checks and uses the `docker-compose` executable. It does not fall back to `podman-compose`, which can put resolved values on subprocess command lines.

1. Select **Launch containers**. Review the project directory, encrypted file, and Compose file, then press `y` to confirm. Only launch Compose files you trust: services can access the host.
2. Once the provider check passes, paste an authorized age key or press `Ctrl+O` to select a recovery file. Press `Enter` to unlock and launch. An editing session is not opened.
3. A successful result means Compose finished `up -d`, not that the application is healthy. `Esc` cancels an in-flight launch but does not undo resources already started. Use Podman directly to inspect or stop services for now.

Fort passes validated values to Compose via the subprocess environment. Map only the variables your service needs, for example `DB_PASSWORD: ${DB_PASSWORD:?DB_PASSWORD is required}` under `environment:`. Fort rejects runtime control variables such as `PATH`, `LD_PRELOAD`, `SOPS_AGE_KEY`, `DOCKER_HOST`, and `COMPOSE_FILE`. An explicit empty `--env-file` skips the default `.env`; files explicitly referenced by the Compose definition can still be read by Compose.

**Environment injection is not a runtime vault.** Values can remain in container metadata and can be read by authorized inspection or processes. Unlocking Fort does not gate restarts of existing containers. Fort does not display raw provider output because it may contain secrets.

## The CLI

Create an empty encrypted `sops.json` without opening the TUI:

```sh
# Generate a new age key pair and save the private recovery key.
fort init --save-key "$HOME/my-project.agekey"

# Or encrypt for an existing public age recipient instead.
fort init --file staging.sops.json --recipient "$AGE_RECIPIENT"
```

Set `AGE_RECIPIENT` to an existing **public** age recipient and repeat `--recipient` to authorize more than one. `init` never overwrites either output. To open a file at a non-default path, run `fort --file staging.sops.json`.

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
| `make test-sops-patch` | Audit isolation and interoperability; requires `bwrap` with mount and network namespace support |
| `make vuln` | Vulnerability scan; requires `govulncheck` on `PATH` |

Lint runs across the whole module, not just changed files. Keep upstream SOPS and age imports in their designated packages, keep subprocesses in the runtime boundary (currently `internal/project`), and pass configuration explicitly rather than mutating the process environment. Use `//exhaustive:enforce` on switches that must handle every state. Keep any lint suppression narrowly scoped and explain why it is safe. Static analysis does not replace the interoperability tests or security review.

### The SOPS patch

Stock SOPS v3.13.3 reads `/etc/sops/audit.yaml` during package initialization, with no supported opt-out. Fort’s Make targets [patch the pinned SOPS module](patches/sops-v3.13.3-cli-audit.patch) so the official SOPS CLI still loads and validates the audit config, but embedding SOPS in Fort does not. The patch is applied to a temporary module copy; it does not modify `go.mod`, the module cache source, or host configuration.

If `/etc/sops/audit.yaml` exists, `make test` and `make test-interop` refuse to run with the host’s SOPS CLI. Use `make test-sops-patch` to exercise the patched CLI in isolation with fixture configuration and no network access during the tests.

## Project docs

- [Roadmap and session handoff](docs/roadmap.md) — what’s implemented and what to pick up next.
- [Release process](docs/releases.md) — how tags build and publish downloads.
- [Product and implementation brief](docs/product-brief.md) — project scope, architecture, and security decisions.
