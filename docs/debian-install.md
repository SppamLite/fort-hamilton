# Install Fort on Debian

## Install today

On Debian 13 (`trixie`) `amd64` with `sudo` and `ca-certificates`, choose the [installer](#automatic-installation) or the [manual steps](#manual-installation). Both use the same signed [Cloudsmith](https://cloudsmith.com) repository. Neither needs an account or `gpg`.

If you already use `fort-hamilton.sources`, `fort-hamilton-testing.sources` or a manual Cloudsmith entry, [upgrade with that source](#verify-and-upgrade). The two `.sources` files are identical. There is no separate testing feed. Never add a second entry.

If you use Debian’s `fort-validator`, choose the [portable archive](../README.md#linux-release-download) instead. Both Debian packages install `/usr/bin/fort`.

## Automatic installation

[Read the script](install.sh) before you run it. You must trust GitHub Pages to deliver the script. Its checksum protects the APT source file, not the script itself. To use a checksum from an independently trusted copy of this guide, [install manually](#manual-installation).

With `curl` installed, run this command as your normal user in an interactive terminal. It works in Bash, Fish and `sh`. Do not pipe it into `sudo sh`.

```sh
sh -c 'installer=$(curl -fsSL --proto "=https" https://sppamlite.github.io/fort-hamilton/install.sh) && [ -n "$installer" ] && exec sh -c "$installer"'
```

The command runs the script only after a successful, nonempty download. The installer reuses either unchanged `.sources` file. It uses `sudo` only to add a missing source, refresh APT and install the exact [candidate from Cloudsmith](#2-refresh-apt-and-check-the-candidate) without removing packages. It then compares the installed version with the candidate and makes sure that `fort` resolves to `/usr/bin/fort`.

The installer follows the signed APT index, not the latest GitHub tag. A new release becomes available through APT after Cloudsmith publishes the package and updates the index. Run `apt policy fort-hamilton` to see the installed version and the candidate.

If APT fails, the new source stays in place. Fix the reported error before you retry. Review edited or duplicate entries before you proceed. For a separate manual entry, continue at [step 2](#2-refresh-apt-and-check-the-candidate).

## Manual installation

You do not need `curl` or a downloaded shell script. If the repository is already configured, start at [step 2](#2-refresh-apt-and-check-the-candidate). Run one command at a time. Stop on any error.

### 1. Add the repository once

Take the SHA-256 checksum below from an independently trusted copy of this guide. A checksum from the download site alone cannot authenticate the file. APT compares the entire file, including the public key in `Signed-By`, with that checksum before `sudo` installs it.

```sh
/usr/lib/apt/apt-helper download-file \
  https://sppamlite.github.io/fort-hamilton/fort-hamilton.sources \
  "$HOME/fort-hamilton.sources" \
  SHA256:12cd86bde43094a1ebd8f684c46c14c2210d45a12640dd022f2b9fccffeb41be &&
sudo install -m644 "$HOME/fort-hamilton.sources" /etc/apt/sources.list.d/fort-hamilton.sources
```

If the checksum does not match, stop and investigate. If Pages is unavailable, use the [manual Cloudsmith setup](#manual-setup-without-github-pages) instead.

### 2. Refresh APT and check the candidate

```sh
sudo apt update --error-on=any
```

Run `apt policy fort-hamilton`. The candidate is the version that APT plans to install. Continue only if it is a final `X.Y.Z` version and the only repository that offers that version is `https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian` under `trixie/main amd64`. If the candidate is missing, contains `~rc` or has another origin, stop.

### 3. Install Fort

```sh
sudo apt install --no-remove fort-hamilton
```

## Verify and upgrade

APT offers stable releases during normal upgrades. To upgrade now, repeat [steps 2 and 3](#2-refresh-apt-and-check-the-candidate) without uninstalling Fort or replacing the source.

After installation or upgrade, compare `apt policy fort-hamilton` with `/usr/bin/fort --version`. For installed package `X.Y.Z`, expect `fort (vX.Y.Z)`. Run `fort` to open the editor. You need Podman only to [launch services](../README.md#launch-with-fort-up) or inspect containers.

If `PATH` selects a different program, run `/usr/bin/fort`. Use `command -v fort` to identify the other copy before you change `PATH`.

## Uninstall

Run `sudo apt remove fort-hamilton`. To stop receiving repository updates, remove only the source you added. For a fresh automatic installation, run `sudo rm /etc/apt/sources.list.d/fort-hamilton.sources`. For an older or manual installation, identify the source filename first. After removing the source, run `sudo apt update --error-on=any`.

## Install a single download without a repository

Follow the [Linux download instructions](../README.md#linux-release-download) to compare the `.deb` with `SHA256SUMS` from the same immutable release before installation. This method does not add a repository for updates. For a release candidate, use the files from its own [GitHub release](https://github.com/SppamLite/fort-hamilton/releases), not the stable release.

## Manual setup without GitHub Pages

Use this fallback only if Pages is unavailable and you have no Fort source. Otherwise, use the [Debian guide](#manual-installation). Stop if any command fails.

As your normal user, download the key with the SHA-256 from an independently trusted copy of the [key record](#cloudsmith-repository):

```sh
/usr/lib/apt/apt-helper download-file https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key "$HOME/fort-hamilton.asc" SHA256:68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330
```

Only if the digest matches, install the key:

```sh
sudo install -Dm644 "$HOME/fort-hamilton.asc" /etc/apt/keyrings/fort-hamilton.asc
```

Use the key only for this source:

```sh
printf '%s\n' 'deb [arch=amd64 signed-by=/etc/apt/keyrings/fort-hamilton.asc] https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian trixie main' | sudo tee /etc/apt/sources.list.d/fort-hamilton.list
```

Continue with [the APT refresh and candidate comparison](#2-refresh-apt-and-check-the-candidate).

## Cloudsmith repository

[Cloudsmith](https://cloudsmith.com) provides free open-source hosting for `sppamlitte/fort-hamilton`. The public repository is `https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian` for Debian 13 `amd64`, suite `trixie` (not `stable`), component `main`. It is not part of Debian's archive.

GitHub Pages serves the [installer](install.sh) and [APT source file](fort-hamilton.sources). Cloudsmith serves the packages and indexes. For publication and monitoring, see the [release guide](releases.md#promote-a-debian-package-to-cloudsmith).

Cloudsmith [signs the repository metadata](https://docs.cloudsmith.com/supply-chain-security/signing-keys) with its own key. APT authenticates that signature, not the identity of the GitHub build. We compared the fingerprint of the [public key](https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key) with Public Keys in the authenticated Cloudsmith dashboard:

| Cloudsmith key record | Value |
| --- | --- |
| OpenPGP fingerprint | `0672 B63D 3C2C EC48 0997 E5E3 C645 7CE2 6755 3125` |
| SHA-256 of the ASCII-armored key file | `68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330` |

The [manual installation](#manual-installation) and [automatic installer](#automatic-installation) use the SHA-256 of the entire `.sources` file. Use the key digest above only for the [fallback without Pages](#manual-setup-without-github-pages).

If the key changes, stop. Compare the new fingerprint with the authenticated dashboard. Before you rotate keys or move providers, plan an authenticated update for existing clients. APT does not fetch a new embedded key when Pages changes.

Update the fingerprint, key digest and fallback command here together with the embedded key in `fort-hamilton.sources`. Recompute the source file digest for `install.sh`, `debian-install.md` and `index.html`. Never upload private keys or give CI personal Cloudsmith credentials. Retain [linked attribution](https://docs.cloudsmith.com/resources/open-source-hosting-policy).
