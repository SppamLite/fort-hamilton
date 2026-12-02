# Try Fort with a demo secrets file

**Demo only.** The private key is intentionally public. Anyone can decrypt `sops.json`. Never use this key or recipient for real secrets, and never add real values to this example.

| File | What it shows |
| --- | --- |
| [`.env.example`](.env.example) | A plaintext reference for the three demo variables, including an empty string. Fort does not import this file. |
| [`sops.json`](sops.json) | The same variables as standard SOPS JSON. Variable names stay readable; the values are encrypted, except that SOPS represents an empty string as `""`. |
| [`demo.agekey`](demo.agekey) | The demo private key, which unlocks `sops.json`. |
| [`demo-recipient.txt`](demo-recipient.txt) | The corresponding public recipient, which can encrypt but cannot decrypt. |

## Open and edit a copy

With `fort` on your `PATH`, start from the repository root:

```sh
demo_dir=$(mktemp -d) &&
  cp -R examples/secrets/. "$demo_dir/" &&
  cd "$demo_dir" &&
  fort
```

1. Select **Edit secrets**, then press `Ctrl+O` to open a recovery file.
2. Enter `demo.agekey` and press `Enter` to unlock.
3. Press `Ctrl+R` to reveal the selected value, or `Enter` to edit a row. Press `Ctrl+S` to save to the copied `sops.json`. The plaintext reference is not updated when you edit.

## Compare with the official SOPS CLI

In the demo directory, run this before editing to see the same values as in `.env.example`:

```sh
SOPS_AGE_KEY_FILE="$PWD/demo.agekey" sops decrypt sops.json
```

Try creating another empty encrypted file for the same demo recipient instead:

```sh
mkdir another-demo
fort init --file another-demo/another.sops.json --recipient "$(cat demo-recipient.txt)"
cd another-demo
fort
```

Unlock it with the same demo key (`../demo.agekey`). The new file goes in its own directory so Fort doesn't have to choose between two SOPS files.
