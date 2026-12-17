# Fort secrets demo

See what a Fort project looks like before and after importing a dotenv file. This example uses dummy settings for a NestJS backend, but you don’t need NestJS, Podman, or a Compose file to try it. Use a build of `fort` that supports dotenv import (see [Build from source](../../README.md#build-from-source)).

| File | What it shows |
| --- | --- |
| [`.env.staging`](.env.staging) | Plaintext import source with dummy settings for HTTP, authentication, PostgreSQL, Redis, and email. |
| [`demo-staging.fort.json`](demo-staging.fort.json) | A ready-to-open encrypted Fort document. Variable names are visible in the JSON; values are encrypted. |
| [`demo-staging.private`](demo-staging.private) | The deliberately public demo key that unlocks the example document. |

**Demo only:** Anyone with these files can decrypt the example. The key is bundled for convenience, not as a pattern to follow. For real projects, keep private keys outside the project directory and out of version control. Never use this key or the dummy values in a real deployment.

## Open the bundled document

From the repository root, make a temporary project. Fort requires a key opened via `@path` to be outside the project directory and readable only by its owner. This copies the key next to the temporary project and leaves the checkout untouched:

```sh
demo_dir=$(mktemp -d) &&
  mkdir "$demo_dir/project" &&
  cp examples/secrets-demo/demo-staging.fort.json "$demo_dir/project/" &&
  install -m 600 examples/secrets-demo/demo-staging.private "$demo_dir/demo-staging.private" &&
  cd "$demo_dir/project" &&
  fort
```

1. Choose **Edit secrets**.
2. At the masked prompt, type `@../demo-staging.private` and press `Ctrl+G` to unlock.
3. Values start hidden. Use `↑` / `↓` to select a row, `Ctrl+R` to reveal its demo value, or `Enter` to edit it. Press `Esc` to go back and `q` to quit.

## Import the dotenv file yourself

Start again from the repository root. Use a fresh directory with only the dotenv file: when a Fort document already exists, the home screen offers **Edit secrets** instead of import.

```sh
import_dir=$(mktemp -d) &&
  cp examples/secrets-demo/.env.staging "$import_dir/" &&
  cd "$import_dir" &&
  fort
```

Choose **Import .env.staging**, pick an unused key name such as `demo-staging-import`, and accept the suggested key location or choose a new one outside the project. Review the source, variable count, and output paths, then press `y`. Fort creates `<name>.fort.json` and opens it in the editor with the imported values already saved. It leaves `.env.staging` unchanged.
