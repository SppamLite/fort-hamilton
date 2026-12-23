# Remaining Fort Secret API release tests

Fort `v0.8.0-rc.1` deployed the API from two files on a clean Debian 13.8 `amd64` guest over SSH. The non-root deployment account used Debian’s rootless Podman 5.4.2 and `podman-compose` 1.3.0 without a provider replacement.

## Results from 2026-12-22

| Fort version | What passed | What the run did not cover |
| --- | --- | --- |
| `v0.7.0` | The API passed the response tests below over SSH after the operator replaced `podman-compose` 1.3.0 with 1.6.0 and installed `nftables` and `aardvark-dns`. | Fort refused Debian’s provider. This version had no launch review. The operator used `podman logs`, not Cockpit. |
| [`v0.8.0-rc.1`](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.8.0-rc.1) | Both offline drivers and both live Go tests passed with the same executable. On Debian 13.8, `/usr/bin/fort` passed isolation, name collision, partial failure, recovery and cleanup tests with Podman 5.4.2 and `podman-compose` 1.3.0. The workstation passed launch, rotation, restart and log tests with Podman 6.2.1 and `podman-compose` 1.6.0. | Both live tests used BusyBox, not the API. Neither tested the public installer. |

The RC executable’s SHA-256 was `97aa125cc538bd49f2198c286d66ddebc72f570af564aeb05d030b4020565e2c`. Both runs used BusyBox `1.38.0` with image ID `62fb3ecf4ae7be92598fb8f9baabdfe99be22799b3785ae9eb8e84969982ecc8`.

## Candidate API rehearsal over SSH, 2026-12-22

The guest copy of `fort-hamilton_0.8.0.rc.1_amd64.deb` matched the local `SHA256SUMS` entry (`ceb0bc24c272f3baccc4c11637beb837b7d24cf1665d377c426de78be5635f7b`). `/usr/bin/fort` reported `v0.8.0-rc.1` and matched the executable digest above. The deployment account pulled the pinned image below without registry credentials. Its image ID was `758ce26ad5a4c8e658c66a4ceb120ecc96ead42400156c42be6917c858b0e6c0`.

Fort showed the launch review before masked unlock. After wrong-key rejection and cancellation, no containers or secrets existed. The health and token tests below passed at all four stages. The missing image stopped launch before review or unlock and left the container and secret IDs unchanged. Rotation removed both old secrets. Restart required no key.

Only the two project files and two active secrets remained. The terminal output, HTTP responses, container logs and guest journal showed neither token nor the pasted key. A search of the deployment home, `/tmp` and `/var/tmp` found no copy of the private key material. The controller used SSH and `podman logs`, not Cockpit. The operator discarded the guest and temporary credentials.

## Candidate API rehearsal in Cockpit, 2026-12-22

An automated test used headless Firefox 162.0 to sign in as `deploy` without administrator privileges. A fresh Debian 13.8 `amd64` guest ran the same candidate package and runtime versions as the SSH test, plus Cockpit `337-1+deb13u2` and `cockpit-podman` `108-1`.

In Cockpit’s terminal, Fort showed the pinned image, `APP_ENV` and the `API_TOKEN` mount before unlock. Fort masked both multiline key pastes with `Ctrl+Shift+V`. After wrong-key rejection and cancellation, no containers or secrets existed. The correct key started the API. Cockpit showed the container as `Running` under `deploy`.

After a repeat launch, Cockpit’s Logs tab showed `APP_ENV=production`, `API_TOKEN=configured source=/run/secrets/api-token` and `listening on 0.0.0.0:8080`. Neither the token value nor the private key appeared in the displayed logs.

## Remaining test: public installer

After stable publication, use the [public installer](../releases.md#test-the-cloudsmith-package) on another clean guest. Compare the installed version and executable digest with the approved stable build. Repeat the full deployment below.

Use the [Debian runtime packages](../../internal/acceptance/README.md#debian-13-acceptance-kit) and a non-root login. Record the OS, architecture, Fort version and digest, runtime versions, Compose revision, image digest and results. Keep credentials out of command arguments, reports and transcripts. Destroy the guest even if a test fails.

## Two-file deployment

Use the [upstream Compose template](https://github.com/SppamLite/fort-secret-api/blob/1e66ca6890bc2814af94f66c92fa9d94bfbca9e5/compose.yaml) with only `APP_ENV` and `API_TOKEN` from Fort. Pin `services.api.image` to `ghcr.io/sppamlite/fort-secret-api@sha256:b31cf134ec7d9b0f0b35be892ca154d7cb55f77ddac0a493fbfb53327f8e7702`. The [local demo](../../examples/secret-api/README.md) uses public credentials and takes all 12 inputs from Fort, so it tests a different configuration.

1. On the workstation, prepare two encrypted documents under the same key. Use `APP_ENV=production` for the first and `APP_ENV=staging` for the second. Give each a different disposable `API_TOKEN`.
2. Transfer only `compose.yaml` and the first document as `secret-api-production.fort.json`. Keep the key and plaintext files on the workstation. Pull the pinned image without registry credentials as the deployment user.
3. In the Cockpit terminal, run `/usr/bin/fort up`. Review and confirm the plan. Paste a wrong key at the masked prompt and cancel after rejection. Make sure that no containers or secrets appeared.
4. Repeat with the correct key. Test the responses below. In Cockpit, inspect the running container and its startup logs.
5. Temporarily reference an unavailable image. Make sure that Fort refuses launch before unlock and leaves the container and secret IDs unchanged. Repeat the response tests. Restore the pinned Compose file.
6. Replace the document at the same path and run `/usr/bin/fort up` again. Test the responses after rotation and again after a container restart without another unlock.
7. Make sure that only the two project files and the two active project secrets remain in their respective locations. Look for a saved private key on the guest. Make sure that neither token nor the key appears in responses, terminal output or logs. [Podman’s default secret store](../compose-secrets.md#launch) does not encrypt the active secrets.

At each stage, require `GET /healthz` to return HTTP 200 and `{"status":"ok"}` within 30 seconds. Test `GET /api/env-variables` through a private connection to the guest’s loopback port 8080:

| Stage | Missing or wrong token | Original token | Replacement token |
| --- | --- | --- | --- |
| Initial launch and failed preflight | 401 | 200, `APP_ENV=production` | 401 |
| Rotation and restart | 401 | 401 | 200, `APP_ENV=staging` |

Every authenticated 200 response must report `API_TOKEN_SOURCE=/run/secrets/api-token`, `LOG_LEVEL=info` and `SQLITE_PATH=/data/messages.db`.

Once the public installer and deployment pass, record the results with the release and remove this proposal. The other [live release tests](../releases.md#live-release-acceptance) remain separate.
