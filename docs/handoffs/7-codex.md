# Issue 7 — Codex release build handoff

ADR 0004 part 2, branch `feat/codex-7-release`, base `01132a3f44b6c0efc19981dcb684300d7d3e0b42`. Maintainer deferred `deploy apply` to after v1.0. Claude owns plan/recovery; Codex owns this build lane. No cluster, tag, publishing, credential or dependency changes.

Implementation: Go standard-library release builder produces four Windows/Linux amd64/arm64 ZIPs with deterministic ordering/time/mode, source revision/toolchain and packaged committed Apache/third-party notices. Clean committed source, exclusive output and binary build metadata checks; checksum manifest is last. CI uses pinned actions, read-only permissions, two builds, checksum/notice/member verification and same archived binary smoke on Windows/Linux. Arm64 is cross-build only. Artifacts unsigned and time-limited; final release SBOM, artifact scan, legal review and maintainer publishing approval remain gates. See README.

Verification: pending exact-head local and hosted runs; record results on PR review thread and in overnight report. No merge or tag approved here.

## Integrated release audit and documentation refresh (2026-12-23)

PR #27 merged; #28 and #29 add the committed-source clone/explicit embedded assets, SPDX 2.3 binaries, Go notices and final-bin vulnerability scans. Main `c3c8132` passed foundation CI 51471967785 and release CI 51471967817. Codex independently downloaded actual artifact 17720458100, checked its GitHub SHA-256, verified all four archive checksums/members/notices/SBOM bindings, reran binary govulncheck with no vulnerabilities found, and native Windows amd64 version/doctor passed. Local full rebuild blocked by sandbox MSYS Git process restriction; hosted two-build reproducibility succeeded. Arm64 is cross-build only. See #28/#29 reviews and #7 thread for exact findings and verified evidence.

Current main integration: all 13 storage tests, infra and synthetic real-kubectl checks, deploy plan, contract/integration, six hard-kill cases, recovery refusals and lease/evidence tests passed on Windows Go 1.27.5. Link test skipped locally (Windows privilege); hosted Linux CI passed. #19 recovery was independently reviewed post-merge; no blocking findings, #18 closed. WAL sidecar behavior documented as P3 limitation, no actual state changed. #7 remains open for P2 Git isolation, Unicode notice, RC version and exact-head review/CI; Claude owns those code/version fixes, Codex integration docs and review. No publication, merge or tag performed in this workstream.
