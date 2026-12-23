# Fort secrets demo

Open the bundled encrypted document or import [`.env.staging`](.env.staging) into a new one. The dotenv file contains dummy values for HTTP, authentication, PostgreSQL, Redis, and email in a NestJS backend. You do not need NestJS, Podman, or a Compose file.

Anyone can decrypt the example with the public demo key [`demo-staging.private`](demo-staging.private). Never use this key or the demo values in a real deployment. Keep real private keys outside the project and out of version control.

Use an interactive Linux `amd64` terminal with [Fort](../../README.md#build-from-source) on your `PATH`. Start each example from the repository root.

## Open the bundled document

In [`demo-staging.fort.json`](demo-staging.fort.json), you can see the variable names, but Fort [encrypts the values](../../docs/encryption.md#exact-json-profile). Open [`demo-staging.private`](demo-staging.private) on your workstation. Copy only the encrypted document into a temporary project so that edits leave the checkout unchanged:

```sh
demo_dir=$(mktemp -d) &&
  cp examples/secrets-demo/demo-staging.fort.json "$demo_dir/" &&
  cd "$demo_dir" &&
  fort
```

1. Choose `Edit secrets`.
2. At the [masked prompt](../../README.md#unlock-prompts), paste only the key line from `demo-staging.private`. Press the unlock shortcut shown on screen.
3. Use `↑` or `↓` to select a row. Values start hidden. Choose `Reveal` to show the value or press `Enter` to edit the row.
4. Press `Esc` to go back and `q` to quit.

## Import the dotenv file yourself

Copy only `.env.staging` into a fresh directory. If Fort finds an encrypted document, it offers `Edit secrets` instead of import.

```sh
import_dir=$(mktemp -d) &&
  cp examples/secrets-demo/.env.staging "$import_dir/" &&
  cd "$import_dir" &&
  fort
```

Choose `Import .env.staging` and follow the [import steps](../../README.md#import-an-existing-dotenv-file) with an unused key name such as `demo-staging-import`.

Fort saves the imported values in `<name>.fort.json` and opens it in the editor. The plaintext `.env.staging` stays unchanged.
