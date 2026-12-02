# Compose secrets: opt-in and lifecycle

Use `x-fort-sops` on a top-level Compose secret to name exactly one key from the selected SOPS file. Service-level `secrets` entries decide which containers get that secret and where it goes:

```yaml
services:
  app:
    image: localhost/my-app:1.0
    secrets:
      - source: signing-key
        target: signing-key.pem   # /run/secrets/signing-key.pem
      - source: api-token
        type: env                # podman-compose extension
        target: API_TOKEN
secrets:
  signing-key:
    x-fort-sops: SIGNING_KEY
  api-token:
    x-fort-sops: UPSTREAM_TOKEN
```

Use long-form service entries with a literal `source` and `target` for Fort-managed secrets. These entries support only `source`, `target`, and optional `type`. A mount target is a filename directly under `/run/secrets` (`type: mount` is the default). An env target is a variable name. Use files when the application supports them. `x-fort-sops` must be the only field in its declaration. Unused declarations and SOPS keys are not staged; a selected key that is missing, empty, or at least 512,000 bytes stops launch before staging. `environment:`, `env_file:`, and `${…}` do not receive any decrypted SOPS values. Explicit `env_file:` entries still belong to Compose, not Fort.

This launch mode supports a single YAML document (up to 2 MiB) with literal, unique mapping keys. It does not support YAML anchors, aliases, merge keys, custom tags, Compose `include` or `extends`, service profiles, or builds. All image names must be literal. Fort checks that all images are already in the local rootless Podman store and disables pulling and building. Use trusted Compose files: services can still grant host access. The supported provider is `podman-compose` 1.6.0, verified locally with Podman 6.2.1; there is no Docker Compose fallback. Pass the original Compose file to Fort, not directly to the provider.

## Launch

From the directory containing `compose.yaml` and exactly one `*.sops.json` (or `sops.json`), run `fort up`. Review and confirm the files, then enter a visible `@/path/to/recovery.agekey` or paste the private age key. Pasted keys start hidden; `Ctrl+R` toggles visibility, and `Esc` cancels the unlock. Services start detached. For a runnable example, see [Secret API](../examples/secret-api/).

## Naming and replacement

- The canonical Compose file path determines the scope and an explicit `fort-…` Compose project name. A symlink to the same file uses the same scope; moving or renaming it creates a different stack. Fort does not adopt a stack started outside that name. A directory lock prevents concurrent Fort launches against the same Compose directory.
- An explicit Compose `container_name` changes the displayed container name, not Fort’s project or secret scope. The name must be unique in the local Podman store. See the [Secret API example](../examples/secret-api/#build-and-run) for migrating an already-named container.
- Every attempt stages a fresh random generation. Fort assigns a Podman name of the form `<project>-<generation>-<slot>` to each selected alias and labels the secret with the scope and generation. It never uses Podman `--replace` or `--ignore` on create. A conflict fails staging rather than adopting or overwriting an existing secret.
- Only `podman secret create … -` reads decrypted bytes, via stdin. Fort sends a rewritten Compose definition to the provider via stdin; it contains generated external names and container targets, not SOPS values. Relative paths are resolved from the canonical Compose file’s directory. Fort supplies a filtered runtime environment and disables implicit `.env` loading.
- New references make `podman-compose` recreate affected containers. This can interrupt service. A successful command means Compose exited successfully, not that services are healthy. Podman’s default secret store is access-controlled, not encrypted; existing containers can restart without Fort or the age identity.

## Cleanup and recovery

- If staging fails or is canceled before Compose starts, Fort makes a bounded cleanup attempt for that generation, including a create interrupted before its result was known.
- If Compose fails or is canceled once it may have started, Fort leaves the generation in place: some containers may have been created, replaced, or started. It does not attempt to roll back containers or delete their data. Fix the cause and rerun `fort up`.
- After a successful launch, Fort retains the current generation and prunes older owned secrets only if no container, including a stopped container or an orphan, has their generation label. Removal is by Podman secret ID, not name. Do not use Fort-generated names or labels outside Fort; they are private to this lifecycle. Cleanup failures are reported separately from launch success.
- A hard crash may leave secrets behind. A later successful launch can prune unused generations. Until Fort supports stopping a stack, use the displayed project name to find its containers and secrets:

  ```sh
  project=fort-… # Replace with the project name from fort up.
  podman ps -a --filter "label=io.podman.compose.project=$project"
  podman secret ls --filter "name=^$project-"
  ```

  After removing the containers that use a generation, use `podman secret inspect` without `--showsecret` to check the intended secrets for `io.fort-hamilton.scope` and `io.fort-hamilton.generation`. Remove only the corresponding secret IDs with `podman secret rm`. Do not use `podman secret rm --all`.
