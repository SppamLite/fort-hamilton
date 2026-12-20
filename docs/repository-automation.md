# Repository automation plan

Phases 1 through 4 are complete. The remaining script review is next. For current release instructions, follow [Releasing Fort](releases.md).

## Decisions

GitHub Releases hosts the original binaries, packages and checksums. GitHub Pages serves the homepage, [installer](install.sh) and APT source file. Keep [Cloudsmith](apt-distribution.md) for Debian installations and updates. Users can still download packages directly if Cloudsmith is unavailable.

Keep Make as the contributor interface and GoReleaser as the package builder. Use ordinary Go for release rules, structured data and tasks that coordinate several programs. Contributors can use the same compiler, tests and linter as Fort. Prefer clear, tested functions over shorter shell pipelines. No new task framework or scripting language is needed.

Keep `docs/install.sh` in POSIX shell. Small command sequences and tests that run inside a minimal Debian container can stay in shell. The goal is readable automation, not the removal of every shell script.

## 1. Retire the inactive APT fallback

The audit found no dependency on local repository generation, signing or hosting in the live release path. We removed the rehearsals and the draft Pages workflow. Git history retains the old implementation. The maintainer chose to proceed without a new review of Cloudsmith’s post-trial terms.

Keep `make promote-apt` and `scripts/check-apt-release.sh --verify-only`, including comparison with an optional downloaded `.deb`. The installer still needs to recognize the original `fort-hamilton-testing.sources` filename on existing clients.

Before and after changes to distribution, run `bash scripts/test-apt-release.sh` and `make apt-check-installer`. Use `CONTAINER_ENGINE=docker` for the latter if needed. Run the homepage staging step from [distribution CI](../.github/workflows/check-distribution.yml) with a fresh output path. Compare the staged files and permissions.

## 2. Introduce Go tooling with homepage staging

`make stage-homepage SITE=...` runs [cmd/dev](../cmd/dev) in the root Go module. The [homepage package](../internal/dev/homepage) stages all five public files. Its tests use temporary directories to cover file selection, symlinks, checksum pins, installer syntax, output creation and permissions. Distribution CI tests changes to this code. Pages deployment stays manual. Both workflows use the Go version from `go.mod`.

Keep development commands independent of `cmd/fort`. Keep Make recipes short. Pass explicit arguments to `exec.CommandContext` where an external tool is necessary. Limit any exception to the subprocess rule in `.golangci.yml` to the package that runs the command.

## 3. Move package checks to Go

`make check-packages` compares the executable, licenses and notices in the archive, Debian package and RPM with the original build. For a [tagged build](releases.md#test-a-tagged-build-without-publishing), pass `TAG` to also test the archive name and executable version. The command reads `dist/` without rebuilding or publishing anything.

The [package tests](../internal/dev/packages) use local fixtures for missing, duplicate and incorrect files. Run them with `make test` or `make check`. The build job in CI also runs the command on a real snapshot.

## 4. Move release verification and promotion to Go

`make verify-apt VERSION=vX.Y.Z` compares the original build with GitHub. Set `CLOUDSMITH_DEB` to compare an optional third copy. The original [verification-only command](../scripts/check-apt-release.sh) calls the same Go code. Only `make promote-apt` invokes Cloudsmith.

The [Go release package](../internal/dev/release) separates the rules from external commands. Go tests cover release metadata and checksums with local data. The [offline command tests](../scripts/test-apt-release.sh) exercise the Make interface and command arguments. Keep these safeguards:

- Accept only immutable, published GitHub releases with the expected tag, commit, release status and Debian package. Reject missing required metadata.
- Compare the original build, GitHub downloads and checksums. Never rebuild for promotion. Recheck the local package after authentication and before upload.
- Promote final tags only. Default to a dry run. Require `CONFIRM` on the Make command line to match `VERSION` exactly. An environment variable alone must not authorize publication.
- Reject publication in CI. Keep `--no-republish` and separate approval for the Cloudsmith upload.

## 5. Review the remaining scripts

Consider ShellCheck and shfmt for retained shell. Revisit `scripts/release-notices.py` and the examples only if a rewrite improves readability or testing. Record the conventions for contributors once the first migrations show what works.
