# Product decisions

This page explains what Fort aims to do. See the [README](../README.md) for current features and instructions.

- Keep Fort focused on editing secrets, starting services, and inspecting their state and logs on the same machine. Fort does not run a service that supplies secrets to apps. It does not manage accounts or coordinate deployments.
- Support the same project workflow from the command line and the terminal menu. Keep image pulling and building separate from launch. Ask for a private key only when Fort needs to decrypt secrets.
- Keep the editor independent of Podman. Use the local Podman CLI for container operations. Revisit the Podman API if a feature needs frequent status updates or if CLI output becomes hard to support. Do not require a Podman socket for the editor.
- Prefer secrets mounted as files. If an app needs an environment variable, use the `podman-compose` extension. Do not put decrypted values in Compose variables if the provider exposes them in command arguments.
- Keep [native encryption](encryption.md) offline in the Fort executable. Use one `.fort.json` and one named key pair per environment. Recreate older environments manually rather than guessing the format or converting files in place.
- Keep private keys outside the project. Never use the displayed key name to find a file automatically. Mask unlock input by default, never save pasted keys, and authenticate the entire environment before changing containers. Keep decrypted values in memory only as long as needed. Go cannot guarantee their erasure.
- Distinguish rotating the document master key from replacing the key pair and from changing application credentials. Older copies still unlock with their original private keys. [Back up private keys](../README.md#key-backup-and-recovery) separately from deployed files.
- Make the terminal interface work with a keyboard. Pair colors with text or symbols. Keep the selected item clear when the terminal is small or changes size.
- Target Linux `amd64` home servers that run Podman without root. Cockpit is optional. Test on target systems before claiming support.
