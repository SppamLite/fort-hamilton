# First stable release

Target fresh installs from Cloudsmith via APT on Debian 13 (`trixie`) `amd64`. Earlier Fort builds need no upgrade path.

1. Import a `.env` file or create `<name>.fort.json` manually.
2. Review or edit the encrypted file without needing Podman.
3. Run `fort up` to unlock the file and launch [Secret API](../examples/secret-api/) with rootless Podman.

## Release blockers

**Fort can silently save the wrong value.** At `22ad627`, a 350 ms pause after `ESC [` in the opening bracketed-paste marker changed `test-marker-123` to `200~test-marker-123` in a local pseudo-terminal. The extra bytes persisted after saving and reopening.

- [ ] Fix [paste handling](../internal/tui/terminal_input.go). Add a terminal regression test through save and reopen. Test split markers in the editor and masked unlock prompt over SSH too. Preserve the exact input or reject it visibly without applying a partial edit. Keep Esc responsive. Update the [review record](encryption.md#review-record) when resolved.
- [ ] Clear the three `bb lint` formatting failures in `internal/identity/private_linux.go`, `internal/identity/private_linux_test.go` and `internal/tui/unlock_prompt_test.go`. Require passing [CI checks](releases.md#what-ci-checks) on the approved commit.
- [ ] Align [live acceptance](releases.md#live-release-acceptance) and the [API test](../internal/acceptance/README.md#two-file-api-deployment) with the release test below. The upstream template and [reduced fixture](../internal/project/testdata/secret-api.yaml) select two inputs. Add an offline check that the bundled key unlocks all 12 example settings and that they match the dotenv and Compose files.

## Before production use

- [ ] Obtain an independent [format and implementation review](encryption.md#reviewer-brief) before shipping stable. Record the revision, reviewer, findings and resolutions. The earlier AI review leaves this open.
- [ ] Review the [security limits](../README.md#security), including key exposure in the terminal and server memory, Podman plaintext storage, swap, crash dumps and backups. With dummy credentials, interrupt setup and [restore a key backup](../README.md#key-backup-and-recovery) without the original workstation. Test interrupted key replacement separately.
- [ ] Rehearse a leaked key. Replace the key pair, revoke and reissue application credentials at their source, redeploy and verify that the old credentials fail.

## Proposed cuts before tagging

- [ ] Use [Secret API](../examples/secret-api/README.md) for both import and deployment in the [README](../README.md#installation). Link to APT and Debian runtime setup from the example. A source build and a [second demo](../examples/secrets-demo/) should be optional.
- [ ] Retire `v0.7.0` provider advice from the README and [homepage](index.html) at release. Replace the [old screenshot](fort-editor.png) and `s` shortcut with the current [Save controls](../README.md#editor-controls). Move [past rehearsals](releases.md#deployment-test-record) to release notes.
- [ ] Use only `<name>.fort.json` in discovery, help, errors and tests. Reject a bare `.fort.json` clearly. Drop special reuse of `fort-hamilton-testing.sources` from the [installer](install.sh), [guide](debian-install.md) and [tests](../dev/test/test-apt-installer.sh). Preserve duplicate-source and origin checks.
- [ ] Leave logs and status to Podman. Remove Logs, key label renaming and public key browsing from the [menu](../internal/tui/model.go) and update [help](../cmd/fort/main.go). Preserve key recovery, rotation and conflict protection. Separate the [Debian kit](../internal/acceptance/README.md#debian-13-acceptance-kit) checks for isolation, cancellation and retry from its Logs UI test. Treat Cockpit and a second runtime pair as optional coverage.

## Release test on real Debian stable

- [ ] **Before publication**, [build once](releases.md#prepare-and-publish), check packages and [licenses](releases.md#licenses-and-source), then rehearse the steps below using the exact tagged `.deb` on clean Debian VMs or machines. Run the Debian kit against `/usr/bin/fort` with an empty Podman store.
- [ ] **After GitHub publication**, [compare the downloads](releases.md#verify-the-downloads), obtain separate approval to [promote the same package to Cloudsmith](releases.md#promote-a-debian-package-to-cloudsmith) and [verify Pages](releases.md#publish-the-installation-homepage).
- [ ] **Verify public delivery** on separate clean Debian guests using the [two APT installation methods](releases.md#test-the-cloudsmith-package). Require Cloudsmith as the sole origin of the approved candidate. Compare the package version and hash, executable hash and `fort` path (`/usr/bin/fort`) with the approved build. Repeat the full run below with the public installer. Neither CI’s local APT fixture nor a direct `.deb` install proves this path.

### From a fresh install to a running API

Use disposable accounts, dummy data and [example files](../examples/secret-api/) from the release tag. Keep the API on loopback.

1. **Import.** Before installing Podman on the editing machine, copy only [`.env.staging`](../examples/secret-api/.env.staging) as `.env` into a fresh directory. [Import](../README.md#import-an-existing-dotenv-file) all 12 entries. Verify the original is unchanged, the named document contains encrypted values and the new private key is outside the project with mode `0600`.
2. **Create.** In another empty directory, [create a file manually](../README.md#create-an-encrypted-file) with a fresh key. Add a dummy value, save, quit and reopen. Verify the value and confirm that discarded edits leave the file unchanged.
3. **Launch.** On the Debian deployment host, [prepare rootless Podman](../internal/acceptance/README.md#debian-13-acceptance-kit). Transfer only the imported document and [compose.yaml](../examples/secret-api/compose.yaml). Pull the pinned image as the deployment user. Run `fort up` and review 11 environment targets and the token mount. Try the wrong key and cancel. Expect no new containers or secrets. Repeat with the correct key.
4. **Verify.** Require the [documented API responses](../examples/secret-api/README.md#check-the-running-api), including health 200, missing or wrong token 401 and authenticated 200 with all settings and the token path.
5. **Edit and redeploy.** On the editing machine, reopen the imported document with values masked, change `LOG_LEVEL` and the dummy token, save and reopen. Replace only the document at the same path and relaunch. Verify the changed setting, old token 401, new token 200 and exactly 12 project secrets. Keep keys and tokens out of command arguments, responses and logs. Follow [project cleanup](compose-secrets.md#manual-cleanup).

## Sign-off

- [ ] Record the commit, tag, OS, APT origin, hashes, runtime versions, image digest and results in the release notes. Omit credentials and transcripts. Announce stable only after the public run passes. Follow [publication failure recovery](releases.md#if-publishing-fails) on any mismatch.

## Later ideas

The [split-paste finding](encryption.md#review-record) now [blocks release](#release-blockers).

- Move `rewriteCompose` in [compose_secrets.go](../internal/project/compose_secrets.go) to a test file. Only tests call it. Simplify [`beginInput`](../internal/tui/editor.go) since every caller passes `false` for masking. Keep masking for value fields.
- Revisit additional distribution formats, `fort stop`, wider mouse support, export, profiles, unattended operation and managed backups only when a concrete workflow needs them. Continue [monitoring the signed APT index](releases.md#monitor-the-signed-index).
