# FiftyTwoLabs Forge — Repository Integration Recommendations
**Status: proposed integration guide.** Integrations are candidates and require validation, not a representation of currently supported repositories.

## Architecture and ownership
Keep the IDP separate from consuming applications. A repository should own its domain logic, tests, and approved project configuration; Forge should own the generic catalog, typed operation contracts, execution policies and evidence interface. Do not copy the entire control plane into each application, commit private credentials or make public examples depend on private services. Adopt a pinned compatible release when available.

| Repository category | Recommended technologies (adapt to existing implementation) | Suggested verification |
|---|---|---|
| Developer platform | Go, Python, TypeScript, SQL | Clean install, service registration, approved execution, security and evidence |
| AI and agent runtime | Go/Python, existing storage | Synthetic evaluation, authorization, bounded orchestration, failure/cancellation |
| Full-stack application | Existing backend, TypeScript and existing database | Integration fixtures, authentication, migrations, accessible UI |
| Data platform and analytics | Python, SQL, Spark where justified | Reconciliation, idempotency, schema, lineage and throughput |
| Cloud infrastructure | HCL, Go/Python, Rego | Plan validation, policy denials, scoped recovery and cleanup |
| Security tool | Existing implementation; Go/Python/Rego where appropriate | Least-privilege boundaries, negative tests and redacted scanner evidence |
| Public documentation/portfolio | Existing web technology or generated content | Verified release references, accessible docs, reviewed evidence only |

## Onboarding checklist
1. Confirm repository access, ownership, license, source revision, supported dependencies, and existing verification commands.
2. Sanitize configuration; exclude secrets, personal/customer data, sensitive internal endpoints and raw reports. Rotate exposed credentials separately if needed.
3. Register the repository using an approved, validated service manifest and adapter IDs.
4. Baseline its existing test/build/security checks in a disposable or otherwise suitably isolated environment.
5. Define representative synthetic scenarios, expected assertions, resource bounds and allowed operations. Never assume untrusted source is safe to execute.
6. Use bounded approved adapters and record revision, scope, outcome, measured values and limitations. Missing or skipped required checks do not pass.
7. Review evidence for disclosure risks before exporting aggregate results.
8. Maintain compatible versions, freshness, policy exceptions with expiry, and regression checks.

## Phased adoption
- **Wave 0:** validate Forge itself using a synthetic sample service and clean installation.
- **Wave 1:** adopt in a trusted reference repository using a pinned release and a generic adapter.
- **Wave 2:** add independently verified application, data, AI and security adapters.
- **Wave 3:** expand optional infrastructure integrations from local/test to explicitly approved environments.

## Safe extension boundaries
- Register approved adapter IDs rather than arbitrary command strings; enforce timeouts, output limits and isolation.
- Keep deployment plans separate from execution, resolve targets and require approvals for mutating operations.
- Maintain source and evidence provenance without transmitting private data or identities.
- Prefer existing language/tooling where appropriate. Alternate implementations need a measurable engineering reason.
- Avoid default cloud resource creation, unrestricted repository writes, and unverified compliance or performance claims.

See the companion technical architecture and technology roadmap for intended contracts and scope.
