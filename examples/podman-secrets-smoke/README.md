# Podman runtime secrets smoke tests

Do not use real secrets with these tests. Both tests use dummy values only.

Before you run either test, pull `docker.io/library/busybox:1.38.0` with Cockpit or Podman. Run the pull as the same rootless (non-root) Linux user that runs the tests.

## Fort launch, rotation, and inspection test

Make sure that `podman-compose` 1.6.0, Python 3, and the official `sops` CLI are on your `PATH`. Run this command from the repository root:

```sh
make test-fort-up
```

This test builds Fort, prepares a disposable copy of the public demo SOPS file, and drives `fort up` through a PTY (pseudoterminal). It tests these behaviors:

- Rejection of missing or ambiguous project files.
- Unlock with a masked pasted key and with a visible `@` recovery-file path.
- Delivery of only the two selected values, without placing them in delegated Podman argv (command-line arguments) or environment variables.
- Preflight failure on a missing image without disturbing a running stack.
- Secret rotation and old-secret removal on a second launch.
- Container restart without unlocking the age key again.
- `fort status` without a terminal. The row for the stopped container must show its name and `exited`.
- `fort logs` for the stopped container. The command must print the last 100 lines and exit. The test uses public dummy lines from standard output and standard error.

Before inspection, the test removes the SOPS file and age key from the temporary project. It passes no SOPS or age key variables to either command. For `fort logs`, the test waits for the exact prompt `Container number (Enter to cancel): `, including the trailing space. It types `1` and presses Enter. It does not test `--follow`.

The test refuses to start if its generated project already has containers, secrets, or a pod. On exit, it removes its containers and secrets, removes the matching empty Compose pod without force, and checks that none remain.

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

Do not adapt this script for real credentials. It is a runtime experiment, not a Fort deployment command, and it does not decrypt a SOPS file. The default Podman secret store is access-controlled rather than encrypted, and any process inside the container can read secrets exposed to it.
