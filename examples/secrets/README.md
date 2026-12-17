# Create and edit a demo environment

[`.env.example`](.env.example) is a plaintext reference, not an import file. Use only its dummy values. This example needs `fort` on your `PATH`, but no Compose file or containers.

From the repository root, create a fresh directory outside the checkout:

```sh
demo_dir=$(mktemp -d) &&
  cp examples/secrets/.env.example "$demo_dir/" &&
  cd "$demo_dir" &&
  fort init
```

1. Choose a key name such as `fort-editor-demo`. Press `Enter` to accept the suggested private key destination outside the project, or enter a new path. Note the path for unlocking.
2. Review the name and destination, then press `y`. Fort saves the private key and creates an empty `.fort.json` in the demo directory.
3. Run `fort` there and select **Edit secrets**. At the prompt for your key name, paste the private key file contents (comments are fine) or enter `@` followed by the saved path. Input is masked. Press the indicated unlock key: `Enter` for a bracketed paste or `Ctrl+G` for typed input.
4. Press `Ctrl+N` for each row in `.env.example`. Enter the variable name, press `Tab`, enter the value and press `Enter` to apply. For the empty entry, leave the value blank.
5. Press `Ctrl+S` to save. Press `Esc` to return home and `q` to quit. Reopen with `fort` to check the saved rows. `Ctrl+R` reveals the selected value; `Enter` edits it.

Fort encrypts every value, including the empty string. Variable names and the key name remain visible in `.fort.json`. Editing the document never updates `.env.example`. Keep the private key separate: you need it to reopen the document, and deleting the temporary demo directory won't remove the key.
