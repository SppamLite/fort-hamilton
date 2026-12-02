# Podman Compose smoke fixture

**Dummy values only.** This fixture tests two Compose environment forms: an interpolated value mapped to a different name and a name-only entry inherited from the provider’s environment. BusyBox runs a shell checker, prints `PASS` or `FAIL` without printing the values, and exits. There is no build, network, or published port.

## Check the provider without starting containers

From the repository root:

```sh
make test-compose-argv
```

This opt-in check uses `podman-compose` from `PATH` and gives it a stub Podman executable. It checks the arguments the provider sends to the stub; it does not call the real Podman, pull an image, or run the checker container. `podman-compose` 1.6.0 is expected to **fail** for both environment entries. A passing result only covers the recorded arguments; it is not proof of delivery to a real container. Fort’s launcher does not use these environment forms for SOPS values.

## Run the container with dummy values

This runs the fixture directly, not through Fort. It may pull the BusyBox image if it isn’t cached. Copy the example first so Podman’s `:Z` bind mounts can relabel the disposable copies on SELinux hosts, not your checkout. From the repository root, in a POSIX shell:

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

Expect `PASS` and exit status 0. This direct run tests delivery to the container, **not** whether the provider avoids putting the dummy values in argv. Never substitute real secrets. `fort up` supports encrypted launch through [native Podman secrets](../../docs/compose-secrets.md), not this interpolation path.
