# Install Fort on Debian

## Install today

Use a Debian 13 (`trixie`) server on `amd64` with `sudo` and `ca-certificates`. [Cloudsmith](https://cloudsmith.com) hosts Fort’s public **testing** feed; it contains release candidates, not a Fort stable release. GitHub Pages hosts the setup file, not the packages. No Cloudsmith or GitHub account is required.

If you use Debian’s `fort-validator`, choose the [portable archive](../README.md#linux-release-download) instead. Both Debian packages install `/usr/bin/fort`.

### 1. Add the repository once

From your SSH session, download the `.sources` file as your normal user. Debian’s APT helper checks the SHA-256 of the entire file, including the public signing key embedded in `Signed-By`. You don’t need `curl` or `gpg` for this setup.

```sh
/usr/lib/apt/apt-helper download-file \
  https://sppamlite.github.io/fort-hamilton/fort-hamilton-testing.sources \
  "$HOME/fort-hamilton-testing.sources" \
  SHA256:12cd86bde43094a1ebd8f684c46c14c2210d45a12640dd022f2b9fccffeb41be &&
sudo install -m644 "$HOME/fort-hamilton-testing.sources" /etc/apt/sources.list.d/fort-hamilton-testing.sources
```

If the checksum doesn’t match, stop and investigate. If Pages is unavailable, use the [manual Cloudsmith setup](apt-distribution.md#manual-setup-without-github-pages) instead. Don’t configure both sources.

### 2. Refresh APT and check the candidate

```sh
sudo apt update --error-on=any && apt policy fort-hamilton
```

Confirm that the candidate is the version you want from `dl.cloudsmith.io` under `trixie/main`. The initial candidate is `0.4.0~rc.4`.

### 3. Install Fort

```sh
sudo apt install --no-remove fort-hamilton
/usr/bin/fort --version
```

The `0.4.0~rc.4` package reports `fort (v0.4.0-rc.4)`. Run `fort` to open the editor. You only need Podman to [launch services with `fort up`](../README.md#launch-with-fort-up). APT can offer newer testing releases during normal upgrades.

## Target install experience

**Planned, not a live endpoint or release channel.** The goal is three actions over SSH: trust the repository key, add the repository, and install `fort-hamilton` with APT. On Debian 13, one `.sources` file can handle the first two actions together.

With a Fort-owned HTTPS URL and a published checksum, the commands would look like this (`example.org` and the checksum are placeholders; don’t run this example as written):

```sh
/usr/lib/apt/apt-helper download-file \
  https://apt.example.org/fort-hamilton.sources \
  "$HOME/fort-hamilton.sources" 'SHA256:<published-checksum>' &&
sudo install -m644 "$HOME/fort-hamilton.sources" /etc/apt/sources.list.d/fort-hamilton.sources &&
sudo apt update --error-on=any && sudo apt install --no-remove fort-hamilton
```

- **One setup file, no installer script.** The `.sources` file contains the repository address and the public key embedded in `Signed-By`, so there’s no separate download or dearmoring step. A separate public key URL can support manual setup: verify the ASCII-armored key, install it under `/etc/apt/keyrings/`, and reference it with `Signed-By`.
- **Stable by default when available.** The public instructions for production servers should point to a Fort stable feed, with release candidates in a separate opt-in testing feed. Debian stable is the client OS; the APT suite should name the supported Debian codename (currently `trixie`).
- **Advertise only published architectures.** Start with `amd64`. Add `arm64` only after Fort builds, publishes, and tests Debian packages for it.

The current setup already uses one verified file and standard APT commands. A project-owned address and a separate stable feed are the remaining pieces of the target. GitHub Pages can serve the setup file while Cloudsmith continues to sign and serve the APT repository. A project-owned hostname for the repository itself is optional and needs provider support.
