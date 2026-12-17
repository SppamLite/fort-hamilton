# Secret API

This example is a small Go HTTP service with one public route and one route protected by a bearer token. Fort selects `API_TOKEN` from the `.fort.json` you create here and mounts it at `/run/secrets/api-token`. The service reads that file once at startup and never includes the token in HTTP responses.

The service serves plain HTTP on a loopback-only host port (`127.0.0.1:8080`).

## Create the demo environment

Use a fresh key pair and only the public dummy token below. The service deliberately logs this particular token. Never use real credentials here.

Use a Linux `amd64` host. Install Go 1.27.4 or newer, Make, rootless (non-root) Podman, and `podman-compose` 1.6.0. [Build Fort](../../README.md#build-from-source) before you run this example. Use the same non-root user to build the image and start the service.

From `examples/secret-api/`, run `../../fort init` (or `fort init` if installed). If you already have a `.fort.json` here, use a fresh copy of the example rather than replacing it.

1. Choose a key name such as `secret-api-demo` and a new private key path outside the checkout. Review the resolved path and press `y` to create the key pair and `.fort.json`.
2. Run `../../fort` and select **Edit secrets**. At the prompt for your key name, paste the private key file contents or enter `@` followed by the saved path. Both are masked. Use the displayed shortcut to unlock: `Enter` for a bracketed paste or `Ctrl+G` for typed input.
3. Press `Ctrl+N`, type `API_TOKEN`, press `Tab`, and enter `not-a-real-token`. Press `Enter` to apply and `Ctrl+S` to save. Wait for the save confirmation, then press `Esc` and `q` to quit.

Keep the private key separate from the project. The existing `x-fort-sops: API_TOKEN` selector in [`compose.yaml`](compose.yaml) works with `.fort.json` unchanged.

## Build and run

Run these commands from the same directory:

```sh
make image
../../fort up
```

The command `make image` builds a Linux `amd64` binary and puts it in `localhost/fort-secret-api:demo`. It uses `scratch`, so it does not pull a base image. Compose uses that prebuilt image with `pull_policy: never`.

Follow the prompts from `fort up`:

1. Note the `fort-...` project name that Fort prints, because you need it for cleanup.
2. Review the paths and selected secret count, then press `y` to confirm.
3. Unlock with the same private key as in the editor. Wait for the launch result before testing the endpoints.

### Container naming and host port

The container name is `fort-secret-api`, and its parent pod name is `pod_<project>`, where `<project>` is the generated Fort project name. If you launched this example before it set `container_name`, find the old container ID with the project label in [Clean up](#clean-up). Then run `podman rename OLD_CONTAINER_ID fort-secret-api` once before running `fort up` again. You do not need to rebuild the image.

The service binds to `127.0.0.1:8080`. If port `8080` is busy, change the host port in [`compose.yaml`](compose.yaml) (for example, `127.0.0.1:8081:8080`) and update the `curl` URLs below. To run a second copy in the same Podman store, give it a unique `container_name` and host port.

### Test the endpoints and logs

Run these commands after the container starts:

```sh
curl -i http://127.0.0.1:8080/healthz
# 200 OK, {"status":"ok"}

curl -i http://127.0.0.1:8080/api/message
# 401 Unauthorized

# This literal is the public demo value. Do not put real credentials in shell commands.
curl -i -H 'Authorization: Bearer not-a-real-token' http://127.0.0.1:8080/api/message
# 200 OK, {"message":"Hello from Fort!"}
```

Run `podman logs fort-secret-api` (or open the Logs tab in Podman Desktop) to read startup, shutdown, and request logs. The startup log prints `demo_api_token=not-a-real-token` only when the mounted token equals the original public demo value. It always prints `token_fingerprint`, which is the first 16 hex characters of the SHA-256 hash of the token. The API never logs request headers or query strings.

To compare `token_fingerprint` after rotating to a new dummy token, run:

```sh
printf '%s' 'another-demo-token' | sha256sum | cut -c1-16
```

If you edit the Go source code, run `make image` and then `../../fort up` again to recreate the container. To run unit tests for token loading, HTTP responses, and log redaction without Podman, run `go test ./...` in `examples/secret-api/`.

## Rotate the token

Follow these steps from `examples/secret-api/` to rotate `API_TOKEN` without rebuilding the image:

1. Run `../../fort`, select **Edit secrets**, and unlock `.fort.json` with your demo private key.
2. Select `API_TOKEN`, press `Enter`, then `Tab` to focus the value. Replace it with `another-demo-token` and press `Enter` to apply.
3. Press `Ctrl+S` to save, then `Esc` and `q` to quit.
4. Run `../../fort up`, confirm the launch, and unlock with the same private key.

Fort stages a new Podman secret and recreates the container, which causes a brief service interruption. After `/healthz` returns `200`, requests with `not-a-real-token` return `401` and requests with `another-demo-token` return `200`.

## Clean up

Fort does not provide `fort down` yet. Remove the containers, secrets, pod, and network manually using the `fort-...` project name printed by `fort up`.

1. List all containers for this project, stop any running ones, and remove each listed container ID:

   ```sh
   project='fort-...' # Replace with the printed project name.
   podman ps -a --filter "label=io.podman.compose.project=$project"

   container_id='...' # Replace with an ID from that list; repeat for each container.
   podman stop "$container_id" # Run only if the container is running.
   podman rm "$container_id"
   ```

2. List candidate Podman secrets for this project and inspect each one without `--showsecret`. Make sure that `io.fort-hamilton.scope` matches `$project` and that `io.fort-hamilton.generation` is present, then remove each matched secret ID:

   ```sh
   podman secret ls --filter "name=^$project-"

   secret_id='...' # Replace with an ID from that list; repeat for each matched secret.
   podman secret inspect "$secret_id"
   podman secret rm "$secret_id"
   ```

3. If `pod_$project` still exists, inspect it with `podman pod inspect "pod_$project"` to make sure that it is empty, then run `podman pod rm "pod_$project"`.
4. If Compose created a network, list it with `podman network ls --filter "label=io.podman.compose.project=$project"` and remove that network by name with `podman network rm`.
5. If you no longer need the built image, run `podman image rm localhost/fort-secret-api:demo`.
