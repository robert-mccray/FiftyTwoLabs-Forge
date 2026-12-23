# Project state

Updated 2026-12-23 after maintainer-authorized PR #1 integration (merge commit `75f338c343ca76182c7fbd4aae7220ac94ad6e24`, tested foundation head `db25a911fc5acd957bf3f14a9008fe854e6d8f7f`). PR #8 reconciles the shared engineering workflow with the foundation and is documentation/process-only.

## Implemented development baseline

Go CLI, strict JSON service manifest, embedded Python standard-library SQLite bridge, approved sample scaffold, bounded sample verification, durable evidence/status, sanitized export, and Windows/Linux CI. See [foundation notes](v1-foundation.md). This is 1.0.0-dev, not production-ready or a stable release.

## Verification

Foundation GitHub Actions run 51141332281 reported success. Local Windows Go vet/test/build and source-based version/doctor checks passed; Linux golden-path verification was reported in the contract gap assessment. A prior standalone Windows smoke invocation failed; distinguish that from the successful source-based checks. The reconciled documentation commit has not been independently runtime-tested on GitHub yet.

## Remaining work

Issue #2: read-only doctor, CLI/exit-code tests and CI hardening. Issue #3: versioned service, adapter and evidence schemas, fixtures and Go contract tests. Issues #4/#5 own durable state/outcome and adapter validation enforcement. Issues #6/#7 cover end-to-end expansion, optional local deployment and release gates. No general-purpose adapter execution, production deployment or release approval.

See [roadmap](ROADMAP.md), [startup prompts](runbooks/agent-startup.md), and [contract decision](decisions/0001-contract-versioning.md). Review and claim issues before work. Each agent uses its own worktree, runtime state and handoff. The integration owner records verified merges, revisions, exact checks, blockers and next milestone. No automatic merges.
