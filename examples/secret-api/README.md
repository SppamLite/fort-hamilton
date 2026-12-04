# Secret API

This example is a small Go HTTP service with one public route and one route protected by a bearer token. Fort mounts `API_TOKEN` from [`sandbox.sops.json`](sandbox.sops.json) at `/run/secrets/api-token`. The service reads that file once at startup and never includes the token in HTTP responses.

The service serves plain HTTP on a loopback-only host port (`127.0.0.1:8080`).

## Demo credentials

Do not put real credentials in this example, and do not use its age key or recipient for real secrets. All keys and values here are public, so anyone can decrypt `sandbox.sops.json`.

- Initial `API_TOKEN`: `not-a-real-token`
- Recovery file: [`demo.agekey`](demo.agekey) in this directory
- Public age recipient: `age160c0nmtp5hhpqjem63aadulu9f2cuw57g00lgd0e7y7rr7fwru4sf45ur3`

If you want to unlock by pasting instead of using the recovery file, copy this public demo private key into the unlock prompt:

```text
AGE-SECRET-KEY-16JLAVLV35C84L3LQAV89KPM9LS4L6M0EAN8JT6MLQ9XT59Q30M5SJDKYRP
```

## Build and run

Use a Linux `amd64` host. Install Go 1.27.4 or newer, Make, rootless (non-root) Podman, and `podman-compose` 1.6.0. [Build Fort](../../README.md#build-from-source) before you run this example. Use the same non-root user to build the image and start the service.

Run these commands from `examples/secret-api/` (use `fort up` if `fort` is on your `PATH`):

```sh
make image
../../fort up
```

The command `make image` builds a Linux `amd64` binary and puts it in `localhost/fort-secret-api:demo`. It uses `scratch`, so it does not pull a base image. Compose uses that prebuilt image with `pull_policy: never`.

Follow the prompts from `fort up`:

1. Note the `fort-...` project name that Fort prints, because you need it for cleanup.
2. Type `y` and press `Enter` at the approval prompt.
3. At the unlock prompt, type `@demo.agekey` or paste the public demo private key above, then press `Enter`.

Recovery paths that start with `@` stay visible as you type. Press `Ctrl+R` if you want to show a pasted key before pressing `Enter`.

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

1. Run `../../fort` (or `fort`), select `Edit secrets`, and press `Ctrl+O` to open a recovery file.
2. Enter `demo.agekey` and press `Enter` to unlock `sandbox.sops.json`.
3. Select `API_TOKEN`, press `Enter`, set a new non-empty dummy value such as `another-demo-token`, and press `Enter`.
4. Press `Ctrl+S` to save, then press `Esc` twice to exit Fort.
5. Run `../../fort up`, approve the launch, and unlock with `@demo.agekey`.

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
