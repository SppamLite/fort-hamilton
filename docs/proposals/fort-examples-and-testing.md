# Fort examples and deployment tests

[Fort Secret API](https://github.com/SppamLite/fort-secret-api) now publishes a [prebuilt image](https://github.com/SppamLite/fort-secret-api/pkgs/container/fort-secret-api). Use it to answer one release question. Can an operator install Fort on a clean Debian server, deploy two files and verify that the application received the intended configuration?

Keep the sample application in its own repository. Fort owns the deployment tests and the [launch rules](../roadmap.md). The [first rehearsal with the published image](fort-rehearsal-2026-12-22.md) recorded a provider mismatch on Debian 13 and the results after recovery. The [Go acceptance tests](../../internal/acceptance/) now run through the existing Babashka tasks. The Go tests replace the Python drivers and the direct Podman shell demo.

## What a successful deployment looks like

A developer can keep using a local `.env` with a NestJS, Go or Rust application. On the workstation, the developer prepares production values in Fort and keeps the private key separate. CI builds and publishes the application image. The server receives exactly two project files.

```text
secret-api/
├── compose.yaml
└── secret-api-production.fort.json
```

The operator pulls the image named in Compose and runs `fort up` as the same non-root user. Fort shows the deployment for review, accepts the pasted private key and starts the service. The operator can inspect the result in Cockpit. Keep pulls explicit and preserve Fort's refusal to build or pull during launch.

The two-file rule applies to the project directory. Podman maintains its own images, containers and secrets. Its [default secret storage](../compose-secrets.md) can retain plaintext. A clean directory alone does not prove that secrets are encrypted everywhere on the server.

## Simplify the examples

| Original directory | Destination | Reason |
| --- | --- | --- |
| [secrets-demo](../../examples/secrets-demo/) | Keep in Fort | Teach dotenv import, encryption and editing offline. Clearly label the bundled key and values as public fixtures. |
| [secret-api](../../examples/secret-api/) | Keep the deployment files and public demo credentials in Fort | Run the [standalone application](https://github.com/SppamLite/fort-secret-api#test-a-release-with-fort) without copying its source or build tools into Fort. |
| `compose-smoke` | [Compose argument diagnostic](../../internal/project/testdata/compose-argv/) | Keep the known provider failure separate from passing Fort tests. |
| `podman-secrets-smoke` | [Go deployment tests](../../internal/acceptance/) | Test secret delivery, rotation and recovery through the built Fort CLI. |

The local [deployment demo](../../examples/secret-api/) selects all 12 inputs from Fort. The release rehearsal below uses the upstream template with two Fort bindings and ten public Compose settings. Offline tests use separate fixtures for the [single mount](../../internal/project/testdata/api-token.yaml) and [the two upstream bindings](../../internal/project/testdata/secret-api.yaml). They run without cloning the sample, contacting a registry or installing Podman.

## What to test

| When | Test | Evidence required |
| --- | --- | --- |
| Every change | Go unit tests | Dotenv parsing, document authentication, Compose validation, target mapping, review order, pagination, log handling and cleanup decisions. |
| Pull requests | Go integration tests against the built CLI | Create, edit and reopen a dummy document. Transfer only the two deployment files to a different home. Drive a real terminal with an isolated fake Podman. Check exact secret bytes on stdin, masked unlock and absence of values in arguments, environment and terminal output. |
| Pull requests | Negative cases using the same fake runtime | Reject conflicting sources, ambiguous documents, unsupported versions, missing images, wrong keys and tampering. Allow necessary read-only probes. Assert no deployment changes, pulls or builds. |
| Distribution checks | Existing `bb apt-check-installer` | Exercise installer behavior in an offline Debian container. This does not establish that the public repository serves the intended release. |
| Before release | Disposable Debian VM with the candidate package | Install the exact candidate artifact, verify its digest and version, then run the deployment checks below. |
| After publication | Fresh Debian VM with the public installer | Follow the published instructions, verify the installed version and repeat the same deployment checks using the public image. |

Use Debian stable as the first target. Record the actual release and architecture for each run, starting with Debian 13 amd64. A VM gives rootless Podman a normal user session, storage and networking without configuring nested containers. Keep OS provisioning separate so Ubuntu or Fedora can reuse the deployment checks later. Include a manual Cockpit terminal and logs check for release rehearsals.

## Sample image for the first rehearsal

The [package page](https://github.com/SppamLite/fort-secret-api/pkgs/container/fort-secret-api) listed `latest` and the [release list](https://github.com/SppamLite/fort-secret-api/releases) was empty at review time. Use the [Compose template at commit 1e66ca6](https://github.com/SppamLite/fort-secret-api/blob/1e66ca6890bc2814af94f66c92fa9d94bfbca9e5/compose.yaml). On the workstation, replace its entire `image` line with the following line under `services.api`.

```yaml
    image: ghcr.io/sppamlite/fort-secret-api@sha256:b31cf134ec7d9b0f0b35be892ca154d7cb55f77ddac0a493fbfb53327f8e7702
```

Verify that the guest can pull this digest without registry credentials. Once a tagged sample release is available, review its digest-pinned Compose asset and adopt it explicitly. Avoid resolving `latest` during tests. Record the selected Compose revision and image digest with the test results.

The [sample API](https://github.com/SppamLite/fort-secret-api/blob/1e66ca6890bc2814af94f66c92fa9d94bfbca9e5/README.md) reports selected public settings. The SQLite fields are example strings. The service needs no database or persistent volume.

| Input | Delivery | What proves it worked |
| --- | --- | --- |
| `APP_ENV` | Fort secret with `type: env` | The authenticated response changes from `production` to `staging` after redeployment. |
| `API_TOKEN` | Fort secret mounted at `/run/secrets/api-token` | The response reports that path in `API_TOKEN_SOURCE`. Only the active token succeeds. |
| Public settings | Compose `environment` | Check representative strings such as `LOG_LEVEL=info` and `SQLITE_PATH=/data/messages.db`. |

## Fresh-server acceptance procedure

1. **Prepare on the workstation.** Import the sample [dotenv file](https://github.com/SppamLite/fort-secret-api/blob/1e66ca6890bc2814af94f66c92fa9d94bfbca9e5/.env.example) into Fort as `secret-api-production`. Keep only `APP_ENV=production` and a fresh disposable `API_TOKEN`. Keep the private key on the workstation. Prepare a second encrypted document under the same key with `APP_ENV=staging` and a different token.
2. **Install on a clean guest.** Set up rootless Podman and `podman-compose` for an unprivileged login. Follow the [candidate package procedure](../releases.md) or the [published installation instructions](../../README.md#installation) for the corresponding test. Record OS, Fort, Podman and provider versions. Use the installed Fort executable throughout.
3. **Transfer only the two project files.** Copy the prepared Compose file and first encrypted document. Pull the exact image from Compose as the deployment user. Keep source, build tools, plaintext dotenv files and private key files off the guest.
4. **Try a wrong key.** Run `fort up`, review the plan, confirm, paste a different key and cancel after rejection. Verify that no application containers or staged secrets appeared.
5. **Launch.** Repeat with the correct key at the masked prompt. Poll `http://127.0.0.1:8080/healthz` on the guest for up to 30 seconds. Require HTTP 200 and `{"status":"ok"}`. Check the authenticated endpoint below before proceeding.
6. **Check failed preflight.** Temporarily reference an unavailable image. Require launch to fail while the original service still accepts its token and reports `production`. Restore the pinned Compose file.
7. **Rotate and restart.** Replace the encrypted document at the same path. Run `fort up` again and verify the rotated credentials below. Restart the container and repeat the checks without re-entering the private key.
8. **Inspect and clean up.** In Cockpit, confirm the running container and expected startup label. Check that only the two project files remain, no pasted key was saved, obsolete project secrets were removed and neither token nor private key appears in logs or captured output. Destroy the guest even after failure.

### Required responses from `GET /api/env-variables`

| Stage | No token or wrong token | Original token | Replacement token |
| --- | --- | --- | --- |
| Initial launch and failed preflight | 401 | 200, `APP_ENV=production` | 401 |
| After rotation and again after restart | 401 | 401 | 200, `APP_ENV=staging` |

For every 200 response, check the source and public fields listed above. Reject any response containing the token value or private key. A healthy process alone does not prove secret delivery.

Keep the HTTP client and terminal driver on the test controller where practical. Use a private connection to the guest's loopback endpoint. Keep credentials out of command arguments, test reports and terminal transcripts. Report the failed step and status only.

A missing image fails before deployment. It cannot exercise a failure after containers have changed. Retain a separate opt-in, real Podman test for the existing two-service partial failure, retained secret generations, recovery and unrelated container protection. Keep the sample application small.

## Go runner results, 2026-12-22

The offline workflow passed without the Python drivers. The Go runner also passed both live tests with the same [Fort v0.8.0-rc.1](https://github.com/SppamLite/fort-hamilton/releases/tag/v0.8.0-rc.1) executable as the earlier Python runs. Its SHA-256 digest was `97aa125cc538bd49f2198c286d66ddebc72f570af564aeb05d030b4020565e2c`. Both runtime pairs used BusyBox `1.38.0` with image ID `62fb3ecf4ae7be92598fb8f9baabdfe99be22799b3785ae9eb8e84969982ecc8`.

- The workstation ran rootless Podman 6.2.1 and `podman-compose` 1.6.0. Launch, rotation, restart, log inspection and cleanup passed.
- The disposable Debian 13.8 `amd64` guest ran rootless Podman 5.4.2 and `podman-compose` 1.3.0. The kit used `/usr/bin/fort` from the verified Debian package. Service isolation, name collision protection, partial failure, retention of both secret generations and recovery passed. No test containers, pods, secrets or networks remained.

Both offline drivers passed against the same RC executable. The Go driver also saves an edit, reopens the document and checks the edited bytes on standard input. The regular Go suite reopens both encrypted fixtures. The live recorder checks that it saw container creation with `--pull=never`. The live test verifies both secret values inside BusyBox and removes the test resources. This replaces the shell demo's delivery checks without testing the provider's handling of external secrets independently of Fort.

These tests do not replace the separate sample API rehearsal or public installer checks. The public installer targets stable releases, not this release candidate.

## Migration order

1. Rehearse the two-file deployment above with the installed Fort binary. Record which checks pass before changing the current harness.
2. Decouple offline tests from the examples. [TestComposeSecretAPISelection](../../internal/project/launch_linux_test.go#L457) covers one mounted token and the sample's two bindings in separate fixtures. [The offline test](../../internal/acceptance/offline_linux_test.go) uses the single-token fixture for its two-page review.
3. Remove the embedded API module and its separate test, race and vulnerability scan entries. Update Babashka tasks, task tests, CI paths and documentation together. Move the [Compose argument fixture](../../internal/project/compose_argv_linux_test.go#L84) before retiring its example directory.
4. Replace the Python drivers and generated stubs with Go. Reuse the Linux terminal setup in [the shared test helper](../../internal/testpty/pty_linux.go). Keep Babashka responsible for orchestration. Preserve existing task names during migration and keep live tests opt-in.
5. Compare old and new coverage against the same Fort build. Retire the old kit and smoke examples after the offline suite passes independently and the live failure and recovery checks pass. Verify the public installer separately after publication.
