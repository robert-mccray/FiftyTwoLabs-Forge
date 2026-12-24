# FiftyTwoLabs Forge — Technical Architecture
**Status: proposed design.** This document describes the intended architecture and release boundaries, not shipped functionality.

## 1. Purpose and scope
Forge is a local-first internal developer platform (IDP) for registering services, scaffolding projects, running approved verification, evaluating security, optionally deploying to a dedicated local Kubernetes cluster, and inspecting engineering evidence.

The first release targets an independent, single-operator local installation. The developer portal follows in v1.1. Users should not need an account, credential or configuration belonging to any other research environment. Use synthetic examples; keep deployment-specific configuration and credentials outside source control.

## 2. Architecture and evolution
```mermaid
flowchart TD
  DEV[Developer or operator]
  CLI[Forge CLI - Go]
  UI[Developer portal - React and TypeScript; v1.1]
  API[Local control plane - Go; v1.1]
  CORE[Go application services and authorization]
  CAT[Service registry and template catalog]
  JOB[Bounded job executor and policy gate]
  GOW[Go infrastructure adapters]
  PY[Python verification and evaluation adapters]
  K[Dedicated Kind / local containers]
  GH[GitHub metadata and approved workflows; v1.1]
  DB[(SQLite local state)]
  ART[Versioned artifact and evidence store]
  OBS[Prometheus and Grafana]
  POL[Policy-as-code and IaC adapters; v1.2]
  DEV --> CLI
  DEV --> UI
  UI --> API
  API --> CORE
  CLI --> CORE
  CORE --> CAT
  CORE --> JOB
  CAT --> DB
  JOB --> DB
  JOB --> GOW
  JOB --> PY
  JOB --> ART
  GOW --> K
  GOW --> GH
  JOB --> POL
  ART --> OBS
  DB --> OBS
```

**v1.0:** CLI calls Go application services in-process; no always-on server or web portal required. SQLite and local evidence files suffice for a single-user installation. Reuse selected Python verification logic through a versioned adapter protocol. Optional local Kind and monitoring components activate only when the developer opts in.

**v1.1:** add a loopback-bound Go API, local authenticated React/TypeScript portal, approved job queue, cancellation and audit records. API and CLI share the same domain services, authorization and validation rather than reimplementing operations. Local operator is not a multi-tenant identity model.

**v1.2+:** optional HCL/Terraform infrastructure adapters, Rego policies, environment promotion and GitOps. Evaluate durable queue, PostgreSQL and distributed workers only when concurrency, recovery or shared access requirements justify them. Rust is optional future work, not a dependency of v1.0/v1.1.

## 3. Technology choices and rationale
| Layer | Proposed implementation | Why / guardrails |
|---|---|---|
| CLI | Go, Cobra (evaluate dependency) | Portable versioned binary; typed command flags, cancellation and error handling. Not a reason to rewrite all working Python. |
| Application/core | Go standard library, narrow interfaces | Registry, scheduler, adapter bindings, validation and authorization; process boundary where necessary. |
| Developer portal | React + TypeScript; v1.1 | Typed contracts, service catalog, run status and evidence UI. No direct privileged browser commands. |
| API | Go HTTP + versioned JSON REST; v1.1 | Clear contract, status errors and authorization; defer gRPC until interservice need. |
| Verification/evaluation | Python 3, standard library where practical | Reuse reproducible data/AI/load/security fixtures; optional pinned environments. |
| State | SQLite and versioned migrations | Local catalog, run metadata, approvals and audit; serialized writes/transaction integrity. Review driver/build portability. |
| Artifacts | Local files + checksummed metadata | Version, source revision, run ID, workload, result, scope; review/redact prior to export. |
| Local workloads | Docker + Kind, kubectl or Go client | Explicit dedicated context, isolation and bounded operations; no default cloud provisioning. |
| Security | Approved external scanners, normalized findings, basic gate | Redact and distinguish tool error from finding/skip. Missing required tool is not a pass. |
| IaC and policy | HCL/Terraform, Rego/OPA later | Plan-first, narrowly scoped approvals and test cases; initial version may use typed basic policy config. |
| Observability | Structured logs; Prometheus/Grafana optional | Run counters, durations, errors, freshness; avoid unbounded labels or sensitive identifiers. |
| CI/release | GitHub Actions, pinned dependencies, isolated runners | Unit/integration tests, build, scan, SBOM, checksums and exact validated release tag. |

## 4. Proposed repository layout
```text
FiftyTwoLabs-Forge/
  cmd/forge/                # Go CLI entry point
  cmd/forge-server/         # v1.1 local API entry point
  internal/
    catalog/                # registry and manifests
    scaffold/               # approved templates, safe filesystem writes
    execution/              # fixed adapter registry, timeout/cancel
    policy/                 # gates and approvals
    evidence/               # validation, redaction and export
    storage/                # SQLite implementation, migrations
    infrastructure/         # dedicated local deployment operations
    api/                    # v1.1 REST handlers
    auth/                   # v1.1 local operator authorization
  adapters/python/          # pinned Python verification adapters
  contracts/                # versioned JSON schemas and API definition
  templates/                # review-approved synthetic sample service
  examples/                 # public synthetic manifests and fixtures
  web/                      # v1.1 React portal
  monitoring/               # sample dashboards and local scrape config
  migrations/               # ordered, tested schema changes
  tests/                    # contract, integration, end-to-end fixtures
  docs/                     # public-safe runbooks and ADRs
  .github/workflows/
  README.md
  CHANGELOG.md
  SECURITY.md
  CONTRIBUTING.md
  LICENSE                   # only after owner/license review
  go.mod
```
This is an initial layout, not an assertion that any directory already exists. Keep private profiles and generated state out of source control.

## 5. Domain model
| Entity | Required data / invariant |
|---|---|
| Service | Stable ID, name, owner, repo reference, template/version, adapter allowlist; path authorized locally |
| Environment | ID, type, approved target/context, safety guard; never implicitly production |
| Template | ID, version, input schema, approved artifact hash, output constraints |
| Job | ID, service ID, operation, adapter/version, target, source revision, requested identity, timestamps, state |
| Approval | Job/plan ID and hash, operator, decision, time/expiry; invalidated when plan changes |
| Evidence | Unique run ID, job ID, schema version, commit, test mode, measurements/units, outcome and limitation, artifact hash |
| Finding | Scanner, advisory identifier, severity, scope, status, revision, exception expiry if accepted |
| Audit event | Actor, operation, resource, decision and time; avoid storing sensitive payloads |

Separate job lifecycle from evidence outcome: **queued → running → succeeded/failed/cancelled**, with **awaiting_approval** before privileged execution; blocked, expired and rejected operations must never execute. Evidence outcomes distinguish passed, failed, skipped, pending/unknown and operational error. No data must not count as passed. A successful process exit is only one signal, not proof that assertions passed.

SQLite schema must support foreign keys, idempotency for request/run IDs, transactional status transitions and versioned migration tests. Keep raw output out of public exports and set explicit local retention. Store secrets in environment/OS-protected stores, not the database. Back up before migrations, test restoration.

## 6. Integration contracts
These examples are proposed interfaces to implement and verify; not working commands yet.

```yaml
schemaVersion: forge.service/v1
name: sample-api
owner: sample-team
source: .
template: sample-http-service@1
adapters:
  - unit-test@1
  - synthetic-load@1
  - dependency-scan@1
environment: local
```

Proposed CLI surface:
- forge version / doctor
- forge service register / list / show
- forge project init --template sample-http-service
- forge verify --service sample-api
- forge deploy plan --service sample-api --environment local
- forge deploy apply --plan ID
- forge evidence list / show / export --sanitized
- forge status

Adapter request and response use versioned structured JSON with operation, source revision, run ID, bounded configuration, timeout and expected result. Execute a known adapter ID from the bundled/approved registry, not an arbitrary shell command supplied by a manifest or UI. Spawn fixed argument arrays without shell interpolation; define work directory, environment allowlist, output limit, timeout, cancellation and exit/status mapping. Use temporary directories or disposable containers for code under test, and treat untrusted projects as unsafe outside isolation. Do not pass secrets to generic workers. Validate and redact the output before indexing.

The Go CLI works without the dashboard. v1.1 REST target endpoints (planned):
| Endpoint | Method | Scope |
|---|---|---|
| /api/v1/health | GET | Minimal availability only |
| /api/v1/services | GET, POST | Authorized read/register |
| /api/v1/templates | GET | Approved version list |
| /api/v1/plans | POST | Preview a bounded operation |
| /api/v1/jobs | GET, POST | List or request approved jobs |
| /api/v1/jobs/{id}/approve | POST | Operator approval tied to plan hash |
| /api/v1/jobs/{id}/cancel | POST | Owner/operator permission |
| /api/v1/evidence | GET | Sanitized scoped evidence |
| /api/v1/scorecards | GET | Freshness and gate outcome |
| /api/v1/audit | GET | Operator-only |

Use explicit error codes and bounded pagination. Persist request IDs to support safe retries; never automatically repeat a mutating operation with unknown completion. Authentication and authorization are server-side, including browser-origin/CSRF protections appropriate to the chosen auth mechanism.

## 7. End-to-end flows
### Foundation: register and verify
1. Developer installs the pinned binary/dependency profile and runs doctor.
2. Validated manifest is registered; template version and adapter identities are resolved.
3. Verification runs in a bounded workspace; record source revision, fixture and runtime.
4. Adapter emits structured results; schema checks and secret redaction occur.
5. Forge records status and evidence; gate uses documented thresholds and freshness.
6. Operator exports sanitized results with scope and limitations.

### Deployment: plan then apply
1. Generate a proposed local deployment plan without mutation; resolve the target and template checksum.
2. Reject non-dedicated or unknown Kubernetes contexts and insecure configuration.
3. Require explicit operator approval of the exact plan hash and expiry.
4. Revalidate target and permissions at apply; use only known resource operations.
5. Collect readiness/recovery evidence; confirm rollback if failure occurs; clean up only owned fixtures.
6. Record failure and remaining actions accurately; preserve logs locally under retention policy.

## 8. Security and trust boundaries
- User/browser → authenticated control plane; trust only server-verified actor and scoped permissions. Bind local service to loopback by default.
- Control plane → adapter process; allowlisted operation and fixed argv, bounded resource/time limits, sanitized outputs, isolated test data; never generic remote command execution.
- Adapter → container/Kubernetes; context, namespace and ownership checks; distinguish plan from apply. No host mounts or privileged containers by default.
- Control plane → GitHub; read-only metadata unless narrowly scoped dispatch is specifically approved. Not arbitrary branch writes.
- Local evidence → public exports; redact internal paths, raw scanner output, customer identifiers, credentials and private endpoints. Publish only after explicit review.
- Supply chain: lock dependencies, scan tracked files and history, create SBOM, verify checksums/tags, document exceptions and disclosures. Separate credential revocation from cleanup.
- No multi-tenant or compliance/HA claims. Threat model/test denied actions, path traversal, malformed payloads, cancelled jobs, wrong cluster context, secret leakage, stale approval and doubled request.


## 9. Release verification
| Release | Acceptance evidence |
|---|---|
| Foundation v1.0 | Independent installation, validated manifests, reproducible sample verification, explicitly scoped local deployment, scanner/fixture outcomes, redacted evidence, documented prerequisites, reviewed license and artifact checksums |
| Self-service v1.1 | Local authentication and authorization, plan/apply, denial and cancellation tests, upgrade from v1.0, onboarding demo and regression suite |
| Later integrations | Provider-specific safety tests, policy decisions, resource ownership and cost review; no implicit production provisioning |

Test tiers: unit, contract, integration, end-to-end, security, upgrade and rollback. Evaluate dependencies for provenance and compatibility and scan release artifacts before publication. Record test scope, version, measurements and known limitations. A skipped or missing required check cannot pass a release gate. No compliance, production performance, or availability claims are implied.

The maintainer decided on 2026-12-24 that v1.0 covers the outcomes of the built-in fixture only. Scanner results as Forge evidence, metrics and dashboards move to v1.1, and `deploy apply` was already moved to a later release. Forge's own source and release files are scanned in CI.

## 10. Architectural decisions to evaluate
- Go-first CLI and core; Python for approved verification adapters.
- SQLite local state and versioned evidence files first; distributed state only when justified by measured requirements.
- Independent public-facing product with versioned extension contracts.
- Explicit permission boundaries, bounded execution and plan/apply approval.
- Additive schema evolution and compatibility tests.
- Local React developer portal and authenticated Go API in v1.1.
- Optional infrastructure-as-code and policy adapters in later releases.
