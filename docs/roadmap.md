# What’s next for Fort

`v0.8.0` is the planned baseline for fresh installations on Debian 13 `amd64` with rootless Podman, SSH and Cockpit. The [deployment rehearsals](releases.md#deployment-test-record) passed on candidate or development builds, not a final `v0.8.0` package. Earlier releases do not need a migration test for this milestone.

## Before production use

- [ ] Obtain an independent review of the [version 1 format](encryption.md) and its implementation. Record the revision, reviewer, findings and resolution of each blocker. Give the reviewer the [brief](encryption.md#reviewer-brief). An [AI review](encryption.md#review-record) found no blockers, but does not replace this review.
- [ ] Decide whether the [security limits](../README.md#security) fit the deployment. The server handles the key in memory and Podman can retain plaintext. Review clipboard history, terminal recording, swap, crash dumps, disk encryption and backups on both machines.
- [ ] With dummy credentials, [restore an encrypted offline key backup](../README.md#key-backup-and-recovery) on a trusted machine without the original workstation. Interrupt setup and [key replacement](encryption.md#editing-durability-and-rotation) separately and practice recovery after each interruption.
- [ ] Rehearse a leaked private key. Replace the key pair, revoke and reissue the application credentials at their source, then redeploy. Make sure the old credentials no longer work.

## Release `v0.8.0`

- [ ] Review the approved commit’s [CI results](releases.md#what-ci-checks) and [packaged licenses](releases.md#licenses-and-source). Build the final tag once. Run [live acceptance](releases.md#live-release-acceptance) with those exact files, including the two-file deployment over SSH and in Cockpit.
- [ ] [Publish the tested files](releases.md#prepare-and-publish) and compare the downloads. Get separate approval before [promoting the Debian package](releases.md#promote-a-debian-package-to-cloudsmith).
- [ ] Update the [homepage](releases.md#publish-the-installation-homepage) and README for the published version. On separate clean guests, [test both installation methods](releases.md#test-the-cloudsmith-package). Repeat the [Secret API deployment](../internal/acceptance/README.md#two-file-api-deployment) with the public installer. Record the results with the release.

## Later ideas

These are not release requirements. Keep local `.env` development independent of Podman. Leave container policy to Compose and the runtime.

- Reproduce split bracketed-paste markers over a slow SSH link. Fix them in Ultraviolet or Fort's input reader without delaying a lone Esc.
- Consider `fort stop` without an unlock. Use the launch lock and preserve containers, networks, volumes and secrets.
- Extend mouse controls beyond the editor. Preserve keyboard access, explicit confirmation, selection and paste in Cockpit and SSH terminals.
- Review [signed index dates](releases.md#monitor-the-signed-index) before changing the seven-day alert or setting a client age limit. Evaluate signed RPM installation on Fedora separately.
- Evaluate dotenv export, profiles, noninteractive commands and encrypted backups when a concrete workflow needs them.
