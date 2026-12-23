# Fort Hamilton

Your secrets. Your machine.

Fort Hamilton (`fort`) is a terminal editor for application secrets on Linux. It encrypts the values you normally put in a `.env` file and saves them in `<name>.fort.json`. You can edit the file offline without Podman or a key service.

Keep using a local `.env` file during development. Your application can read the same environment variables in production without a Fort library or decryption code.

To start services on a server, transfer the encrypted file, not the private key. Run `fort up` beside `compose.yaml`, review the launch plan and unlock the file at the prompt. Each service gets only the secrets you select for it.

The [version 1 encryption format](docs/encryption.md) needs independent security review before production use.

| I want to… | Start here |
| --- | --- |
| Install Fort | [Debian 13 with APT](#debian-13-via-apt), [Linux downloads](#linux-release-download) or [source build](#build-from-source) |
| Try the editor | [Create a file](#create-an-encrypted-file), [import a `.env` file](#import-an-existing-dotenv-file) or [open the demo](examples/secrets-demo/) |
| Edit an existing file | [Unlock prompts](#unlock-prompts) and [editor controls](#editor-controls) |
| Manage keys | [Backup and recovery](#key-backup-and-recovery), [key changes](#inspect-rename-or-rotate-keys) and [rotation limits](#security) |
| Run services | [Secret API demo](examples/secret-api/), [Compose setup](docs/compose-secrets.md), [launch](#launch-with-fort-up) and [logs](#read-container-status-and-logs) |
| Work on Fort | [Development](#development), [roadmap](docs/roadmap.md) and [release process](docs/releases.md) |

## Installation

Fort supports Linux `amd64` (`x86_64`) only. It does not support ARM. The [installation page](https://sppamlite.github.io/fort-hamilton/) lists the downloads.

### Debian 13 via APT

If you use Debian’s `fort-validator`, use the [portable archive](#linux-release-download) instead. Both Debian packages install `/usr/bin/fort`. If you already installed Fort through APT, [upgrade without adding a second source](docs/debian-install.md#verify-and-upgrade).

The command below runs a [downloaded script](docs/install.sh). To install without running that script, follow the [manual steps](docs/debian-install.md#manual-installation). Both methods use the same signed [Cloudsmith](https://cloudsmith.com) repository for updates.

With `curl`, `sudo` and `ca-certificates` installed, run this command as your normal user in an interactive terminal:

```sh
(installer=$(curl -fsSL --proto '=https' https://sppamlite.github.io/fort-hamilton/install.sh) && [ -n "$installer" ] && sh -c "$installer")
```

### Linux release download

For an installation without root, choose `fort-linux-amd64.tar.gz`. For a system package, choose the Debian `.deb` or Fedora `.rpm`. Neither package adds a repository for updates.

Download one file and `SHA256SUMS` from the [same immutable v0.7.0 release](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.7.0) into an empty directory. You do not need a GitHub account. In that directory, run this block in Bash and enter the exact filename:

```bash
unset verified
read -r -p 'Downloaded filename: ' file
[[ -f ./$file && $file != */* ]] &&
  awk -v file="$file" '$2 == file' SHA256SUMS | sha256sum --strict -c - &&
  verified=$file
```

If you do not see your filename followed by `: OK`, stop. The checksum tells you whether the download matches the release, not who built it. In the same Bash session, install the file that passed:

```bash
case "${verified:-}" in
  fort-linux-amd64.tar.gz) tar -xzf "$verified" fort && install -Dm755 fort "$HOME/.local/bin/fort" ;;
  fort-hamilton_*_amd64.deb) sudo apt install --no-remove "./$verified" ;;
  fort-hamilton-*.x86_64.rpm) sudo dnf install "./$verified" ;;
  *) echo 'No verified Fort download. Nothing installed.' >&2 ;;
esac
```

Run `command -v fort` and `fort --version`. Make sure that the path and version match your installation. An older copy in `$HOME/.local/bin` can take precedence over `/usr/bin/fort`.

### Build from source

Use Linux `amd64` and Go 1.27.5 or newer. Fort includes its encryption libraries. From the repository root, run:

```sh
go build -o fort ./cmd/fort
./fort --help
```

To install your build for your user, run:

```sh
install -Dm755 ./fort "$HOME/.local/bin/fort"
```

## Create an encrypted file

Use a separate directory for each environment, such as `sandbox/` and `production/`. Fort stops if it finds more than one `.fort.json` or `<name>.fort.json` in the current directory. Keep the private key outside that directory. You need `compose.yaml` only for container operations.

For a first run, start in an empty directory on a trusted machine. Use dummy values only.

1. Run `fort` in an interactive terminal. Choose `Create secrets`.
2. Enter a key name such as `bath-beach-sandbox`, or press `Enter` to accept the suggested directory name. Use 1–128 ASCII letters, digits, hyphens, underscores or periods. Fort rejects `.` and `..` alone and names that contain `AGE-SECRET-KEY-` in any letter case.
3. Choose a new private key file outside the project and any Git repository. If Fort finds a `.git` file or directory above the destination, it warns you before you confirm. Press `Enter` to accept the suggested path under `$XDG_CONFIG_HOME/fort/keys/`, normally `~/.config/fort/keys/bath-beach-sandbox.private`.
4. Review both paths. For `bath-beach-sandbox`, Fort creates `bath-beach-sandbox.private` at the suggested location and `bath-beach-sandbox.fort.json` in the project. Press `y` to create both files, `n` to edit the private key path or `Esc` to cancel. Fort never overwrites either file during setup.
5. In the editor, press `n` to add a row. Type `API_TOKEN`. Press `Tab` and enter `not-a-real-token`.
6. Choose `Done` to apply the row. Choose `Save` to write the encrypted file.
7. [Back up the private key](#key-backup-and-recovery). You need it to reopen the file.

## Import an existing dotenv file

If the directory contains no encrypted file, `fort` offers to import `.env`, `.env.*` or `*.env`. It skips symbolic links and templates such as `.env.example` and `app.sample.env`. The [secrets demo](examples/secrets-demo/) includes a sample `.env.staging`.

1. Run `fort` in the project directory. Choose `Import` and select one file. Fort does not merge files.
2. Choose a key name and a new private key path as in [Create an encrypted file](#create-an-encrypted-file).
3. Review the source, variable count and both output paths. Press `y` to encrypt the values and open the saved file.

When you confirm, Fort reads the source again. If the file changed, was replaced or is no longer available, Fort stops before it writes either output. Start the import again to review the current file.

Fort leaves the original file in plain text. Keep it out of Git. Fort warns if Git tracks the file, does not ignore it or cannot report its status. An ignore rule does not remove a tracked file or its history. Back up the private key before you remove the original file.

Fort accepts UTF-8 files up to 8 MiB. Secret values must contain only printable ASCII characters (space through `~`). If Fort finds a duplicate name or unsupported syntax, it reports the line number. Use these rules:

- Write `KEY=value` or `export KEY=value`. Comments and empty values are valid.
- Quote values that contain spaces. Write each value on one line. In double quotes, use `\\` for a backslash and `\"` for a double quote. Fort rejects escapes such as `\n` and `\t`.
- Use single quotes for literal text such as `$NAME` or `${NAME}`. Fort does not expand references, read values from the process environment or run shell commands.

## The TUI

Run `fort` to open the terminal user interface (TUI). Use `↑` and `↓` to move, `Enter` to select and `q` to quit from the home screen. To reopen a file, choose `Edit secrets`.

### Review before you confirm

If a review needs more than one page, press `↓` for the next page or `↑` to go back. Fort accepts `y` only on the last page. If you resize the terminal, the review starts again on the first page. Press `Esc` to cancel.

### Unlock prompts

Never put a private key in a shell command. At the masked prompt, paste one complete private key. You can paste the entire single-key file with its comments and line breaks. Fort does not save pasted keys.

Keep the private key file on a trusted workstation. Do not copy it to the server. Fort accepts key text only, not a file path. When you unlock on a server, the server still receives the key in memory.

Follow the shortcut on the prompt:

- If you see `Enter Unlock`, press `Enter`. The terminal sent the paste as one block.
- If you see `Ctrl+] Unlock`, press Control and right bracket together. When you type or the terminal sends individual keystrokes, `Enter` inserts a newline instead.
- To cancel, press `Esc`. To clear the input, press `Ctrl+U`.

Do not reveal input in a shared or recorded terminal. Press `↓` to show or hide the input. If the input is too long to fit, the preview shows the end.

### Editor controls

Click a name or value to edit it. Click `Done` to apply the row in memory. Only `Save` writes the encrypted file. Values start hidden. Do not choose `Reveal` in a shared or recorded terminal.

If the editor shows `Directory sync failed`, keep it open and choose `Save` again. The file is visible, but a crash could still undo the save. If you made no further edits, Fort retries the sync without rewriting the file.

If another editor saves first, Fort combines independent edits in memory. If both editors changed the same variable differently, Fort shows the name but hides both values. Press `l` to keep your local change or `d` to keep the change on disk. Either change can be a deletion. Press `Esc` during the review to cancel all choices and return to your original draft. After the review, inspect the combined draft and choose `Save` again if you have unsaved changes. Fort does not export a plaintext copy.

If the terminal does not send mouse clicks, use the keyboard. To select a button, press `←` or `→`, then `Enter`. If a variable name does not fit in the edit field, Fort shows the full name before it applies the edit. For a rename, review both names. The delete prompt shows the full name and hides the value. Delete and discard confirmations start on `Cancel`.

| Action | Key |
| --- | --- |
| Move between rows | `↑` / `↓` |
| Add a row or edit the selected row | `n` / `Enter` |
| Move from name to value or back to name | `Tab` / `Shift+Tab` |
| Focus the row buttons (Done, Reveal, Cancel) | `↓` in either field |
| Apply the row without saving the file | `↓`, then `Enter` in either field |
| Focus the table buttons (Add, Find, Reveal, Delete, Save) | `Tab` in the table |
| Find a variable by name | `/` |
| Save changes to disk | `Shift+Tab`, then `Enter` in the table |
| Leave the buttons, cancel an edit or go back | `Esc` |

Fort accepts only printable ASCII characters in secret values (space through `~`, bytes `0x20` to `0x7E`). Values can be empty. Fort preserves leading and trailing spaces. This rule applies to the editor, dotenv imports and encrypted documents. Fort cannot open a document that contains an unsupported value.

In the value field, Fort treats backslashes literally. For example, `\n` means two characters. If you enter a tab, a line break or a non-ASCII character such as `，`, cancel the edit and enter the value again.

## Security

Fort encrypts values, not variable names, the key name or the public key. Unchanged entries remain recognizable across saves. Anyone with the public key can create a new valid file, and an older valid file can replace the current one. Before launch, make sure that both project files come from a trusted source and match the intended revision.

Fort uses a random master key for each new document. Rotate it before 1 million value encryptions across all copies that share it. Never reach `2^32` encryptions with one key. Count individual value encryptions, including empty values, repeated edits, branches and restored backups, not saves or current rows. Fort cannot track all copies. If you do not know the history, rotate before editing and replace stale copies.

A copy of the deployment directory alone does not reveal the encrypted values. During `fort up`, Fort unlocks the whole document in memory and sends only the selected values to Podman. Podman’s default secret store can retain those values in plaintext. Anyone who controls the deployment account or the host may be able to read deployed secrets without the private key.

A compromised host, clipboard or terminal can expose keys and values. Go cannot guarantee that it erases all copies from memory. See the [encryption format](docs/encryption.md) for how Fort protects values, saves files and recovers after an interruption.

### Key backup and recovery

Fort writes the private key in plain text with permissions `0600`. It creates missing directories with permissions `0700`. Never commit the key or send it with a deployment. If you lose every copy, the public key cannot recover your secrets.

- For each private key, keep an encrypted offline backup. Test it by unlocking a trusted copy of the document on a trusted machine.
- To restore a key, open the backup on a trusted workstation. Paste the key at the [masked prompt](#unlock-prompts). Fort accepts up to 64 KiB, including comments.
- If setup or replacement stops midway, keep all keys. Open `Key details` and try to unlock the document before you discard anything. If setup saved only the key, run `Create secrets` with a fresh destination. Fort generates a different pair.
- Keep old keys for old backups. If a key leaks, replace the key pair on a trusted machine. Revoke and replace exposed credentials at their source, including any in backups. Update the values and redeploy. Rotating the master key alone does not block someone who knows the private key.

### Inspect, rename, or rotate keys

Choose `Key details` in `fort`. The name and fingerprint are hints until you unlock. Fort compares the entire public key, not the fingerprint. Before a change, review the document path and key name. Press `y` to confirm, then unlock with the current private key.

| Key | Result |
| --- | --- |
| `p` | Show the full public key without authentication. Use the arrow keys to page through it. |
| `n` | Rename the key label only. The keys and filenames stay the same. |
| `r` | Generate a new master key and encrypt all values again for the same key pair. |
| `k` | Replace the key pair and master key without renaming the document. Choose a name and new private key path. Approve the paths, then unlock with the old key. |

After rotation or replacement, reopen the file to test it. Back up any new private key and redeploy the updated file. Neither action changes application passwords or tokens.

## Launch with `fort up`

Use local rootless Podman (Podman without root) 5.4.2 or newer and `podman-compose` 1.3.0 or newer in the 1.x series. The Debian 13 packages meet these minimums. Use the same non-root account for Fort, images and containers. Fort does not pull or build images.

1. [Select secrets in `compose.yaml`](docs/compose-secrets.md#opt-in-syntax) and prepare the images locally. Try the [Secret API demo](examples/secret-api/) with public credentials or follow the [standalone walkthrough](https://github.com/SppamLite/fort-secret-api#test-a-release-with-fort) to create your own.
2. Transfer only the encrypted document over a trusted channel. Put it beside the trusted `compose.yaml` on the server.
3. In an interactive terminal, run `fort up` from that directory. For example:

   ```sh
   cd ~/.config/project-name/sandbox
   fort up
   ```

4. Review the resolved Compose path, encrypted document path and key name. For each service, check the image reference, image ID and digest. Check each variable name and alias against the destination file or environment variable. Fort hides the values.
5. On the last page, press `y` to approve the plan or `Esc` to cancel. At the [unlock prompt](#unlock-prompts), paste the private key and unlock to launch. The `Up` menu option uses the same review.

On systemd hosts, containers may stop when you log out of your last session. If Fort reports that user lingering is disabled, see [Keep containers running after logout](docs/compose-secrets.md#keep-containers-running-after-logout). The warning does not block launch.

Fort authenticates the entire document before it sends selected values to Podman. Canceling at the prompt or failing authentication leaves containers untouched. Once Compose starts, a failure can leave some services updated and others unchanged.

A launch can recreate all containers and interrupt service. Before Fort reports success, it checks that every planned container is running with the new generation. If Fort cannot verify the deployment, it keeps both old and new secrets. Test the application after launch to make sure that it uses the new credentials. Podman’s default secret store restricts access but does not encrypt secrets. Containers can restart without your private key. Use Podman or Cockpit to stop them. See [updates and cleanup](docs/compose-secrets.md#launch).

### Read container status and logs

Run `fort` from the same directory and choose `Logs`. Fort lists container names and states, including containers that exited. Press `Enter` for the last 100 lines or `f` to follow new lines. Press `Ctrl+C` to stop following or `Esc` to go back.

Use the same Podman account and keep `compose.yaml` at its launch path. Fort does not read its contents or need a private key, encrypted file or Compose provider to read logs. Applications can print secrets in logs.

## Development

For maintenance tasks, install [Babashka v1.13.231](https://github.com/babashka/babashka/releases/tag/v1.13.231) and put `bb` on your `PATH`. From the repository root, run `bb tasks` to list the available tasks. Run `bb test-dev` to test them. You do not need Babashka to build Fort with Go, install Fort or run it.

Run `bb build` to build `./fort` for Linux `amd64` with CGO disabled. The default version is `development`. To set a version, run `bb build --version v1.2.3`. Set `GO` to select a different Go executable. Run `bb clean` to remove only `./fort`.

If you need the version of `golangci-lint` that CI uses, run `bb install-lint` from the repository root. Add `GOBIN` (or `$(go env GOPATH)/bin` if unset) to `PATH`, or set `GOLANGCI_LINT` to the executable path.

Run `bb check` from the repository root. It tests Fort and the maintenance tasks, runs the Go linter and compares downloaded modules with their recorded hashes.

| Task | Command or guide |
| --- | --- |
| Test Fort | `bb test` |
| Run Go vet or verify module downloads | `bb vet` or `bb verify` |
| Format or lint Go code | `bb fmt` or `bb lint` |
| Check shell scripts or format development and test scripts | `bb check-shell` or `bb fmt-shell` |
| Run the Go race detector for Fort (requires a C compiler and development headers) | `bb race` |
| Scan Fort and its tests with the pinned `govulncheck` | `bb vuln` |
| Test setup and launch [without Podman](internal/acceptance/#test-without-podman-or-containers) | `bb test-offline` |
| Test for [secrets in Compose arguments](internal/project/testdata/compose-argv/) | `bb test-compose-argv` (expect a failure with `podman-compose` 1.6.0) |
| Test launch, rotation and logs with [rootless Podman](internal/acceptance/#live-test-prerequisites) | `bb test-fort-up` |
| Build the [Debian 13 acceptance kit](internal/acceptance/#debian-13-acceptance-kit) for a disposable guest | `bb debian-acceptance [--kit PATH] [--binary PATH]` |
| Build packages locally, publish a release or test the installer | [Release guide](docs/releases.md) |
| Verify existing packages without rebuilding | `bb check-packages [--tag TAG]` |
| Stage the homepage in a new directory without deploying it | `bb stage-homepage --site PATH` |
| [Compare the Debian package or preview an upload](docs/releases.md#promote-a-debian-package-to-cloudsmith) | `bb verify-apt --version TAG` or `bb promote-apt --version TAG` |
| [Check the signed index](docs/apt-distribution.md#monitor-the-signed-index) on Cloudsmith | `bb monitor-apt` |
| Review the package source and signing keys | [APT distribution](docs/apt-distribution.md) |
| Review project decisions and planned work | [Roadmap](docs/roadmap.md) |

### Build and release tasks

Put short maintenance tasks in [bb.edn](bb.edn), longer functions in [dev/tasks](dev/tasks) and tests in [dev/test](dev/test). Pass command arguments individually. For release tests, use temporary directories and local fixtures instead of real credentials, tags or `dist/` files. For distribution changes, follow the [release guide](docs/releases.md#what-ci-checks).

For example, run `bb verify-apt --help` to see the verification options. Both `bb verify-apt` and `bb promote-apt` contact GitHub. To compare a separate download without contacting Cloudsmith, pass `--cloudsmith-deb PATH` to `bb verify-apt`. Even a preview with `bb promote-apt` contacts Cloudsmith. Follow the [approval procedure](docs/releases.md#upload-with-the-cloudsmith-cli) before you use `--confirm TAG`.

CI runs `bb race` and `bb vuln` separately from `bb check`. Go downloads the scanner version in `dev/tasks/go.clj` on first use. The scanner queries the public Go vulnerability database at `https://vuln.go.dev`.

On Linux `amd64`, `bb check-shell` downloads ShellCheck and shfmt from GitHub on first use. It compares their SHA-256 hashes with the pins in [dev/tasks/tools.clj](dev/tasks/tools.clj) before it installs them in `.tools/`. You need `curl`, `tar`, `gzip` and `sha256sum`.

`bb fmt-shell` formats shell scripts under `dev/`, `internal/project/testdata/compose-argv/*.sh` and `internal/project/delegate.sh`. Run `bb check-shell` afterward. It also lints [the public installer](docs/install.sh). Do not format the installer with shfmt. Homepage staging and installer tests require the `repo=`, `url=` and `pin=` assignments to start in the first column.

## License

Fort Hamilton’s own code uses the [MIT License](LICENSE). Third-party code keeps its original licenses. See the [release licenses and notices](docs/releases.md#licenses-and-source).
