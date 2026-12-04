# Open work

## Show status and stop services

Add Status and Stop for the project name that Fort generates. If the provider allows it, run both commands without asking for a key. Do not force container removal or delete volumes by default. If the terminal interface gains launch support, reuse the existing launch plan and unlock prompt.

## Prepare releases

Test the Linux `amd64` release on Debian and Alpine. Test launch with the built binary and deployment files. Record the provider versions in the release notes.

Before a public release, review the license and dependency notices. Add a `govulncheck` job to CI and set an exact tool version.

## Later ideas

Consider dotenv import and export, recipient rotation, profiles, commands that run without an interactive terminal, and encrypted backups.
