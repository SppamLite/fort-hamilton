# Open work

- Add Status and Stop for the generated Fort project name. Keep these commands independent of unlock when the provider permits it. Do not force container removal or delete volumes by default. If the TUI gains launch support, reuse the existing plan and unlock prompt.
- Run release binaries on Debian and Alpine, including native `arm64`. Smoke-test launch with the built binary and deployment files, not a checkout. Record the tested provider versions in the release notes.
- Review license and dependency notices before public distribution. Add a pinned `govulncheck` CI job.
- Consider dotenv import and export, explicit recipient rotation, profiles, headless commands, and encrypted backups after the current launch work.
