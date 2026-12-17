# Create and edit a demo environment

[`.env.example`](.env.example) is a plaintext reference, not an import file. Use only its dummy values. This example needs `fort` on your `PATH`, but no Compose file or containers.

From the repository root, create a fresh directory outside the checkout:

```sh
demo_dir=$(mktemp -d) &&
  cp examples/secrets/.env.example "$demo_dir/" &&
  cd "$demo_dir" &&
  fort
```

1. Select **Create secrets** and choose a key name such as `fort-editor-demo`. Press `Enter` to accept the suggested private key destination outside the project, or enter a new path. Note the path for unlocking.
2. Review the destinations, then press `y`. Fort saves `fort-editor-demo.private` at the suggested location and opens the new `fort-editor-demo.fort.json` in the editor.
3. Press `Ctrl+N` for each row in `.env.example`. Enter the variable name, press `Tab`, enter the value and press `Enter` to apply. For the empty entry, leave the value blank.
4. Press `Ctrl+S` to save. Press `Esc` to return home and `q` to quit. Reopen with `fort` and choose **Edit secrets**. Paste the private key or enter `@` followed by its path, then use the displayed unlock shortcut. `Ctrl+R` reveals the selected value; `Enter` edits it.

Fort encrypts every value, including the empty string. Variable names and the key name remain visible in the encrypted document. Editing the document never updates `.env.example`. Keep the private key separate: you need it to reopen the document, and deleting the temporary demo directory won't remove the key.
