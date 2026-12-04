# Product decisions

This page explains what Fort aims to do. See the [README](../README.md) for current features and instructions.

- Keep Fort focused on editing secrets and starting services on the same machine. Fort does not run a service that supplies secrets to apps. It does not manage accounts or coordinate deployments.
- Keep the editor independent of Podman. Consider using the Podman API only when a feature benefits from Go types. Do not make the editor depend on a Podman socket.
- Prefer secrets mounted as files. If an app needs an environment variable, use the `podman-compose` extension. Do not put decrypted values in Compose variables if the provider exposes them in command arguments.
- Keep decrypted values in memory only as long as needed. Do not promise that Go erases them. If SOPS needs to change settings for the whole process, run it in a separate Fort process with a restricted environment.
- If Fort adds recipient rotation, explain what happens to old files. A removed recipient can still decrypt an older copy of the file.
- Make the terminal interface work with a keyboard. Pair colors with text or symbols. Keep the selected item clear when the terminal is small or changes size.
- Target Linux `amd64` home servers that run Podman without root. Cockpit is optional. Test on target systems before claiming support.
