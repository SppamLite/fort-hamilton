# Podman runtime secrets smoke tests

Use dummy values only. Never adapt these tests for real credentials. The default Podman secret store restricts access but does not encrypt secrets. Processes inside a container can read secrets available to them.

Run all commands from the repository root on Linux. Both Python tests use the Linux `amd64` build of Fort. They need Make, Go 1.27.4 or newer, and Python 3.11 or newer on your `PATH`.

## Test without Podman or containers

To test only the creation and decryption of two encrypted environments, run this command with Go 1.27.4 or newer. Leave `FORT_SMOKE_DIR` unset so Go removes the temporary files:

```sh
go test -count=1 ./examples/podman-secrets-smoke
```

To try the full command-line workflow with a simulated server, run:

```sh
make build && python3 examples/podman-secrets-smoke/offline.py
```

[The offline test](offline.py) uses simulated terminals to run `Create secrets`, edit a value, and reopen the document. It copies `bath-beach-sandbox.fort.json` and the [Secret API Compose file](../secret-api/compose.yaml) to the simulated server, but not the private key.

A restricted `PATH` keeps `fort up` from calling real Podman. The test uses a hash to make sure that the Podman stand-in receives the exact secret bytes on standard input. If the server has two encrypted documents or the document’s message authentication code (MAC) is damaged, Fort must not call the stand-in.

## Prepare for either live test

Use local rootless Podman and `podman-compose`. Use absolute paths for both programs’ directories on `PATH`. Use Cockpit or Podman to pull `docker.io/library/busybox:1.38.0` before the test. Run the test as the same non-root Linux user who pulled the image.

### Test Fort launch, rotation, and logs

This test requires `podman-compose` 1.6.0. The following command builds Fort and runs [the Python launch test](fort-up.py):

```sh
make test-fort-up
```

A Go helper creates fresh dummy key pairs and two encrypted environments. The test generates its own `compose.yaml` and uses one `fort-smoke.fort.json` at a time. Both private keys stay outside the temporary project.

The test refuses to reuse a project with existing containers, secrets, or a pod. It tests [`fort up`](../../README.md#launch-with-fort-up) in a simulated terminal:

- Fort rejects missing project files and a symlink in place of the encrypted document. A wrong key with the right name prompts a retry. Canceling the retry must not call Podman.
- Fort masks both a multiline key paste with comments and an `@path`. After the paste, the test looks for private key text and dummy plaintext in the project’s top-level files.
- Only the two selected values reach the container. Neither appears in Podman command arguments or in the Podman process environment.
- A missing image stops the launch without changing the running container or its secrets.
- A second launch rotates the token, replaces the container, and removes the old secrets. The container can restart without another unlock.
- After the test deletes the document and both keys, `Logs` lists the stopped container as `exited` and shows the last 100 lines from standard output and standard error. The test does not follow live logs.

The test removes its containers and secrets, removes the matching empty pod without force, and makes sure that none remain.

### Test Podman directly without Fort

[The shell script](smoke.sh) uses the local Podman CLI and `podman-compose`, not Fort, Docker Compose, or the Podman API socket. It does not read `.fort.json`.

```sh
sh examples/podman-secrets-smoke/smoke.sh
```

The script sends two dummy values to `podman secret create` on standard input. It runs `podman compose up -d` with a wrapper that rejects dummy values in Podman arguments and enforces `pull_policy: never`.

[The Compose file](compose.yaml) mounts one external secret at `/run/secrets/app-token` and exposes the other as `FORT_SMOKE_TOKEN`. The `type: env` syntax is a `podman-compose` extension, not portable Compose syntax.

Expect BusyBox to print `PASS` without the values and exit with status `0`. The script stops the stack and deletes both secrets but keeps the image. If cleanup fails, it names the resources it could not remove.
