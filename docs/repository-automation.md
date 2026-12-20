# Repository automation plan

Start with the [self-hosted APT audit](#1-retire-the-inactive-apt-fallback). No migration work is complete yet. For current release instructions, follow [Releasing Fort](releases.md).

## Decisions

GitHub Releases hosts the original binaries, packages and checksums. GitHub Pages serves the homepage, [installer](install.sh) and APT source file. Keep [Cloudsmith](apt-distribution.md) for Debian installations and updates. Users can still download packages directly if Cloudsmith is unavailable.

Retire the inactive self-hosted APT fallback. Maintaining a second repository means maintaining signing keys, indexes, expiration rules and recovery procedures. Fort does not need that work to distribute prebuilt binaries. Remove unused code before rewriting any scripts.

Keep Make as the contributor interface and GoReleaser as the package builder. Use ordinary Go for release rules, structured data and tasks that coordinate several programs. Contributors can use the same compiler, tests and linter as Fort. Prefer clear, tested functions over shorter shell pipelines. No new task framework or scripting language is needed.

Keep `docs/install.sh` in POSIX shell. Small command sequences and tests that run inside a minimal Debian container can stay in shell. The goal is readable automation, not the removal of every shell script.

## 1. Retire the inactive APT fallback

Limit the first pull request to this cleanup. Do not port scripts to Go, publish packages or deploy Pages.

1. Trace callers through `scripts/`, `Makefile`, `.github/workflows/`, `.goreleaser.yaml` and the release guides. Distinguish fallback-only code from shared checks. The `apt` filename alone does not tell you which is which.
2. Confirm that the Cloudsmith open-source plan retains the features Fort needs after the trial. If this is still unknown, record the audit results and stop before removing the fallback.
3. Review the removal candidates below. Remove only the fallback paths, unused Make targets and settings. Keep the Debian image used by the installer test. Git history retains the old implementation.
4. Update [APT distribution](apt-distribution.md), [Releasing Fort](releases.md), the [roadmap](roadmap.md) and workflow path filters. Review `docs/apt-key-ceremony.md` and `docs/apt-pages.yml` separately from the live `.github/workflows/pages.yml`.

| Fallback responsibility | Candidates under `scripts/` |
| --- | --- |
| Build and test a repository | `build-apt-repo.sh`, `check-apt-repo.sh`, `check-apt-keys.sh` |
| Prepare and authenticate metadata | `prepare-apt-metadata.sh`, `verify-apt-metadata.sh`, `verify-apt-promotion.sh` |
| Stage and rehearse hosting on Pages | `assemble-apt-pages.sh`, `stage-apt-pages.sh`, `check-apt-pages.sh`, `check-apt-deployment.sh` |

Keep the Cloudsmith behavior of `scripts/check-apt-release.sh --verify-only`, including comparison with an optional downloaded `.deb`. Keep `make promote-apt` and the existing installer and homepage tests. Do not remove support for the original `fort-hamilton-testing.sources` filename on existing clients.

Before and after the cleanup, run `bash scripts/test-apt-release.sh` and `make apt-check-installer`. Use `CONTAINER_ENGINE=docker` for the latter if needed. Run the homepage staging step from [distribution CI](../.github/workflows/check-distribution.yml) with a fresh output path. Compare the staged files and permissions. Search for stale references to removed files and targets. Record any tests that could not run.

## 2. Introduce Go tooling with homepage staging

Start with `cmd/dev` and `internal/dev/homepage` in the root Go module. Keep them independent of `cmd/fort`. Test file selection, symlink rejection, checksum pins, installer syntax, output directory creation and file permissions with temporary directories.

Keep Make recipes short. Pass explicit arguments to `exec.CommandContext` where an external tool is necessary. Limit any exception to the subprocess rule in `.golangci.yml` to the package that runs development commands. Update both Pages and distribution CI to use the Go version from `go.mod` and run on changes to the new code.

## 3. Move package checks to Go

Compare the executable and license files in the archive, Debian package and RPM with the original build. Test missing, duplicate and incorrect files. Keep `make test` and `make check` as the normal way to run Go tests and lint the tooling.

## 4. Move release verification and promotion to Go

Separate release decisions from calls to Git, GitHub and Cloudsmith. Test the decisions with local data. Keep the offline command tests until the replacement covers the same cases, including these safeguards:

- Accept only immutable, published GitHub releases with the expected tag, commit, release status and Debian package. Reject missing required metadata.
- Compare the original build, GitHub downloads and checksums. Never rebuild for promotion. Recheck the local package after authentication and before upload.
- Promote final tags only. Default to a dry run. Require `CONFIRM` on the Make command line to match `VERSION` exactly. An environment variable alone must not authorize publication.
- Reject publication in CI. Keep `--no-republish` and separate approval for the Cloudsmith upload.

## 5. Review the remaining scripts

Consider ShellCheck and shfmt for retained shell. Revisit `scripts/release-notices.py` and the examples only if a rewrite improves readability or testing. Record the conventions for contributors once the first migrations show what works.
