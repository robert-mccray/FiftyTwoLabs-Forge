# Project state — release readiness

Reviewed 2026-12-23 against `main` at `c3c8132a229b26b7646a4117bcbcf7aa2beac952` (tree `25ef50f8e4cf2ee2b4417885370db7bc70fd1ccc`). This snapshot records observed implementation and outstanding release gates; live issue/PR status on GitHub remains authoritative. The CLI is still `1.0.0-dev`. No public release or tag is implied.

## Integrated milestones

| Issue | Result | Integrated PRs |
|---|---|---|
| #2, #3, #11 | CLI/CI, versioned contracts, approved Go 1.27.5 minimum and test-only validator | #9, #10, #12 |
| #5 | Bounded executor and CLI, Unix group-lifetime fix | #13, #14, #15 |
| #4 | Validated registry, SQLite schema 2 transactional migration with verified private v1 backup | #16 |
| #6 | Pinned-root sample scaffold, template validation and executable lifecycle tests | #20 |
| #18 | Explicit interrupted-run recovery with OS lease and verified precondition facts; independently reviewed, closed #18 | #19 |
| #22 | Apache-2.0 selection, canonical license and third-party notices | #23 |
| #7 | Read-only local deployment planning; release builder, committed-source isolation, SPDX SBOM and binary scanning | #21, #24, #25, #27, #28, #29 |

The maintainer deferred `deploy apply` to after v1.0 in #25. Plans do not contact a cluster and cannot prove that a loopback endpoint is genuinely a disposable Kind cluster. No live resource has been changed. Recovery is explicit; legacy records or a changed embedded template may remain unrecoverable. SQLite schema 2 cannot be read by an older binary; retain the verified v1 backup. See [storage handoff](handoffs/4-codex.md), [recovery decision](decisions/0003-interrupted-run-recovery.md), [deploy/release decision](decisions/0004-local-deploy-and-release.md), and [licensing decision](decisions/licensing.md).

## Verification evidence

- Early main CI: [51324649758](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51324649758) (#2/#3/#11), [51439274142](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51439274142) (#5), [51440904984](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51440904984) (#4), [51442206609](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51442206609) (#6 exact head) and [51451980655](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51451980655) (#18 exact head) succeeded. Independent review and known limitations are recorded in issue/PR threads.
- Current `c3c8132` main [foundation CI 51471967785](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51471967785) and [release CI 51471967817](https://github.com/robert-mccray/FiftyTwoLabs-Forge/actions/runs/51471967817) succeeded. Four target archives built reproducibly with SPDX SBOMs, SHA256SUMS, license/notices and binary scans. Windows/Linux amd64 `version` and `doctor` passed from the downloaded archives. ARM64 is cross-compiled, not runtime-tested. No signing, stable publication, or production readiness is established.
- Codex independently downloaded the exact hosted main artifact `17720458100`, verified GitHub digest and archive membership, rechecked all four checksums and SBOM bindings, reran all four binary vulnerability scans (no findings), and ran the extracted Windows amd64 CLI. Local Windows Git clone test was blocked by sandbox MSYS process restriction; hosted reproducibility checks passed. Inspection/reverification of #4/#7/#18 on current main passed all 13 storage tests, deployment and recovery tests, contract/integration tests, and build; Windows symlink tests may skip when privilege is unavailable; Linux CI supplies link coverage. No actual database is used.

## Remaining release gates

- #7 remains open. Claude owns the follow-up to #28 (ambient Git hooks/filters in local checkout) and #29 (Unicode 17 data notice) and `v1.0.0-rc.1` version preparation. Codex independently reviews each fix. Neither previously merged PR should be reverted; public release waits for disposition of these P2 findings and final exact-head verification.
- P3 precision: read-only `deploy plan` does not create or migrate a Forge-default database or change rows. An externally enabled SQLite WAL journal can create `-wal`/`-shm` sidecars during read-only access, even on refusal; no database-byte change was observed. Document the limitation rather than claiming absolute no-files-created for externally modified state. See ADR 0004.
- Check candidate revision, all four archive checksums and SBOMs, source and binary vulnerability scans, license notices, native smoke, and exact-head review/CI before requesting merge. Any tag or GitHub release publication requires separate explicit maintainer approval. No live cluster use or significant architectural change without approval.

Use the [roadmap](ROADMAP.md), [startup prompts](AGENT-STARTUP-PROMPTS.md), [parallel-development runbook](runbooks/parallel-development.md) and per-issue handoffs. Scope claims and isolated worktrees are mandatory.
