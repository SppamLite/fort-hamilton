# Open work

## Show status and logs

Add `fort logs` as the next step after `fort up`. List only the containers for the project name that Fort generates. Show each container's state, including containers that exit during startup. Let the user pick a container, read its recent logs, and follow new lines.

Use the same container list for `fort status`. Run both commands through local Podman without opening the SOPS file or asking for a private key. Test that an exited container stays in the list and that unrelated containers stay out of it.

## Launch and view logs from the terminal menu

Add Up and Logs to the `fort` menu. Reuse the existing launch plan and unlock prompt for Up. Use the same container list and log reader as `fort logs`.

## Stop services

Add `fort stop` for the same project without asking for a private key. Use the same directory lock as `fort up` so the two commands cannot run at the same time. Leave containers, networks, volumes, and secrets in place.

## Prepare releases

Test the Linux `amd64` release on Debian and Alpine. Test launch with the built binary and deployment files. Record the provider versions in the release notes.

Before a public release, review the license and dependency notices. Add a `govulncheck` job to CI and set an exact tool version.

## Later ideas

Consider dotenv import and export, recipient rotation, profiles, commands that run without an interactive terminal, and encrypted backups.
