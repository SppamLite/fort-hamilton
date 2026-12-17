# Open work

## Platform priorities

Development uses Fedora Workstation 45 with Go, `golangci-lint`, and Cosign managed by mise. Debian stable remains the production server OS and the first target for [APT distribution](apt-distribution.md).

## Review native encryption before production

Get an independent security review of the [version 1 format](encryption.md) and implementation. Rehearse [backup and recovery](../README.md#key-backup-and-recovery), including an interrupted key replacement. Test **Create secrets** in the TUI on a development machine, transfer only the encrypted document to a server with the existing Compose setup, and check masked unlock over SSH and Cockpit. Verify that the application receives the expected values and the server retains no pasted private key.

## Stop services

Add `fort stop` for the same project without asking for a private key. Use the same directory lock as `fort up` so the two commands cannot run at the same time. Leave containers, networks, volumes, and secrets in place.

## Prepare releases

Test the Linux `amd64` release on Debian and Alpine. Test launch with the built binary and deployment files. Record the provider versions in the release notes.

Before each release, review the [packaged licenses and notices](releases.md#licenses-and-source) against the dependency changes. Add a `govulncheck` job to CI and set an exact tool version.

## Package distribution

The [first Cloudsmith publication](apt-distribution.md#first-testing-publication) passed a clean Debian 13 `amd64` installation test for `v0.4.0-rc.3`. The public channel is for testing, not stable releases.

- Publish the Pages bootstrap and test its live HTTPS URL on clean Debian 13 `amd64`. Pages serves only the homepage and bootstrap; Cloudsmith serves and signs the APT repository.
- Test an upgrade from `0.4.0~rc.3` when the next approved package is available. Check the APT candidate and installed executable before and after the upgrade. For the native-encryption release, review the separate secrets migration before promotion.
- Confirm Cloudsmith’s metadata refresh schedule and decide how to detect stale indexes without `Valid-Until`. Verify that the open-source plan retains the required features after the trial before archiving the self-hosted signing rehearsals.
- Evaluate Fedora 45 `x86_64` and verify the installed executable after Cloudsmith signs the RPM.

## Mouse support in the TUI

Use Bubble Tea mouse events for clickable buttons, menu items, and secret rows, plus wheel scrolling for lists and logs. Start with the unlock prompt’s **Show/Hide**, **Unlock**, and **Cancel** buttons. Keep keyboard shortcuts available for every action, reveal values only on an explicit click or keypress, and preserve existing confirmations.

Test clicks and scroll behavior after resizing, and verify that mouse capture doesn’t get in the way of terminal text selection or pasting a key in Cockpit and native terminals over SSH. Keep a keyboard-only mode for terminals that don’t forward mouse events or users who prefer native selection.

## Later ideas

Consider dotenv import and export, profiles, commands that run without an interactive terminal, and encrypted backups.
