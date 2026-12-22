# Install Fort on Debian

## Install today

Use Debian 13 (`trixie`) on `amd64` with `sudo` and `ca-certificates`. The [installer](#automatic-installation) and [manual steps](#manual-installation) use the same signed [Cloudsmith](https://cloudsmith.com) repository. Choose one method. Neither needs an account or `gpg`.

If you already use the repository, [upgrade with your existing source](#verify-and-upgrade). This includes the original release candidate. Future release candidates are [direct downloads](#install-a-single-download-without-a-repository) only.

If you use Debian’s `fort-validator`, choose the [portable archive](../README.md#linux-release-download) instead. Both Debian packages install `/usr/bin/fort`.

## Automatic installation

This method runs a script from GitHub Pages. [Read the script](install.sh) before you run it. The script compares the APT source file with a checksum inside the script. That comparison cannot tell you whether the script itself is genuine. To use a checksum from a separately trusted copy of this guide, [install manually](#manual-installation).

With `curl` installed, run this command as your normal user in an interactive terminal. Do not pipe it into `sudo sh`.

```sh
(installer=$(curl -fsSL --proto '=https' https://sppamlite.github.io/fort-hamilton/install.sh) && [ -n "$installer" ] && sh -c "$installer")
```

The command runs the script only if the download succeeds and returns a nonempty file. The installer reuses an unchanged current or original Fort source. It uses `sudo` only to add the source if needed, refresh APT and install the exact version that APT selects. It stops unless that version matches `X.Y.Z` and comes only from the expected Cloudsmith repository. After installation, run `fort`.

If the installer reports that `PATH` does not select the installed program, run `/usr/bin/fort`. Use `command -v fort` to find which copy your shell selects. Review your `PATH` before you change it.

If the installer added the source before APT failed, the source stays in place. Fix the reported error and rerun the installer. If you edited the source or have duplicate entries, review them first. For a separate manual Cloudsmith entry, go to [step 2](#2-refresh-apt-and-check-the-candidate).

## Manual installation

You do not need `curl` or a downloaded shell script. Run one command at a time. Stop on any error.

If you already have `fort-hamilton.sources`, `fort-hamilton-testing.sources` or a manual Cloudsmith entry, start at [step 2](#2-refresh-apt-and-check-the-candidate). The URL and signing key are the same. Never add a second entry.

### 1. Add the repository once

Use a trusted copy of this guide for the SHA-256 checksum below. APT compares the entire file, including the public key in `Signed-By`, against that checksum before `sudo` installs the file.

```sh
/usr/lib/apt/apt-helper download-file \
  https://sppamlite.github.io/fort-hamilton/fort-hamilton.sources \
  "$HOME/fort-hamilton.sources" \
  SHA256:12cd86bde43094a1ebd8f684c46c14c2210d45a12640dd022f2b9fccffeb41be &&
sudo install -m644 "$HOME/fort-hamilton.sources" /etc/apt/sources.list.d/fort-hamilton.sources
```

If the checksum does not match, stop and investigate. If Pages is unavailable, use the [manual Cloudsmith setup](apt-distribution.md#manual-setup-without-github-pages) instead.

### 2. Refresh APT and check the candidate

```sh
sudo apt update --error-on=any
```

Run `apt policy fort-hamilton`. The candidate is the version that APT plans to install. Continue only if it is a final `X.Y.Z` version from `https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian` under `trixie/main`. If the candidate is missing, comes from elsewhere or contains `~rc`, stop.

### 3. Install Fort

```sh
sudo apt install --no-remove fort-hamilton
```

## Verify and upgrade

Run `apt policy fort-hamilton` and `/usr/bin/fort --version`. For Debian package `X.Y.Z`, expect `fort (vX.Y.Z)`. Run `fort` to open the editor. You do not need Podman unless you [launch services](../README.md#launch-with-fort-up) or inspect containers.

APT offers stable releases during normal upgrades. To upgrade now, repeat [steps 2 and 3](#2-refresh-apt-and-check-the-candidate). Compare the installed version with the package version again. Upgrading from `0.4.0~rc.4` to `0.7.0` needs no uninstall or change of repository.

## Uninstall

Run `sudo apt remove fort-hamilton`. To stop receiving repository updates, remove only the source you added. For a fresh automatic installation, run `sudo rm /etc/apt/sources.list.d/fort-hamilton.sources`. For an older or manual installation, identify the source filename first. After removing the source, run `sudo apt update --error-on=any`.

## Install a single download without a repository

Follow the [Linux download instructions](../README.md#linux-release-download) with the `.deb` and `SHA256SUMS` from the same release. The instructions compare the package with the release before installation. This method does not add a repository for updates.
