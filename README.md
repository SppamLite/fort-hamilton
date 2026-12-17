# Fort Hamilton

Your secrets. Your machine.

[Linux downloads and installation instructions](https://sppamlite.github.io/fort-hamilton/)

Fort Hamilton (`fort`) is a local terminal editor for application secrets. Edit the same names and values you’d put in a `.env` file. Fort encrypts every value in `<name>.fort.json` for one named key pair. Editing works offline in a single executable, without Podman or a key service.

On a trusted development machine, [create and edit the environment](#create-an-encrypted-file). Transfer only the encrypted document to your server alongside `compose.yaml`. Run [`fort up`](#launch-with-fort-up) and unlock at the prompt. Services receive only the secrets they select, as mounted files or environment variables. Use Fort to inspect status and logs, and Podman or Cockpit to stop services.

## Upgrading to native encryption

**Breaking change:** The native build reads only Fort’s own encrypted format. There is no automatic conversion or migration command. Renaming an older encrypted file won’t work.

1. Preserve the original encrypted file, its keys, and a working way to read it. Verify access before replacing your old binary.
2. On a trusted machine, run `fort` with the native build and choose **Create secrets**. Re-enter the original variable names and values, save, and reopen the document to verify it. [Back up the new private key](#key-backup-and-recovery) separately.
3. Install the native build on the server. Put the new `<name>.fort.json` beside the existing `compose.yaml` yourself. Keep the service bindings and application configuration unchanged. Verify the deployment before retiring the old setup.

## Installation

Fort supports Linux on `amd64` (`x86_64`) only. Fort does not support ARM.

[v0.4.0-rc.4](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.4.0-rc.4) is the first release candidate with native `.fort.json` encryption. If you used an older SOPS release, [migrate your environment](#upgrading-to-native-encryption) before upgrading.

### Debian 13 via APT

[Cloudsmith](https://cloudsmith.com) provides free open-source hosting for Fort’s public **testing channel**. Use Debian 13 (`trixie`) on `amd64`. The older `0.4.0~rc.3` package has been removed from this feed. No Cloudsmith or GitHub account is required.

If you use `fort-validator`, choose the [portable archive](#linux-release-download) instead. Both packages install `/usr/bin/fort`.

You’ll need `sudo` and `ca-certificates`. Copy and paste one command at a time. **Stop if a command fails.**

**1. Add the repository once.** If you already use Fort’s Cloudsmith `.list` entry, keep it and skip to step 2. Don’t add both entries.

Download the `.sources` file from GitHub Pages as your normal user. Debian’s APT helper checks the SHA-256 of the entire file, including its embedded repository signing key:

```sh
/usr/lib/apt/apt-helper download-file https://sppamlite.github.io/fort-hamilton/fort-hamilton-testing.sources "$HOME/fort-hamilton-testing.sources" SHA256:12cd86bde43094a1ebd8f684c46c14c2210d45a12640dd022f2b9fccffeb41be
```

Install it only if the download and verification succeed:

```sh
sudo install -m644 "$HOME/fort-hamilton-testing.sources" /etc/apt/sources.list.d/fort-hamilton-testing.sources
```

If Pages is unavailable, use the [manual Cloudsmith setup](docs/apt-distribution.md#manual-setup-without-github-pages) instead. If the digest doesn’t match, stop and investigate.

**2. Refresh APT and check the available version.**

```sh
sudo apt update --error-on=any
```

```sh
apt policy fort-hamilton
```

Confirm that the candidate comes from `dl.cloudsmith.io` under `trixie/main` and is the version you want.

**3. Install Fort and check its version.**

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

Use a Linux `amd64` machine with Go 1.27.4 or newer, Make, and Git. Fort includes its encryption libraries. You don’t need a separate encryption tool or Podman to edit secrets.

Run these commands from the repository root to build Fort:

```sh
make build
./fort --help
```

You can also build directly with `go build -o fort ./cmd/fort`.

To install your local build into `$HOME/.local/bin`, run this command from the repository root:

```sh
install -Dm755 ./fort "$HOME/.local/bin/fort"
```

## Try the examples

For an editor demo, start in an empty directory. Run `fort`, choose **Create secrets**, and [add a dummy value](#create-an-encrypted-file) such as `API_TOKEN` = `not-a-real-token`. Don’t use real credentials in examples.

- [Podman Compose smoke fixture](examples/compose-smoke/): Test a Compose provider for argument leaks without starting containers.
- [Secret API](examples/secret-api/): Build and start a small Go web service with a mounted token, test authentication, and rotate the token.
- [Podman runtime secrets smoke tests](examples/podman-secrets-smoke/): Test `fort up`, secret rotation, and cleanup with a pre-pulled BusyBox image and dummy values.

## One directory per project

Keep each project and environment in its own directory:

```text
~/.config/project-name/
├── sandbox/
│   ├── compose.yaml
│   └── project-name-sandbox.fort.json
└── production/
    ├── compose.yaml
    └── project-name-production.fort.json
```

Run `fort` or `fort up` from the project directory. Fort looks only in the current directory for `compose.yaml` and a single encrypted document: `<name>.fort.json` or the legacy filename `.fort.json`. If more than one candidate exists, Fort stops rather than choosing one. If your Compose file is named `compose.yml`, rename it to `compose.yaml`. Keep private keys outside the project.

## The TUI

Run `fort` in an interactive terminal to open the TUI (terminal user interface). The editor works without `compose.yaml` or Podman. The [secrets demo](examples/secrets-demo/README.md) walks through opening a bundled document and importing a sample `.env.staging` file.

The home screen offers these actions:

- **Import:** If there’s no encrypted document and Fort finds a dotenv file, [encrypt its values in one step](#import-an-existing-dotenv-file).
- **Create secrets:** If there’s no encrypted document, [name a key pair and open a new document](#create-an-encrypted-file).
- **Edit secrets:** [Unlock](#unlock-prompts) the existing document to add or change values.
- **Key details:** View the unverified key name, fingerprint, and full public key, or [rename, rotate, or replace the key](#inspect-rename-or-rotate-keys).
- **Up:** Review the launch plan, press `y` to approve it, then unlock. [`fort up`](#launch-with-fort-up) skips the separate confirmation.
- Logs: Choose a project container, including one that exited. Press `Enter` to read recent lines or `f` to follow new lines. Press `Ctrl+C` to stop following without closing the log view. Press `Esc` to go back. Fort does not need a private key to read logs.

### Unlock prompts

Fort asks for the key by name, for example, `Enter the private key for bath-beach-sandbox:`. Paste one complete private key or the contents of its single-key file, including comments and line breaks.

If the file is on the machine running Fort, you can enter `@` followed by its path instead, such as `@~/.config/fort/keys/bath-beach-sandbox.private`. Fort never looks up a file from the key name.

- Paste the key, then press `↓` to check what was pasted. Press `↓` again to hide it, `Enter` to unlock, or `Esc` to cancel.
- If you typed an `@path` or the terminal sent the paste as individual keystrokes, the prompt shows `Ctrl+] Unlock` instead. Press Control and right bracket together to submit. In this mode `Enter` inserts a newline so it cannot submit a partial key.

Keys and paths start masked. The preview shows the end if the input is longer than one line. Only reveal them in a private, unrecorded terminal. Fort never saves a pasted key. Never pass a private key as a command argument.

### Editor controls

These shortcuts work without the browser-reserved `Ctrl+N`, `Ctrl+S`, and `Ctrl+R` combinations. Don’t reveal values while sharing or recording your terminal.

| Editor action | Key |
| --- | --- |
| Move between rows | `↑` / `↓` |
| Edit the selected row and its name | `Enter` |
| Switch between variable name and value in the edit form | `Tab` |
| Apply a row without saving the file | `Enter` in the form |
| Add a row | `n` |
| Find rows by variable name | `/` |
| Remove the selected row | `d`, then `y` |
| Show or hide the selected value | `r` |
| Show or hide the value in the edit form | `↓` |
| Save changes | `s` |
| Go back | `Esc` |

For multiline values, paste the text directly into the value field, or type `\n` to insert a newline.

### Podman Compose status

The command [`podman compose`](https://docs.podman.io/en/latest/markdown/podman-compose.1.html) calls a separate Compose provider program. Install `podman-compose` if your Podman package does not include it. You do not need Podman or `podman-compose` to edit secrets.

Press `r` on the home screen to refresh project discovery and test whether `podman-compose` is available. Fort runs `podman compose version` from a temporary directory outside the project with `podman-compose` selected. Fort never starts containers during this test and never falls back to Docker Compose.

The provider check tests `podman-compose`, not the state of your containers. To see container states, open **Logs**. Fort does not pass decrypted values through standard Compose variable interpolation, because that method can expose values in command-line arguments.

### Import an existing dotenv file

Run `fort` in your project directory. If there’s no encrypted document, Fort offers **Import** for an eligible `.env`, `.env.*`, or `*.env` file. It skips symlinks and template names such as `.env.example` and `app.sample.env`. If it finds several files, pick just one. Fort doesn’t merge files or change its one-encrypted-document-per-directory rule.

Choose a key name and a private key destination outside the project. Review the source, variable count, and both output paths. Press `y` to encrypt the imported values directly into `<name>.fort.json` and open the saved document for editing. The plaintext source stays untouched. Keep it out of Git: Fort warns when it can tell the file is tracked or not ignored. Adding an ignore rule doesn’t untrack a file already in Git or remove it from history. Back up the new private key before retiring the plaintext file.

The importer accepts a strict UTF-8 dotenv subset: `KEY=value` assignments (optionally prefixed by `export`), comments, empty values, and single- or double-quoted values that may span lines. Quote values that contain spaces. Single quotes preserve literal text; double quotes support common escapes like `\n`, `\t`, `\\`, and `\"`. Fort rejects duplicate keys and unsupported syntax with a line number. It doesn’t expand references like `$NAME` or `${NAME}`, execute shell syntax, or look up values from the process environment. Use single quotes for literal dollar references.

### Create an encrypted file

In an interactive terminal on a trusted machine, run `fort` in your project directory and choose **Create secrets** to start with an empty document:

1. **Key name:** Press `Enter` to accept the directory name if offered, or enter a name such as `bath-beach-sandbox`. Use 1–128 ASCII letters, digits, hyphens, underscores or periods, but not `.` or `..` alone.
2. **Save private key to:** Press `Enter` for the suggested path or choose a new file outside the project. The suggested file is under `$XDG_CONFIG_HOME/fort/keys/`, normally `~/.config/fort/keys/bath-beach-sandbox.private` for this example.
3. **Confirm key pair:** Review both destinations. Press `y` to confirm, `n` to edit the private-key path, or `Esc` to cancel. For `bath-beach-sandbox`, Fort saves `bath-beach-sandbox.private` at the suggested location and creates `bath-beach-sandbox.fort.json` in the project directory. It won’t overwrite either file.
4. Fort opens the editor without asking for the new key again. Press `n`, enter `API_TOKEN`, press `Tab`, and enter `not-a-real-token`. Press `Enter` to apply the row, then `s` to save. [Back up the private key](#key-backup-and-recovery); you’ll need it the next time you open the document.

### Inspect, rename, or rotate keys

Run `fort` and choose **Key details**. Viewing public key information doesn’t require unlocking. Changes require the current private key.

| Action | Effect |
| --- | --- |
| `p` View full public key | Shows the complete public key, without authenticating it. Use the arrow keys to page through it. |
| `n` Rename key | Changes only the key name in the document. The key pair and both filenames stay the same. |
| `r` Rotate document | Generates a fresh document master key and re-encrypts every value for the same key pair. |
| `k` Replace key pair | Prompts for a new name and private key path. Confirm, then unlock with the **old** private key. Fort generates a new key pair and master key and re-encrypts every value without renaming the document. |

After rotation, verify that you can reopen the encrypted document, back up any new private key, and redeploy the updated document. Rotation does not change application passwords or tokens. See [rotation limits](#security).

## The CLI

The supported invocations are `fort`, `fort up`, `fort --help`, and `fort --version`.

### Launch with `fort up`

Transfer only the encrypted document to the server over a trusted channel. Put it beside your trusted `compose.yaml`; don’t copy the private key file with it. For compatibility, keep the literal `x-fort-sops` field in existing Compose files. Its value names a variable in the encrypted document, such as `API_TOKEN`, not the key pair. Services opt in with an explicit secret target. See the [Compose secrets guide](docs/compose-secrets.md) for syntax, value limits, and cleanup.

Run `fort up` from the project directory in an interactive terminal:

```sh
cd ~/.config/project-name/sandbox
fort up
```

After checking the project files, Fort shows their paths at the [masked unlock prompt](#unlock-prompts). Verify the paths, then paste the requested private key. Press `Enter` after a bracketed paste, or `Ctrl+]` if the prompt shows that shortcut. Press `Esc` to cancel. There’s no separate confirmation.

Fort checks the full public key, authenticates and decrypts the entire environment in memory, then stages only the selected secrets. Canceling at the prompt or failing verification leaves running containers untouched. Once Compose starts, cancellation or failure can leave a partially updated stack.

Services always start detached (running in the background). Launch requires local rootless (non-root) Podman, `podman-compose` 1.6.0, and container images that already exist in your local Podman store. Launch can recreate containers and does not test application health. Podman’s default secret store is access-controlled but unencrypted. Containers can restart without your private key.

### Read container status and logs

Run `fort` from the project directory and choose **Logs**. The picker shows container names and states, including exited containers. Select a container and press `Enter` for the last 100 log lines, or `f` to follow. Press `Ctrl+C` to stop following or `Esc` to go back.

Inspection needs `compose.yaml` at its launch path and the same local Podman account. It does not read the Compose contents or need an encrypted document, a private key, or a Compose provider. Logs can contain sensitive data that an application prints.

## Deploy or update from Cockpit

Use the same non-root Linux account for Fort and Podman. Podman keeps a separate set of images and containers for each user. Cockpit is optional. If you already have a terminal on the server, start at step 2.

1. Sign in to Cockpit. Open Terminal under Tools.
2. Change to the directory containing `compose.yaml` and the encrypted document.
3. For a new deployment or service, define the service in `compose.yaml`. For an upgrade, change the `image:` tag. If a service needs a secret from the encrypted document, [declare it in Compose](docs/compose-secrets.md#opt-in-syntax). Fort does not supply values for `.env` interpolation.
4. Run `podman pull IMAGE` for each new image from a registry. Replace `IMAGE` with its full reference from `compose.yaml`. Fort does not pull or build images during launch.
5. Run [`fort up`](#launch-with-fort-up) and unlock when prompted.
6. Run `fort` and choose [**Logs**](#read-container-status-and-logs), or inspect the containers in Cockpit.

Keep `compose.yaml` at the same path to update the same project. Fort can recreate containers during an update. It does not take over containers you create separately in Cockpit. If the app has a health endpoint, test it after launch. A successful launch does not tell you whether the app is ready.

## Security

**Version 1 needs independent security review before production use.** See the [encryption and recovery specification](docs/encryption.md) for the format, limits, and verification steps.

The encrypted document holds a flat environment of UTF-8 strings without NUL bytes. An empty string is encrypted and distinct from a missing variable. Fort preserves whitespace and line breaks. [Selected Compose secrets](docs/compose-secrets.md#empty-values-and-size-limits) cannot be empty.

Fort uses [age](https://age-encryption.org/) hybrid keys (ML-KEM-768 + X25519) to wrap a random document master key for one public key. HKDF-SHA-256 derives separate keys for AES-256-GCM value encryption and HMAC-SHA-256 document authentication. A compatible age tool can read the private key and unwrap the decoded master key envelope. It cannot decrypt the entire document: recovery also requires Fort’s format and authentication rules.

### Encrypted saves and rotation limits

Ordinary saves keep the wrapped master key and unchanged ciphertexts. Fort encrypts added, changed, and renamed variables with fresh random nonces and updates the document authentication code. Renaming the key pair’s label does not re-encrypt values.

**Rotate before 1 million value encryptions across all copies sharing a master key.** The hard ceiling is **2^32 messages per master key**. Each value encryption counts as one message, including empty values, repeated edits, and writes to branches or restored backups. Count encryptions, not saves or current rows. Copying an encrypted file does not reset the count. Fort cannot count work on other copies. If the history is uncertain, [rotate](#inspect-rename-or-rotate-keys) before further edits and replace stale working copies.

During a save, Fort writes only ciphertext (encrypted data) to a `0600` temporary file in the same directory and flushes it to disk. It then replaces the destination file atomically (in one step, so readers never see a half-written file). Fort detects concurrent changes before replacing the file, but an external writer can still race the final rename. If syncing the directory fails after replacement, the new file is in place, but it is not guaranteed to survive a system crash.

### Key backup and recovery

- **Back up each private key separately.** The file is plaintext, created with mode `0600` in a directory outside the project. Fort creates missing directories with mode `0700`. Keep an encrypted offline backup and test it by unlocking a trusted copy of the encrypted document on a trusted machine. Never commit the private key or bundle it with a deployment.
- **To restore**, use the matching private key at the [unlock prompt](#unlock-prompts). For `@path`, restore a regular file outside the project, at most 64 KiB, with mode `0600` or `0400` and no symlinks in the path. Filenames and comments are descriptive. If all copies of the matching private key are lost, the public key cannot recover the environment.
- **If setup or replacement is interrupted**, keep all private keys and inspect the encrypted document from **Key details**. Verify by unlocking before discarding anything. If only the private key was saved during initialization, choose **Create secrets** again with a fresh private-key destination. A new run generates a different pair.
- **Keep old keys for old backups.** Rotation protects the rewritten document only. Historical files remain decryptable with their original private keys. If a key leaks, use **Key details → Replace key pair** on a trusted machine, revoke and replace exposed application credentials at their source, update the values, and redeploy. Rotating only the master key won’t lock out someone who has the private key.

### What encryption does not protect

- **Metadata and history:** Variable names, the key name, and the public key are visible. Unchanged ciphertexts reveal which entries stayed the same. Treat the name and fingerprint as hints until unlock. The fingerprint is the lowercase hexadecimal SHA-256 digest of the canonical public key text without a trailing newline. Fort checks the full public key derived from your private key, not the fingerprint.
- **Origin and freshness:** The authentication code is not a signature. Anyone with the public key can create a completely new valid document. An older valid file can also be replayed in full. Verify the source and revision of both project files separately before launching.
- **Runtime exposure:** A compromised host, clipboard, or terminal can capture keys or plaintext during unlock. Go cannot guarantee that every copy is erased from memory. Podman, containers, and application logs can expose deployed values even after Fort exits.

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
| `make lint` | Checks source and test files against `.golangci.yml` |
| `make fmt` | Formats code with `gofumpt` and `goimports` |
| `make build && python3 examples/podman-secrets-smoke/offline.py` | Exercises setup, editing, transfer and launch through pseudoterminals with a stub runtime (Python 3.11+) |
| `make test-compose-argv` | Tests `podman-compose` with a stub Podman and fails if dummy values reach argv (command-line arguments) |
| `make test-fort-up` | Runs the [Podman runtime smoke tests](examples/podman-secrets-smoke/). Requires rootless Podman, `podman-compose` 1.6.0, Python 3, and pre-pulled BusyBox |
| `make vuln` | Runs a vulnerability scan. Requires `govulncheck` on `PATH` |

## Project docs

Read these documents for more detail on Compose secrets, releases, architecture, and roadmap plans:

- [Encryption and recovery](docs/encryption.md): Version 1 format, limits, verification and test vectors.
- [Local measurements](docs/encryption-measurements.md): Snapshot sizes, dependencies and benchmarks.
- [Compose secrets guide](docs/compose-secrets.md): Opt-in syntax, runtime secret ownership, and cleanup.
- [Open work](docs/roadmap.md): Tasks that are not yet implemented.
- [Release process](docs/releases.md): How version tags build and publish downloads.
- [APT distribution](docs/apt-distribution.md): Cloudsmith signing key, verification record and self-hosted fallback.
- [Product decisions](docs/product-brief.md): Design choices and tradeoffs.

## License

Fort Hamilton's own code is licensed under the [MIT License](LICENSE). Third-party code retains its original licenses. See [release licenses and notices](docs/releases.md#licenses-and-source).
