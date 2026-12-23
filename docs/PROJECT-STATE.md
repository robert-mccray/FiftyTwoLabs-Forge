# Project state

Updated 2026-12-23 after maintainer-authorized integration of PRs #9, #10 and #12. Main merge commit `694c6d0ae55453d6b6df4e0fc444a2879d0b10a9`; exact tested tree `72207bfbdff469383b518cfb3202ae3dbb77c3e0`. Issues #2, #3 and #11 are complete and closed.

The maintainer subsequently approved PRs #13/#14/#15; main `93c5ba0730edd819e4f024b6423c97abdacac93b` includes the executor and CLI integration and Unix group lifetime fix. Issue #5 is completed and closed.

## Implemented development baseline

Go CLI with read-only doctor, portable exit codes and executable smoke tests; strict JSON service manifest; embedded Python standard-library SQLite bridge; approved sample scaffold and bounded sample verification; durable evidence/status and sanitized export. Versioned service, adapter request/response and evidence v1/v2-draft schemas with synthetic fixtures and contract tests. Go 1.27.5 minimum (ADR 0002), validator test-only, no third-party Go runtime modules. This is 1.0.0-dev, not production-ready or a stable release.

## Verification

[Post-merge CI run 51324649758](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51324649758): all four Windows/Ubuntu and Python 3.10/3.13 jobs succeeded, including pinned Go toolchain, module checks, formatting, vet, tests, build and production/test-inclusive vulnerability checks on each OS. Prior combined exact tree run 51323106360 also passed all four. See [integration handoff](handoffs/11-codex.md) for detailed results, resolved Windows newline issue and limitations. Post-merge run [51439274142](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51439274142) for #13 passed all four jobs. This does not establish production readiness.

## Remaining work

- Issue #4: Codex, registry and SQLite persistence enforcement, tested migration and storage lifecycle.
- Issue #5: completed; bounded execution, evidence validation/redaction and CLI wiring integrated. See [Claude handoff](handoffs/5-claude.md).
- Issues #6/#7: end-to-end expansion, optional local deployment and release gates, dependent on #4/#5.
- Issue #18: hard-kill stale run recovery needs coordinated truthful representation; no fake source fingerprint, automatic age-only cancellation, or success inferred from missing evidence.

See [roadmap](ROADMAP.md), [startup prompts](runbooks/agent-startup.md), [contract decision](decisions/0001-contract-versioning.md) and [Go decision](decisions/0002-minimum-go-version.md). Use issue ownership and isolated worktrees. Maintainer approves merges and live resource changes.
