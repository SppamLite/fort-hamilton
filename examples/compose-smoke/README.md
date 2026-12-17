# Podman Compose smoke fixture

Do not use real secrets with this fixture. It uses dummy values only to test two Compose environment forms. One form maps an interpolated variable to a new name, and the other inherits a name-only variable from the provider environment.

The container runs BusyBox with a shell script that prints `PASS` or `FAIL` without printing the values, then exits. This fixture uses no build step, no network, and no published port.

## Test the provider without starting containers

Run this command from the repository root with `podman-compose` on your `PATH`:

```sh
make test-compose-argv
```

This test runs `podman-compose` against a stub Podman executable and inspects the argv (command-line arguments) passed to that stub. It does not call real Podman, pull images, or run any container.

In `podman-compose` 1.6.0, this test fails as expected because both environment forms leak dummy values into argv. A passing result tests only the recorded arguments, not container delivery. Fort does not use these Compose environment forms for values from `.fort.json`. It streams selected values to `podman secret create` on standard input and gives Compose only secret references.

## Run the container with dummy values

This manual test runs `podman-compose` directly, not through Fort. If the BusyBox image is not already cached locally, Podman pulls it. Copy the fixture into a temporary directory first so Podman `:Z` bind mounts relabel the temporary files on SELinux hosts instead of your repository checkout.

Run these commands from the repository root in a POSIX shell:

```sh
(
  set -eu
  smoke_dir=$(mktemp -d)
  cp examples/compose-smoke/compose.yaml examples/compose-smoke/check.sh \
    examples/compose-smoke/dummy-values.txt "$smoke_dir/"
  cd "$smoke_dir"
  set -a
  . ./dummy-values.txt
  set +a
  trap 'podman-compose --env-file /dev/null down; rm -rf -- "$smoke_dir"' EXIT
  podman-compose --env-file /dev/null run --rm check
)
```

Expect `PASS` and exit status `0`. This run tests only whether the values reach the container, not whether `podman-compose` keeps them out of argv. For encrypted launches with Fort, use `fort up` with [native Podman secrets](../../docs/compose-secrets.md).
