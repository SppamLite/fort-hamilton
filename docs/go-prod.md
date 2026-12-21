# Fort production checklist for Debian 13

The baseline is Debian 13 `amd64`, rootless Podman 5.4.2 and `podman-compose` 1.3.0. Fort accepts Podman 5.4.2 or newer and `podman-compose` 1.3.0 or newer in the 1.x series. Use the same Fort executable for both runtime pairs. [Live release acceptance](#live-release-acceptance) is still pending.

## Verify editor input in deployment terminals

The [value editor](../internal/tui/editor.go) treats tabs and line breaks as data. Choose `Done` to apply a row, then `Save` to write the file. See [editor controls](../README.md#editor-controls) for the keyboard commands.

- [x] Test `first`, a carriage return and `second` through the terminal decoder. Reopen the dummy document before and after an explicit save. Compare bytes without printing them.
- [x] Test slow input, tabs, shortcut letters, CR, LF and CRLF with and without paste markers in [automated tests](../internal/tui/editor_panel_test.go). Make sure that the value stays masked and the editor does not apply or save the row.
- [ ] Repeat in the workstation terminal and over SSH or Cockpit if used. Test the buttons, keyboard controls and mouse wheel after a resize. Make sure that the browser does not intercept required keys.

Until the live tests pass, avoid unmarked multiline pastes. Use a terminal with tested bracketed paste or import a reviewed file.

## Before production use

- [ ] Obtain an [independent review](roadmap.md#review-native-encryption-before-production) of the encryption format and implementation. Record the revision, reviewer, findings and resolution of each release blocker.
- [ ] Test recovery on a trusted machine without the original workstation. Keep encrypted offline backups of private keys separate from the documents. Rehearse interrupted setup and [key replacement](encryption.md#editing-durability-and-rotation) with dummy data.
- [ ] Rehearse a leaked key. Replace the Fort key and revoke and reissue application credentials at their source. Replacing a Fort key alone does not revoke a token or password.
- [ ] Decide where plaintext is allowed. The server receives the private key in memory and unlocks the entire document. [Podman storage](compose-secrets.md#naming-and-replacement) can retain plaintext. If policy forbids either behavior, do not deploy with this workflow.
- [ ] Use a separate key and document per environment. Keep keys outside repositories and synchronized directories. Review clipboard history, terminal recording, swap, crash dumps, disk encryption and backups on both hosts.

## Live release acceptance

Use a disposable non-root account and dummy credentials only. Do not run failure tests on production. Record the source revision, executable digest, runtime versions, image IDs, outcomes and downtime. Do not record keys, values or terminal transcripts.

- [ ] Run the [Debian 13 acceptance kit](../examples/podman-secrets-smoke/README.md#debian-13-acceptance-kit) with the approved executable on Podman 5.4.2 and `podman-compose` 1.3.0. The offline self-test does not count as a live run.
- [ ] Run the [general launch test](../examples/podman-secrets-smoke/README.md#test-fort-launch-rotation-and-logs) with the same executable on Podman 6.2.1 and `podman-compose` 1.6.0. Use `--binary` rather than rebuilding Fort.
- [ ] Test application access after rotation. Use distinct dummy values per service and one unselected value. Make sure that only the intended services receive them and that no value appears in arguments or logs. Test which container users can read each mount.
- [ ] Cancel a launch midway. Inspect the running generations and recover at the same resolved Compose path with the approved images, configuration, document and application data. Measure downtime before [removing unused resources](compose-secrets.md#manual-cleanup).
- [ ] Decide whether restart requires an operator. Test logout and a cold reboot before anyone logs in. Do not put a private key in a service unit or command line.
- [ ] Install the [tagged Debian package](releases.md) in a clean guest. Test package upgrade and rollback. Keep a known-good package and recovery instructions offline.

## Remaining code changes

| Area | Acceptance criteria |
| --- | --- |
| [Launch and key changes](../internal/project/launch_linux.go) | Bind approval to resolved paths, document and Compose revisions, and image digests. Recheck them under the lock before writing. A same-key document update or Compose edit during the prompt must require fresh approval. |
| [Key export](../internal/identity/path_linux.go) | Warn when a destination is inside an enclosing Git worktree. Test a sibling directory from a nested project. |
| [Import](../internal/tui/import.go) | Recheck the source identity and contents at confirmation. After an edit, same-size replacement or deletion, require a fresh review before writing either the key or the document. Distinguish a failed Git query from an ignored file. |
| [Save durability](../internal/secrets/store_linux.go) | Keep the warning until a directory sync succeeds. Let Save retry the sync and wait for active writes during controlled shutdown. Test a full disk, failed sync and terminal disconnect. |
| [Launch limits](../internal/project/launch_linux.go) | Reject environment entries that exceed Linux process limits before staging. Test the single-entry and total size limits. Bound secret creation and Compose execution times. Test stalls before and after Compose starts. |

## Hardening and release work

- [ ] Preserve `U+FFFD` or refuse unsupported terminal input explicitly. Import, name-only edits and reopen preserve it, but the current Ultraviolet decoder drops it before Fort receives raw or bracketed input. Retest both modes in `TestValueTerminalPaste` after a decoder fix. Do not migrate affected values until they round-trip correctly.
- [ ] Enforce one encrypted document per directory under the creation lock. Test concurrent setup with different filenames. Let users reconcile conflicting edits without exporting plaintext.
- [ ] Show complete names, paths, images and secret destinations before approval, without values. Test similar 255-byte names and deep paths at `32×15` and `80×24`, including delete confirmation and direct `fort up`.
- [ ] Extend [package tests](../internal/dev/packages/check.go) to cover Debian metadata, the `fort-validator` conflict, executable ownership and permissions, and exactly one checksum per artifact.
- [ ] Test failed installer downloads and a different `fort` earlier on `PATH`. Require distribution tests for the same commit before deploying Pages. Monitor the signed APT index date.
- [ ] Add the Go race detector and a pinned `govulncheck` to CI. Keep live Debian runtime tests separate from the installer fixture.
