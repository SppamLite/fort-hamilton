# Move Fort maintenance to Babashka

Use `cmd/fort/` for what we ship, `internal/` for how Fort works and `dev/` for how we maintain it. Make `bb tasks` the entry point for maintainers. Building the Go executable directly and installing or running Fort must remain possible without Babashka.

## Working through the list

Start with the first unchecked section. Keep each change small enough to review independently. Check off an item after running its checks. Record any skipped checks and why. Keep existing callers working until their replacements pass. Update affected CI jobs and documentation alongside each switch.

Use the same names for the 24 root Make targets listed below. For example, `make check` becomes `bb check`. Run tasks from the repository root. Keep simple commands in `bb.edn` and put longer functions in `dev/tasks/*.clj` with tests under `dev/test/`. Prefer bundled libraries and explicit process arguments. Avoid a second command dispatcher.

Use temporary directories, local fixtures and fake external services for migration tests. Never publish, deploy, push tags, upload packages or overwrite an existing release build to verify this work.

## 1. Set up the task runner

- [ ] Add a root `bb.edn` with `dev` on the classpath. Give public tasks a one-line description. Use `:exec-fn` for tasks with options and verify their `--help` output.
- [ ] Add `bb test-dev` using `clojure.test`. Verify a failing assertion or unexpected exception produces a nonzero exit. Keep fixtures independent of the working checkout.
- [ ] Document local setup and pin Babashka in CI. The maintainer has v1.13.231 installed. Verify the selected Linux amd64 download and pin its checksum or use a commit-pinned setup action. Run `bb tasks` and `bb test-dev` in CI.

## 2. Replace everyday Make recipes

- [ ] Implement `build` and `clean`. Honor `GO`, set `GOWORK=off` and preserve Linux amd64, disabled CGO, readonly modules, trimmed paths and version injection. Check `./fort --version` for both the default and an explicit version. Clean only the root executable.
- [ ] Port `test`, `test-example`, `vet`, `verify`, `race` and `vuln`. Preserve the separate Secret API module, race detector settings and pinned scanner. Check that a failed first command stops the task.
- [ ] Port `install-lint`, `lint` and `fmt`. Preserve the pinned linter, `GOBIN`, `GOLANGCI_LINT` override and config verification. Update the CI cache key to include the new tool definitions.
- [ ] Make `check` run the existing test, example, lint and module verification checks plus `test-dev`. Keep race, vulnerability scanning and live container tests separate. Compare with `make check` before switching the build workflow.

## 3. Centralize pinned tools

- [ ] Replace the three download recipes with one installer and data for GoReleaser, ShellCheck and shfmt. Retain pinned versions, HTTPS, timeouts, SHA-256 verification before extraction, executable modes, temporary cleanup and versioned paths in `.tools/`.
- [ ] Test a cache hit, a raw executable, an archive with a nested binary, a failed download and a bad checksum. A failure must leave no partial cached tool.
- [ ] Port `check-shell` and `fmt-shell`. Cover retained development and example scripts and `internal/project/delegate.sh`. Lint `docs/install.sh` separately and never reformat its column-one assignments.

## 4. Move homepage staging and installer checks

- [ ] Port `stage-homepage` and the cases in `internal/dev/homepage/stage_test.go`. Use `bb stage-homepage --site PATH`. Preserve the five-file allowlist, regular-file and symlink checks, installer syntax, all three checksum pins, new-directory requirement and cleanup on failure.
- [ ] Stage with both implementations in separate new directories. Compare names, bytes and modes under a restrictive umask. Expect directory mode `0755` and file mode `0644`. Confirm an existing destination stays untouched.
- [ ] Port `apt-check-installer`. Move the shell fixture under `dev/` and replace its nested Make invocation. Keep the pinned Debian image, offline container and Docker/Podman override. Run the fixture before and after the change. Keep the public installer in POSIX shell.
- [ ] Switch distribution checks and manual Pages staging to Babashka. Preserve the deployment permissions and branch restrictions. Remove the old homepage package, dispatch case and corresponding lint exception once callers have switched.

## 5. Build and inspect release artifacts

- [ ] Port `release-snapshot` and `release-build`. Keep GoReleaser, its config check, snapshot distinction, disabled publishing and manifest verification. Test in a disposable checkout because GoReleaser cleans `dist/`.
- [ ] Move the snapshot check and notice collector behind Babashka tasks. Update both hooks in `.goreleaser.yaml`. Check static Linux amd64 linkage, help and exact version output. Compare generated notices against the existing collector for the same binary and dependencies.
- [ ] Implement `check-packages` with optional `--tag`. Move the Go archive verifier and tests from `internal/dev/packages/` into `dev/` with a small direct entry point. Keep it in the existing Go module. Update lint paths and run its fixture tests and a real snapshot comparison.
- [ ] Confirm the verifier still checks archive contents, executable bytes, ownership, permissions, Debian metadata, licenses, notices and exact checksum entries. Verification must never rebuild the artifacts.

## 6. Migrate APT verification and promotion

- [ ] Capture the existing cases in `internal/dev/release/rules_test.go` and `scripts/test-apt-release.sh` as offline tests. Keep fake Git, GitHub and Cloudsmith commands. Replace the fixture's assumptions about Make, `cmd/` and `internal/` with a temporary Babashka project or explicit fixture paths.
- [ ] Implement `verify-apt` with required `--version TAG` and optional `--cloudsmith-deb PATH`. Preserve stable channel rules, local and remote commit comparison, immutable published final release metadata, exact assets, manifest checks and optional third-copy comparison. Verification must never invoke Cloudsmith.
- [ ] Implement `promote-apt` with required `--version TAG` and optional `--confirm TAG`. Default to a dry run. Only an explicit matching command-line confirmation may authorize upload. Reject publication in CI. Preserve authentication, the final local artifact recheck and `--no-republish`.
- [ ] Test missing, empty, mismatched, duplicate and environment-only confirmation, changed artifacts during download or authentication, and CLI failures. Assert the exact fake upload arguments. Never test against a real upload destination.
- [ ] Switch remaining callers and update the release guide. Preserve the verification-only shell interface if external callers still rely on it. Remove the obsolete Go release package, dispatcher, tests superseded by equivalent coverage and lint exceptions.

## 7. Finish maintenance and example workflows

- [ ] Port `test-compose-argv` and `test-fort-up`. Preserve opt-in live tests and document prerequisites. Add a named task for the existing offline Python smoke test and use it in CI.
- [ ] Port `debian-acceptance`. Support a fresh kit path and an exact supplied executable. Test both paths and prove a supplied executable is copied without rebuilding. Verify kit checksums, fixtures and offline driver.
- [ ] Move the signed APT index monitor and tests under `dev/`. Port to Babashka with fixtures for signature failure, malformed or duplicate dates, missing timezone, future dates and stale data. Parse only authenticated output. Preserve the scheduled workflow and alert thresholds.
- [ ] Review remaining scripts individually. Keep shell where it runs inside minimal clients and Python where the example drivers need it. Leave `examples/secret-api/Makefile` independent unless its standalone image workflow is deliberately migrated.

## 8. Retire the old entry points

- [ ] Audit all four workflows for setup, paths, ignored paths, cache inputs and commands. Ensure every changed task triggers its relevant checks. Preserve manual publication and separate race and vulnerability jobs.
- [ ] Update the README, release guide, APT guide and example instructions. Document option mappings, required tools and which commands contact services. Keep a direct Go build recipe.
- [ ] Remove the root Makefile, `cmd/dev/`, `internal/dev/` and obsolete root scripts once no callers remain. Search tracked files for stale references, including test fixtures, hooks, lint exceptions and documentation links.
- [ ] From a clean checkout run `bb tasks`, `bb build`, `bb check`, `bb check-shell`, `bb race`, `bb vuln`, offline smoke tests, installer tests, staging and snapshot package verification. Confirm the product imports no maintenance packages. Record any checks that require a separate host.
- [ ] Compare the resulting maintenance file count and line count with the starting revision, separating tests from implementation. Review a tool upgrade and a release verification failure for readability. Remove temporary migration wrappers and retire this checklist and its roadmap link when complete.
