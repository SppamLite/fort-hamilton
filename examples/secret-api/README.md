# Secret API

This Go service uses plain HTTP. Compose publishes it only on the host’s loopback address, `127.0.0.1:8080`. The `/healthz` route is public. The `/api/message` route requires a bearer token.

Never use real credentials here. Use a fresh key pair and only the dummy tokens below. The service deliberately logs `not-a-real-token` when it reads that value at startup.

## Create the demo environment

Use Linux `amd64` with Go 1.27.4 or newer, Make, rootless Podman 5.4.2 or newer, `podman-compose` 1.3.0 or newer in the 1.x series, and `curl`. [Build Fort](../../README.md#build-from-source) from the repository root. Run the remaining commands from `examples/secret-api/` as the same non-root user.

If this directory already contains an encrypted document, use a fresh copy of the example. Do not replace the existing document.

1. Run `../../fort` (or `fort` if installed) in an interactive terminal.
2. Choose [Create secrets](../../README.md#create-an-encrypted-file). Enter `secret-api-demo` as the key name.
3. Choose a new private key file outside the checkout. Review both paths. Press `y` to save the key and open `secret-api-demo.fort.json`.
4. Press `n` to add a row. Type `API_TOKEN`. Press `Tab` to move to the value. Enter `not-a-real-token`.
5. Press `Enter` to apply the row. Press `s` to save. After Fort confirms the save, press `Esc` and then `q` to quit.

## Build and start the service

[The Compose file](compose.yaml) names the container `fort-secret-api`. If port `8080` is busy, change the mapping to `127.0.0.1:8081:8080`. In that case, use port `8081` in the `curl` commands. For a second copy in the same Podman store, use a different `container_name` and host port.

```sh
make image
../../fort up
```

`make image` builds a Linux `amd64` binary and packages it in `localhost/fort-secret-api:demo`. The [Containerfile](Containerfile) starts from `scratch`, so Podman pulls no base image. Compose uses the local image with `pull_policy: never`.

At the [masked prompt](../../README.md#unlock-prompts), make sure that both project paths are correct. Paste your demo private key. After a bracketed paste, press `Enter`. If the prompt shows `Ctrl+]`, press that instead. Wait for the [launch result](../../README.md#launch-with-fort-up). Note the `fort-...` project name for cleanup.

The `x-fort-sops: API_TOKEN` entry selects the value that Fort mounts at `/run/secrets/api-token`. The service reads the file once at startup and never returns the token in an HTTP response.

## Test the routes and read the logs

After the container starts, run these requests. Only the last request includes the token:

```sh
curl -i http://127.0.0.1:8080/healthz
# 200 OK, {"status":"ok"}

curl -i http://127.0.0.1:8080/api/message
# 401 Unauthorized

# This literal is the public demo value. Do not put real credentials in shell commands.
curl -i -H 'Authorization: Bearer not-a-real-token' http://127.0.0.1:8080/api/message
# 200 OK, {"message":"Hello from Fort!"}
```

Run `podman logs fort-secret-api` or open the Logs tab in Podman Desktop to see startup, request, and shutdown logs. The startup log shows `demo_api_token=not-a-real-token` only for the original public token. It always shows `token_fingerprint`, the first 16 hex characters of the token’s SHA-256 hash. The API never logs request headers or query strings.

To test token loading, responses, and log redaction without Podman, run `go test ./...`. If you change the Go code, run `make image` and then `../../fort up` again.

## Rotate the token

You do not need to rebuild the image. Fort creates a new Podman secret and replaces the container, so the service stops briefly.

1. Run `../../fort`. Choose `Edit secrets` and unlock with the demo private key.
2. Select `API_TOKEN`. Press `Enter` and then `Tab` to edit the value.
3. Replace the value with `another-demo-token`. Press `Enter` to apply the change.
4. Press `s` to save. After Fort confirms the save, press `Esc` and then `q` to quit.
5. Run `../../fort up`. Unlock with the same private key.

Once `/healthz` returns `200`, repeat the last `curl` request with each token. Expect `401` for `not-a-real-token` and `200` for `another-demo-token`. Compare the new `token_fingerprint` in the startup log with this output:

```sh
printf '%s' 'another-demo-token' | sha256sum | cut -c1-16
```

## Clean up

Fort does not provide `fort down` yet. Use the project name from `fort up` for [manual cleanup](../../docs/compose-secrets.md#manual-cleanup). Keep the same shell open so that `$project` stays set.

1. List the project’s containers. For each listed ID, stop the container if it is running. Then remove it.

   ```sh
   project='fort-...' # Replace with the printed project name.
   podman ps -a --filter "label=io.podman.compose.project=$project"

   container_id='...' # Replace with an ID from that list; repeat for each container.
   podman stop "$container_id" # Run only if the container is running.
   podman rm "$container_id"
   ```

2. Inspect each candidate secret without `--showsecret`:

   ```sh
   podman secret ls --filter "name=^$project-"

   secret_id='...' # Replace with an ID from that list; repeat for each matched secret.
   podman secret inspect "$secret_id"
   ```

   Remove the secret only if `io.fort-hamilton.scope` matches `$project` and `io.fort-hamilton.generation` is present:

   ```sh
   podman secret rm "$secret_id"
   ```

3. If the parent pod `pod_$project` still exists, run `podman pod inspect "pod_$project"`. If the pod is empty, run `podman pod rm "pod_$project"`.
4. List project networks with `podman network ls --filter "label=io.podman.compose.project=$project"`. If Compose created a network, remove it by name with `podman network rm`.
5. If you no longer need the image, run `podman image rm localhost/fort-secret-api:demo`.
