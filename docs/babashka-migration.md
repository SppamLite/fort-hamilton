# Move Fort maintenance to Babashka

Use `cmd/fort/` for what we ship, `internal/` for how Fort works and `dev/` for how we maintain it. Make `bb tasks` the entry point for maintainers. Building the Go executable directly and installing or running Fort must remain possible without Babashka.

## Working through the list

Start with the first unchecked section. Keep each change small enough to review independently. Remove each item once its tests pass. Record any skipped tests and why. Update callers, CI jobs and documentation with each switch. Remove the old target instead of adding a compatibility wrapper.

Keep the root Make target names for the new tasks. Give each task a one-line description. Use `:exec-fn` for tasks with options and test their `--help` output. Run tasks from the repository root. Keep simple commands in `bb.edn` and put longer functions in `dev/tasks/*.clj` with tests under `dev/test/`. Prefer bundled libraries and explicit process arguments. Avoid a second command dispatcher.

Use temporary directories, local fixtures and fake external services for migration tests. Never publish, deploy, push tags, upload packages or overwrite an existing release build to verify this work.

Release validation: A real snapshot passed package verification in a disposable checkout. The tagged build used a fake GoReleaser because this revision has no release tag. The Go tests cover tagged packages.

Example validation: Both kit paths passed the offline Debian self-test. Before and after migration, `podman-compose` 1.6.0 exposed both dummy values to the Podman stub, so the argument test failed as expected. The live Podman launch remains opt-in. Live Debian acceptance requires a disposable Debian 13 guest. The monitor used offline fixtures instead of contacting Cloudsmith.

## 8. Retire the old entry points

- [ ] Audit all four workflows for setup, paths, ignored paths, cache inputs and commands. Ensure every changed task triggers its relevant checks. Preserve manual publication and separate race and vulnerability jobs.
- [ ] Update the README, release guide, APT guide and example instructions. Document option mappings, required tools and which commands contact services. Keep a direct Go build recipe.
- [ ] Search tracked files for stale references to the removed entry points, including test fixtures, hooks, lint exceptions and documentation links.
- [ ] From a clean checkout run `bb tasks`, `bb build`, `bb check`, `bb check-shell`, `bb race`, `bb vuln`, offline smoke tests, installer tests, staging and snapshot package verification. Confirm the product imports no maintenance packages. Record any checks that require a separate host.
- [ ] Compare the resulting maintenance file count and line count with the starting revision, separating tests from implementation. Review a tool upgrade and a release verification failure for readability. Remove temporary migration wrappers and retire this checklist and its roadmap link when complete.
