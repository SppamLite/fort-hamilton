# Give a service access to a secret

Fort reads one encrypted document beside `compose.yaml`. It does not give Compose the whole environment. Each service names the secrets it needs and where to put them.

Use local rootless Podman (Podman without root) 5.4.2 or newer and `podman-compose` 1.3.0 or newer in the 1.x series. Use absolute paths on `PATH` for the directories that contain both programs. Debian 13 supplies the minimum versions. The second test pair is Podman 6.2.1 with `podman-compose` 1.6.0. Passing the version check does not mean that we tested every combination. Try the [Secret API demo](../examples/secret-api/) with its bundled Compose file and public key material. To create your own credentials, follow the [standalone walkthrough](https://github.com/SppamLite/fort-secret-api#test-a-release-with-fort).

## Opt-in syntax

In the top-level `secrets` section, give each secret an alias. Set `x-fort-sops` to the variable name in the encrypted file, never the value. Under each service, use `source` to select an alias and `target` to choose the destination.

In this example, `app` reads `SIGNING_KEY` from `/run/secrets/signing-key.pem` and receives `UPSTREAM_TOKEN` as the environment variable `API_TOKEN`:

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

Prefer a mounted file if the application can read one. The default, `type: mount`, takes a filename directly under `/run/secrets`. Use the `podman-compose` extension `type: env` only for an environment variable.

Each service gets only the secrets it references. Two services can share a source or use the same target name for different sources. A top-level declaration alone does not send a value to Podman.

Set the application user in the image or the Compose service’s `user` field. Fort uses Podman’s default ownership and permissions for mounted files. It does not read container permissions from `.env` or accept `uid`, `gid` or `mode` on a managed secret reference. Other processes in the same container may be able to read the file. Only deploy trusted images and Compose files. A host mount or access to the Podman socket can expose data outside the service’s assigned secrets.

For secrets that Fort manages, follow these rules:

- Put only `x-fort-sops` under each top-level alias.
- Select at least one secret in at least one service. Use literal `source` and `target` fields. The only other field you can add is `type`.
- Use a different target for each secret of the same type in a service. Do not point another Compose secret at a Fort mount or environment variable.
- Do not set `io.fort-hamilton.generation` or `com.docker.compose.service` on any service. Fort uses these labels to track generations and select secrets for each service.

Fort disables automatic `.env` loading and rejects `env_file` on every service, including services that use no Fort secrets. Compose can put values from these files in Podman command arguments. Move secrets into the encrypted document and select them with `x-fort-sops`.

Use `environment` only for nonsecret settings. If a service uses a Fort `type: env` secret, use literal variable names in its `environment` mapping or list. For example, if the secret targets `API_TOKEN`, remove both `API_TOKEN=value` and bare `API_TOKEN` entries from that service. Other services can use the same variable name. Fort does not supply decrypted values to `${...}` expressions or detect credentials stored under unrelated names.

The optional [Compose argument diagnostic](../internal/project/testdata/compose-argv/) shows how `podman-compose` 1.6.0 exposes both interpolated and inherited environment values in Podman arguments.

### Empty values and size limits

Fort authenticates the whole document but sends only the values that services select. Each selected variable must exist and contain 1–511,999 printable ASCII bytes. If a value is missing, empty or too large, Fort stops before it creates any Podman secrets or changes containers.

Linux imposes two more limits on `type: env`:

- Each `NAME=value` entry, including its final zero byte, must fit in 32 memory pages (131,072 bytes on Debian 13 `amd64`). Fort uses the target name, not the name in the encrypted document.
- Each service has a shared limit for its arguments and environment. Fort estimates this limit from the host stack limit and reserves one page for the executable path and runtime settings. It counts each secret target separately, plus the Compose `environment`, `command` and `entrypoint` entries and their pointers. Image defaults, variable substitutions and container settings can change the actual space available.

If an environment variable exceeds either limit, use a mounted file instead.

An unused declaration needs no matching variable. An unselected variable can contain an empty string. Fort never substitutes a space or newline for an empty string.

## Supported Compose subset

Use only a trusted `compose.yaml`. A service can request access to the host through bind mounts or published ports. Fort accepts this subset of Compose:

- Use one YAML document of at most 2 MiB. Each mapping key must be literal and unique in its mapping.
- Omit YAML anchors, aliases, merge keys and custom tags.
- Omit Compose `include`, `extends`, `profiles` and `build` sections.
- Use service names of at most 247 bytes. Start each name with an ASCII letter, digit or underscore. The remaining characters can also include dots and hyphens.
- Use `scale` or `deploy.replicas` for a positive replica count. If you set both, use the same number. Fort supports `replicated` mode and up to 4,096 containers in total. Use a literal `container_name` only for a single replica.
- Keep the default container name separator. Omit `x-podman.name_separator_compat` and `x-podman.docker_compose_compat` settings.
- Omit `in_pod` settings. Fort disables shared pods. Use service names instead of `localhost` to connect between services on a Compose network.
- Give each service a literal `image:` name. Fort requires the image in the local Podman store and sets `pull_policy: never`.

## Launch

Use the same non-root Linux account for Fort and Podman. Each user has a separate set of images and containers. If you use Cockpit, sign in and open Tools → Terminal. Otherwise, use your server terminal.

1. Go to the directory that contains `compose.yaml` and the encrypted document.
2. For a new service, add its definition to `compose.yaml`. For an update, change the `image:` tag. [Select the secrets](#opt-in-syntax) that the service needs.
3. For each new registry image, run `podman pull IMAGE`. Replace `IMAGE` with its full reference from `compose.yaml`. Fort does not pull or build images.
4. Run [`fort up`](../README.md#launch-with-fort-up), review the images and secret destinations, then confirm and unlock. Do not pass a file with `x-fort-sops` directly to `podman-compose`.
5. Open [Logs](../README.md#read-container-status-and-logs) in `fort` or inspect the containers in Cockpit. If the application has a health endpoint, test it. A successful launch does not mean that the application is ready.

Before the unlock prompt, Fort resolves the Compose path and records the local image ID and SHA-256 digest for each image. Before it stages secrets, Fort locks the project directories and compares the path, both files and the images with the versions it read before the prompt. If any of them changed, review the project and start again. Fort sends full local image IDs to Compose so that a later tag change cannot select a different image.

If Fort cannot find the provider, install `podman-compose` from the Debian 13 repository. On the `fort` home screen, press `r` to refresh the project and check both versions. Fort repeats the check before it asks for the private key and again before it stages secrets. Both programs must report one stable `major.minor.patch` version each. Fort rejects prereleases, ambiguous output and `podman-compose` 2.x or later. Fort runs [`podman --remote=false compose version`](https://docs.podman.io/en/latest/markdown/podman-compose.1.html) from a temporary directory outside the project with `podman-compose` selected. This test does not start containers, report their state or fall back to Docker Compose.

## Keep containers running after logout

On systemd hosts, user lingering keeps your account’s service manager running after the last SSH or Cockpit session closes. Without it, rootless containers may stop when you log out.

If Fort finds Podman, the home screen shows the current account’s lingering status. Press `r` to refresh it. Both `Up` and `fort up` ask `loginctl` again before launch review. Only a confirmed `Disabled` status triggers a warning. `Unavailable` means Fort cannot find `loginctl` on an absolute `PATH` entry. `Unknown` means the query failed, timed out or returned an unexpected result. Neither status blocks launch.

If you want services to continue after logout, run this command as the deployment user:

```sh
loginctl enable-linger
```

If you need administrator approval, ask the administrator to enable lingering for the deployment account. This setting affects all of that account’s user services. Fort never changes it.

## Restart policies and reboot

Fort passes each service’s `restart` setting, such as `always` or `unless-stopped`, to Compose unchanged. If you omit `restart`, Fort leaves it unset. Podman and the host’s startup configuration determine which containers start after a reboot. Lingering alone does not start containers. Fort does not install boot services or run `fort up` at startup. Do not put a private key in a service unit or on a command line.

## Naming and replacement

Fort derives the `fort-...` project name from the full path of `compose.yaml` after it resolves symbolic links. It resolves relative paths from that file’s directory. A link to the same file refers to the same project. Moving the file changes the project name, so keep the path the same for updates.

A directory lock prevents two `fort up` commands from launching the same project at once. Before it stages secrets, Fort checks the planned container names against all containers in the local store, including stopped containers. If an existing name does not belong to the expected project, service and replica, Fort stops. Give each copy a unique `container_name`. Do not start or rename containers with other tools during a launch.

Each launch creates a new set of Podman secrets, called a generation. Fort labels each secret with `io.fort-hamilton.scope` for the project and `io.fort-hamilton.generation` for the launch. It does not overwrite existing secrets.

Fort sends the exact bytes of each value to `podman secret create` on standard input. It preserves spaces, dollar signs, quotes and equals signs. It does not append a newline. Fort removes managed secret references from the Compose file that it sends to the provider. A temporary wrapper reads the service label and adds the matching Podman `--secret` options to `run` or `create`. These options contain generated names and targets, not values. Fort tests that the wrapper can run in `/tmp` before it stages secrets.

Fort adds the new generation label to every service, including services that use no secrets. This can cause `podman-compose` to recreate all containers. This can interrupt service. Existing containers can restart without Fort or your private key. The default Podman secret store restricts access but does not encrypt secrets. Processes that can read the container’s files or environment can read the secrets there. Applications can also expose them in logs.

After Compose exits, Fort checks that every expected replica is running with the new generation and the correct name, project and service labels. Extra containers in the project also prevent success. This check requires long-running services. A job that already exited does not pass. Test the application separately to make sure that it accepts the new credentials.

## Cleanup and recovery

Do not reuse Fort’s secret names or labels outside Fort. Fort uses them to decide what it can remove. If a crash leaves unused secrets, a later successful `fort up` removes unused generations.

To cancel a launch, press `Esc` or `Ctrl+C`. If the terminal stays connected, Fort reports whether Compose may have changed services. If the connection drops, Fort can cancel when it receives a hangup signal. A network outage alone does not guarantee that the signal arrives immediately.

After reconnecting, inspect the containers in Cockpit or Podman. If the deployment is incomplete, review the files and images, then run `fort up` again from the same project directory. Fort does not retry automatically or roll back application data.

### Automatic cleanup

Fort allows one minute to create all secrets for a launch and five minutes for Compose to start the stack. If either operation times out, Fort stops the corresponding process group. The same cleanup rules apply as for cancellation.

| When | What Fort does |
| --- | --- |
| Launch fails or you cancel before Compose starts | Fort tries to delete every secret from this attempt, even if `podman secret create` stopped before it returned a result. The cleanup has a time limit. |
| Compose starts but fails, you cancel, or Fort cannot verify the deployment | Fort keeps the new secrets because some containers may already use them. It does not roll back containers or delete their data. Fix the problem and rerun `fort up`. |
| Launch succeeds | Fort keeps the current generation. It removes older Fort secrets by ID only if no container uses their generation label, including stopped and orphaned containers. Fort reports cleanup errors separately from launch success. |

### Manual cleanup

Do not run `podman secret rm --all`. It deletes unrelated secrets in your Podman store. To find the containers and secrets for one project, use the `fort-...` name that `fort up` printed:

```sh
project=fort-... # Replace with the project name from fort up.
podman ps -a --filter "label=io.podman.compose.project=$project"
podman secret ls --filter "name=^$project-"
```

1. Stop and remove the project’s containers first.
2. Inspect each candidate with `podman secret inspect` without `--showsecret`. Make sure that its `io.fort-hamilton.scope` and `io.fort-hamilton.generation` labels match the project and launch.
3. Use `podman secret rm` only with the matching secret IDs.
