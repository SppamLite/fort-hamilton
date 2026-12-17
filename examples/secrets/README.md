# Create and edit a demo environment

[`.env.example`](.env.example) contains dummy values. Fort skips templates; copy it as `.env` in a fresh directory to try importing. This example needs `fort` on your `PATH`, but no Compose file or containers.

From the repository root, create a fresh directory outside the checkout:

```sh
demo_dir=$(mktemp -d) &&
  cp examples/secrets/.env.example "$demo_dir/.env" &&
  cd "$demo_dir" &&
  fort
```

1. Select **Import .env** and choose a key name such as `fort-editor-demo`. Press `Enter` to accept the suggested private key destination outside the project, or enter a new path. Note the path for unlocking.
2. Review the source, variable count, and destinations, then press `y`. Fort saves the key and opens the populated `fort-editor-demo.fort.json` in the editor. No extra save is needed.
3. Press `Esc` to return home and `q` to quit. Reopen with `fort` and choose **Edit secrets**. Paste the private key or enter `@` followed by its path, then use the displayed unlock shortcut. `Ctrl+R` reveals the selected value; `Enter` edits it.

Fort encrypts every value, including the empty string. Variable names and the key name remain visible in the encrypted document. Importing or editing never updates `.env`. Keep the private key separate: you need it to reopen the document, and deleting the temporary demo directory won't remove the key.
