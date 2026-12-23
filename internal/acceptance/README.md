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

### Split paste over SSH

`bb test-offline` pauses for 350 ms inside both paste markers. Fort must unlock without showing the key and save the exact value. A separate paste pauses just after the first `Esc` byte, which Fort cannot distinguish from the Escape key. Fort must handle `Esc` promptly, reject the late paste with a warning, and accept a retry.

To repeat the test over SSH, configure a trusted OpenSSH alias named `fort-test` for the same disposable Linux host and non-root user that run the tests. The SSH session must see the same paths. Set up key authentication and verify the SSH host key first. The test uses a remote pseudo-terminal, needs no Podman, and sends the dummy key only to the masked prompt.

```sh
bb build
go test -mod=readonly -count=1 -v -run '^TestAcceptance$/^split-paste-ssh$' ./internal/acceptance \
  -args -mode offline -binary ../../fort -ssh-host fort-test
```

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
- Fort masks the pasted private key line. After the paste, the test looks for private key text and dummy plaintext in the project’s top-level files.
- `check` runs as container UID 0 and `worker` as UID 1000. Each reads its own `/run/secrets/app-token` and `FORT_SMOKE_TOKEN` and the same `/run/secrets/shared` file. The test compares hashes from inside each container and reports the worker mount’s owner, group and mode. Fort leaves permissions to Podman.
- Five secrets must exist for the project. The sixth value has a declaration but no service requests it. The recorder rejects dummy values in Podman arguments and its process environment. The test also scans container logs.
- A missing image stops the launch without changing the running container or its secrets.
- A second launch rotates both environment tokens, replaces both containers and removes the old secrets. The test repeats the access checks after rotation and after restart without another unlock.
- After the test deletes the document and both keys, `Logs` lists the stopped container as `exited` and shows the last 100 lines from standard output and standard error. The test does not follow live logs.

The test removes its containers and secrets, removes the matching empty pod without force, and makes sure that none remain.

## Two-file API deployment

Run the [packaged end-to-end test](packaged_linux_test.go) to exercise the roadmap’s [fresh install to running API workflow](../../docs/roadmap.md#from-a-fresh-install-to-a-running-api). The test installs the exact supplied `.deb` on both guests and compares `/usr/bin/fort` with the copy in the package. Only the Go test runner is built on the workstation. Neither Fort nor the package is rebuilt.

1. Prepare two separate disposable Debian 13 `amd64` guests with no Fort installation. On each guest, use a non-root account with passwordless `sudo` for package installation. Leave Podman off the editing guest. On the deployment guest, install the [Debian runtime packages](#debian-13-acceptance-kit) and `curl`. Use an empty rootless Podman store with port 8080 free. The test pulls the pinned image from the registry.
2. Set up OpenSSH aliases `fort-test-editor` and `fort-test-deploy` with key authentication and verified host keys. The test refuses unknown host keys and rejects aliases that reach the same machine. Do not point the aliases at production.
3. Set `package` to the absolute path to the approved `.deb`. From the repository root, run:

```sh
go test -mod=readonly -count=1 -v -timeout=8m -run '^TestDebianPackageSecretAPI$' ./internal/acceptance \
  -args -deb "$package" -editor-ssh fort-test-editor -deployment-ssh fort-test-deploy
```

If you use a separate SSH client configuration, add `-ssh-config` with its absolute path. If the checkout’s example differs from the tagged [Secret API example](../../examples/secret-api/), extract the tagged example and pass its absolute directory with `-example-dir`. Do not substitute the upstream template or the [reduced fixture](../project/testdata/secret-api.yaml).

The test transfers only the imported document and `compose.yaml` into the deployment directory. It checks wrong-key cancellation, all 12 targets, the authenticated API response, token replacement and cleanup. It does not save terminal transcripts. Discard both guests after the run. This test does not replace the Debian kit or [public APT delivery tests](#public-apt-delivery).

## Public APT delivery

Run this test only after the approved final package is on Cloudsmith and Pages serves the reviewed `install.sh` and `fort-hamilton.sources`. It checks public downloads, but does not upload or publish anything. It does not replace the [GitHub download comparison](../../docs/releases.md#verify-the-downloads).

1. Prepare two fresh disposable Debian 13 `amd64` guests. Use a non-root account with passwordless `sudo` on each. Neither guest can have Fort or a Fort APT source configured. Both need `ca-certificates`. The installer guest also needs `curl` and the `script` command from `util-linux`.
2. Set up the OpenSSH aliases `fort-test-manual` and `fort-test-installer` with key authentication and verified host keys. Set `package` to the absolute path to the approved final `.deb` from the release build.
3. From the repository root, run:

```sh
go test -mod=readonly -count=1 -v -timeout=12m -run '^TestDebianPublicAPT$' ./internal/acceptance \
  -args -deb "$package" -manual-ssh fort-test-manual -installer-ssh fort-test-installer
```

Use `-ssh-config` for a separate OpenSSH configuration. If the reviewed Pages files are outside this checkout, pass their directory with `-reviewed-pages-dir`. The test compares those bytes with the public downloads before running the downloaded installer. On each guest, it requires Cloudsmith as the sole origin of the approved candidate and compares the downloaded package and installed executable with the approved `.deb`. It runs the installer twice to make sure that it reuses the original source file.

To run the API test after delivery, keep the installer guest and prepare rootless Podman there as the same non-root user. In the [two-file API deployment](#two-file-api-deployment) command, pass that guest as `-deployment-ssh` and add `-deployment-preinstalled`. The test checks the installed executable without reinstalling Fort on that guest. Use a separate fresh editor guest without Podman. Discard all the guests when the tests finish.
