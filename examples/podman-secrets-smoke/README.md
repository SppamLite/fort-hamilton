# Podman runtime secrets smoke test

**Dummy values only.** This experiment uses the local Podman CLI and `podman-compose`, not Fort, Docker Compose, or the Podman API socket. The Compose fixture uses two pre-created external Podman secrets: one mounted at `/run/secrets/app-token` and one set as `FORT_SMOKE_TOKEN` inside BusyBox. The `type: env` entry is a `podman-compose` extension, not portable Compose syntax.

Pre-pull `docker.io/library/busybox:1.38.0` in Cockpit or with `podman pull docker.io/library/busybox:1.38.0`. Use the **same rootless Linux user** to pull the image and run the check. From the repository root:

```sh
sh examples/podman-secrets-smoke/smoke.sh
```

The script checks for the existing image, streams dummy values to `podman secret create` via stdin, and runs `podman compose up -d` with `podman-compose` explicitly selected. A wrapper rejects delegated Podman calls that include either dummy value in their arguments and checks that the provider honors the no-pull policy. Expect BusyBox to exit 0 and print `PASS` without showing the values. The script stops the disposable stack and removes the two uniquely named secrets it created. It does not remove the image. If cleanup fails, it reports the affected names.

This is a runtime experiment, not a Fort deployment command. It does not decrypt a SOPS file. Podman’s default secret store is access-controlled, not an encrypted vault. A process inside the container can still read a secret made available to it. Do not adapt the script for real credentials.
