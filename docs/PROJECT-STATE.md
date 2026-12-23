# Project state

Updated 2026-12-23 after maintainer-authorized integration of PRs #9, #10 and #12. Main merge commit `694c6d0ae55453d6b6df4e0fc444a2879d0b10a9`; exact tested tree `72207bfbdff469383b518cfb3202ae3dbb77c3e0`. Issues #2, #3 and #11 are complete and closed.

The maintainer subsequently approved PRs #13/#14/#15; main `93c5ba0730edd819e4f024b6423c97abdacac93b` includes the executor and CLI integration and Unix group lifetime fix. Issue #5 is completed and closed.

The maintainer then approved PR #16; main `7142c24e553f5f86b4870773051065e5c2c16a2d` contains registry/storage enforcement, SQLite schema 2 migration and coordinated doctor diagnostic. Exact tested tree `c443e6559c6bbfec67fab7edea5b4611ce7e0783`. Issue #4 is complete and closed. PR #17 was closed as superseded.

## Implemented development baseline

Go CLI with read-only doctor, portable exit codes and executable smoke tests; strict JSON service manifest; embedded Python standard-library SQLite bridge with validated payloads, transactional migration and verified private v1 backups; approved sample scaffold and bounded sample verification; durable evidence/status and sanitized export. Versioned service, adapter request/response and evidence v1/v2-draft schemas with synthetic fixtures and contract tests. Go 1.27.5 minimum (ADR 0002), validator test-only, no third-party Go runtime modules. This is 1.0.0-dev, not production-ready or a stable release.

## Verification

[Post-merge CI run 51324649758](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51324649758): all four Windows/Ubuntu and Python 3.10/3.13 jobs succeeded, including pinned Go toolchain, module checks, formatting, vet, tests, build and production/test-inclusive vulnerability checks on each OS. Prior combined exact tree run 51323106360 also passed all four. See [integration handoff](handoffs/11-codex.md) for detailed results, resolved Windows newline issue and limitations. Post-merge run [51439274142](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51439274142) for #13 passed all four jobs. Post-merge [51440904984](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51440904984) passed all four jobs for #16; independent review no findings, test-inclusive scans passed. No live database was migrated. This does not establish production readiness.

## Remaining work

- Issue #4: completed; see [Codex handoff](handoffs/4-codex.md).
- Issue #5: completed; bounded execution, evidence validation/redaction and CLI wiring integrated. See [Claude handoff](handoffs/5-claude.md).
- Issue #6: Codex, scaffold safety and end-to-end tests, now unblocked. Issue #7 follows #6.
- Issue #18: Claude, hard-kill stale run recovery needs coordinated truthful representation; no fake source fingerprint, automatic age-only cancellation, or success inferred from missing evidence.

See [roadmap](ROADMAP.md), [startup prompts](runbooks/agent-startup.md), [contract decision](decisions/0001-contract-versioning.md) and [Go decision](decisions/0002-minimum-go-version.md). Use issue ownership and isolated worktrees. Maintainer approves merges and live resource changes.
