# Secret API

A small Go HTTP service with one public route and one route that requires a bearer token. Fort mounts the `API_TOKEN` entry from [`sandbox.sops.json`](sandbox.sops.json) at `/run/secrets/api-token`. The service reads it once, at startup; it never logs it or includes it in a response.

**Public demo only.** The committed [`../secrets/demo.agekey`](../secrets/demo.agekey) can decrypt this fixture, and the initial token is `not-a-real-token`. Do not put real credentials in this sample, or reuse the demo recipient for real secrets. The sample serves plain HTTP on a loopback-only published port.

## Build and run

From `examples/secret-api/`, use Go 1.27.4 or newer, Make, a working local rootless Podman, the Fort-supported `podman-compose` provider, and a built Fort binary. Build and launch as the same rootless user:

```sh
make image
../../fort up
```

Use `fort up` instead if the binary is on `PATH`. `make image` builds `localhost/fort-secret-api:demo` from a static Linux binary and `scratch`; it pulls no base image. Compose only uses that pre-built image. At the confirmation prompt, type `y` and press Enter, then enter `@../secrets/demo.agekey` at the hidden unlock prompt. Note the `fort-…` project name Fort prints; you’ll use it for cleanup.

The host port is `8080` on `127.0.0.1`. If that port is busy, edit the **host** port in [`compose.yaml`](compose.yaml) (for example, `127.0.0.1:8081:8080`) and update the curl URLs below.

```sh
curl -i http://127.0.0.1:8080/healthz
# 200 OK, {"status":"ok"}

curl -i http://127.0.0.1:8080/api/message
# 401 Unauthorized

# This literal is the public demo value; don't put real credentials in shell commands.
curl -i -H 'Authorization: Bearer not-a-real-token' http://127.0.0.1:8080/api/message
# 200 OK, {"message":"Hello from Fort!"}
```

Run `go test ./...` from this directory to test token loading and HTTP behavior without Podman.

## Rotate the token

1. Run `../../fort` (or `fort`) from this directory. Select **Edit secrets** to open `sandbox.sops.json` and unlock it with the public demo recovery file `../secrets/demo.agekey` (`Ctrl+O` at the editor’s unlock prompt).
2. Select `API_TOKEN`, press Enter, give it another nonempty dummy token such as `another-demo-token`, and save with `Ctrl+S`. Exit the editor.
3. Run `../../fort up` again and confirm and unlock as before. Fort stages a new secret and recreates the service, so expect a brief interruption. Once `/healthz` responds again, the original token should get `401`; the new token should get `200`. No image rebuild is needed.

## Clean up

There’s no `fort down` yet. Use the exact project name printed by `fort up` to list this stack’s containers, including stopped ones. Stop any that are running, then remove only the listed container IDs:

```sh
project='fort-…' # Replace with the printed project name.
podman ps -a --filter "label=io.podman.compose.project=$project"

container_id='…' # Replace with an ID from that list; repeat for each container.
podman stop "$container_id" # Only if it is running.
podman rm "$container_id"
```

Once these containers are removed, list the project’s candidate secrets. Before removing each one, inspect its metadata (without `--showsecret`): `io.fort-hamilton.scope` must match the printed project name, and `io.fort-hamilton.generation` must be present. Remove only those verified secret IDs.

```sh
podman secret ls --filter "name=^$project-"

secret_id='…' # Replace with an ID from that list; repeat for each verified secret.
podman secret inspect "$secret_id"
podman secret rm "$secret_id"
```

If Compose created a network, list it with `podman network ls --filter "label=io.podman.compose.project=$project"` and remove the listed project network by name with `podman network rm`.

The image can be reused; remove it with `podman image rm localhost/fort-secret-api:demo` if you no longer need it.
