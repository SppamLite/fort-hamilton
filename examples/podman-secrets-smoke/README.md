# Podman runtime secrets smoke tests

Do not use real secrets with these tests. All tests use dummy values only.

## Offline CLI rehearsal (no containers)

Run `make build && python3 examples/podman-secrets-smoke/offline.py` from the repository root with Python 3.11 or newer. This drives `fort init`, the editor, and `fort up` through Linux pseudoterminals. It copies only `.fort.json` to a separate simulated server alongside the example Compose file. A stub verifies the exact secret bytes by digest. A damaged MAC must result in zero calls. The closed `PATH` prevents a real Podman launch.

## Live runtime prerequisites

Before you run either live test below, pull `docker.io/library/busybox:1.38.0` with Cockpit or Podman. Run the pull as the same rootless (non-root) Linux user that runs the tests.

## Fort launch, rotation, and inspection test

Make sure that `podman-compose` 1.6.0, Python 3, Go 1.27.4 or newer, and Make are on your `PATH`. Run this command from the repository root:

```sh
make test-fort-up
```

This test builds Fort and drives `fort up` through a PTY (pseudoterminal). Python runs a Go test helper to generate fresh dummy key pairs and two encrypted environments in a temporary directory. Only the selected `.fort.json` goes into the disposable Compose project. The private keys stay outside it.

The test checks:

- Rejection of missing project files and a symlink in place of `.fort.json`.
- A wrong private key with the same key name triggers a retry. Canceling at that point must not invoke Podman.
- Unlock with a masked multiline paste (including comments) and a masked `@path` to the private key. After the pasted unlock, the test checks the project’s top-level files for private key text and dummy plaintext values.
- Delivery of only the two selected values, without placing them in delegated Podman argv (command-line arguments) or environment variables.
- Preflight failure on a missing image without disturbing a running stack.
- Secret rotation and old-secret removal on a second launch.
- Container restart without unlocking the environment again.
- `fort status` without a terminal. The row for the stopped container must show its name and `exited`.
- `fort logs` for the stopped container. The command must print the last 100 lines and exit. The test uses public dummy lines from standard output and standard error.

Before inspection, the test removes `.fort.json` and both temporary private keys. Neither inspection command needs a private key. For `fort logs`, the test waits for the exact prompt `Container number (Enter to cancel): `, including the trailing space. It types `1` and presses Enter. It does not test `--follow`.

The test refuses to start if its generated project already has containers, secrets, or a pod. On exit, it removes its containers and secrets, removes the matching empty Compose pod without force, and checks that none remain.

To check just the fixture generation and decryption without Podman, images, or containers, run `go test -count=1 ./examples/podman-secrets-smoke` from the repository root. Go cleans up the temporary files in this standalone mode.

## Native Podman fixture

This script tests the local Podman CLI and `podman-compose` directly. It does not call Fort, Docker Compose, or the Podman API socket.

The fixture defines two external Podman secrets: one mounted at `/run/secrets/app-token`, and one exposed as the `FORT_SMOKE_TOKEN` environment variable inside BusyBox. The `type: env` entry is a `podman-compose` extension, not portable Compose syntax.

Run this command from the repository root:

```sh
sh examples/podman-secrets-smoke/smoke.sh
```

The script performs these steps:

1. Makes sure that `docker.io/library/busybox:1.38.0` exists in the local rootless Podman store.
2. Streams dummy values to `podman secret create` over stdin.
3. Runs `podman compose up -d` with `podman-compose` selected and a wrapper around Podman.
4. Fails if either dummy value appears in delegated Podman argv or if the provider ignores `pull_policy: never`.
5. Stops the disposable stack and deletes the two temporary secrets without removing the BusyBox image.

Expect BusyBox to exit with status `0` and print `PASS` without printing the dummy values. If cleanup fails, the script prints the names of the leftover resources.

Do not adapt this script for real credentials. It is a runtime experiment, not a Fort deployment command, and it does not read `.fort.json`. The default Podman secret store is access-controlled rather than encrypted, and any process inside the container can read secrets exposed to it.
