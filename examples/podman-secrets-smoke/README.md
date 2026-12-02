# Podman runtime secrets smoke test

Both checks use dummy values only. Pre-pull `docker.io/library/busybox:1.38.0` with Cockpit or Podman as the **same rootless Linux user** that runs the checks.

## Fort launch and rotation

From the repository root, run `make test-fort-up` with `podman-compose` 1.6.0, Python 3, and the official SOPS CLI on `PATH`. The test builds Fort, updates a disposable copy of the public demo’s encrypted file, and drives `fort up` through a PTY. It checks rejection of missing or ambiguous project files, unlock with a masked pasted key or a visible recovery-file path, and delivery of only the two selected values without exposing them in Podman’s argv or environment. It also verifies that a missing image leaves the running stack alone, a second launch rotates and prunes the old secrets, and a container can restart without unlocking. The test removes its containers and secrets.

## Native Podman fixture

This experiment uses the local Podman CLI and `podman-compose`, not Fort, Docker Compose, or the Podman API socket. The Compose fixture uses two pre-created external Podman secrets: one mounted at `/run/secrets/app-token` and one set as `FORT_SMOKE_TOKEN` inside BusyBox. The `type: env` entry is a `podman-compose` extension, not portable Compose syntax.

From the repository root:

```sh
sh examples/podman-secrets-smoke/smoke.sh
```

The script checks for the existing image, streams dummy values to `podman secret create` via stdin, and runs `podman compose up -d` with `podman-compose` explicitly selected. A wrapper rejects delegated Podman calls that include either dummy value in their arguments and checks that the provider honors the no-pull policy. Expect BusyBox to exit 0 and print `PASS` without showing the values. The script stops the disposable stack and removes the two uniquely named secrets it created. It does not remove the image. If cleanup fails, it reports the affected names.

This is a runtime experiment, not a Fort deployment command. It does not decrypt a SOPS file. Podman’s default secret store is access-controlled, not an encrypted vault. A process inside the container can still read a secret made available to it. Do not adapt the script for real credentials.
