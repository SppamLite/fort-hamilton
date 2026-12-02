# Secret API

A small Go HTTP service with one public route and one route that requires a bearer token. Fort mounts the `API_TOKEN` entry from [`sandbox.sops.json`](sandbox.sops.json) at `/run/secrets/api-token`. The service reads it once, at startup, and never includes it in a response.

The sample serves plain HTTP on a loopback-only published port.

## Demo credentials

**Public demo only.** Anyone can decrypt this fixture. Never put real credentials in this sample or use its age key or recipient for real secrets.

- Initial `API_TOKEN`: `not-a-real-token`
- Recovery file: [`demo.agekey`](demo.agekey), in this directory
- Public age recipient: `age160c0nmtp5hhpqjem63aadulu9f2cuw57g00lgd0e7y7rr7fwru4sf45ur3`

To unlock by pasting rather than using the recovery file, copy this **public demo private key** into Fort’s unlock prompt:

```text
AGE-SECRET-KEY-16JLAVLV35C84L3LQAV89KPM9LS4L6M0EAN8JT6MLQ9XT59Q30M5SJDKYRP
```

## Build and run

From `examples/secret-api/`, use Go 1.27.4 or newer, Make, a working local rootless Podman, `podman-compose` 1.6.0, and a [built Fort binary](../../README.md#build-from-source). Build and launch as the same rootless user:

```sh
make image
../../fort up
```

Use `fort up` instead if the binary is on `PATH`. `make image` builds `localhost/fort-secret-api:demo` from a static Linux binary and `scratch`; it pulls no base image. Compose only uses that pre-built image. At the confirmation prompt, type `y` and press Enter, then enter `@demo.agekey` or paste the demo key above at the unlock prompt. The recovery-file path is visible as you type; press `Ctrl+R` if you want to check a pasted key. Note the `fort-…` project name Fort prints; you’ll use it for cleanup.

In Podman Desktop, the container appears as `fort-secret-api`. Its parent pod uses `pod_<project>`, where `<project>` is Fort’s generated project name. If you already launched this example before it had a fixed name, identify the old container using the project label in [Clean up](#clean-up), then run `podman rename OLD_CONTAINER_ID fort-secret-api` once before the next `fort up`. No image rebuild is needed.

The host port is `8080` on `127.0.0.1`. If that port is busy, edit the **host** port in [`compose.yaml`](compose.yaml) (for example, `127.0.0.1:8081:8080`) and update the curl URLs below. To run another copy in the same Podman store, give it a different `container_name` and host port.

```sh
curl -i http://127.0.0.1:8080/healthz
# 200 OK, {"status":"ok"}

curl -i http://127.0.0.1:8080/api/message
# 401 Unauthorized

# This literal is the public demo value; don't put real credentials in shell commands.
curl -i -H 'Authorization: Bearer not-a-real-token' http://127.0.0.1:8080/api/message
# 200 OK, {"message":"Hello from Fort!"}
```

In Podman Desktop’s **Logs** tab (or with `podman logs fort-secret-api`), you’ll see when the API starts and stops, plus the route and status for health checks and message requests. The startup log shows `demo_api_token=not-a-real-token` only when the mounted token matches the original public demo value. It always shows a `token_fingerprint` (the first 16 hex characters of its SHA-256 hash), so you can cross-check a rotated demo token without logging its value. The API never logs request headers or query strings.

```sh
# Compare this output to token_fingerprint after rotating to this dummy value.
printf '%s' 'another-demo-token' | sha256sum | cut -c1-16
```

To update a running demo after changing the Go code, run `make image` and then `../../fort up` again to recreate the container.

Run `go test ./...` from this directory to test token loading, HTTP behavior, and log redaction without Podman.

## Rotate the token

1. Run `../../fort` (or `fort`) from this directory. Select **Edit secrets** to open `sandbox.sops.json` and unlock it with the local `demo.agekey` file (`Ctrl+O` at the editor’s unlock prompt).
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

If the demo’s pod is still present, confirm it is empty with `podman pod inspect "pod_$project"`, then remove it with `podman pod rm "pod_$project"`. If Compose created a network, list it with `podman network ls --filter "label=io.podman.compose.project=$project"` and remove the listed project network by name with `podman network rm`.

The image can be reused; remove it with `podman image rm localhost/fort-secret-api:demo` if you no longer need it.
