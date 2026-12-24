# Issue 7 — Codex release build handoff

ADR 0004 part 2, branch `feat/codex-7-release`, base `01132a3f44b6c0efc19981dcb684300d7d3e0b42`. Maintainer deferred `deploy apply` to after v1.0. Claude owns plan/recovery; Codex owns this build lane. No cluster, tag, publishing, credential or dependency changes.

Implementation: Go standard-library release builder produces four Windows/Linux amd64/arm64 ZIPs with deterministic ordering/time/mode, source revision/toolchain and packaged committed Apache/third-party notices. Clean committed source, exclusive output and binary build metadata checks; checksum manifest is last. CI uses pinned actions, read-only permissions, two builds, checksum/notice/member verification and same archived binary smoke on Windows/Linux. Arm64 is cross-build only. Artifacts unsigned and time-limited; final release SBOM, artifact scan, legal review and maintainer publishing approval remain gates. See README.

Verification: pending exact-head local and hosted runs; record results on PR review thread and in overnight report. No merge or tag approved here.
