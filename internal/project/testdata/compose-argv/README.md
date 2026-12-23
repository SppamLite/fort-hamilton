# Compose argument diagnostic

Run `bb test-compose-argv` from the repository root on Linux. Use a trusted `podman-compose` on an absolute `PATH` entry. Use only the bundled [dummy values](dummy-values.txt).

The [Compose fixture](compose.yaml) maps `FORT_SMOKE_SOURCE` to `FORT_SMOKE_MAPPED` and inherits `FORT_SMOKE_INHERITED` by name. A Podman stub records the arguments from the provider. The diagnostic does not pull images or start containers.

Expect a failure with `podman-compose` 1.6.0. It puts both dummy values in Podman arguments. A pass means the stub recorded `create` or `run` and found neither value in any recorded argument. It does not test delivery inside a container.

This diagnostic runs separately from `bb check` and `bb test-offline`. It tests the provider, not [`fort up`](../../../../docs/compose-secrets.md#naming-and-replacement). Fort removes managed references before it calls Compose and sends values to `podman secret create` on standard input.
