# Podman Compose smoke fixture

Do not use real secrets. `podman-compose` 1.6.0 exposes both dummy values in Podman command-line arguments.

[The Compose file](compose.yaml) maps `FORT_SMOKE_SOURCE` to `FORT_SMOKE_MAPPED` and inherits `FORT_SMOKE_INHERITED` by name. Run either test from the repository root.

## Test for argument leaks without containers

Use Linux, [Babashka](../../README.md#development), Go 1.27.5 or newer and a trusted copy of `podman-compose`. This test runs only when you request it. The `PATH` entry for `podman-compose` must be an absolute path.

```sh
bb test-compose-argv
```

A stand-in for Podman records the arguments that `podman-compose` sends. The test never calls real Podman, pulls images, or starts containers. Expect the test to fail with `podman-compose` 1.6.0. A pass covers only the recorded arguments.

[`fort up`](../../docs/compose-secrets.md) avoids both forms. It sends selected values from `.fort.json` to `podman secret create` on standard input. Compose gets only secret references.

## Test delivery to a container

Use a POSIX shell, Podman, and `podman-compose`. This test bypasses Fort. If `docker.io/library/busybox:1.38.0` is missing locally, Podman pulls it. The container needs no build, network, or published port.

Run the full block. It copies the files to a temporary directory so that `:Z` mounts on SELinux hosts relabel the copies, not your checkout:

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

[The script](check.sh) prints `PASS` or `FAIL` without printing the values. Expect `PASS` and exit status `0` when both values reach BusyBox. This test does not detect argument leaks.
