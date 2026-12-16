# Open work

## Platform priorities

Development uses Fedora Workstation 45 with Go, `golangci-lint`, and Cosign managed by mise. Debian stable remains the production server OS and the first target for [APT distribution](apt-distribution.md).

## Stop services

Add `fort stop` for the same project without asking for a private key. Use the same directory lock as `fort up` so the two commands cannot run at the same time. Leave containers, networks, volumes, and secrets in place.

## Prepare releases

Test the Linux `amd64` release on Debian and Alpine. Test launch with the built binary and deployment files. Record the provider versions in the release notes.

Before each release, review the [packaged licenses and source](releases.md#licenses-and-source) against the dependency changes. Add a `govulncheck` job to CI and set an exact tool version.

## Package distribution

The [first Cloudsmith publication](apt-distribution.md#first-testing-publication) passed a clean Debian 13 `amd64` installation test for `v0.4.0-rc.3`. The public channel is for testing, not stable releases.

- Test an upgrade from `0.4.0~rc.3` when the next approved package is available. Check the APT candidate and installed executable before and after the upgrade.
- Confirm Cloudsmith’s metadata refresh schedule and decide how to detect stale indexes without `Valid-Until`. Verify that the open-source plan retains the required features after the trial.
- Evaluate Fedora 45 `x86_64` and verify the installed executable after Cloudsmith signs the RPM. Keep GitHub Pages homepage-only and the local signing rehearsals as a fallback.

## Later ideas

Consider dotenv import and export, recipient rotation, profiles, commands that run without an interactive terminal, and encrypted backups.
