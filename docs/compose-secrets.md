# Compose secrets: opt-in and lifecycle

`fort up` looks for exactly one encrypted document (`<name>.fort.json` or legacy `.fort.json`) beside `compose.yaml` in the current directory. Keep your existing Compose bindings and variable names. Fort does not export the decrypted environment to Compose. Each service opts in to the secrets it needs.

## Opt-in syntax

The `x-fort-sops` field is the existing Compose selector, retained so you do not have to edit your Compose files. Its value names a variable in the encrypted document, not the secret value itself. No external encryption tool is involved. See the [Secret API Compose example](../examples/secret-api/compose.yaml).

For example, bind `signing-key` to `SIGNING_KEY` and `api-token` to `UPSTREAM_TOKEN`. Then reference the aliases under the service's `secrets` list to mount one as a file and expose the other as `API_TOKEN`:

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
  signing-key: {x-fort-sops: SIGNING_KEY}
  api-token: {x-fort-sops: UPSTREAM_TOKEN}
```

Follow these rules when you declare Fort-managed secrets:

- Put only the variable selector inside each Fort-managed top-level secret block.
- Use long-form entries under service `secrets` with literal `source` and `target` values.
- Use only `source`, `target`, and optional `type` in Fort-managed service entries.
- Opt at least one service into a Fort-managed secret.
- Do not set the reserved `io.fort-hamilton.generation` label on any service.

A mount target is a filename directly under `/run/secrets`, and `type: mount` is the default. An `env` target is an environment variable name and uses a `podman-compose` extension. Prefer mounted files whenever your application supports them.

Fort validates the entire document but stages only variables referenced by a service. An unused declaration does not require a matching variable. Standard `environment:`, `env_file:`, and `${...}` expressions never receive decrypted values from Fort. Explicit `env_file:` entries remain managed by Compose.

### Empty values and size limits

The encrypted document can store an empty string. It is different from a missing variable. An unselected empty string does not block launch. For both `mount` and `env`, each **selected** variable must exist and contain 1–511,999 UTF-8 bytes. Fort distinguishes missing, empty, and oversized selections. If any selection fails, Fort stops before staging the first secret or changing containers. It never substitutes a space or a newline for an empty value.

## Supported Compose subset

Fort parses `compose.yaml` strictly before launch. Your file must meet these requirements:

- One YAML document of at most 2 MiB with literal, unique mapping keys.
- No YAML anchors, aliases, merge keys, or custom tags.
- No Compose `include`, `extends`, `profiles`, or `build` sections.
- Literal image names on every service.

Fort makes sure that every service image already exists in your local rootless (non-root) Podman image store. It sets `pull_policy: never` and disables image pulling and building.

Only launch trusted `compose.yaml` files. Services in a Compose file can still request host access such as bind mounts or published ports.

The supported Compose provider is `podman-compose` 1.6.0, tested locally with Podman 6.2.1. Fort does not fall back to Docker Compose. Always launch through `fort up` rather than passing a Compose file with Fort selectors directly to `podman-compose`.

## Launch

Follow the [launch instructions](../README.md#launch-with-fort-up). See the [Secret API example](../examples/secret-api/) for a complete runnable project.

## Naming and replacement

### Project scope and locks

Fort calculates the project scope and `fort-...` Compose project name from the canonical (resolved) path of `compose.yaml`. A symlink (a file that points to another path) to the same Compose file shares the same scope. Moving or renaming the file creates a new stack.

Fort does not adopt a stack started outside its generated project name. A directory lock prevents two `fort up` runs from launching the same Compose directory at the same time.

An explicit `container_name` changes the displayed container name, not the Fort project or secret scope. That container name must be unique in your local Podman store. See the [Secret API build and run guide](../examples/secret-api/#build-and-run) for migrating an existing named container.

### Generations and secret handoff

Each launch creates new Podman secrets with the `io.fort-hamilton.scope` and `io.fort-hamilton.generation` labels. Fort does not overwrite an existing secret.

Fort sends the exact bytes of each selected value to `podman secret create` on standard input. It does not trim whitespace, append a newline, expand dollar signs, or reinterpret quotes, equals signs, Unicode, or line breaks. The rewritten Compose YAML contains secret references, not values. Fort does not put the values in command arguments, the provider environment, or temporary files. Its temporary Podman wrapper contains only a command, not secret data.

Fort resolves relative paths from the directory of the resolved `compose.yaml` file. It does not load `.env` implicitly.

### Container restarts and secret storage

Because each launch references new secret names, `podman-compose` recreates affected containers. This recreation can interrupt a running service. A zero exit status means `podman-compose` finished without error, not that your application is healthy.

The default Podman secret store is access-controlled, not encrypted. Existing containers can restart without Fort or your private key. A process with access to the container's files or environment can read the secrets delivered there. Applications can also expose them in logs.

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
