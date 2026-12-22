# FiftyTwoLabs Forge — Technology and Contributor Learning Roadmap
**Status: proposed technology direction.** These are planned capabilities and learning opportunities, not statements that Forge has shipped them.

Forge uses languages according to engineering responsibility. Keep existing working code when appropriate, prefer narrow interfaces, and avoid adding languages solely for variety.

| Language | Responsibilities |
|---|---|
| Go | CLI, core services, job lifecycle, local API, infrastructure integrations |
| Python | Verification, benchmark fixtures, data and AI evaluation adapters |
| TypeScript | React developer portal, API client, accessible evidence views |
| SQL | Service registry, audit/run history and evidence queries |
| HCL | Optional infrastructure-as-code configuration and modules |
| Rego | Optional policy-as-code decisions and deny/allow tests |
| PowerShell/Bash | Installation, diagnostics and CI automation |
| YAML/JSON | Validated manifests, workflows and contracts |
| Rust | Future elective if profiling justifies a systems utility |
| C#/.NET | Optional enterprise integration where warranted |

## Release progression
| Target | Technology focus | Learning outcomes |
|---|---|---|
| v1.0 foundation | Go, Python, SQL, shell, YAML | CLI commands, schema validation, persistence, bounded adapter execution and synthetic fixture evidence |
| v1.1 self-service | Go HTTP, React/TypeScript, SQL | Local authorization, plan/approve, concurrent job lifecycle, accessible UI, migration and cancellation |
| v1.2 proposed | HCL, Rego, Go | Infrastructure modules, plan-first workflows, deny rules and environment safeguards |
| v1.3+ exploratory | Advanced Go, Python, SQL | Scheduling, regression detection, recovery, observability and release assessments |
| Future | Optional Rust | Profile equivalent workloads, explain memory/concurrency tradeoffs, adopt only with benefit |

## Contributor practice by language
- **Go:** write typed commands, table-driven tests, error wrapping, context deadlines, bounded worker pools and transactional state transitions. Test invalid manifests, cancellation and wrong-context deployment. Avoid arbitrary shell execution.
- **Python:** implement schema-valid structured adapters; distinguish assertions from process errors; test redaction, fixtures, failure paths and reconciliation. Keep datasets synthetic in public examples.
- **TypeScript:** design typed API contracts, loading/error/empty states, accessible forms and session-aware operation requests; test denied actions and disconnects. Authorization remains server-side.
- **SQL:** model normalized catalog, jobs and evidence; enforce relationships, idempotency, indexes, migrations and backup/restore. Unknown or stale evidence is not success.
- **HCL/Rego:** use local/test plans, narrowly scoped resources and policy test cases including denials. No automatic paid cloud provisioning.
- **Shell:** use robust quoting, exit codes, explicit working directories and predictable cleanup; never log credentials.
- **Rust:** learn ownership, borrowing and profiling with a bounded utility before evaluating integration. Avoid gratuitous rewrites.

## Demonstrate a complete engineering skill
1. Implement a narrow feature and document its contract.
2. Write success and negative tests.
3. Trigger and diagnose a deliberate failure.
4. Measure reproducible behavior with a stated environment, fixture and limitation.
5. Explain architecture, permission boundaries and tradeoffs in a concise decision record.

These activities exercise platform engineering, cloud engineering, DevSecOps, data/AI integration, full-stack development and reliability engineering. Public evidence should cite verified commits and runs, identify local/synthetic scope and avoid unsupported production or certification claims.
