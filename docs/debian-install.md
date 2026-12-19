# Install Fort on Debian

## Install today

Use Debian 13 (`trixie`) on `amd64` with `sudo` and `ca-certificates`. Choose **one** installation method. Both use the same [Cloudsmith](https://cloudsmith.com) repository and receive updates through APT. Neither requires an account or `gpg`.

**First stable release pending.** The repository was initially used for `0.4.0~rc.4`. Wait for a final version before using the commands below for a stable install. Future release candidates are [direct downloads](#install-a-single-download-without-a-repository) only.

If you use Debian’s `fort-validator`, choose the [portable archive](../README.md#linux-release-download) instead. Both Debian packages install `/usr/bin/fort`.

## Automatic installation

After the first stable release, copy and paste this command into an interactive terminal as your normal user. It requires `curl`. Don’t pipe it into `sudo sh`.

```sh
curl -fsSL https://sppamlite.github.io/fort-hamilton/install.sh | sh
```

This executes code served by GitHub Pages. [Inspect the installer](install.sh) before running it. The script checks the `.sources` file against its embedded SHA-256, but that check cannot authenticate the script itself. To use a pin from a separately trusted copy of this guide instead, choose [manual installation](#manual-installation).

The installer checks your system, reuses an unchanged current or historical Fort source, and uses `sudo` only to add the source if needed, refresh APT and install the exact stable candidate. It stops if the version isn’t `X.Y.Z` or that version doesn’t come exclusively from the expected Cloudsmith repository. When it reports success, run `fort`.

If APT fails after the source was added, the source stays configured. Fix the reported error and rerun the installer. For an existing manual Cloudsmith entry, skip to [step 2](#2-refresh-apt-and-check-the-candidate). If a file was edited or you have duplicate entries, review them before proceeding. Never configure the same repository twice.

## Manual installation

No `curl` or downloaded shell script is required. Run one command at a time and stop on any error.

**Already configured?** If you have `fort-hamilton.sources`, `fort-hamilton-testing.sources` or the manual Cloudsmith entry, skip step 1. The URL and signing key are unchanged.

### 1. Add the repository once

Use a trusted copy of this guide for the SHA-256 pin. APT checks the whole file, including the public key embedded in `Signed-By`, before `sudo` installs it.

```sh
/usr/lib/apt/apt-helper download-file \
  https://sppamlite.github.io/fort-hamilton/fort-hamilton.sources \
  "$HOME/fort-hamilton.sources" \
  SHA256:12cd86bde43094a1ebd8f684c46c14c2210d45a12640dd022f2b9fccffeb41be &&
sudo install -m644 "$HOME/fort-hamilton.sources" /etc/apt/sources.list.d/fort-hamilton.sources
```

If the checksum fails, stop and investigate. If Pages is unavailable, use the [manual Cloudsmith setup](apt-distribution.md#manual-setup-without-github-pages) instead. Don’t configure both sources.

### 2. Refresh APT and check the candidate

```sh
sudo apt update --error-on=any
```

Check `apt policy fort-hamilton` before installing. Expect a final `X.Y.Z` candidate from `https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian` under `trixie/main`. Stop if the candidate is missing, comes from elsewhere or contains `~rc`.

### 3. Install Fort

```sh
sudo apt install --no-remove fort-hamilton
```

## Verify and upgrade

Run `apt policy fort-hamilton` and `/usr/bin/fort --version`. Debian version `X.Y.Z` should report `fort (vX.Y.Z)`. Launch the editor with `fort`. You only need Podman to [launch services with `fort up`](../README.md#launch-with-fort-up).

APT offers future final releases during normal upgrades. To upgrade explicitly, repeat steps 2 and 3 and check the installed version again. Debian sorts `0.4.0~rc.4` before `0.4.0`, so upgrading from the original candidate to that final version needs no uninstall.

## Uninstall

Run `sudo apt remove fort-hamilton`. To stop receiving repository updates, remove only the source you added. For the automatic installer on a fresh system, that’s `sudo rm /etc/apt/sources.list.d/fort-hamilton.sources`. For older or manual setups, check the filename first. Then run `sudo apt update --error-on=any`.

## Install a single download without a repository

Download the `.deb` and `SHA256SUMS` from the same [immutable GitHub release](https://github.com/SppamLite/fort-hamilton/releases) into an empty directory. For example, for `v0.4.0-rc.4`:

```sh
deb=fort-hamilton_0.4.0.rc.4_amd64.deb
awk -v file="$deb" '$2 == file' SHA256SUMS | sha256sum --strict -c - &&
  sudo apt install --no-remove "./$deb"
```

Expect the exact filename followed by `: OK` before installation. This checks the package against that release and does not subscribe you to updates.
