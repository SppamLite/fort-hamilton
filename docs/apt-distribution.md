# APT distribution

Cloudsmith hosts the APT repository. To install Fort, use the [Debian 13 guide](debian-install.md#install-today) or a [verified GitHub download](../README.md#linux-release-download) without a repository. To publish a package, follow the [Cloudsmith release procedure](releases.md#promote-a-debian-package-to-cloudsmith).

## Cloudsmith repository

[Cloudsmith](https://cloudsmith.com) provides free open-source hosting for `sppamlitte/fort-hamilton`. The public repository is `https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian` for Debian 13 `amd64`, suite `trixie`, component `main`. This is not Debian's own archive. We upload only final `vX.Y.Z` releases. The suite stays `trixie`, not `stable`. APT does not generally exclude release candidates, so keep future candidates on GitHub.

GitHub Releases hosts the original files and `SHA256SUMS`. The maintainer uploads the same local `.deb` to Cloudsmith by hand. GitHub Pages serves the homepage, [optional installer](install.sh) and [APT source file](fort-hamilton.sources), not the packages or indexes.

Cloudsmith [signs the repository metadata](https://docs.cloudsmith.com/supply-chain-security/signing-keys) with its own key. APT authenticates that signature, not the identity of the GitHub build. We compared the fingerprint of the [public key](https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/gpg.key) with Public Keys in the authenticated Cloudsmith dashboard:

| Cloudsmith key record | Value |
| --- | --- |
| OpenPGP fingerprint | `0672 B63D 3C2C EC48 0997 E5E3 C645 7CE2 6755 3125` |
| SHA-256 of the ASCII-armored key file | `68ccdf3d7bd96c1fd62d43fe82636f9e033caa2f30ffa8cc7d145f4f687ff330` |

The [manual installation](debian-install.md#manual-installation) uses the SHA-256 of the entire `.sources` file, not the key digest above. For a first install, take that digest from an independently trusted copy of the guide. A checksum from the same site as the file is not independent evidence. The [automatic installer](debian-install.md#automatic-installation) uses the same digest, but you must trust Pages to deliver the script itself.

If the Cloudsmith key changes, stop. Compare the new fingerprint with the authenticated dashboard before you update the embedded key and the digest in `install.sh`, `debian-install.md` and `index.html` together. Before you rotate keys or move providers, plan an authenticated update for existing clients. APT does not fetch a new embedded key when Pages changes. Never upload private keys or give CI personal Cloudsmith credentials. Retain [linked attribution](https://docs.cloudsmith.com/resources/open-source-hosting-policy).

### Monitor the signed index

Cloudsmith's signed metadata lacks `Valid-Until`. [Monitor signed APT index](../.github/workflows/monitor-apt.yml) runs daily at 08:23 UTC and on manual request on `master`. It downloads `trixie/InRelease` and uses `gpgv` with the key in [the source file](fort-hamilton.sources). Only after the signature passes does it read the signed `Date` and report the age in the run log.

The job fails if it cannot download the index or verify the signature. It also fails if the signed `Date` is missing, repeated, invalid, lacks a time zone, is more than five minutes in the future or is more than seven days old. The seven-day threshold alerts maintainers. It does not change APT settings or block Pages deployment.

To repeat the check, install [Babashka](../README.md#development), `curl`, `gpg` and `gpgv`. Run `bb monitor-apt` from the repository root. This command contacts Cloudsmith. If the date is too old, compare it with earlier runs and the last approved upload. Check the clock and contact Cloudsmith if the index did not refresh. Use the run history to [review the threshold](roadmap.md#package-distribution) before you set a maximum age on clients.

### Manual setup without GitHub Pages

If you already configured this repository, skip to [refreshing APT](debian-install.md#2-refresh-apt-and-check-the-candidate). Do not add a second entry. If Pages is unavailable and you have no entry, use the Cloudsmith key and source below. Stop if any command fails.

As your normal user, download the key with its recorded SHA-256:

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

Continue with [the APT refresh and candidate comparison](debian-install.md#2-refresh-apt-and-check-the-candidate).

## First stable release

The original `fort-hamilton-testing.sources` and the renamed `fort-hamilton.sources` contain identical bytes. Existing clients need no change. Do not create a second repository, change the key or configure both files.

We promoted [v0.7.0](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.7.0) to the existing Cloudsmith repository without replacing the release candidate. Debian 13 `amd64` selected `0.7.0` on a clean client and on an upgrade from `0.4.0~rc.4`. The automatic installer passed with the tagged `.sources` file and reused the source on a second run.

| Files that matched | SHA-256 |
| --- | --- |
| `fort-hamilton_0.7.0_amd64.deb` in the local build, immutable GitHub release and Cloudsmith | `b034873dfcca4ecdc6518e3db041217abacf1aad63c79413e3734133e78648c5` |
| Local executable and installed `/usr/bin/fort` | `b9701c9d24cc8124e418f99f01bbcfda21243550d41fbeb497f0ce3c408435d2` |

### Historical testing publication

The first Cloudsmith package was [`v0.4.0-rc.4`](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.4.0-rc.4), Debian version `0.4.0~rc.4`. The Cloudsmith `.deb` and immutable GitHub asset matched (SHA-256 `fcb992e9addee4267bab91d6541e1c1a59b4946d4a938c62b5a45deb8256f98f`). A clean installation from the live repository passed on Debian 13 `amd64` with the Pages `.sources` file. There is no separate Cloudsmith testing feed.
