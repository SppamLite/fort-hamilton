# Product decisions

These are design choices, not a list of current features. See the [README](../README.md) for user instructions.

- Fort owns the local editing and launch workflow. It is not a runtime vault, account service, or deployment orchestrator. Keep secret editing independent of the runtime. Reconsider Podman API bindings only for a feature that benefits from typed calls. Do not make the editor depend on a socket.
- Prefer mounted secrets. Use the provider's environment extension when the application needs it. Do not use standard Compose interpolation for decrypted values if the provider exposes them in command arguments.
- Keep plaintext lifetime short. Do not promise that Go erases plaintext from memory. If a future SOPS API requires process-wide settings, isolate them in a private Fort subprocess with a restricted environment.
- Explain that removing a recipient cannot revoke access to old ciphertext if Fort adds recipient rotation.
- Keep the terminal interface keyboard-first. Pair color with words or symbols. Preserve focus and readability on small terminals and after resize.
- Target rootless Linux home servers. Cockpit is optional. Test on target systems before claiming portability.
