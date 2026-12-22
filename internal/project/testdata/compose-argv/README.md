# Compose argument diagnostic

Run `bb test-compose-argv` from the repository root on Linux. Use a trusted `podman-compose` on an absolute `PATH` entry. Use only the bundled [dummy values](dummy-values.txt).

The [Compose fixture](compose.yaml) maps `FORT_SMOKE_SOURCE` to `FORT_SMOKE_MAPPED` and inherits `FORT_SMOKE_INHERITED` by name. A Podman stub records the arguments from the provider. The diagnostic does not pull images or start containers.

Expect the diagnostic to fail with `podman-compose` 1.6.0. The provider puts both dummy values in Podman command arguments. A pass covers only the recorded arguments. This diagnostic runs separately from `bb check` and `bb test-offline`.

[`fort up`](../../../../docs/compose-secrets.md) sends selected values to `podman secret create` on standard input. Compose receives only secret references.
