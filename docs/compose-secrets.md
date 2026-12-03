# Compose secrets: opt-in and lifecycle

Fort does not inject decrypted secrets into Compose automatically. You opt in per secret in `compose.yaml` so only selected values reach the containers that need them.

## Opt-in syntax

Add `x-fort-sops` to a top-level Compose secret to bind it to one key in the project SOPS file. Then reference that alias under a service `secrets` list to choose which container receives it and where it goes:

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

Follow these rules when you declare Fort-managed secrets:

- Put `x-fort-sops` as the only field inside its top-level secret block.
- Use long-form entries under service `secrets` with literal `source` and `target` values.
- Use only `source`, `target`, and optional `type` in Fort-managed service entries.
- Opt at least one service into a Fort-managed secret.
- Do not set the reserved `io.fort-hamilton.generation` label on any service.

A mount target is a filename directly under `/run/secrets`, and `type: mount` is the default. An `env` target is an environment variable name and uses a `podman-compose` extension. Prefer mounted files whenever your application supports them.

Fort ignores unused `x-fort-sops` declarations and unselected SOPS keys. If a selected SOPS key is missing, empty, or 512,000 bytes or larger, Fort stops the launch before staging any secrets. Standard `environment:`, `env_file:`, and `${...}` expressions never receive decrypted SOPS values from Fort. Explicit `env_file:` entries remain managed by Compose, not Fort.

## Supported Compose subset

Fort parses `compose.yaml` strictly before launch. Your file must meet these requirements:

- One YAML document of at most 2 MiB with literal, unique mapping keys.
- No YAML anchors, aliases, merge keys, or custom tags.
- No Compose `include`, `extends`, `profiles`, or `build` sections.
- Literal image names on every service.

Fort makes sure that every service image already exists in your local rootless (non-root) Podman image store. It sets `pull_policy: never` and disables image pulling and building.

Only launch trusted `compose.yaml` files. Services in a Compose file can still request host access such as bind mounts or published ports.

The supported Compose provider is `podman-compose` 1.6.0, tested locally with Podman 6.2.1. Fort does not fall back to Docker Compose. Always launch through `fort up` rather than passing the `x-fort-sops` file directly to `podman-compose`.

## Launch

Run `fort up` from a directory that contains `compose.yaml` and one `*.sops.json` or `sops.json` file.

1. Review the discovered files and the generated `fort-...` project name.
2. Type `y` and press `Enter` to approve the launch.
3. Type `@/path/to/recovery.agekey` to unlock with a recovery file, or paste your private age key.
4. Press `Enter` to unlock and start the stack, or press `Esc` to cancel.

Recovery paths that start with `@` stay visible as you type. Pasted private keys start hidden, and `Ctrl+R` shows or hides the input. Services start detached (running in the background). See the [Secret API example](../examples/secret-api/) for a complete runnable project.

## Naming and replacement

### Project scope and locks

Fort calculates the project scope and `fort-...` Compose project name from the canonical (resolved) path of `compose.yaml`. A symlink (a file that points to another path) to the same Compose file shares the same scope. Moving or renaming the file creates a new stack.

Fort does not adopt a stack started outside its generated project name. A directory lock prevents two `fort up` runs from launching the same Compose directory at the same time.

An explicit `container_name` changes the displayed container name, not the Fort project or secret scope. That container name must be unique in your local Podman store. See the [Secret API build and run guide](../examples/secret-api/#build-and-run) for migrating an existing named container.

### Generations and secret handoff

Each launch creates a new random generation ID. Fort names each staged Podman secret `<project>-<generation>-<slot>` and tags it with the `io.fort-hamilton.scope` and `io.fort-hamilton.generation` labels. Fort never passes `--replace` or `--ignore` to `podman secret create`. If a secret name conflicts, Fort stops staging instead of overwriting an existing secret.

Fort streams decrypted secret bytes only to `podman secret create ... -` over stdin. Fort then sends a rewritten Compose YAML document to `podman-compose` over stdin. That rewritten YAML contains generated external secret names and container targets, never decrypted SOPS values.

Fort resolves relative Compose paths from the canonical directory of `compose.yaml`. It passes a filtered environment to the provider and passes `--env-file /dev/null` to disable implicit `.env` loading.

### Container restarts and secret storage

Because each launch references new secret names, `podman-compose` recreates affected containers. This recreation can interrupt a running service. A zero exit status means `podman-compose` finished without error, not that your application is healthy.

The default Podman secret store is access-controlled, not encrypted. Existing containers can restart without Fort or your age private key.

## Cleanup and recovery

### Automatic cleanup

If staging fails or you cancel before `podman-compose` starts, Fort tries to delete all secrets created for that generation. This bounded cleanup also covers a `podman secret create` call that was interrupted before its result was known.

If `podman-compose` fails or you cancel after it started, Fort leaves the staged generation in place. Some containers can already exist, be replaced, or be running. Fort does not roll back containers or delete container data. Fix the problem and run `fort up` again.

After a successful launch, Fort keeps the current generation and removes older Fort-owned secrets only when no container uses their generation label. That test includes stopped containers and orphan containers. Fort removes secrets by Podman secret ID, not by name, and reports cleanup errors separately from launch success. Do not reuse Fort-generated secret names or labels outside Fort, because Fort manages their lifecycle.

### Manual cleanup

A sudden crash can leave unused secrets behind. A later successful `fort up` removes unused generations automatically.

Until Fort supports stopping a stack, use the `fort-...` project name printed by `fort up` to find its containers and secrets:

```sh
project=fort-... # Replace with the project name from fort up.
podman ps -a --filter "label=io.podman.compose.project=$project"
podman secret ls --filter "name=^$project-"
```

Remove the stack containers first. Then inspect each candidate secret with `podman secret inspect` (without `--showsecret`) to make sure that its `io.fort-hamilton.scope` and `io.fort-hamilton.generation` labels match the stack. Remove only those matched secret IDs with `podman secret rm`.

Do not run `podman secret rm --all`. That command deletes unrelated secrets in your Podman store.
