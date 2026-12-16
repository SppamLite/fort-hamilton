# Fort Hamilton

Your secrets. Your machine.

[Linux downloads and installation instructions](https://sppamlite.github.io/fort-hamilton/)

Fort Hamilton (`fort`) is a local terminal editor for application secrets. It works with any application that reads configuration from environment variables or mounted secret files, in any language or framework. Fort stores the same key-value pairs that a `.env` file holds, but saves them as standard [SOPS](https://getsops.io/) JSON encrypted for [age](https://age-encryption.org/) recipients. You can open supported files with Fort or with the official SOPS CLI.

![The secrets editor in Fort with three example environment variables and hidden values](docs/fort-editor.png)

Current status: Fort edits SOPS secrets and manages age recovery keys. Launch services and read their logs from the terminal menu or the command line. Use Podman or Cockpit to stop services.

## Installation

Fort supports Linux on `amd64` (`x86_64`) only. Fort does not support ARM.

### Debian 13 via APT

[Cloudsmith](https://cloudsmith.com) provides free open-source hosting for Fort’s public **testing channel**. It includes release candidates, starting with `v0.4.0-rc.3`. Use Debian 13 (`trixie`) on `amd64`. No Cloudsmith or GitHub account is required.

If you use `fort-validator`, choose the [portable archive](#linux-release-download) instead. Both packages install `/usr/bin/fort`.

You’ll need `sudo` and `ca-certificates`. Copy and paste one command at a time. **Stop if a command fails.**

**1. Download and verify the signing key.** Debian’s APT helper saves the key in your home directory and checks its [SHA-256](docs/apt-distribution.md#cloudsmith-testing-repository).

```sh
/usr/lib/apt/apt-helper download-file https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key "$HOME/fort-hamilton.asc" SHA256:68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330
```

If the download succeeds, install the verified key:

```sh
sudo install -Dm644 "$HOME/fort-hamilton.asc" /etc/apt/keyrings/fort-hamilton.asc
```

**2. Add the repository.** `signed-by` limits the key to this repository.

```sh
echo 'deb [arch=amd64 signed-by=/etc/apt/keyrings/fort-hamilton.asc] https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian trixie main' | sudo tee /etc/apt/sources.list.d/fort-hamilton.list
```

**3. Refresh APT and check the available version.**

```sh
sudo apt update --error-on=any
```

```sh
apt policy fort-hamilton
```

Confirm that the candidate comes from `dl.cloudsmith.io` under `trixie/main` and is the version you want (`0.4.0~rc.3` for this release).

**4. Install Fort and check its version.**

```sh
sudo apt install --no-remove fort-hamilton
```

```sh
/usr/bin/fort --version
```

APT can now offer later testing releases during normal upgrades. For a one-time install without adding a repository, use a verified GitHub download below.

### Linux release download

Choose an immutable release on [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases). Download one file into an empty directory. Use `fort-linux-amd64.tar.gz` for an installation without root. If the release includes native packages, choose the `.deb` for Debian or the `.rpm` for Fedora instead.

Both packages install `/usr/bin/fort`. If you use Debian's `fort-validator`, use the archive instead. The two packages conflict. Older releases such as `v0.3.0-rc.1` lack signed build records.

Use a current [GitHub CLI](https://cli.github.com/) with `gh auth login`. In the download directory, run these commands in Bash. Enter the exact tag you chose. The commands verify the release and the build workflow before installation:

```bash
unset verified
repo=SppamLite/fort-hamilton
read -r -p 'Fort release tag (including v): ' tag
read -r -p 'Downloaded filename: ' file
[[ $tag == v[0-9]* && -f ./$file ]] &&
  gh release verify-asset "$tag" "./$file" --repo "$repo" &&
  gh attestation verify "./$file" --repo "$repo" --deny-self-hosted-runners \
    --signer-workflow "$repo/.github/workflows/build-release.yml" --source-ref "refs/tags/$tag" &&
  verified=$file
```

If verification fails, stop. Do not rely on an unsigned checksum. To verify a single download without a GitHub account, use [Cosign](docs/releases.md#verify-the-signed-checksum).

#### Install the verified file

After verification, install only the file you verified. In the same Bash session, run:

```bash
case "${verified:-}" in
  fort-linux-amd64.tar.gz) tar -xzf "$verified" fort && install -Dm755 fort "$HOME/.local/bin/fort" ;;
  fort-hamilton_*_amd64.deb) sudo apt install "./$verified" ;;
  fort-hamilton-*.x86_64.rpm) sudo dnf install "./$verified" ;;
  *) echo 'No verified Fort download. Nothing installed.' >&2 ;;
esac
```

Run `command -v fort` and `fort --version`. Make sure that you run the version you installed. A previous copy in `$HOME/.local/bin` can take precedence over `/usr/bin/fort`. Native packages from GitHub do not add an APT or DNF repository.


### Build from source

Use a Linux `amd64` machine with Go 1.27.4 or newer, Make, and Git. Fort includes age and SOPS. You do not need to install `age`, `sops`, or Podman to edit secrets.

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
- Up: Review the launch plan and press `y` to approve it. At the prompt, paste your private age key or enter `@` followed by the path to a recovery file.
- Logs: Choose a project container, including one that exited. Press `Enter` to read recent lines or `f` to follow new lines. Press `Ctrl+C` to stop following without closing the log view. Press `Esc` to go back. Fort does not need a private key to read logs.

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

The provider check tests `podman-compose`, not the state of your containers. To see container states, open Logs or run `fort status`. Fort does not pass decrypted values through standard Compose variable interpolation, because that method can expose values in command-line arguments.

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

### Read container status and logs

Run `fort status` from the project directory to list container names and states. To read logs, run `fort logs` in an interactive terminal. Choose a container by number, or press `Enter` without a number to cancel. Fort shows the last 100 log lines. Run `fort logs --follow` to continue reading new lines. Press `Ctrl+C` to stop following them.

Both commands include exited containers, so you can inspect a service that failed to start. They need `compose.yaml` at its launch path and the same local Podman account. They do not read the Compose contents or need a SOPS file, private key, or Compose provider. Logs can contain sensitive data that an application prints.

## Deploy or update from Cockpit

Use the same non-root Linux account for Fort and Podman. Podman keeps a separate set of images and containers for each user. Cockpit is optional. If you already have a terminal on the server, start at step 2.

1. Sign in to Cockpit. Open Terminal under Tools.
2. Change to the directory that contains `compose.yaml` and the project SOPS file.
3. For a new deployment or service, define the service in `compose.yaml`. For an upgrade, change the `image:` tag. If a service needs a secret from the SOPS file, [declare it in Compose](docs/compose-secrets.md#opt-in-syntax). The SOPS file does not replace `.env`.
4. Run `podman pull IMAGE` for each new image from a registry. Replace `IMAGE` with its full reference from `compose.yaml`. Fort does not pull or build images during launch.
5. Run `fort` from the project directory and choose Up. Approve the launch and unlock the SOPS file when prompted. You can also run [`fort up`](#launch-with-fort-up) directly.
6. Choose Logs and pick the service container. You can also run [`fort logs`](#read-container-status-and-logs) or view logs from Podman containers in Cockpit.

Keep `compose.yaml` at the same path to update the same project. Fort can recreate containers during an update. It does not take over containers you create separately in Cockpit. If the app has a health endpoint, test it after launch. A successful launch does not tell you whether the app is ready.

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

Run these commands from the repository root. Start with `make check` to run the tests and code checks.

If you need `golangci-lint`, run `make install-lint` to install the version that CI uses. Go installs it in `GOBIN`, or in `$(go env GOPATH)/bin` if `GOBIN` is unset. Add that directory to `PATH`, or set `GOLANGCI_LINT` to the full path of the executable.

| Command | What it does |
| --- | --- |
| `make check` | Runs the Fort and Secret API tests, checks the code, and verifies the Go modules |
| `make release-snapshot` | Replaces `dist/` with [local Linux packages and checksums](docs/releases.md#build-a-local-snapshot) without publishing them |
| `make release-build` | Replaces `dist/` with [packages for a clean version tag](docs/releases.md#test-a-tagged-build-without-publishing) without publishing them |
| `make apt-repo` | Builds an [unsigned local APT repository](docs/releases.md#test-a-local-apt-repository) in `dist/apt/` from an existing Fort `.deb` |
| `make apt-check` | Tests installation and rejection of invalid APT downloads in disposable Debian containers |
| `make apt-check-release VERSION=v0.4.0-rc.3` | [Reassembles a test APT repository](docs/releases.md#rehearse-an-apt-release) from signed metadata and a verified GitHub release |
| `make lint` | Checks source and test files against `.golangci.yml` with the patched SOPS module |
| `make fmt` | Formats code with `gofumpt` and `goimports` |
| `make test-interop` | Tests two-way compatibility with the official `sops` CLI on `PATH` and decrypts the committed demo |
| `make test-compose-argv` | Tests `podman-compose` with a stub Podman and fails if dummy values reach argv (command-line arguments) |
| `make test-fort-up` | Runs the [Podman runtime smoke tests](examples/podman-secrets-smoke/). Requires rootless Podman, `podman-compose` 1.6.0, Python 3, `sops`, and pre-pulled BusyBox |
| `make test-sops-patch` | Tests audit isolation and compatibility. Requires `bwrap` with mount and network namespace support |
| `make vuln` | Runs a vulnerability scan. Requires `govulncheck` on `PATH` |

### The SOPS patch

SOPS v3.13.3 reads `/etc/sops/audit.yaml` at startup and offers no way to skip it. The Make targets [patch a temporary copy of SOPS](patches/sops-v3.13.3-cli-audit.patch) so Fort does not read that file. The SOPS CLI still reads it. The patch does not change `go.mod`, the Go module cache, or files on your host.

If `/etc/sops/audit.yaml` exists on your host, `make test`, `make test-interop`, and `make test-fort-up` stop before running tests. Run `make test-sops-patch` instead. This command tests SOPS with a test configuration and no network access.

## Project docs

Read these documents for more detail on Compose secrets, releases, architecture, and roadmap plans:

- [Compose secrets guide](docs/compose-secrets.md): Opt-in syntax, runtime secret ownership, and cleanup.
- [Open work](docs/roadmap.md): Tasks that are not yet implemented.
- [Release process](docs/releases.md): How version tags build and publish downloads.
- [APT distribution](docs/apt-distribution.md): Cloudsmith signing key, verification record and self-hosted fallback.
- [Product decisions](docs/product-brief.md): Design choices and tradeoffs.

## License

Fort Hamilton's own code is licensed under the [MIT License](LICENSE). Third-party code retains its original licenses. The [modified SOPS files](#the-sops-patch) remain under the [Mozilla Public License 2.0](https://github.com/getsops/sops/blob/v3.13.3/LICENSE).

[Release builds](docs/releases.md#licenses-and-source) from `v0.4.0-rc.3` include license notices and `MPL-SOURCES.zip` with the MPL-covered source used to build Fort. Native packages place the ZIP under `/usr/share/doc/fort-hamilton/`. If your system excludes documentation (as Debian slim does), use the ZIP in the matching portable archive.
