# Deploy Fort Secret API

Run the [standalone API](https://github.com/SppamLite/fort-secret-api) with a prebuilt image and two project files. Fort reads all 12 inputs from the encrypted document. It supplies 11 as environment variables and mounts `API_TOKEN` at `/run/secrets/api-token`. The API returns all 11 environment settings to authenticated callers. Do not put sensitive values in those settings.

Use this example only with public sample data. Do not expose it to the network. The [Compose file](compose.yaml) publishes the API only on `127.0.0.1:8080`.

## Import the example dotenv file

[Install Fort with APT on Debian 13](../../docs/debian-install.md#install-today), or choose [another installation method](../../README.md#installation). You do not need Podman to import or edit the file. To get the example files, extract the source archive for your version from [GitHub Releases](https://github.com/SppamLite/fort-hamilton/releases) or use a checkout of that tag. You do not need to build Fort.

From the root of that directory, copy the [example dotenv file](.env.staging) to an empty directory and open Fort there:

```sh
edit_dir=$(mktemp -d) &&
  cp examples/secret-api/.env.staging "$edit_dir/.env" &&
  (cd "$edit_dir" && fort)
```

Follow the [dotenv import steps](../../README.md#import-an-existing-dotenv-file). Choose `Import .env` and enter `secret-api-staging` as the key name. Before you confirm, make sure that the review shows 12 variables and the output paths you expect. Fort saves `secret-api-staging.fort.json` and opens it with values hidden. It leaves `.env` unchanged. Keep the new private key outside the project.

## Launch the demo

On Debian 13, follow the [rootless Podman setup](../../internal/acceptance/README.md#debian-13-acceptance-kit) for the runtime packages and user account. You do not need to build or run the acceptance kit for this example. On other Linux systems, see the [supported Podman and Compose versions](../../docs/compose-secrets.md). Use an interactive terminal and keep port 8080 free.

If you skipped the import, use the [bundled encrypted document](secret-api-staging.fort.json) and its [private key](secret-api-staging.private). Anyone can use that key and the demo token.

On a separate deployment host, put only `compose.yaml` and `secret-api-staging.fort.json` in a new directory and enter it. Leave the private key and `.env` on the editing machine. To deploy an imported file on the same machine, quit the editor and run these commands in the same shell:

```sh
demo_dir=$(mktemp -d) &&
  cp examples/secret-api/compose.yaml "$edit_dir/secret-api-staging.fort.json" "$demo_dir/" &&
  cd "$demo_dir"
```


Pull the pinned image and launch as the same non-root user. Fort does not pull or build images.

```sh
image=$(awk '$1 == "image:" {print $2}' compose.yaml) &&
  podman pull "$image" &&
  fort up
```

[Review and confirm](../../README.md#review-before-you-confirm) the pinned image, the 11 environment variables and the token mount. At the [unlock prompt](../../README.md#unlock-prompts), paste only the key line from the matching private key file on your workstation.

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

To change `LOG_LEVEL`, edit the encrypted document with Fort on your workstation. Choose [Save](../../README.md#editor-controls), replace the document in the deployment directory and run `fort up` again. Editing the dotenv file alone has no effect. If you change `HTTP_PORT`, also update the container port in `compose.yaml` to match.

Before deleting the temporary directory, follow the [project cleanup instructions](../../docs/compose-secrets.md#manual-cleanup). Podman stores containers and secrets outside the directory.

To try your own values, follow the [standalone walkthrough](https://github.com/SppamLite/fort-secret-api#test-a-release-with-fort) with a new key and document.
