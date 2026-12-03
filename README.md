# Fort Hamilton

Your secrets. Your machine.

Fort Hamilton (`fort`) is a local terminal editor for application secrets. It works with any application that reads configuration from environment variables or mounted secret files, in any language or framework. Fort stores the same key-value pairs that a `.env` file holds, but saves them as standard [SOPS](https://getsops.io/) JSON encrypted for [age](https://age-encryption.org/) recipients. You can open supported files with Fort or with the official SOPS CLI.

![The secrets editor in Fort with three example environment variables and hidden values](docs/fort-editor.png)

Current status: Fort edits SOPS secrets, manages age recovery keys, and starts opted-in Compose projects with `fort up`. Container launch works only from the CLI. Fort does not manage container status or shutdown yet.

## Installation

### Linux release download

Go to [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases) and select a version. Download `SHA256SUMS` and the archive for your machine: `fort-linux-amd64.tar.gz` for `x86_64`, or `fort-linux-arm64.tar.gz` for `aarch64`.

Run these commands in your download directory to test the archive digest and install `fort`. Set `archive` to the filename that you downloaded:

```sh
archive=fort-linux-amd64.tar.gz
awk -v archive="$archive" '$2 == archive' SHA256SUMS | sha256sum --strict -c - &&
  tar -xzf "$archive" &&
  install -Dm755 fort "$HOME/.local/bin/fort"
```

Use the `SHA256SUMS` file from the same release as the archive. The checksum compares your download against the published SHA-256 digest, but it is not a cryptographic signature. Make sure that `$HOME/.local/bin` is on your `PATH` so you can run `fort` from any directory. If no release is available for your machine, build from source.

### Build from source

You need a Linux machine with Go 1.27.4 or newer, Make, and Git. Fort includes age and SOPS inside the binary, so you do not need `age`, `sops`, or Podman installed to edit secrets.

Run these commands from the repository root to build Fort:

```sh
make build
./fort --help
```

Do not use plain `go build`. Fort requires a [small patch to its pinned SOPS dependency](#the-sops-patch), and `make build` applies that patch.

To install your local build into `$HOME/.local/bin`, run this command from the repository root:

```sh
install -Dm755 ./fort "$HOME/.local/bin/fort"
```

## Try the examples

Four example directories show how Fort works:

- [Secrets demo](examples/secrets/): Edit dummy SOPS data in Fort, or decrypt it with the official SOPS CLI. Do not use its public private key for real secrets.
- [Podman Compose smoke fixture](examples/compose-smoke/): Test a Compose provider for argument leaks without starting containers.
- [Secret API](examples/secret-api/): Build and start a small Go web service with a mounted SOPS token, test authentication, and rotate the token.
- [Podman runtime secrets smoke tests](examples/podman-secrets-smoke/): Test `fort up`, secret rotation, and cleanup with a pre-pulled BusyBox image and dummy values.

## One directory per project

Keep each project and environment in its own directory:

```text
projects/
├── bath-beach/
│   ├── compose.yaml
│   └── sandbox.sops.json
└── north-forest/
    ├── compose.yaml
    └── production.sops.json
```

Run `fort` or `fort up` from the project directory. Fort looks only in the current directory for `compose.yaml` and one `*.sops.json` or `sops.json` file. If more than one SOPS filename matches, Fort stops and does not pick between them. If your project uses an older filename such as `compose.yml`, rename it to `compose.yaml`.

## The TUI

Run `fort` in an interactive terminal to open the TUI (terminal user interface). The editor works without `compose.yaml` or Podman.

The home screen offers these actions:

- Create secrets: Appears when no encrypted file exists in the directory. Enter a path outside the project for the new private recovery key, add entries, and press `Ctrl+S` to save.
- Edit secrets: Appears when an encrypted file exists in the directory. Paste the private age key, or press `Ctrl+O` to open a recovery key file. A key file from `age-keygen` works if it holds one native X25519 private key.
- Manage identities: Paste a private age key to see its public age recipient. Fort does not save the pasted key.

Pasted private keys and secret values start hidden. Press `Ctrl+R` to show or hide them. Press `Home` or `End` to jump to either end of a long key. Do not show keys or secret values while you share or record your terminal.

| Editor action | Key |
| --- | --- |
| Move between rows | `↑` / `↓` |
| Edit the selected row and its name | `Enter` |
| Switch between variable name and value in the edit form | `Tab` |
| Add a row | `Ctrl+N` |
| Find rows by variable name | `/` |
| Remove the selected row | `d` |
| Show or hide the selected value | `Ctrl+R` |
| Save changes | `Ctrl+S` |
| Go back | `Esc` |

For multiline values, paste the text directly into the value field, or type `\n` to insert a newline.

### Podman Compose status

The command [`podman compose`](https://docs.podman.io/en/latest/markdown/podman-compose.1.html) calls a separate Compose provider program. Install `podman-compose` if your Podman package does not include it. You do not need Podman or `podman-compose` to edit secrets.

Press `r` on the home screen to refresh project discovery and test whether `podman-compose` is available. Fort runs `podman compose version` from a temporary directory outside the project with `podman-compose` selected. Fort never starts containers during this test and never falls back to Docker Compose.

The TUI only reports provider status. Use `fort up` from the CLI to start containers. Fort does not pass decrypted values through standard Compose variable interpolation, because that method can expose values in command-line arguments.

## The CLI

### Create an encrypted file

You can create an empty encrypted file without opening the TUI. Run one of these commands inside your project directory:

```sh
# Generate a new age key pair and save the private recovery key.
fort init --save-key "$HOME/my-project.agekey"

# Or encrypt for an existing public age recipient instead.
fort init --file staging.sops.json --recipient "$AGE_RECIPIENT"
```

When you use `--recipient`, set `AGE_RECIPIENT` to an existing public age recipient. Repeat `--recipient` to authorize more than one recipient.

Use `--file` to choose the encrypted filename. If you omit `--file`, Fort creates `sops.json` and stops if any SOPS file already exists in the current directory. End custom filenames with `.sops.json` so `fort` and `fort up` discover them. `fort init` never overwrites an existing encrypted file or recovery file.

### Launch with `fort up`

In a trusted `compose.yaml` file, add `x-fort-sops: KEY_NAME` to each top-level secret that Fort manages. Opt a service into that secret by listing it under `secrets:` with an explicit target. Read the [Compose secrets guide](docs/compose-secrets.md) for a full example and lifecycle rules.

Run `fort up` from the project directory in an interactive terminal:

```sh
cd projects/bath-beach
fort up
```

Follow the prompts to start the stack:

1. Review the discovered files and the generated project name.
2. Type `y` and press `Enter` to approve the launch.
3. At the unlock prompt, type `@/path/to/project.agekey` for a recovery file, or paste your private age key.
4. Press `Enter` to unlock and start the services, or press `Esc` to cancel.

Recovery paths that start with `@` appear in plain text as you type. Pasted keys stay hidden by default. Press `Ctrl+R` to show or hide the input. Fort never saves your unlock input. Shown text stays inside the temporary alternate terminal screen, but screen recording tools can still capture it.

Services always start detached (running in the background), so `-d` is optional. Launch requires local rootless (non-root) Podman, `podman-compose` 1.6.0, and container images that already exist in your local Podman store. Launch can recreate containers and does not test application health. Podman stores runtime secrets in its own access-controlled, unencrypted store so containers can restart without your age key.

## Compatibility and recovery

### Supported SOPS files

Fort supports a flat JSON object whose keys are environment variable names and whose values are UTF-8 strings without NUL bytes. The file must use one or more native age X25519 recipients in the default key group. Fort preserves empty strings, whitespace, and multiline values.

Fort rejects nested data, non-string values, selective encryption, active non-age backends, explicit key groups or thresholds, and unknown policy fields. The default `_unencrypted` suffix rule is allowed only when no variable name ends with `_unencrypted`. Encrypted files must be regular files, not symlinks (files that point to another path), and at most 16 MiB.

### Encrypted saves

Fort tests the SOPS MAC (message authentication code, a value that detects tampering) when it opens a file. Ordinary edits keep the existing recipient list.

During a save, Fort writes only ciphertext (encrypted data) to a `0600` temporary file in the same directory and flushes it to disk. It then replaces the destination file atomically (in one step, so readers never see a half-written file). Fort detects concurrent changes before replacing the file, but an external writer can still race the final rename. If syncing the directory fails after replacement, the new file is in place, but it is not guaranteed to survive a system crash.

### Recovery keys

Fort never saves a pasted private key. Fort writes a new private key only when you approve a recovery file path, and it never overwrites an existing file. That recovery file is plaintext with mode `0600`. When reading a recovery file, Fort requires a regular file (not a symlink) of at most 64 KiB.

Do not store recovery files inside the project directory, and do not pass private keys on the command line. Keep a separate backup of every recovery key. If you discard an unsaved draft in the editor, Fort does not delete the exported recovery file. If you lose every authorized private key, you cannot recover the secrets.

### What stays visible

SOPS leaves variable names readable in the encrypted file. The SOPS MAC is not a signature over the whole file. It does not authenticate recipient labels or the presence of empty-string entries. Treat project files as trusted configuration, not as signed manifests.

## Development

Run development commands from the repository root. The project uses `golangci-lint` v2.15.0, which matches CI. Run `make install-lint` to install it into `GOBIN` (or `$(go env GOPATH)/bin` by default). Put that directory on your `PATH`, or set `GOLANGCI_LINT` to the executable path.

| Command | What it does |
| --- | --- |
| `make check` | Runs Go tests, lint (including `govet` and formatting), and `go mod verify` |
| `make lint` | Tests production and test code against `.golangci.yml` with the patched SOPS module |
| `make fmt` | Formats code with `gofumpt` and `goimports` |
| `make test-interop` | Tests two-way compatibility with the official `sops` CLI on `PATH` and decrypts the committed demo |
| `make test-compose-argv` | Tests `podman-compose` with a stub Podman and fails if dummy values reach argv (command-line arguments) |
| `make test-fort-up` | Runs the [Podman runtime smoke tests](examples/podman-secrets-smoke/). Requires rootless Podman, `podman-compose` 1.6.0, Python 3, `sops`, and pre-pulled BusyBox |
| `make test-sops-patch` | Tests audit isolation and compatibility. Requires `bwrap` with mount and network namespace support |
| `make vuln` | Runs a vulnerability scan. Requires `govulncheck` on `PATH` |

Lint runs across the whole module, not only changed files. Keep upstream SOPS and age imports inside their designated packages, and keep subprocesses inside `internal/project`. Pass configuration explicitly instead of mutating process environment variables. Add `//exhaustive:enforce` on switches that must cover every enum state. Keep any lint suppression narrowly scoped and explain why it is safe. Static analysis does not replace compatibility tests or security review.

### The SOPS patch

Unpatched SOPS v3.13.3 reads `/etc/sops/audit.yaml` during package initialization and provides no opt-out. The Make targets apply [a patch to the pinned SOPS module](patches/sops-v3.13.3-cli-audit.patch). With this patch, the official SOPS CLI still loads audit configuration, while embedding SOPS in Fort does not. The build applies this patch to a temporary copy of the module. It does not modify `go.mod`, the Go module cache, or host files.

If `/etc/sops/audit.yaml` exists on your host, `make test`, `make test-interop`, and `make test-fort-up` refuse to run with the host SOPS CLI. Run `make test-sops-patch` instead to test the patched CLI inside an isolated namespace with fixture configuration and no network access.

## Project docs

Read these documents for more detail on Compose secrets, releases, architecture, and roadmap plans:

- [Compose secrets guide](docs/compose-secrets.md): Opt-in syntax, runtime secret ownership, and cleanup.
- [Roadmap and session handoff](docs/roadmap.md): Implemented features and next tasks.
- [Release process](docs/releases.md): How version tags build and publish downloads.
- [Product and implementation brief](docs/product-brief.md): Product scope, architecture, and security decisions.
