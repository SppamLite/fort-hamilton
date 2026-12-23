# Give a service access to a secret

Fort reads one encrypted document beside `compose.yaml`. Each service names the secrets it needs and where to put them. Fort passes the selected values to Podman, not to Compose.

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

- Put only `x-fort-sops` under each top-level alias. Aliases and mount filenames must match `[A-Za-z0-9_][A-Za-z0-9_.-]*`. Environment targets must match `[A-Za-z_][A-Za-z0-9_]*`.
- Select at least one secret in at least one service. Use literal `source` and `target` fields. The only other field you can add is `type`.
- Use a different target for each secret of the same type in a service. Do not point another Compose secret at a Fort mount or environment variable.
- Use literal service label keys. Fort reserves `io.fort-hamilton.scope`, `io.fort-hamilton.generation`, `com.docker.compose.project.working_dir`, `io.podman.compose.project`, `io.podman.compose.service`, `com.docker.compose.project`, `com.docker.compose.service` and `com.docker.compose.container-number` on all services.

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
- Set `scale` or `deploy.replicas` to a positive decimal integer without leading zeros. If you set both, use the same number. The default is one replica. Fort supports only `replicated` mode and up to 4,096 containers in total.
- Omit service-level `name`. For a single replica, you can set `container_name` to a unique literal name that matches `[A-Za-z0-9_][A-Za-z0-9_.-]*`.
- Keep the default container name separator. Omit `x-podman.name_separator_compat` and `x-podman.docker_compose_compat` settings.
- Omit `in_pod` settings. Fort disables shared pods. Use service names instead of `localhost` to connect between services on a Compose network.
- Give each service a literal `image:` name. Fort requires the image in the local Podman store and sets `pull_policy: never`.

## Launch

Use the same non-root account for Fort and Podman. If you use Cockpit, open Tools → Terminal. For each new registry image, run `podman pull IMAGE` with the full reference from `compose.yaml`. Fort does not pull or build images.

Follow the [`fort up` review and unlock steps](../README.md#launch-with-fort-up). Do not pass a file with `x-fort-sops` directly to `podman-compose`. After launch, inspect [Logs](../README.md#read-container-status-and-logs) and test the application. A running container does not prove that the application is ready.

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

`fort up` runs Compose from the directory of the resolved `compose.yaml` without a `-p` override. By default, `podman-compose` uses the directory name. For example, in `app/`, Compose uses `app_pgdata` for a volume called `pgdata`. Fort does not rename volumes or networks.

To keep a project name across directory changes, set a top-level `name:` in `compose.yaml` or export `COMPOSE_PROJECT_NAME` before starting Fort. Use lowercase letters, digits, hyphens and underscores. Start with a letter or digit. If you set both names, they must match because provider versions disagree about which takes precedence. Fort does not load `.env`. If you previously used `-p` or set the name in `.env`, supply the same name explicitly.

Before switching from an older Fort release that used a `fort-...` project name, compare the project shown at review with the existing project. A different name can start a database on an empty volume. To keep the entire stack, use the old project name as the top-level `name:`. To reuse only the data, stop the old database first. Use `podman volume ls` to find the exact volume name and declare it as an external volume so Compose fails if it is missing:

```yaml
volumes:
  pgdata:
    external: true
    name: app_pgdata
```

A directory lock prevents two `fort up` commands from launching from the same directory at once. If existing containers identify another directory or Fort deployment for the same project, Fort stops. Before it stages secrets, Fort checks the planned container names against all containers in the local store, including stopped containers. If an existing name does not belong to the expected project, service and replica, Fort stops. If you set `container_name`, use a different name for each project copy. Do not start or rename containers with other tools during a launch.

Each launch creates a new set of Podman secrets, called a generation. Fort labels secrets and containers with `io.fort-hamilton.scope` for the resolved Compose file path and `io.fort-hamilton.generation` for the launch. The path hash keeps Fort’s secret cleanup and logs separate from Compose naming. It does not overwrite existing secrets.

Fort sends the exact bytes of each value to `podman secret create` on standard input. It preserves spaces, dollar signs, quotes and equals signs. It does not append a newline. Fort removes managed secret references from the Compose file that it sends to the provider. A temporary wrapper reads the service label and adds the matching Podman `--secret` options to `run` or `create`. These options contain generated names and targets, not values. Fort tests that the wrapper can run in `/tmp` before it stages secrets.

Fort adds the new generation label to every service, including services that use no secrets. `podman-compose` can recreate all containers and interrupt service. Existing containers can restart without Fort or your private key. The default Podman secret store restricts access but does not encrypt secrets. Processes that can read the container’s files or environment can read the secrets there. Applications can also expose them in logs.

After Compose exits, Fort checks that every expected replica is running with the new generation and the correct name, project and service labels. Extra containers in the project also prevent success. This check requires long-running services. A job that already exited does not pass. Test the application separately to make sure that it accepts the new credentials.

## Cleanup and recovery

Do not reuse Fort’s secret names or labels outside Fort. Fort uses them to decide what it can remove. After a crash, a later successful `fort up` retries [automatic cleanup](#automatic-cleanup).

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

Do not run `podman secret rm --all`. It deletes unrelated secrets in your Podman store. To find the containers, use the Compose project name from `fort up`. To find the secrets, use the `io.fort-hamilton.scope` label from a project container:

```sh
project=app # Replace with the project name from fort up.
podman ps -a --filter "label=io.podman.compose.project=$project" --format '{{.Names}} {{.Label "io.fort-hamilton.scope"}}'
scope=fort-... # Replace with the scope from the container.
podman secret ls --filter "name=^$scope-"
```

1. Stop and remove the project’s containers first.
2. Inspect each candidate with `podman secret inspect` without `--showsecret`. Make sure that its `io.fort-hamilton.scope` and `io.fort-hamilton.generation` labels match the project and launch.
3. Use `podman secret rm` only with the matching secret IDs.
