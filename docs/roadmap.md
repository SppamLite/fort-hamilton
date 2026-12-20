# Fort roadmap

The [README](../README.md) explains what you can do with Fort today. The decisions below guide development. The remaining sections describe open work, not features you can rely on.

## Product decisions

Fort is a local tool for editing secrets, starting services and reading container status and logs. It does not run a service that supplies secrets, manage accounts or coordinate deployments across machines.

The main target is a Linux `amd64` home server that runs Podman without root. Cockpit is optional. Development uses Fedora Workstation 45 with Go and `golangci-lint` managed by mise. Debian stable is the production server OS and the first target for [APT packages](apt-distribution.md). Test on each target before claiming support.

Use these rules when you change Fort:

- Keep the editor independent of Podman. Use the local Podman command line for containers. Reconsider the Podman API if a feature needs frequent status updates or if the command output becomes hard to support.
- Use the same project files for the terminal menu and the command line. Keep image pulls and builds separate from launch. Ask for a private key only when Fort needs to decrypt secrets.
- Prefer [mounted secrets](compose-secrets.md). If an application needs an environment variable, use the `podman-compose` extension. Do not use Compose substitution that exposes values in command arguments.
- Keep [encryption](encryption.md) offline in the Fort executable. Use one encrypted document and one named key pair per environment. Keep private keys and [backups](../README.md#key-backup-and-recovery) separate from deployments.
- Mask unlock input. Never infer a key path from a name or save a pasted key. Authenticate the whole environment before changing containers. Keep decrypted values in memory only as long as needed. Go cannot guarantee their erasure.
- Distinguish [master key rotation](../README.md#inspect-rename-or-rotate-keys) from key pair replacement and application credential changes. Old copies still unlock with their original keys.
- Keep every action accessible from the keyboard. Pair colors with text or symbols. Keep the selection visible when the terminal is small or changes size.

## Review native encryption before production

1. Obtain an independent security review of the [version 1 format](encryption.md) and its implementation.
2. Rehearse [backup and recovery](../README.md#key-backup-and-recovery), including an interrupted key replacement.
3. Use `Create secrets` on a development machine. Transfer only the encrypted document to a server with an existing Compose project.
4. Test masked unlock over SSH and in Cockpit. Make sure that the application receives the expected values and the server retains no pasted private key.

## Stop services

Add `fort stop` for the current project. Do not ask for a private key. Use the same directory lock as `fort up` so that the two commands cannot run together. Leave containers, networks, volumes and secrets in place.

## Prepare releases

Test the Linux `amd64` release on Debian and Alpine. Test launch with the built executable and deployment files. Record the provider versions in the release notes.

Before each release, compare the [packaged licenses and notices](releases.md#licenses-and-source) with the dependency changes. Add a `govulncheck` job to CI with an exact tool version.

## Package distribution

The [first stable Cloudsmith release](apt-distribution.md#first-stable-release), `v0.7.0`, passed a clean Debian 13 `amd64` installation and an upgrade from `0.4.0~rc.4`. These tasks remain:

- [Publish the updated homepage](releases.md#publish-the-installation-homepage). Test the public installer in a fresh Debian 13 terminal.
- Find out how often Cloudsmith refreshes its metadata. Decide how to detect stale indexes without `Valid-Until`.
- Follow the [repository automation plan](repository-automation.md) to retire the inactive self-hosted APT fallback before moving release scripts to Go. First confirm that Cloudsmith retains the required features after the trial.
- Evaluate Fedora 45 `x86_64`. After Cloudsmith signs the RPM, test the installed executable.

## Mouse support in the TUI

Use Bubble Tea mouse events for buttons, menu items and secret rows. Start with `Show/Hide`, `Unlock` and `Cancel` at the unlock prompt. Add wheel scrolling to lists and logs. Reveal values only after an explicit click or keypress. Keep existing confirmations.

Test clicks and scrolling after a resize. Make sure that users can still select terminal text and paste a key in Cockpit and native terminals over SSH. Keep a keyboard-only mode for users who prefer native selection or whose terminals do not forward mouse events.

## Later ideas

Fort already [imports dotenv files](../README.md#import-an-existing-dotenv-file). Possible additions include dotenv export, profiles, commands that work without an interactive terminal and encrypted backups.
