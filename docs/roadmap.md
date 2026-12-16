# Open work

## Platform priorities

Development uses Fedora Workstation 45 with Go, `golangci-lint`, and Cosign managed by mise. Debian stable remains the production server OS and the first target for [APT distribution](apt-distribution.md).

## Stop services

Add `fort stop` for the same project without asking for a private key. Use the same directory lock as `fort up` so the two commands cannot run at the same time. Leave containers, networks, volumes, and secrets in place.

## Prepare releases

Test the Linux `amd64` release on Debian and Alpine. Test launch with the built binary and deployment files. Record the provider versions in the release notes.

Before each release, review the [packaged licenses and source](releases.md#licenses-and-source) against the dependency changes. Add a `govulncheck` job to CI and set an exact tool version.

## First APT testing channel

Complete the [Cloudsmith publication checklist](apt-distribution.md#before-the-first-testing-publication) with a new, explicitly approved release candidate. Test installation and upgrade on a clean Debian 13 `amd64` client over public HTTPS without SSH. Keep GitHub Pages homepage-only and the local signing rehearsals as a fallback.

After Debian, evaluate Fedora 45 `x86_64` and verify the installed executable after Cloudsmith signs the RPM. Automate local promotion only after the manual procedure works.

## Later ideas

Consider dotenv import and export, recipient rotation, profiles, commands that run without an interactive terminal, and encrypted backups.
