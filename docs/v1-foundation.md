# Forge v1.0 foundation — current implementation scope

| Milestone | Observed scope at RC `33f8761` |
|---|---|
| F02 | Strict JSON manifest and versioned service/adapter/evidence contracts and test fixtures; no arbitrary adapters |
| F10 | Go CLI, version, read-only doctor, documented prerequisites; v1.0.0-rc.1 pre-release published; stable publication pending |
| F11 | Durable SQLite schema 2 catalog, checked manifests, duplicate ID denial, transactional v1 migration and verified backup |
| F12 | Approved embedded sample, exclusive scaffold writes and template validation; no arbitrary repository code |
| F13 | Bounded synthetic verification, timeout/output limits, durable outcomes; explicit OS-lease recovery with limitations |
| F14–F15 | Dedicated local Kind plan-only command, wrong-context refusal, SPDX SBOM and packaged binary scans; live apply deferred |
| F16 | Basic status/freshness and redacted export; metrics/dashboard integration pending |
| F17–F18 | Windows/Linux CI, four-target reproducible unsigned archives, checksums, Apache-2.0 notices and smoke tests; pre-release tag published; additional hardening and stable release pending |

## Decisions and limits

- Go standard-library CLI, Go 1.27.5 minimum; test-only JSON Schema validator, no third-party Go runtime modules.
- Strict JSON rather than YAML for service manifests; no manifest-supplied commands.
- SQLite schema 2 with transactional writes, unique services/runs, foreign keys and guarded terminal transitions. The embedded Python standard-library driver is behind a narrow Go storage boundary. Retain verified pre-upgrade v1 backups; older binaries cannot open schema 2. Do not restore into live state.
- Approved fixture execution is bounded and isolated but not an OS sandbox for untrusted code. Evidence is synthetic, not a production benchmark. Interrupted-run recovery requires a demonstrably abandoned local lease and matching facts; never invent a passing result or infer cleanup of descendants.
- Deployment planning reads existing current-schema state and local kubeconfig only; it never contacts a cluster or changes registered data. Externally enabled WAL mode can create SQLite sidecars during reads. No apply command is part of v1.0.
- Release archives have SPDX SBOM, packaged notices and checksums. CI scans source/test dependencies and packaged binaries, rebuilds for reproducibility and tests unpacked Linux/Windows amd64. ARM64 is only cross-built; archives are unsigned. The maintainer published [v1.0.0-rc.1](https://github.com/robert-mccray/FiftyTwoLabs-Forge/releases/tag/v1.0.0-rc.1), not a stable release. See [project state](PROJECT-STATE.md) for remaining release gates.

## Learning exercise

1. Trace `cmd/forge/main.go` through catalog validation and the SQLite bridge.
2. Read the migration and guarded update in `internal/storage/bridge.py`. Explain why a duplicate ID or second finish cannot succeed.
3. In a disposable `FORGE_HOME`, run the golden path, modify the sample and verify again. Explain why Forge records skipped rather than executing altered code.
4. Inspect the timeout, recovery and evidence tests; distinguish job state, outcome and actual process cleanup.
5. Inspect a release archive, verify its SHA-256 and SBOM binding, and trace why deployment planning cannot apply a resource.
