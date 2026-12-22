# Two-file deployment rehearsal, 2026-12-22

Fort `v0.7.0` did not launch with the default Debian 13 Compose provider. The same installed binary passed the [API checks](fort-examples-and-testing.md#required-responses-from-get-apienv-variables) after a provider change and the installation of two recommended network packages. This was not a full release acceptance run.

## Test environment

- The disposable QEMU/KVM guest ran Debian 13.8 `amd64`. The workstation verified the Debian genericcloud image against the Debian SHA-512 list.
- The guest installed `fort-hamilton_0.7.0_amd64.deb` from the local release build at `73e2b3e2317bf6256d7d515adb42d0bfa0615a63`. Its SHA-256 digest matched `SHA256SUMS` on the workstation and the package copy in the guest: `b034873dfcca4ecdc6518e3db041217abacf1aad63c79413e3734133e78648c5`.
- `/usr/bin/fort --version` reported `v0.7.0`. The executable and the workstation release binary both had SHA-256 digest `b9701c9d24cc8124e418f99f01bbcfda21243550d41fbeb497f0ce3c408435d2`.
- A separate user without sudo ran rootless Podman `5.4.2` and Fort. The operator enabled user lingering before the successful launch.
- The workstation used the [Compose template and dotenv example](https://github.com/SppamLite/fort-secret-api/tree/1e66ca6890bc2814af94f66c92fa9d94bfbca9e5) at `1e66ca6890bc2814af94f66c92fa9d94bfbca9e5`. The deployment user pulled `ghcr.io/sppamlite/fort-secret-api@sha256:b31cf134ec7d9b0f0b35be892ca154d7cb55f77ddac0a493fbfb53327f8e7702` without registry credentials. The image ID was `758ce26ad5a4c8e658c66a4ceb120ecc96ead42400156c42be6917c858b0e6c0`.

## Failures and recovery

1. Fort rejected an unrelated hybrid key at the masked prompt. After cancellation, the user had no containers or Podman secrets. With the correct key, Fort refused Debian's `podman-compose` `1.3.0-1` and required `1.6.0`. This release does not show a launch plan or ask for confirmation before unlock.
2. The operator installed `podman_compose.py` from the PyPI `1.6.0` wheel as `/usr/local/bin/podman-compose`. The minimal install used `--no-install-recommends`. Netavark `1.14.0-2` could not find `nft`. Launch left a container in the `Created` state and retained two staged secrets. After installation of `nftables` `1.1.3-1`, `fort up` started the service and removed both earlier secret IDs.
3. The first restart after rotation stopped the container but failed during DNS cleanup. After installation of `aardvark-dns` `1.14.0-3`, the same container passed both `podman start` and `podman restart` without another unlock.

## Deployment results

The workstation imported only `APP_ENV` and `API_TOKEN` from a prepared dotenv file. It edited a copy of the encrypted document under the same key for rotation. The controller used an SSH terminal and forwarded the guest loopback endpoint over SSH.

| Stage | No token | Wrong token | Original token | Replacement token | `APP_ENV` |
| --- | --- | --- | --- | --- | --- |
| Initial successful launch | 401 | 401 | 200 | 401 | `production` |
| Unavailable image | 401 | 401 | 200 | 401 | `production` |
| Rotation | 401 | 401 | 401 | 200 | `staging` |
| Start after DNS recovery | 401 | 401 | 401 | 200 | `staging` |
| Restart | 401 | 401 | 401 | 200 | `staging` |

At each stage, `/healthz` returned HTTP 200 and `{"status":"ok"}` within 30 seconds. Every authenticated 200 response reported `API_TOKEN_SOURCE=/run/secrets/api-token`, `LOG_LEVEL=info` and `SQLITE_PATH=/data/messages.db`. The missing-image test required unlock before rejection. The container and secret IDs did not change. The operator restored the pinned Compose file before rotation.

The final directory contained only `compose.yaml` and `secret-api-production.fort.json`. Both matched the workstation copies. Only the two active Podman secrets remained. The deployment home, `/tmp` and `/var/tmp` contained no private key marker. Neither token nor the private key appeared in the checked launch output, HTTP responses, container logs or guest journal. This does not establish encryption of Podman's secret store.

The controller verified the startup messages with `podman logs`, not Cockpit. The manual Cockpit terminal and log checks remain open. The operator stopped the VM and removed its disk and temporary workstation files. Repeat the rehearsal on a fresh guest with a candidate that supports the Debian provider and launch review. Test the public installer separately after publication.
