# Deploy Fort Secret API

Run the [standalone API](https://github.com/SppamLite/fort-secret-api) with a prebuilt image and two project files. Fort reads all 12 inputs from the encrypted document. It supplies 11 as environment variables and mounts `API_TOKEN` at `/run/secrets/api-token`. The API returns all 11 environment settings to authenticated callers. Do not put sensitive values in those settings.

The [demo values](.env.staging) and [private key](secret-api-staging.private) are public. Anyone can decrypt this document and use the demo token. Never use them for real secrets or expose this demo to the network. The [Compose file](compose.yaml) publishes the API only on `127.0.0.1:8080`.

## Launch the demo

Use an interactive Linux `amd64` terminal with [Fort built from this checkout](../../README.md#build-from-source), rootless Podman and [a compatible Compose provider](../../docs/compose-secrets.md). Keep port 8080 free.

For a local test, run these commands from the Fort repository root. For a separate server, transfer only `compose.yaml` and `secret-api-staging.fort.json` to a new directory and enter that directory instead. Leave the key and `.env.staging` on the workstation.

```sh
demo_dir=$(mktemp -d) &&
  cp examples/secret-api/compose.yaml examples/secret-api/secret-api-staging.fort.json "$demo_dir/" &&
  cd "$demo_dir"
```

Pull the pinned image and launch as the same non-root user. Fort does not pull or build images.

```sh
image=$(awk '$1 == "image:" {print $2}' compose.yaml) &&
  podman pull "$image" &&
  fort up
```

[Review and confirm](../../README.md#review-before-you-confirm) the pinned image, the 11 environment variables and the token mount. At the [unlock prompt](../../README.md#unlock-prompts), paste only the key line from `secret-api-staging.private` on your workstation.

## Check the running API

Run these commands on the deployment host. The health request must return HTTP `200` and `{"status":"ok"}`. The other two requests must return HTTP `401`: one omits the token and one sends a wrong token.

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/api/env-variables
curl -i -H 'Authorization: Bearer wrong-demo-token' http://127.0.0.1:8080/api/env-variables
```

Use the public demo token for the authenticated request below. For release acceptance, keep the test tokens out of command arguments and logs.

```sh
curl -fsS -H 'Authorization: Bearer fort-public-demo-only' http://127.0.0.1:8080/api/env-variables
```

Expect HTTP `200` and the following JSON. The API reports the token’s file path instead of its value.

```json
{
  "APP_ENV": "staging",
  "API_TOKEN_SOURCE": "/run/secrets/api-token",
  "LOG_LEVEL": "info",
  "HTTP_HOST": "0.0.0.0",
  "HTTP_PORT": "8080",
  "HTTP_READ_TIMEOUT": "5s",
  "HTTP_WRITE_TIMEOUT": "10s",
  "HTTP_MAX_BODY_BYTES": "65536",
  "CORS_ALLOWED_ORIGIN": "https://app.example.test",
  "SQLITE_PATH": "/data/messages.db",
  "SQLITE_BUSY_TIMEOUT_MS": "5000",
  "SQLITE_JOURNAL_MODE": "WAL"
}
```

To change `LOG_LEVEL`, edit the [encrypted document](secret-api-staging.fort.json) with Fort on your workstation. Replace the document in the deployment directory and run `fort up` again. Editing `.env.staging` alone has no effect. If you change `HTTP_PORT`, also update the container port in `compose.yaml` to match.

Before deleting the temporary directory, follow the [project cleanup instructions](../../docs/compose-secrets.md#manual-cleanup). Podman stores containers and secrets outside the directory.

To try your own values, follow the [standalone walkthrough](https://github.com/SppamLite/fort-secret-api#test-a-release-with-fort) with a new key and document.
