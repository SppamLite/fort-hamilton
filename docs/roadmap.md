# First stable release

Fort creates, imports and edits encrypted environment files in the terminal. Editing works without Podman. `fort up` launches services with rootless Podman. Podman manages the containers after launch.

The release target is a fresh install on Debian 13 (`trixie`) `amd64` through Cloudsmith APT. Earlier Fort builds need no upgrade path. Keep the portable Linux `amd64` archive for workstations such as Fedora.

## Review follow-up

- [ ] Warn before `fort up` starts a service with a project-scoped named volume. Fort derives the project name from the Compose file path. Switching to Fort or moving the file can start a database on a new, empty volume. Explain how to reuse the original volume with an explicit `name` in the [Compose guide](compose-secrets.md).
- [ ] Test an existing database with dummy data on rootless Podman. Try the first `fort up` and a move of `compose.yaml` with and without an explicit volume `name`. Make sure that the original data stays intact and that the explicit name keeps it visible.
- [ ] Reproduce `Ctrl+C` with a typed change that the user has not applied with `Done`. If Fort drops the edit, prompt before discarding it and add a regression test.
- [ ] Test access through a `0711` parent directory as a non-root user. Allow traversal without read permission on the parent. Keep the existing checks on symbolic links and the destination directory.
- [ ] Explain where `.env` imports differ from Node 22 `util.parseEnv`. Decide whether to warn about unquoted `#` and double backslashes in double quotes without displaying values.
- [ ] Decide whether to disable core dumps and whether to offer cleanup of stale encrypted `.fort-tmp-*` files. Keep active saves and private key files out of cleanup.

## Simplify Fort before tagging

- [ ] Remove container status and Logs from the [TUI](../internal/tui/model.go), [help](../cmd/fort/main.go), tests and guides. Keep the launch result and the container identity checks that protect deployments.
- [ ] Remove public key browsing and key label renaming. Keep key creation, recovery, replacement, rotation and protection against conflicting edits.
- [ ] Use only `<name>.fort.json` in discovery, help, errors and tests. Reject a bare `.fort.json` with a clear explanation.
- [ ] Move `rewriteCompose` in [compose_secrets.go](../internal/project/compose_secrets.go) to a test file. Remove the unused masking argument from [`beginInput`](../internal/tui/editor.go). Keep value fields masked.

## End-to-end test plan

Use [CI](releases.md#what-ci-checks) for routine changes. Run one automated test of the installed package on a disposable Debian 13 machine for each new release package. Reuse the result if the package and test inputs stay the same. Documentation changes alone do not require a live deployment.

- [ ] Keep direct Go tests for model state and rendering. Use [teatest/v2](https://pkg.go.dev/github.com/charmbracelet/x/exp/teatest/v2) for selected interactions that need the Bubble Tea event loop. Remove duplicate preflight runs from CI.
- [ ] Keep real terminal tests for split pastes, disconnects during saves and credential exposure. Keep focused deployment tests for isolation, cancellation, partial failure and retry. Use dummy data and keep keystrokes and transcripts out of failure reports.
- [ ] Cover interruptions after saving a new key but before installing the document, and after replacing a document but before syncing its directory. Make sure that the correct key opens the saved document and that a retry does not overwrite a key.
- [ ] Replace the separate Debian kit and two-machine SSH workflows with the [installed-package test](#from-a-fresh-install-to-a-running-api). Remove the obsolete guest setup, tasks and CI steps. Update the [test guide](../internal/acceptance/README.md) and [release guide](releases.md#live-release-acceptance) to match.

### From a fresh install to a running API

Use `/usr/bin/fort` from the exact tagged `.deb` and dummy data from [Secret API](../examples/secret-api/). Keep the API on loopback. Never run this test on the production server.

1. Import the sample `.env`, edit a value, save and reopen the encrypted document. Make sure that the private key stays outside the project.
2. Run `fort up` with rootless Podman. Make sure that the API accepts the dummy token and receives the edited value.
3. Replace the token and redeploy. Make sure that the API rejects the old token and accepts the new one.
4. Reboot the disposable Debian machine. Record which containers restart under Podman and compare the result with their restart policies. [Remove the test resources](compose-secrets.md#manual-cleanup).

## Packaging and distribution

- [ ] Publish the `.deb` and portable archive on GitHub Releases. Drop RPM builds, RPM-specific tests and related instructions for now. Keep GoReleaser and simplify [package verification](../dev/packages/) without losing checks for executable identity, versions, checksums, package conflicts or licenses.
- [ ] Keep Go for application code and tests. Trim [Babashka tasks](../bb.edn) and their tests as the release workflow shrinks. Keep the existing website and design tooling. Do not add distribution infrastructure.
- [ ] Drop special reuse of `fort-hamilton-testing.sources` from the [installer](install.sh), [guide](debian-install.md) and [tests](../dev/test/test-apt-installer.sh). Preserve duplicate-source and origin checks.

## Before production use

- [ ] Obtain an independent human review of the [format and implementation](encryption.md#reviewer-brief) before shipping stable. Add the revision, reviewer, findings and resolutions to the [review record](encryption.md#review-record). The two AI reviews and the developer’s hands-on trial did not cover this requirement.
- [ ] Review the [security limits](../README.md#security), including key exposure in the terminal and server memory, Podman plaintext storage, swap, crash dumps and backups.

## Release test on real Debian stable

- [ ] Require passing CI on the approved commit. [Build once](releases.md#prepare-and-publish), review the packages and [licenses](releases.md#licenses-and-source), and run the [installed-package test](#from-a-fresh-install-to-a-running-api) before publication.

- [ ] [Compare the GitHub downloads](releases.md#verify-the-downloads). Get separate approval to [promote the same `.deb` to Cloudsmith](releases.md#promote-a-debian-package-to-cloudsmith).
- [ ] Use a short manual checklist for public delivery. On a clean Debian 13 install, make sure that the [published installer and APT source](releases.md#publish-the-installation-homepage) match the reviewed files and that Cloudsmith is the sole origin of the approved candidate. Compare the package version, package hash and `/usr/bin/fort` hash with the approved build. Do not repeat the API deployment for an identical package.
- [ ] Move [past deployment results](releases.md#deployment-test-record) to the release notes. Record the commit, tag, OS, APT origin, hashes, runtime versions, image digest and results without credentials or transcripts. Announce stable only after public delivery passes. On a mismatch, follow [publication failure recovery](releases.md#if-publishing-fails).

## Later ideas

- Use one optional [VHS](https://github.com/charmbracelet/vhs) tape with dummy data for the README and visual review. Keep VHS out of required development and CI dependencies.
- Revisit wider mouse support, export, profiles, unattended operation and managed backups only when a concrete workflow needs them.
