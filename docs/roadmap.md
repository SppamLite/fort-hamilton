# Open work

## Platform priorities

Development uses Fedora Workstation 45 with Go, `golangci-lint`, and Cosign managed by mise. Debian stable remains the production server OS and the first target for [APT distribution](apt-distribution.md).

## Stop services

Add `fort stop` for the same project without asking for a private key. Use the same directory lock as `fort up` so the two commands cannot run at the same time. Leave containers, networks, volumes, and secrets in place.

## Prepare releases

Test the Linux `amd64` release on Debian and Alpine. Test launch with the built binary and deployment files. Record the provider versions in the release notes.

Before a public release, review the license and dependency notices. Add a `govulncheck` job to CI and set an exact tool version.

## First APT testing channel

Complete the [publication checklist](apt-distribution.md#before-the-first-testing-publication) for Debian 13 `amd64`. Rehearse physical recovery from both backups before permanent key approval. Keep [unsigned preparation](releases.md#prepare-unsigned-testing-metadata), signing approval, and [complete-site deployment](apt-distribution.md#replacement-pages-workflow-design) separate. Review the [inactive Pages draft](apt-pages.yml) and environment protections before replacing the homepage-only workflow. Test the first installation over public HTTPS without SSH.

Consider a hardware-backed signing subkey at a later planned rotation. Test recovery and the authenticated client key update before switching.

## Later ideas

Consider dotenv import and export, recipient rotation, profiles, commands that run without an interactive terminal, and encrypted backups.
