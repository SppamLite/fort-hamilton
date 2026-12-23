# First stable release

Target fresh installs from Cloudsmith via APT on Debian 13 (`trixie`) `amd64`. Earlier Fort builds need no upgrade path.

1. Import a `.env` file or create `<name>.fort.json` manually.
2. Review or edit the encrypted file without needing Podman.
3. Run `fort up` to unlock the file and launch [Secret API](../examples/secret-api/) with rootless Podman.

## Before production use

- [ ] Obtain an independent [format and implementation review](encryption.md#reviewer-brief) before shipping stable. Record the revision, reviewer, findings and resolutions. The earlier AI review leaves this open.
- [ ] Review the [security limits](../README.md#security), including key exposure in the terminal and server memory, Podman plaintext storage, swap, crash dumps and backups.

## End-to-end test plan

End-to-end tests use the installed Fort executable and test what a user can do with it. Run them on disposable machines with dummy credentials. Automate repeatable tests instead of repeating the full workflow by hand. Reuse a passing result when the artifact and its test inputs did not change.

| When | Run | What it proves |
| --- | --- | --- |
| On code changes | [CI](releases.md#what-ci-checks) and focused tests for failures in the code that changed | Fort handles the cases covered by those tests without a live Debian run. |
| For a new release package, or when qualifying changes that affect installation, editing or deployment | The [Debian kit](../internal/acceptance/README.md#debian-13-acceptance-kit) and the [packaged Secret API test](../internal/acceptance/README.md#two-file-api-deployment) on clean Debian 13 with the exact `.deb` | Users can install Fort, edit without Podman, deploy and replace an application credential. |
| At publication and promotion | [Compare the published artifacts](releases.md#verify-the-downloads) and test [public APT delivery](#release-test-on-real-debian-stable) | The public channels deliver the approved package and the installer uses the expected source. |
| When an operating procedure changes | Test the changed procedure with dummy data. For key loss, test starting over without the old workstation, or test [restoring a backup](../README.md#key-backup-and-recovery) if that procedure uses one. For a leaked key, test key replacement, revocation at the source and redeployment. | The chosen procedure works without relying on the old device or assuming that key replacement revokes application credentials. |

A documentation-only change that does not affect packaging or delivery does not require another live Debian run. A change to the installer, APT source or published Pages files requires the delivery tests for that path. Passing these tests does not replace an independent review.


- [ ] Add focused automated tests for interrupted setup and key replacement. Cover interruption after saving the new key and before installing the document. Also cover interruption after replacing an existing document and before syncing its directory. Make sure that the correct key still opens the saved document and that a retry does not overwrite a key.
- [ ] Automate the public APT checks for both installation methods. Reuse the API test after the public installer installs the package. Keep the public tests separate from the offline fixture that simulates the package source.

## Proposed cuts before tagging

- [ ] Use only `<name>.fort.json` in discovery, help, errors and tests. Reject a bare `.fort.json` clearly. Drop special reuse of `fort-hamilton-testing.sources` from the [installer](install.sh), [guide](debian-install.md) and [tests](../dev/test/test-apt-installer.sh). Preserve duplicate-source and origin checks.
- [ ] Leave logs and status to Podman. Remove Logs, key label renaming and public key browsing from the [menu](../internal/tui/model.go) and update [help](../cmd/fort/main.go). Preserve key recovery, rotation and conflict protection. Separate the [Debian kit](../internal/acceptance/README.md#debian-13-acceptance-kit) checks for isolation, cancellation and retry from its Logs UI test.

## Release test on real Debian stable

- [ ] Before publication, require passing [CI tests](releases.md#what-ci-checks) on the approved commit. [Build once](releases.md#prepare-and-publish) and review the packages and [licenses](releases.md#licenses-and-source). Make sure that the exact tagged `.deb` passes the Secret API test on clean Debian and that the Debian kit passes against `/usr/bin/fort` with an empty Podman store.
- [ ] After GitHub publication, [compare the downloads](releases.md#verify-the-downloads). Get separate approval to [promote the same package to Cloudsmith](releases.md#promote-a-debian-package-to-cloudsmith). Make sure the [published Pages files](releases.md#publish-the-installation-homepage) match the reviewed files.
- [ ] Test public delivery on separate clean Debian guests with the [two APT installation methods](releases.md#test-the-cloudsmith-package). Require Cloudsmith as the sole origin of the approved candidate. Compare the package version and hash, executable hash and `fort` path (`/usr/bin/fort`) with the approved build. For the first stable release, also run the API test with the package installed by the public installer. Neither CI’s local APT fixture nor a direct `.deb` installation tests public delivery.

### From a fresh install to a running API

Run the [packaged Secret API test](../internal/acceptance/README.md#two-file-api-deployment) for the workflow below. Use disposable accounts, dummy data and [example files](../examples/secret-api/) from the release tag. Keep the API on loopback.

1. **Import.** Before installing Podman on the editing machine, copy only [`.env.staging`](../examples/secret-api/.env.staging) as `.env` into a fresh directory. [Import](../README.md#import-an-existing-dotenv-file) all 12 entries. Verify the original is unchanged, the named document contains encrypted values and the new private key is outside the project with mode `0600`.
2. **Create.** In another empty directory, [create a file manually](../README.md#create-an-encrypted-file) with a fresh key. Add a dummy value, save, quit and reopen. Verify the value and confirm that discarded edits leave the file unchanged.
3. **Launch.** On the Debian deployment host, [prepare rootless Podman](../internal/acceptance/README.md#debian-13-acceptance-kit). Transfer only the imported document and [compose.yaml](../examples/secret-api/compose.yaml). Pull the pinned image as the deployment user. Run `fort up` and review 11 environment targets and the token mount. Try the wrong key and cancel. Expect no new containers or secrets. Repeat with the correct key.
4. **Verify.** Require the [documented API responses](../examples/secret-api/README.md#check-the-running-api), including health 200, missing or wrong token 401 and authenticated 200 with all settings and the token path.
5. **Edit and redeploy.** On the editing machine, reopen the imported document with values masked, change `LOG_LEVEL` and the dummy token, save and reopen. Replace only the document at the same path and relaunch. Verify the changed setting, old token 401, new token 200 and exactly 12 project secrets. Keep keys and tokens out of command arguments, responses and logs. Follow [project cleanup](compose-secrets.md#manual-cleanup).

## Sign-off

- [ ] Move [past deployment test results](releases.md#deployment-test-record) from the guide to the stable release notes.
- [ ] Record the commit, tag, OS, APT origin, hashes, runtime versions, image digest and results in the release notes. Omit credentials and transcripts. Announce stable only after the public run passes. Follow [publication failure recovery](releases.md#if-publishing-fails) on any mismatch.

## Later ideas

- Move `rewriteCompose` in [compose_secrets.go](../internal/project/compose_secrets.go) to a test file. Only tests call it. Simplify [`beginInput`](../internal/tui/editor.go) since every caller passes `false` for masking. Keep masking for value fields.
- Revisit additional distribution formats, `fort stop`, wider mouse support, export, profiles, unattended operation and managed backups only when a concrete workflow needs them. Continue [monitoring the signed APT index](releases.md#monitor-the-signed-index).
