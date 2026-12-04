# Agent text audit

Baseline: `48679d17bd7cca03604e912f97874372975f94e6`. Sizes are file bytes, not token counts. Line numbers refer to that commit. The inventory covers the tracked tree and local instruction files in the working tree. It excludes global Zed skills, generated binaries, and the editor screenshot. There were no root or nested `AGENTS.md` files, repo skills, Cursor rules, or equivalent assistant configuration files. The nine Markdown files were the complete text set.

| File | Before | After | Audience |
| --- | ---: | ---: | --- |
| `README.md` | 13,600 | 13,059 | Users and contributors |
| `docs/compose-secrets.md` | 7,426 | 6,387 | Compose operators |
| `docs/product-brief.md` | 12,432 | 1,221 | Design decisions |
| `docs/releases.md` | 3,277 | 2,033 | Release operators |
| `docs/roadmap.md` | 5,813 | 739 | Open work and handoff |
| `examples/compose-smoke/README.md` | 2,109 | 2,109 | Fixture operators |
| `examples/podman-secrets-smoke/README.md` | 2,661 | 2,661 | Fixture operators |
| `examples/secret-api/README.md` | 6,255 | 6,255 | Tutorial readers |
| `examples/secrets/README.md` | 2,090 | 2,090 | Tutorial readers |
| Total for original files | 55,663 | 36,554 | Excludes this report and the evaluation protocol |

## Claim inventory

R means restatement. Code or configuration is already the source. E means enforceable. The named check covers the indicated behavior, or the row names what remains untested. J means judgment. This includes product choices, operational advice, and human procedures. User instructions can describe checked behavior so that readers do not need to read code. That exception does not make the text an agent rule. Headings, links, and presentation carry no separate rule.

| Baseline source, lines | Classification and disposition |
| --- | --- |
| `README.md:1–9,47–54,193–200` | R: Name, execution modes and examples reflect CLI dispatch and fixtures. J: Tagline, screenshot and index help users find the product and examples. Keep the public entry point. |
| `README.md:11–45` | R: Build tools, Go version and archives come from `go.mod`, `Makefile`, and release workflow. E: `audit.FortCLIAuditOnly` rejects an unpatched build; CI checks Linux binaries. J: Download, install, PATH and checksum trust instructions. Keep for users. |
| `README.md:56–70,108–122` | E: Directory discovery, ambiguity, no overwrite, key generation and public recipients have `TestDiscover*` and `TestInit*`. R: Exact flags come from CLI usage. J: Separate project environments and use supported paths. Keep CLI examples. |
| `README.md:72–104` | R: Key bindings and multiline editing are in `internal/tui`. E: `TestPrivateKeyVisibility`, `TestNewSecretsPasteSaveAndReturnHome`, and `TestProbe*` check UI and provider behavior. The argv smoke test records why interpolation is unsafe for the tested provider. J: Screen recording warning. Keep the user key map. |
| `README.md:124–144` | E: Confirmation, masking, launch, runtime delivery and preflight are checked by `TestUpKeepsInteractiveConfirmationWithoutOptions`, `TestLaunchUnlock*`, `TestLaunchPreflightDoesNotStageOrStart`, and the runtime smoke test. R: Flags, version, detached mode and output come from the CLI and launcher. J: Trusted Compose input, restart and store warnings. Keep one launch procedure. |
| `README.md:146–168` | E: Format, MAC, recipients, ciphertext saves, concurrent edits, recovery file limits and permissions have `TestDecryptFailsClosed`, `TestRoundTripAndEdit`, `TestFileStore*`, and `Test*Recovery*`. R: File limits and replacement order are in storage code. J: Backup, no real keys on argv, and limits of MAC or crash protection. Keep the user contract. |
| `README.md:170–185` | R: The command index comes from `Makefile`. E: Import boundaries, process environment, enum switches and lint exceptions are enforced by `.golangci.yml` and targeted `//exhaustive:enforce` annotations. Removed the parallel rule list. J: Compatibility and security review still require judgment. |
| `README.md:187–191` | E: The build guard, `check-test-env` and `scripts/check-sops-patch.sh` enforce the patch and test isolation. J: Explain why plain `go build` is not supported and how to test safely. Keep for contributors. |
| `docs/compose-secrets.md:1–47` | R: YAML example and user syntax reflect the parser. E: `TestComposeOptInValidation`, `TestLaunchRejectsBadSelectionBeforePodman`, `TestLaunchStreamsOnlySelectedSecretsAndPrunesOwnedOldIDs`, and new preflight tests check the subset, selection and provider contract. J: Prefer mounts. Keep syntax and failure limits as a user guide. |
| `docs/compose-secrets.md:49–72` | J: Trust the project before launch. Use Fort for its extension. Named containers can need migration. E: Provider selection and canonical scope are checked in provider tests and new `TestLaunchScopeUsesCanonicalComposePath`. Remove repeated launch steps and link to the README. |
| `docs/compose-secrets.md:74–86` | R: Generated names, labels, subprocess flags and in-memory rewrite come from `internal/project`. E: Launch stub tests assert stdin handoff, flags and filtered environment. J: Store, restart and health warnings affect operator decisions. Shorten internal handoff details. |
| `docs/compose-secrets.md:88–112` | E: Launch failure, retention, ownership and cleanup have stub tests and runtime smoke coverage. R: The generation and cleanup implementation remain in `internal/project`. J: Manual cleanup, trust in label ownership, and what to do on partial launch. Keep operator procedures. |
| `docs/product-brief.md:1–30` | R: Name, editor-to-launch workflow, embedded libraries, discovery and status screen. E: Tests cover discovery, interop, preflight and isolated probing. J: Local-first product scope, target host and optional Cockpit. Remove implemented workflow and old test claims. |
| `docs/product-brief.md:31–47` | E: Validation, identity, confirmations, environment filtering and secret bindings have editor, storage and project tests. R: Current states and supported knobs live in code. J: Explain the effect of future rotation; prefer mounts; keep future Status and Stop keyless and non-destructive. Do not add a check for a command that does not exist. |
| `docs/product-brief.md:49–69` | R: Libraries, theme, packages, bindings and current API calls. E: UI behavior, crypto import boundaries, compile guard and SOPS interop. J: Accessibility across resize and focus; upgrade review; future helper tradeoff. Remove the package table and duplicate key map. |
| `docs/product-brief.md:71–86` | E: CLI-only Podman, editor/runtime separation, atomic saves, supported crypto policy and fail-closed tests. New import lints cover the missing boundaries. J: When to revisit bindings and what a runtime vault would mean. Keep the decision, not an implementation directory. |
| `docs/product-brief.md:87–103` | E: Handler, storage, subprocess and PTY tests cover specific no-disclosure paths; no test proves global absence of plaintext. R: Labels, allowlist, stdin protocol and cleanup live in code. J: Keep plaintext lifetime short, reason about new disclosure paths, use dummy fixtures, warn about screen capture and store behavior. Public safety advice stays in operator docs. |
| `docs/product-brief.md:105–128` | R: Target architectures, pins and checksums come from build configuration. E: Build CI checks ELF, link type, help and version. J: Portability claims need native tests; dependency and license review; future scope and references. Move open work to the roadmap and remove the static reference list. |
| `docs/releases.md:1–22` | R: Triggers and prerelease classification come from the workflow. J: Release approval, license review, runtime smoke test, tagging, and published download review. Keep the human runbook. |
| `docs/releases.md:24–46` | R: Asset names, architecture, test tools, permissions and `gh` behavior come from the workflow. E: CI and Make check the release builds. J: Checksum trust limits, native smoke testing and how to recover from a failed release. Remove the CI implementation recap. |
| `docs/roadmap.md:1–15` | R: The state table is code, Make, examples or workflow. Old pass reports are not evidence about the current tree. J: Decide current priorities and update user instructions when behavior changes. Remove the repeated state and session directive. |
| `docs/roadmap.md:17–44` | R: Smoke command inputs, dependency versions, assertions and historical run results. E: Stub argv and Podman runtime smoke scripts encode these checks; the nested API tests now run in `make check`. J: Native release checks, notices and the pending vulnerability job. Remove dated reports and retain open work. |
| `docs/roadmap.md:46–59` | J: Target hosts, test on deployed binaries, priority of Status and Stop, reuse, volume and force defaults, UX and post-release scope. Future behavior is a test candidate after implementation. Keep as a short backlog pending evaluation. |
| `examples/compose-smoke/README.md:1–40` | R: Fixture, expected failure for the tested provider, and manual runtime description. E: `make test-compose-argv` and the fixture's `check.sh` exercise different contracts. J: Use dummy values, isolate SELinux relabeling, and do not confuse delivery with argument safety. Keep the runnable procedure. |
| `examples/podman-secrets-smoke/README.md:1–48` | R: Prerequisites and test steps match the fixture scripts. E: `fort-up.py` and `smoke.sh` check runtime behavior and cleanup. J: Use dummy values and a local rootless image store; understand the store boundary and failed cleanup. Keep for runtime operators. |
| `examples/secret-api/README.md:1–46` | R: Public fixture credentials, mount, image, port and name come from fixtures and Make. E: `TestReadToken` and `TestRoutes` cover token loading and output. J: Demo-only warning, launch steps, migration and port conflicts. Keep the tutorial. |
| `examples/secret-api/README.md:48–113` | E: `TestRoutes`, `TestStartupLogShowsOnlyPublicDemoToken` and `TestRequestLogsUseOnlyKnownRoutesAndStatus` now run in root CI. Rootless smoke covers runtime rotation behavior in its fixture. R: Current response and log details come from code. J: Curl examples, dummy token rotation, interruption and safe cleanup are user procedures. |
| `examples/secrets/README.md:1–49` | R: File contents and editor keys come from fixtures and code. E: `TestExample` and `TestCLIInterop` cover the demo and decryption. J: Use a disposable copy and never reuse the public key for real data. Keep the runnable steps. |

## Blinded evaluation

The [preregistration](../scripts/agent-eval/preregistration.json) froze one real task: `fort status`, listed in the original roadmap. The score is out of 10. Eight points are automated and two come from a separate judge model. A larger set needs a median improvement of at least 2 points. The hash at registration was `19de3feec913ea25e2764e4314924f0cfb53c8b133f27fe55000835967e9b1b8`.

| Condition | Treatment bytes | Scored runs | Median | Opened or auto-loaded |
| --- | ---: | ---: | ---: | --- |
| A | 55,663 | 0/3 | Not measured | Not measured |
| B | 542 | 0/3 | Not measured | Not measured |
| C | 16 | 0/3 | Not measured | Not measured |

No decision on the remaining judgment text. Dry runs built and tested the original baseline and a temporary clean commit with the new checks. Each run made sure that the three snapshots differed only in text. The common code passed the regression check and failed the seven `status` probes, as expected. The local run environment did not provide a model API for the controlled runner. The Zed subagent tool does not expose the complete requests, tool reads, or a per-trial project root. An unobserved subagent run would not prove that a model saw only its assigned text. No files are marked as never opened, and no claim is made about where text helped or hurt.

### Run the experiment

Use Linux with `bwrap`, Python 3.12 or later, Go, Make, Git, the pinned `golangci-lint`, and the official SOPS CLI. Put SOPS under `/usr` and warm the Go module cache with `make check`. Run against a clean commit that includes the enforcement changes but does not implement `fort status`. The runner uses temporary detached commits. It does not change the checkout. It hides Git history and local editor configuration from the trials.

Set `AGENT_EVAL_BASE_URL` to an OpenAI-compatible API base URL, and set `AGENT_EVAL_API_KEY`, `AGENT_EVAL_SOLVER`, and a different `AGENT_EVAL_JUDGE`. The endpoint receives selected repo contents, patches, or probe results. Review its terms before you send data. Set a provider budget for up to 324 solver requests and nine judge requests. Keep the results directory private. It contains the full model exchanges and the condition map.

Run `python3 scripts/agent-eval/run.py --code-ref HEAD --output /tmp/fort-eval-results --dry-run` to calibrate without calling a model. Use a new output directory when you run without `--dry-run`. Read `scorecard.json` and use each trial's `trace.jsonl` to make sure that all context exposure matches the protocol. The judge sees only the task, its rubric, sanitized diffs and measurements of each binary. A winning bundle does not prove that every document in it helped. Repeat with narrower conditions before attributing any gain to one document.
