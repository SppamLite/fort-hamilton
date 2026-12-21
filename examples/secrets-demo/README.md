# Fort secrets demo

Open the bundled encrypted document or import [`.env.staging`](.env.staging) into a new one. The dotenv file contains dummy values for HTTP, authentication, PostgreSQL, Redis, and email in a NestJS backend. You do not need NestJS, Podman, or a Compose file.

Never use the demo key or dummy values in a real deployment. The repository includes the private key [`demo-staging.private`](demo-staging.private), so anyone can decrypt the example. Keep real private keys outside the project and out of version control.

Use an interactive Linux terminal. Put [a build of `fort` that supports dotenv import](../../README.md#build-from-source) on your `PATH`. Start each example from the repository root because each command block changes directories.

## Open the bundled document

In [`demo-staging.fort.json`](demo-staging.fort.json), you can see the variable names, but Fort [encrypts the values](../../docs/encryption.md#exact-json-profile). For `@path`, Fort requires a regular key file outside the project with permissions `0600` or `0400`. These commands put the key one directory above a temporary project and leave the checkout unchanged:

```sh
demo_dir=$(mktemp -d) &&
  mkdir "$demo_dir/project" &&
  cp examples/secrets-demo/demo-staging.fort.json "$demo_dir/project/" &&
  install -m 600 examples/secrets-demo/demo-staging.private "$demo_dir/demo-staging.private" &&
  cd "$demo_dir/project" &&
  fort
```

1. Choose `Edit secrets`.
2. At the [masked prompt](../../README.md#unlock-prompts), type `@../demo-staging.private`. Press `Ctrl+]` to unlock.
3. Use `↑` or `↓` to select a row. Values start hidden. Choose `Reveal` to show the value or press `Enter` to edit the row.
4. Press `Esc` to go back and `q` to quit.

## Import the dotenv file yourself

If you opened the bundled document, return to the repository root first. Copy only `.env.staging` into a fresh directory. If Fort finds an encrypted document, it offers `Edit secrets` instead of [import](../../README.md#import-an-existing-dotenv-file).

```sh
import_dir=$(mktemp -d) &&
  cp examples/secrets-demo/.env.staging "$import_dir/" &&
  cd "$import_dir" &&
  fort
```

1. Choose `Import .env.staging`.
2. Enter an unused key name such as `demo-staging-import`.
3. Accept the suggested private key path or choose a new file outside the project.
4. Review the source, variable count, and both output paths. Press `y` to confirm.

Fort saves the imported values in `<name>.fort.json` and opens it in the editor. The plaintext `.env.staging` stays unchanged.
