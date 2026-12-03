# Demo secrets file

Do not use this private key or recipient for real secrets, and do not add real values to this directory. The private key in this example is public, so anyone can decrypt `sops.json`.

| File | Description |
| --- | --- |
| [`.env.example`](.env.example) | Plaintext reference for the three demo variables with an empty string entry. Fort does not read or import this file. |
| [`sops.json`](sops.json) | The same three variables stored as standard SOPS JSON. Variable names stay readable, and non-empty values are encrypted. |
| [`demo.agekey`](demo.agekey) | The public demo private key that unlocks `sops.json`. |
| [`demo-recipient.txt`](demo-recipient.txt) | The matching public age recipient. It can encrypt new files, but it cannot decrypt them. |

## Open and edit a copy

Make sure that `fort` is on your `PATH`. Run these commands from the repository root to copy the demo into a temporary directory and open it:

```sh
demo_dir=$(mktemp -d) &&
  cp -R examples/secrets/. "$demo_dir/" &&
  cd "$demo_dir" &&
  fort
```

Follow these steps in the Fort TUI (terminal user interface):

1. Select `Edit secrets`, and press `Ctrl+O` to open a recovery file.
2. Type `demo.agekey` and press `Enter` to unlock `sops.json`.
3. Press `Ctrl+R` to show the selected value, or press `Enter` to edit a row.
4. Press `Ctrl+S` to save changes to the copied `sops.json`.

Editing `sops.json` does not update `.env.example`.

## Compare with the official SOPS CLI

Before you edit the copied `sops.json`, run this command in `$demo_dir` to see the same values listed in `.env.example`:

```sh
SOPS_AGE_KEY_FILE="$PWD/demo.agekey" sops decrypt sops.json
```

You can also create a second empty encrypted file for the same public demo recipient inside a new directory:

```sh
mkdir another-demo
fort init --file another-demo/another.sops.json --recipient "$(cat demo-recipient.txt)"
cd another-demo
fort
```

Unlock `another.sops.json` with `../demo.agekey`. Putting the new file in its own directory keeps one SOPS file per project directory so Fort discovers it automatically.
