# Fort deployment tests

Use dummy values only. Never adapt these tests for real credentials. The default Podman secret store restricts access but does not encrypt secrets. Processes inside a container can read secrets available to them.

Run the build commands from the repository root on Linux `amd64`. Use [Babashka](../../README.md#development) and Go 1.27.5 or newer. The Debian kit also needs `sha256sum`. The kit includes compiled programs, so its guest does not need Babashka or Go.

The offline launch test uses a 15-row terminal to exercise a two-page review. The Debian kit uses a larger terminal so the test plan fits on one page.

For manual launches, follow [Review before you confirm](../../README.md#review-before-you-confirm).

`bb check` runs the fixture and recorder tests. CI also runs `bb test-offline` and the Debian kit self-test. Only the live tests use real Podman.

## Test without Podman or containers

To create and reopen both encrypted fixtures without building the CLI, run:

```sh
go test -count=1 -run ^TestLaunchFixtures$ ./internal/acceptance
```

To build Fort and try the full command-line workflow with a simulated server, run:

```sh
bb test-offline
```

[The offline test](offline_linux_test.go) uses simulated terminals to run `Create secrets`, edit a value, and reopen the document. It copies `bath-beach-sandbox.fort.json` and the [single-token Compose fixture](../project/testdata/api-token.yaml) as `compose.yaml` to the simulated server, but not the private key.

A restricted `PATH` keeps `fort up` from calling real Podman. The test uses a hash to make sure that the Podman stand-in receives the exact secret bytes on standard input. If the server has two encrypted documents or conflicting Compose sources, Fort must not call the stand-in. If the message authentication code (MAC) is damaged, Fort can check the provider version and local image but must not stage secrets.

## Debian 13 acceptance kit

Use a disposable Debian 13 `amd64` guest. Do not run this test on the production server. The test creates containers, an internal network and plaintext Podman secrets. It deliberately causes a partial deployment and removes the test resources afterward.

On the build machine, run these commands as a non-root user:

```sh
bb debian-acceptance
cd .tools/debian13-acceptance
sha256sum -c SHA256SUMS
./acceptance.test -test.v -mode self-test
```

By default, `bb debian-acceptance` builds `./fort` and copies it into `.tools/debian13-acceptance`. The task refuses to reuse an existing directory. To choose another location, pass `--kit PATH` with an unused name under an existing directory.

For release acceptance, run `bb debian-acceptance --binary dist/fort_linux_amd64_v1/fort` instead. The task copies the exact tagged executable and compiles only the Go test runner. Compare the `fort` digest in `SHA256SUMS` with the approved release digest.

The kit contains `fort`, `acceptance.test` and `SHA256SUMS`. The offline check uses the same executable for both simulated runtime pairs: Podman 5.4.2 with `podman-compose` 1.3.0 and Podman 6.2.1 with `podman-compose` 1.6.0. It tests document editing, launch review, wrong-key rejection and missing-image refusal. Older versions and `podman-compose` 2.0.0 must fail before unlock. The check does not call real Podman.

Transfer the entire directory to the guest through a trusted channel. The kit contains no private keys. `acceptance.test` generates disposable keys and documents on the guest.

On a fresh Debian 13 guest, install the runtime packages as an administrator:

```sh
sudo apt-get update
sudo apt-get install podman podman-compose uidmap passt aardvark-dns nftables
```

Log in directly as a dedicated non-root user with subordinate UID and GID mappings and a working user runtime directory. Use an empty Podman store with no containers, pods or secrets. Make sure that `/tmp` permits execution. Do not change the host mount policy for this test. In the transferred directory, run:

```sh
sha256sum -c SHA256SUMS
./acceptance.test -test.v -mode self-test
podman --remote=false pull docker.io/library/busybox:1.38.0
./acceptance.test -test.v -mode debian13
```

The pull downloads the image once. The test does not pull or build images. It requires the Debian programs at `/usr/bin/podman` and `/usr/bin/podman-compose`, rootless Podman 5.4.2 and `podman-compose` 1.3.0. It runs the launch checks below and these additional checks:

1. A third service, the observer, gets neither file nor the token. It contacts `check` by service name over the internal network. The application returns a digest of its private file and environment token that it read at startup. The observer must receive the expected digest before rotation, after recovery and after restart.
2. A stopped container outside the project holds a requested name. Fort must refuse the launch without replacing or starting that container or changing the original deployment.
3. During rotation, the test wrapper returns exit code 125 for the observer's creation. Fort must report partial failure and retain both generations. A retry must restore all three services and remove the unused secrets.
4. The [interruption test](interruption_linux_test.go) pauses the second secret creation and sends `Esc`. The original containers and secrets must remain unchanged. The test then pauses the observer’s creation after Compose replaces the other services. Separate launches receive `Esc`, `Ctrl+C` and `SIGHUP`. The last case sends the signal directly to Fort, not through a network disconnect.
5. After each interruption, the test checks that the blocked subprocess released its lock. After Compose starts, both secret generations must remain until the test runs a separate `fort up`. The test reports the time from the start of the interrupted launch through the retry and application test. This is an upper bound on downtime, not a measurement of the outage.

Record the source revision, executable digest, runtime versions, image ID and results. Do not record keys or terminal transcripts. If the run fails, inspect the disposable guest before discarding it. A container restart does not test logout or a cold reboot.

To test an installed package instead of the bundled executable, pass its absolute path to both checks:

```sh
./acceptance.test -test.v -mode self-test -binary /usr/bin/fort
./acceptance.test -test.v -mode debian13 -binary /usr/bin/fort
```

Neither command rebuilds Fort or changes its version policy. Only a live run with the approved executable counts for release acceptance.

## Live test prerequisites

The live tests run only when you request them. Use local rootless Podman and `podman-compose`. Use absolute paths for both programs’ directories on `PATH`. Use Cockpit or Podman to pull `docker.io/library/busybox:1.38.0` before the test. Run the test as the same non-root Linux user who pulled the image.

### Test Fort launch, rotation, and logs

This test uses the [normal launch requirements](../../docs/compose-secrets.md). The following command builds Fort and runs [the Go launch test](live_linux_test.go):

```sh
bb test-fort-up
```

The test runner creates fresh dummy key pairs and two encrypted documents. The test generates its own `compose.yaml` and uses one `fort-smoke.fort.json` at a time. Both private keys stay outside the temporary project.

The test refuses to reuse a project with existing containers, secrets, or a pod. It tests [`fort up`](../../README.md#launch-with-fort-up) in a simulated terminal:

- Fort rejects missing project files and a symlink in place of the encrypted document. After the test confirms the launch, a wrong key with the right name prompts a retry. Before unlock, Fort can only ask Podman for the runtime versions and local image details.
- Fort masks a multiline key paste with comments. After the paste, the test looks for private key text and dummy plaintext in the project’s top-level files.
- `check` runs as container UID 0 and `worker` as UID 1000. Each reads its own `/run/secrets/app-token` and `FORT_SMOKE_TOKEN` and the same `/run/secrets/shared` file. The test compares hashes from inside each container and reports the worker mount’s owner, group and mode. Fort leaves permissions to Podman.
- Five secrets must exist for the project. The sixth value has a declaration but no service requests it. The recorder rejects dummy values in Podman arguments and its process environment. The test also scans container logs.
- A missing image stops the launch without changing the running container or its secrets.
- A second launch rotates both environment tokens, replaces both containers and removes the old secrets. The test repeats the access checks after rotation and after restart without another unlock.
- After the test deletes the document and both keys, `Logs` lists the stopped container as `exited` and shows the last 100 lines from standard output and standard error. The test does not follow live logs.

The test removes its containers and secrets, removes the matching empty pod without force, and makes sure that none remain.

## Two-file API deployment

Use a clean Debian 13 `amd64` guest with the [runtime packages](#debian-13-acceptance-kit), Cockpit and `cockpit-podman`. Test the installed `/usr/bin/fort` as a non-root user. Record the package and executable hashes, OS, runtime versions, Compose revision, image digest and results. Keep tokens and keys out of command arguments, reports and transcripts. Destroy the guest even if the test fails.

Use the [upstream template](https://github.com/SppamLite/fort-secret-api/blob/1e66ca6890bc2814af94f66c92fa9d94bfbca9e5/compose.yaml) with only `APP_ENV` and `API_TOKEN` from Fort. Set `services.api.image` to `ghcr.io/sppamlite/fort-secret-api@sha256:b31cf134ec7d9b0f0b35be892ca154d7cb55f77ddac0a493fbfb53327f8e7702`. The [local demo](../../examples/secret-api/) uses public credentials and selects all 12 inputs, so it tests a different setup.

1. On the workstation, use `Create secrets` to prepare `secret-api-production.fort.json` with `APP_ENV=production` and a disposable token. Edit a copy under the same key to use `APP_ENV=staging` and a different token.
2. Transfer only `compose.yaml` and the first document. Pull the pinned image without registry credentials as the deployment user.
3. Before the first launch, test `/usr/bin/fort up` over SSH and in Cockpit’s terminal. Review the image and targets. Paste a wrong key at the masked prompt and cancel after rejection. No containers or secrets may appear. Repeat with the correct key over SSH. In Cockpit, inspect the running container and startup logs.
4. Temporarily reference an unavailable image. Expect refusal before unlock and unchanged container and secret IDs. Restore the pinned Compose file.
5. Replace the document at the same path. Run `/usr/bin/fort up` in Cockpit’s terminal and paste the correct key. Test the rotated credentials, restart the container without another unlock and test again.
6. Make sure only the two project files and two active project secrets remain. Look for a saved key on the guest. Neither token nor the private key may appear in terminal output, responses or logs.

At each stage below, use a private connection to the guest’s loopback port 8080. Require `GET /healthz` to return HTTP 200 and `{"status":"ok"}` within 30 seconds. Test `GET /api/env-variables` before moving on:

| Stage | Missing or wrong token | Original token | Replacement token |
| --- | --- | --- | --- |
| Initial launch and failed preflight | 401 | 200, `APP_ENV=production` | 401 |
| Rotation and restart | 401 | 401 | 200, `APP_ENV=staging` |

Every authenticated 200 response must report `API_TOKEN_SOURCE=/run/secrets/api-token`, `LOG_LEVEL=info` and `SQLITE_PATH=/data/messages.db`.
