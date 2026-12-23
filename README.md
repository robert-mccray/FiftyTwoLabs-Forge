# FiftyTwoLabs Forge

**Build. Verify. Operate.**

Forge is a local-first internal developer platform for repeatable engineering workflows. The current foundation is development code (`1.0.0-dev`), not a released v1.0.0.

## Quickstart

Requirements: Go 1.23+ and Python 3.10+ with its standard SQLite library. No cloud account, paid infrastructure, Docker or Kubernetes is needed for the sample. Use a trusted local environment. Build on Windows or Linux:

```sh
go build -o forge ./cmd/forge
./forge version
./forge doctor
./forge project init --dir demo --name sample-api --owner sample-team
./forge service register --manifest demo/forge.json
./forge status
./forge verify --service sample-api
./forge evidence list
./forge status
```

On Windows PowerShell build with `go build -o forge.exe ./cmd/forge` and use `./forge.exe` in place of `./forge`. The project destination must not already exist. Run `go test ./...` and `go vet ./...` from the repository root. To export evidence, copy the run ID from the verify response:

```sh
./forge evidence show --id RUN_ID
./forge evidence export --id RUN_ID --sanitized
```

Review the export before publishing. Default state is under the OS user configuration directory, in `FiftyTwoLabs/Forge`. Set `FORGE_HOME` to use a separate private directory; never commit the resulting SQLite database.

## Architecture

The Go CLI validates a strict JSON service manifest, creates a known template, registers it in SQLite, and runs a fixed embedded Python fixture. SQLite is accessed through a bundled, fixed JSON subprocess bridge (no SQL or shell commands supplied by the manifest). The runner executes the trusted embedded sample only after its source files match the approved template hash. It does not run arbitrary repository code. Results and run lifecycle are durable; unknown, pending, skipped, failed, and errors are distinct from passing.

The fixture tests the health endpoint and missing endpoint on loopback, then measures 20 requests with four clients. Metrics are synthetic, local measurements, not production benchmarks. Sample hash is a template fingerprint, not a Git commit. Sanitized exports omit service identity and paths and include an integrity digest, not an authenticated signature.

## Scope and limitations

- Single local operator; no API, portal, remotely submitted jobs or multi-tenant identity.
- Sample template only. Project edits deliberately block the bundled verifier; approved extensible adapters remain future work.
- Python is required for SQLite and verification. A native Go SQLite driver can be evaluated later; no third-party Go dependencies in this iteration.
- Run history lists the latest 1,000 runs; interrupted hard-killed runs remain pending until a future recovery feature. Freshness is 24 hours.
- Container instructions are examples; Kubernetes plan/apply, scanners, SBOM, monitoring, complete evidence contracts and release artifacts are pending. No cloud operations are implemented.
- This is not a sandbox for hostile source, not an independent security audit, and not a claim of production readiness. Keep the state directory private.

See [foundation notes](docs/v1-foundation.md) and the architecture docs. License selection and release review are pending.

## Working with coding agents

- [Shared engineering instructions](AGENTS.md) and [Claude instructions](CLAUDE.md)
- [Project state](docs/PROJECT-STATE.md) and [engineering roadmap](docs/ROADMAP.md)
- [Agent startup prompts](docs/runbooks/agent-startup.md)
- [Parallel development runbook](docs/runbooks/parallel-development.md) and [handoff template](docs/handoffs/TEMPLATE.md)
- [Contract versioning and test dependency decision](docs/decisions/0001-contract-versioning.md)
