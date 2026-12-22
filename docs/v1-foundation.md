# Forge v1.0 foundation - first implementation

| Milestone | Current scope |
|---|---|
| F02 | Strict JSON manifest and typed evidence; adapter and deployment contracts incomplete |
| F10 | Go build, version, doctor, documented prerequisites; release packaging pending |
| F11 | Durable SQLite catalog, strict manifest and duplicate-ID denial |
| F12 | Approved sample HTTP project with tests and Dockerfile; container build/CI verification pending |
| F13 | Fixed synthetic verification, timeout, bounded output, durable outcomes; arbitrary consumer adapters not enabled |
| F14-F15 | Pending: dedicated Kind, approved deployment/recovery, scanner/SBOM gates |
| F16 | Basic status, freshness and redacted export; metrics/dashboard integration pending |
| F17-F18 | CI workflow added; complete release acceptance, provenance/license and public tag pending |

## Decisions

- Go standard library CLI instead of introducing a new CLI dependency.
- Strict JSON rather than YAML for this milestone; no manifest-supplied commands.
- SQLite schema v1 with transactional writes, unique services/runs, foreign keys and guarded terminal transitions. The Python standard library driver is behind a narrow Go storage boundary; future native driver must preserve the SQL schema and run migration tests.
- Embedded approved fixture runs with isolated Python mode, fixed argv, bounded output and timeout, a temporary working directory, and a reduced environment. This is **not** OS security isolation. Only bundled source is executed.
- No private lab assets or outputs imported; sample template and fixture are newly authored.
- GitHub CI is configured for Linux and Windows; only observed runs establish compatibility.

## Learning exercise

1. Trace the command from `cmd/forge/main.go` to catalog validation and storage.
2. Read the migration and guarded update in `internal/storage/bridge.py`. Explain why a duplicate ID or second finish cannot succeed.
3. Run the golden path. Change the generated app, verify again, and explain why Forge records skipped with a failing exit code instead of executing altered code.
4. Inspect the timeout test, the evidence metrics and the difference between job state and outcome.
5. Before extending to actual projects, design a constrained adapter contract with source revision, isolation and approval requirements.
