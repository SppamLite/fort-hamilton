# Fort production review for Debian 13

Fort must support the production server's Debian 13 baseline: rootless Podman 5.4.2 and `podman-compose` 1.3.0. A Fort upgrade must not require an upgrade of either Debian package. The reviewed code does not yet meet this requirement (item 2).

The operator reports successful `fort up` use, probably with Fort `v0.4.0-rc.1` or `v0.4.0-rc.2`. The exact build and the provider that Fort selected for that launch remain unconfirmed.

Leave the running services in place. Do not replace the provider or rerun `fort up` just to diagnose the version difference. A launch can recreate containers. First protect the current keys and documents, then [record the installed versions and paths](#debian-acceptance-record). Until you test the workstation terminal, avoid unmarked multiline pastes in the value editor (item 4).

This review covers Linux `amd64`, Debian 13 (`trixie`), and commit `62b2253`. The Fort application sources, `go.mod` and `go.sum` match release `v0.7.0` (`73e2b3e`). The release tooling differs. The [Debian release record](apt-distribution.md#first-stable-release) shows a successful clean install and upgrade from `0.4.0~rc.4`. It does not establish that the installed program can launch a production stack.

| Priority | Decision |
| --- | --- |
| P0 | Protect existing data now. Resolve the outstanding review before expanding production use. |
| P1 | Before the next affected operation or upgrade, fix the issue or test and record a safe operating restriction. |
| P2 | Address these gaps before wider use or the next release. |

The findings below distinguish results I reproduced with dummy data from code behavior and decisions that depend on the hosts. I did not inspect either Debian machine. The [test record](#test-record) lists the limits of the evidence.

## P0: Protect the existing deployment

### 1. Both hosts: establish recovery and record the independent review

The [README](../README.md#L9), [format specification](encryption.md) and [roadmap](roadmap.md#review-native-encryption-before-production) require an independent review of the version 1 format and implementation. I found no sign-off in this revision. This operational review does not replace it. A standard `age` command alone cannot restore the whole JSON document.

Fort writes the private key before it installs the document. An interrupted [setup](../internal/app/editor.go#L29-L66) can leave only the key. An interrupted [replacement](../internal/tui/setup.go#L325-L337) can leave two keys and either document revision. Loss of the last matching key means loss of the data.

1. Keep an encrypted offline backup of each private key separate from the documents. Keep the corresponding old keys for retained backups. Save the working Fort package and recovery instructions offline.
2. On a trusted machine, make sure that the backed-up key opens a copy of the current document without the original workstation. Use dummy files to rehearse interrupted and completed key replacements. Identify which key opens each revision and compare the restored values without printing them.
3. Obtain and record the independent review against the deployed revision. Resolve its release blockers.
4. Rehearse replacement of a leaked key. Revoke and reissue the application credentials at their source. A new Fort key does not revoke a password or token. Follow the [rotation limits](encryption.md#editing-durability-and-rotation) across copies and backups.

## P1: Before the next affected change

### 2. Server: update Fort to support Podman 5.4.2 and `podman-compose` 1.3.0

The reported versions match Debian's [podman-compose 1.3.0-1](https://packages.debian.org/trixie/podman-compose) and [Podman 5.4.2](https://packages.debian.org/trixie/podman). The [documented test pair](compose-secrets.md) is `podman-compose` 1.6.0 and Podman 6.2.1. Fort does not require Podman 6.2.1. It does require the provider output to include the line `podman-compose version 1.6.0` in this checkout and all five local tags (`v0.4.0-rc.1` through `v0.4.0-rc.4` and `v0.7.0`).

I supplied the two reported lines to a fresh build through a Podman stand-in. After unlock, [the launch test](../internal/project/launch_linux.go#L224-L242) returned `launch needs podman-compose 1.6.0` and Fort exited 1 before staging secrets. This reproduces the behavior of the reviewed build, not a failure on the production server.

[Fort selects the first executable `podman-compose` on an absolute `PATH` entry](../internal/project/provider_linux.go#L114-L138). It sets `PODMAN_COMPOSE_PROVIDER` itself and runs `podman --remote=false compose version` with a limited environment. A shell alias, a different login environment or a different Fort build could explain the difference. None is confirmed. At the reviewed revision, the home screen tested only the command's exit status. The [shared probe](../internal/project/provider_linux.go) now checks for 1.6.0 on the home screen, before unlock and again before staging. It cannot identify the version used by a previous launch. Support for 1.3.0 remains pending.

The version guard was not the only difference at the reviewed revision. Debian's `1.3.0-1` [boolean `--pull` flag](https://github.com/containers/podman-compose/blob/v1.3.0/podman_compose.py#L3570-L3577) takes no value, but Fort passed `--pull=never`. It also [rejects a different target name for an external mounted secret](https://github.com/containers/podman-compose/blob/v1.3.0/podman_compose.py#L640-L668). Fort gives each secret a generated name and keeps the application's target filename. The provider handles `type: env` differently. Do not remove the version guard alone.

Before the next production upgrade, make these changes to Fort:

1. Replace the exact 1.6.0 requirement with one compatibility test for the home screen and `fort up`. Run it before requesting a key. Accept the Debian baseline and explain any missing capability without staging secrets.
2. Adapt the launch arguments and [secret mappings](../internal/project/compose_secrets.go#L127-L178) for 1.3.0. Preserve the requested mount filenames and environment targets across rotations. Never pull or build images, put secret values in command arguments or silently switch a mount to an environment variable.
3. Require a live test of the release binary on Debian 13 with Podman 5.4.2 and `podman-compose` 1.3.0. In a disposable rootless account, test both secret types, service isolation, missing images, rotation, partial failure, cleanup, restart and logs with dummy values. Keep Podman 6.2.1 and `podman-compose` 1.6.0 as a second test pair, not the minimum requirement.
4. Once those tests pass, update the [launch instructions](../README.md#launch-with-fort-up), [Compose guide](compose-secrets.md) and [live test prerequisites](../examples/podman-secrets-smoke/README.md#test-fort-launch-rotation-and-logs) to match the supported versions.

#### Follow-up: shared launch path

[Fort](../internal/project/launch_linux.go) now uses `pull_policy: never`, `up -d --no-build` and `--in-pod=false`. It tests the temporary wrapper before staging. [The Compose rewrite](../internal/project/compose_secrets.go) removes managed secret references and sets the generation label on every service. The [wrapper](../internal/project/delegate.sh) uses `com.docker.compose.service` to add native [Podman secret options](https://github.com/containers/podman/blob/v5.4.2/docs/source/markdown/options/secret.md) to `run` and `create`. It rejects `pull`, `build`, missing or duplicate service labels and missing or unsafe pull policies.

The wrapper records failed creation attempts. Fort reports partial failure and skips cleanup even if Compose returns zero. Fort also checks the running containers after Compose exits (item 3). Fort also checks for conflicting sources before unlock (item 6).

The [provider test](../internal/project/delegate_linux_test.go) exercises the launch path directly without changing the 1.6.0 version restriction. Run it with `FORT_TEST_LAUNCH_PROVIDER=/usr/bin/podman-compose go test -mod=readonly -count=1 -run '^TestLaunchProvider$' ./internal/project`. Use a trusted provider. Both tested providers passed with a Podman stand-in. Before production use, test real container networking without a shared pod, delivery, rotation and recovery on Debian 13.

### 3. Server: test that a successful launch actually updates credentials

I reproduced this through the built `fort up` with the real `podman-compose` 1.6.0 and a stand-in for Podman. The stand-in returned 125 for `create` and 0 for `start`. Fort printed `started` and exited 0. The test simulated those outcomes. It did not start a real container. [Version 1.3.0 uses `run` for detached launches](https://github.com/containers/podman-compose/blob/v1.3.0/podman_compose.py#L2695-L2707), so this specific test does not establish the same failure on the reported stack.

In [detached mode](https://github.com/containers/podman-compose/blob/v1.6.0/podman_compose.py#L3799-L3837), the provider collects creation errors but returns the first start error or zero. It starts containers by name. A name collision or an old container that survived removal can therefore leave the wrong instance running. At the reviewed revision, Fort trusted exit status zero and began cleanup without confirming which generation reached each service. This differs from an application that starts correctly but fails a health test.

[Fort now checks the deployment](../internal/project/deployment_linux.go) before staging and again before cleanup. It refuses a name that belongs to another project or replica. After Compose exits, each expected replica must have the planned name, project, service, replica number and `io.fort-hamilton.generation` label. Every replica must be running. If the list is unavailable or does not match the plan, Fort reports partial failure and skips cleanup. This checks container state at one point in time, not application readiness.

The [delegate tests](../internal/project/delegate_linux_test.go) and [deployment tests](../internal/project/deployment_linux_test.go) cover simulated failures. In an isolated Debian account, repeat with a conflicting name, an unchanged old generation, and one failed service in a multi-service stack. Require a nonzero exit, no change to unrelated containers and no premature cleanup. Test that the application actually uses the new dummy credential before retiring the old one.

### 4. Workstation: a multiline paste can save only the first line without a Save command

I reproduced this in a simulated terminal. I sent `first`, a carriage return and `second` to a masked value field without the terminal's paste markers. Fort applied `first` as the row. The `s` in `second` ran Save. I reopened the file through `fort up` with a stand-in and compared the bytes sent to it. Only `first` arrived.

The [value editor](../internal/tui/editor.go#L56-L125) handles a marked paste as literal data. With individual keystrokes, Enter applies the row and Tab moves between fields. Further text can run [editor shortcuts](../internal/tui/editor.go#L151-L185), including reveal. The [unlock prompt](../internal/tui/unlock_prompt.go#L122-L137) already treats raw input differently.

Avoid raw multiline entry until the editor has an explicit input mode that cannot interpret pasted text as commands. Use a tested terminal with bracketed paste or import a reviewed file. Test the actual workstation terminal, SSH and Cockpit if used. Exercise slow input, CR, LF, CRLF, tabs and command letters. Require exact bytes or a clear refusal, no automatic save and no reveal.


### 5. Both hosts: decide where plaintext and private keys are allowed

[Fort writes a plaintext private key](../internal/identity/private_linux.go#L26-L84) with mode `0600`. The [path rule](../internal/identity/path_linux.go#L33-L85) excludes the current project directory, not an enclosing Git worktree. A sibling directory can still be in the same repository. The default XDG path can also be in a synchronized home directory. Use a private directory outside repositories and file synchronization. Warn on key export into a worktree. Test this from a nested project.

Transferring only the encrypted document does not keep the private key off the server in memory. The remote Fort process receives the pasted key and unlocks the entire document. Only selected values go to Podman. If the server must never receive that key, this workflow does not meet the requirement. Use a separate key and document per environment. Disable terminal recording and clipboard history for these sessions. Review swap, crash dumps, home backups and disk encryption on both machines.

[Podman's default store is not encrypted](compose-secrets.md#naming-and-replacement). Podman 5.4.2 also [copies mounted secrets into container storage](https://github.com/containers/podman/blob/v5.4.2/libpod/container_internal.go#L2640-L2672). Its [default mount mode is `0444`](https://github.com/containers/podman/blob/v5.4.2/pkg/specgenutil/specgen.go#L1086-L1100). Fort does not accept a custom owner or mode. A mount limits delivery to a container, not to one process in it.

Use a dedicated non-root account and trusted images. Protect the actual Podman storage and backups. Test which users inside the container can read a dummy mount. Inspect logs without printing real values. [Fort escapes terminal controls](../internal/tui/logs.go#L396-L409) but does not redact application output. If policy forbids persistent plaintext, stop until the complete storage and restart path meets that policy.

### 6. Server: an explicit `env_file` can undo the protection of a Fort migration

At the reviewed revision, Fort disabled automatic `.env` loading but passed explicit `env_file` entries through. Both [1.3.0](https://github.com/containers/podman-compose/blob/v1.3.0/podman_compose.py#L1069-L1089) and [1.6.0](https://github.com/containers/podman-compose/blob/v1.6.0/podman_compose.py#L1346-L1375) convert `env_file` entries to `-e NAME=value` arguments. With 1.6.0, I observed a dummy marker in `create` arguments when a service used an explicit file alongside an external secret. The separate `make test-compose-argv` test also exposed both of its ordinary Compose variables as expected. Neither result shows that Fort put a managed value in an argument.

[Fort now rejects](../internal/project/compose_secrets.go) explicit `env_file` on every service before unlock. For each service, it checks Fort environment targets against both forms of `environment` and checks Fort targets against other secret references. It cannot identify plaintext credentials under unrelated names. Remove those values from Compose. Prefer `x-fort-sops` mounts.

For the live Debian test, use a different dummy marker per service and an unselected marker. Make sure that only the intended service receives each value and that no marker appears in provider arguments or logs.

### 7. Both hosts: approval does not bind all inputs to the same revision

The [launch plan](../internal/project/launch_linux.go#L44-L81) snapshots Compose before the prompt. The [launcher](../internal/tui/launch.go#L140-L156) opens the document later and drops its revision. It then acquires the directory lock. A concurrent update can combine an old Compose selection with new credentials or launch a stale plan after another deployment. [Key changes](../internal/tui/setup.go#L267-L321) also obtain the revision after the prompt. Rotation compares key details, not the original file revision. Normal editor saves do have [revision protection](../internal/secrets/store_linux.go#L134-L165).

Use one writer and a fixed deployment directory. Pause synchronization and Git updates during review and launch. Record the approved Compose file, encrypted file and image digests together through a trusted channel. [Document authentication does not prove origin or freshness](encryption.md#what-authentication-does-not-prove). Local image existence does not pin a mutable tag.

Bind approval to the resolved paths and revisions. Revalidate them under the lock before staging secrets or changing keys. Show service names, image references and secret destinations without values. Test a same-key document update and a Compose edit while the prompt is open. Both must require new approval before any persistent change.

### 8. Server: plan for downtime, canceled launches and reboot

[Fort requires a terminal](../cmd/fort/main.go#L57-L76). It is not an unattended boot service. Each launch assigns new secret names and can recreate containers even when the values are unchanged. A failed or canceled Compose run can leave mixed versions. [Cleanup](../internal/project/secret_cleanup_linux.go#L16-L71) deliberately keeps generations referenced by stopped and orphaned containers. A cleanup warning [still permits exit zero](../internal/tui/launch.go#L160-L190).

1. Decide whether an operator must unlock after a reboot. If existing containers must resume automatically, configure and test their rootless restart policy, user services and login persistence on Debian. Test logout and a cold reboot before anyone logs in. Do not put a private key in a unit or command line.
2. Keep a known-good set of image digests, Compose file, encrypted document and compatible application data backup. Test recovery to the same resolved path. Two environment directories that link to the same [canonical Compose path](../internal/project/project.go#L82-L89) share one project. Moving it creates a different project.
3. Interrupt one test midway. Inspect container states, generations and application readiness. Restore the approved set or finish the update. Measure downtime. If downtime is unacceptable, do not use in-place recreation for that service.
4. Follow the [scoped cleanup procedure](compose-secrets.md#manual-cleanup) after recovery. Include stopped containers and old backups in the credential retirement plan. Never use a store-wide purge.

### 9. Server: `/tmp` execution and process limits can break a launch after unlock

[Fort writes an executable wrapper under `/tmp`](../internal/project/launch_linux.go). The [provider requires execute access](https://github.com/containers/podman-compose/blob/v1.6.0/podman_compose.py#L2334-L2345). On a `noexec` mount the version probe can pass, but the wrapper cannot run. Fort now tests the wrapper before staging. Do not weaken the host mount policy.

[Fort accepts up to 511,999 bytes](../internal/project/launch_linux.go#L184-L206) for both mounts and environment variables. That is a storage limit. Linux also limits a single `NAME=value` string to [32 pages](https://man7.org/linux/man-pages/man2/execve.2.html), including its terminating zero. On this 4 KiB page host, a direct process test accepted 131,069 bytes for `X` and rejected 131,070 with `E2BIG`. Total arguments and environment have a separate limit. Use mounts for large values. Test boundary sizes and reject impossible environment bindings before staging.

The 15-second launch timeout covers preflight and separate cleanup phases, not each `secret create` or the Compose wait. A stalled command can hold the directory lock until cancellation. Add bounded staging and launch times with distinct failure messages. Test stalls before and after Compose starts and cleanup at the expected maximum number of secrets.

### 10. Workstation: import can save an obsolete copy and leave the original exposed

[Import](../internal/tui/import.go#L73-L100) reads the source once. [Confirmation](../internal/tui/setup.go#L279-L294) looks for an existing encrypted document but does not reread the source. A change or deletion during review can leave Fort reporting success for stale values. The original remains plaintext. [No Git warning](../internal/project/dotenv.go#L46-L105) can mean Git was absent or failed, not that the file is ignored.

Freeze edits during migration. Compare the result with the application's interpretation before retiring the original. [Fort's parser](../internal/secrets/dotenv.go#L19-L44) normalizes physical CRLF in quoted values and does not expand references. Treat any previously committed credentials as exposed. Revalidate the source identity and contents at confirmation. Test modification, same-size replacement and deletion. Require a fresh review before writing either output.

### 11. Workstation: a save warning can disappear before the write is durable

After a successful rename and failed directory sync, the [store](../internal/secrets/store_linux.go#L304-L309) returns `DurabilityError`. The [editor](../internal/app/editor.go#L157-L171) accepts the new revision and marks it clean. The [screen](../internal/tui/view.go#L246-L251) says `Saved` alongside a warning. Pressing [Save again](../internal/tui/editor.go#L232-L264) replaces the warning with `No changes to save.` without another sync. Ordinary asynchronous saves also do not take the [shutdown lock](../internal/tui/model.go#L48-L57) that setup and launch use.

Keep a persistent state for an installed file whose directory did not sync. Provide a real retry and wait for active writes on controlled shutdown. Test a full disk, failed directory sync and terminal disconnect during save. Require a complete old or new file on reopen. Reopening alone proves readability, not crash durability. Resolve the storage error and secure a recoverable copy before deleting any original.

## P2: Hardening and release work

| ID | Finding and action |
| --- | --- |
| 12 | A marked paste can lose valid Unicode. I pasted `aaa` + `U+FFFD` + `bbb` and measured `aaabbb` after reopening. The pinned terminal reader discards `utf8.RuneError` and the text widget filters it too. [The document accepts valid UTF-8](../internal/secrets/document.go#L41-L51). Preserve the character or explicitly refuse unsupported input. Test paste, import, a name-only edit and reopen. If these values occur in production, block that migration. |
| 13 | Concurrent setup can pass discovery twice with different filenames. [Creation locks only after preparation](../internal/secrets/store_linux.go#L62-L80) and refuses replacement of the target, not a second name. [Discovery then refuses both](../internal/project/project.go#L56-L64). Enforce the one-document rule under the lock. For concurrent saves, retain the conflict refusal and offer a way to reconcile staged edits without plaintext export. |
| 14 | [The UI clips long names and paths](../internal/tui/view.go#L109-L115). The list limits names to 28 columns. Delete confirmation can hide a distinguishing suffix. Direct `fort up` lacks the menu's [full-review fit test](../internal/tui/launch.go#L74-L93). Require the full identity before approval. Test similar 255-byte names and deep paths at `32×15` and `80×24`. |
| 15 | [CI](../.github/workflows/build-release.yml#L53-L78) uses a simulated runtime and snapshot packages. The [installer test](../scripts/test-apt-installer.sh#L18-L47) installs a fixture. The [release procedure](releases.md#test-the-cloudsmith-package) exercises real clients after upload. Before publication, install the actual tagged `.deb` in a clean Debian 13 guest, upgrade from the previous version, reopen an old dummy document and rehearse rollback. Keep a known-good package locally. Do not assume an older release candidate is safe for recovery. |
| 16 | [Package comparison](../internal/dev/packages/check.go#L95-L118) skips Debian control metadata. [Archive comparison](../internal/dev/packages/archive.go#L50-L68) ignores ownership and mode. The [passing fixture](../internal/dev/packages/check_test.go#L25-L31) uses `0644` even for `fort`. Require the expected package name, version, architecture, `fort-validator` conflict, executable mode and owner. Require exactly one checksum for each release artifact. This is a test gap, not evidence of a broken `0.7.0` package. |
| 17 | For production, prefer the [manual APT procedure](debian-install.md#manual-installation) with an independently trusted digest. A failed `curl` that sends no data to `sh` can leave the pipeline with exit zero. [The installer](install.sh#L65-L80) tests `/usr/bin/fort`, not the user's `PATH`. Test failed downloads and a shadowing portable binary. Tie [Pages deployment](../.github/workflows/pages.yml) to [distribution tests](../.github/workflows/check-distribution.yml) for the same commit. Monitor the signed index date because [Cloudsmith omits `Valid-Until`](apt-distribution.md#cloudsmith-repository). |
| 18 | Add the race detector and a pinned `govulncheck` job to CI. Keep a Debian runtime test separate from the installer fixture. [Debian's default Go package](https://packages.debian.org/trixie/golang-go) targets 1.24, while [Fort requires 1.27.4 or newer](../go.mod#L3). Provision that toolchain explicitly for offline builds and smoke tests. The installed Fort executable does not need Go. |

## Debian acceptance record

Use the account and login method that ran `fort up`. Do not launch the stack for this comparison. In Bash, identify the command type and all executable paths. If you normally invoke Fort by an explicit path, use that path for the version and digest instead.

```bash
cat /etc/os-release
dpkg --print-architecture
apt-cache policy fort-hamilton fort-validator
type -t fort
type -aP fort
fort --version
if [ "$(type -t fort)" = file ]; then
    sha256sum -- "$(type -P fort)"
fi
```

If `type -t` reports an alias or function, identify the executable it calls locally. Do not share the wrapper contents. Compare the binary with a trusted copy of the same Fort release. The [published `v0.7.0` executable digest](apt-distribution.md#first-stable-release) applies only to that release, not to the earlier release candidates. If `fort-validator` owns `/usr/bin/fort`, that path is not Fort Hamilton.

On the server, compare the shell's provider with a version query that follows the reviewed Fort code. This Python 3 snippet selects the provider from absolute `PATH` entries and limits the child environment. It runs only the version query. It cannot reconstruct an earlier session or changes a wrapper makes to `PATH`.

```sh
apt-cache policy podman podman-compose
podman-compose --version
python3 - <<'PY'
import os, shutil, subprocess

path = os.pathsep.join(p for p in os.get_exec_path() if os.path.isabs(p))
podman = shutil.which('podman')
provider = shutil.which('podman-compose', path=path)
print('Podman:', podman, 'Provider:', provider, flush=True)
if not podman or not os.path.isabs(podman) or not provider:
    raise SystemExit('Missing executable on an absolute PATH entry')
keys = ('HOME', 'XDG_RUNTIME_DIR', 'XDG_CONFIG_HOME', 'XDG_DATA_HOME', 'XDG_CACHE_HOME')
env = {k: os.environ[k] for k in keys if k in os.environ}
env.update(PATH=path, PODMAN_COMPOSE_PROVIDER=provider)
subprocess.run([podman, '--remote=false', 'compose', 'version'], cwd='/tmp',
               env=env, check=True, timeout=15)
PY
```

If the query reports 1.6.0 but the shell reports 1.3.0, compare the two executable paths and environments. If both report 1.3.0, compare the Fort binary and launch context with the last successful deployment. Do not change packages to make the output match the guide.

For the next maintenance window, record rootless status, mount policy, page size and whether the user manager stays active after logout. Expect `true` for rootless Podman. On a minimal server, also confirm that the deployment user has working subordinate UID/GID mappings, a user runtime directory and local images.

```sh
podman --remote=false info --format '{{.Host.Security.Rootless}}'
findmnt -T /tmp -no OPTIONS
getconf PAGESIZE
loginctl show-user "$(id -u)" --property=Linger
```

| Evidence | Result |
| --- | --- |
| Independent review, revision, reviewer and disposition of blockers | Pending |
| Workstation package, terminal paste, import, interruption and restore from offline backup | Pending |
| Production launch history | The operator reports success with likely Fort `v0.4.0-rc.1` or `v0.4.0-rc.2`. The exact build and provider are unconfirmed. |
| Required Debian 13 baseline: Podman 5.4.2 and `podman-compose` 1.3.0 | The kit passed offline preflight. Live candidate and release runs are pending. The normal binary still requires 1.6.0. |
| Per-service isolation, rotation, wrong key, name collision, cleanup and application readiness after a change | Pending separate tests with dummy data. |
| Logout, reboot, partial deployment recovery, measured downtime and package rollback | Pending |

Build the [Debian 13 acceptance kit](../examples/podman-secrets-smoke/README.md#debian-13-acceptance-kit) with `make debian-acceptance`. Run it only in a disposable rootless account with dummy values. The kit candidate requires 1.3.0. Its results do not establish release compatibility. Repeat with `--debian13 --binary /usr/bin/fort` when the approved release permits 1.3.0. `make test-fort-up` still rebuilds `./fort` for the 1.6.0 test. Run logout, cold reboot and package rollback tests separately. Record versions, outcomes and timings, not keys, values or terminal transcripts.

## Test record

The review shell reported Fedora Linux 45 `amd64`, Go 1.27.5, Podman 6.2.1 and `podman-compose` 1.6.0. I compared the Debian package listings and relevant upstream interfaces. I did not install packages, launch live containers, change the host secret store, or test either Debian host over SSH or Cockpit.

| Test | Result |
| --- | --- |
| `make check vet check-shell` and uncached `go test -mod=readonly -count=1 ./...` in the root and `examples/secret-api` modules | Passed. The linter reported zero issues. |
| Fresh temporary build and [offline terminal test](../examples/podman-secrets-smoke/offline.py) | Passed setup, edit, transfer, rejection of damaged input, exact dummy bytes on standard input and no server key file in the fixture. |
| Original version test (item 2) | The provider and launch preflight tests passed. A temporary CLI test with the reported 1.3.0 and 5.4.2 output exited 1 as the source predicts. I inspected Debian's 1.3.0-1 package but did not execute it. |
| Later provider comparison (items 2 and 3) | I ran Debian's extracted `podman-compose` 1.3.0-1 and Fedora's 1.6.0 directly with dummy YAML and a Podman stand-in. Both accepted `--in-pod=false`, `up -d --no-build`, an external mount without a target and an external env secret with a target. With `pull_policy: never`, 1.3.0 emitted `--pull never` and 1.6.0 emitted `--pull=never`. Neither invoked `pull` or `build`. Only 1.3.0 rejected a different mount target. Both exited zero after `run` (1.3.0) or `create` (1.6.0) returned 125 and `start` returned zero. This temporary test did not run Fort, the proposed translation or real containers. |
| Shared launch path (item 2) | Debian `podman-compose` 1.3.0-1 and Fedora 1.6.0 each passed `TestLaunchProvider` with simulated Podman versions 5.4.2 and 6.2.1. The test recorded two generations of mount and env options, an unmanaged secret and a helper with no secrets. It did not run containers or prove application readiness. |
| Deployment verification (item 3) | Both providers generated the planned names and labels for two app replicas and one fixed-name helper across two generations with simulated Podman 5.4.2 and 6.2.1. The launch tests rejected name collisions before staging and skipped cleanup for stale, stopped, missing, extra or incorrectly labeled containers. Live Debian tests remain pending. |
| Additional temporary terminal and provider tests | Reproduced items 3, 4, 6 and 12. Provider tests used 1.6.0. Bracketed CR, CRLF and tab input survived the tested path. These extra tests are not part of the repository suite. |
| `make test-compose-argv` | Failed as [expected](../examples/compose-smoke/README.md#test-for-argument-leaks-without-containers) for both ordinary Compose variables. This test bypasses Fort. |
| `go test -race -mod=readonly -count=1 ./...` | Could not run. With cgo enabled, the build failed because `gcc` was unavailable. `govulncheck` was also absent. |
| Debian acceptance kit | The packaged `--self-test` passed on Fedora with a simulated provider. It exercised the 1.3.0-only candidate, generated dummy fixtures and verified missing-image refusal. The live mode refused the non-Debian host. |
| Real Debian install, upgrade, launch, power loss, restore and reboot | Not run in this review. The existing installation record covers only part of this work. |
