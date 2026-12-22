# Deploy Fort Secret API

Run the [standalone API](https://github.com/SppamLite/fort-secret-api) with a prebuilt image and two project files. Fort supplies `APP_ENV` as an environment variable and mounts `API_TOKEN` at `/run/secrets/api-token`. Compose supplies public settings such as `LOG_LEVEL`.

The [demo values](.env.staging) and [private key](secret-api-staging.private) are public. Anyone can decrypt this document and use the demo token. Never use them for real secrets or expose this demo to the network. The [Compose file](compose.yaml) publishes the API only on `127.0.0.1:8080`.

## Launch the demo

Use an interactive Linux `amd64` terminal with [Fort](../../README.md#installation), rootless Podman and [a compatible Compose provider](../../docs/compose-secrets.md). Keep port 8080 free. Open `secret-api-staging.private` on your workstation so you can paste its contents at the masked prompt.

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

Review the image and the two secret destinations. Press `y` to confirm. Paste the entire demo key file, not its path, and follow the [unlock prompt](../../README.md#unlock-prompts).

## Check the running API

Run these commands on the deployment host. The first request must return `200` and `{"status":"ok"}`. The second must return `401` without a token.

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/api/env-variables
```

Use the public demo token for the authenticated request:

```sh
curl -fsS -H 'Authorization: Bearer fort-public-demo-only' http://127.0.0.1:8080/api/env-variables
```

Expect HTTP `200` and the following JSON. The [dotenv file](.env.staging) and [encrypted document](secret-api-staging.fort.json) contain all 12 inputs. The two `x-fort-sops` entries in [compose.yaml](compose.yaml) select only `APP_ENV` and `API_TOKEN` from the document. The API reports the token’s file path instead of its value.

Compose supplies the other ten settings from `services.api.environment`. For example, changing `LOG_LEVEL` in Fort alone does not change the running API. To change the log level, edit `LOG_LEVEL` in `compose.yaml` and run `fort up` again.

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

Before deleting the temporary directory, follow the [project cleanup instructions](../../docs/compose-secrets.md#manual-cleanup). Podman stores containers and secrets outside the directory.

To try your own values, follow the [standalone walkthrough](https://github.com/SppamLite/fort-secret-api#test-a-release-with-fort) with a new key and document.
