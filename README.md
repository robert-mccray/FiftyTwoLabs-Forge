# FiftyTwoLabs Forge

**Build. Verify. Operate.**

Forge is a local-first internal developer platform for repeatable engineering workflows. The current version is 1.0.0. Published versions are on the [releases page](https://github.com/robert-mccray/FiftyTwoLabs-Forge/releases).

## Quickstart

First [install Forge](docs/INSTALL.md) from a release archive. You need Python 3.10+ with its standard SQLite library. No cloud account, paid infrastructure, Docker or Kubernetes is needed for the sample. Use a trusted local environment. In the folder with the program, run:

```sh
./forge version
./forge doctor
./forge project init --dir demo --name sample-api --owner sample-team
./forge service register --manifest demo/forge.json
./forge status
./forge verify --service sample-api
./forge evidence list
./forge status
```

On Windows PowerShell, use `./forge.exe` in place of `./forge`. The project destination must not already exist. The guide also covers [upgrading, removing and known limits](docs/INSTALL.md#upgrade). To export evidence, copy the run ID from the verify response:

```sh
./forge evidence show --id RUN_ID
./forge evidence export --id RUN_ID --sanitized
```

### Build from source

With Go 1.27.5 or later, run `go build -o forge ./cmd/forge` from the repository root, or `go build -o forge.exe ./cmd/forge` on Windows. Run `go test ./...` and `go vet ./...` to check a change.

### CLI diagnostics and exit codes

Run `forge help`, `forge --help`, or `forge -h` for the command list. `forge version` and help do not require Python or local state. `forge doctor` checks the Python 3.10+ interpreter and SQLite library, reports optional tool presence and the supported state schema, and does not create, open, migrate, or validate a Forge database (`state_inspected: false`). Optional tools are not required for the sample.

| Exit code | Meaning |
|---|---|
| 0 | Command succeeded |
| 1 | Operational failure, failed verification, or missing required prerequisite |
| 2 | Invalid command or arguments |

Malformed command shapes are rejected before opening local state. Errors are printed to stderr; verification can also emit a structured non-passing result to stdout. When verification does not pass, stderr names the reason, such as `timeout`, `output_limit` or `assertion_failed`. Ctrl+C stops the sample and records the run as cancelled. On Unix, SIGTERM does the same; this has not been tested on Windows. CI runs uncached Go tests (including a compiled executable smoke test), LF-normalized formatting, vet, Python sample tests and builds on Windows/Linux with the exact Go 1.27.5 security patch and Python 3.10/3.13. CI verifies modules with normal checksums and scans production and test dependency graphs with pinned govulncheck v1.11.0 on both operating systems. The compiled runtime must contain no third-party Go modules.

Review the export before publishing. Default state is under the OS user configuration directory, in `FiftyTwoLabs/Forge`. Set `FORGE_HOME` to use a separate private directory; never commit the resulting SQLite database.

## Architecture

The Go CLI validates a strict JSON service manifest, creates a known template, registers it in SQLite, and runs a fixed embedded Python fixture. SQLite is accessed through a bundled, fixed JSON subprocess bridge (no SQL or shell commands supplied by the manifest). The runner executes the trusted embedded sample only after its source files match the approved template hash. It does not run arbitrary repository code. Results and run lifecycle are durable; unknown, pending, skipped, failed, and errors are distinct from passing.

The fixture tests the health endpoint and missing endpoint on loopback, then measures 20 requests with four clients. Metrics are synthetic, local measurements, not production benchmarks. Sample hash is a template fingerprint, not a Git commit. Sanitized exports omit service identity, paths and any text Forge did not write itself, refuse unfinished or contradictory records, and include an integrity digest, not an authenticated signature.

## Scope and limitations

- Single local operator; no API, portal, remotely submitted jobs or multi-tenant identity.
- Sample template only. Project edits deliberately block the bundled verifier; approved extensible adapters remain future work.
- Python is required for SQLite and verification. A native Go SQLite driver can be evaluated later; no third-party Go runtime dependencies. The coordinated versioned-contract suite uses github.com/google/jsonschema-go v0.4.4 only in tests (issue #3).
- Run history lists the latest 1,000 runs; a run whose Forge process was killed stays `running` until you close it with `forge evidence recover --id RUN_ID`. It closes as an error, or as skipped if the project had changed, and never as a pass. Runs from before this command cannot be recovered. Keep `FORGE_HOME` on a local disk. Freshness is 24 hours.
- `forge deploy plan --service ID --environment local` prints what a local deployment would create, with an ID and a one-hour expiry. It changes nothing, not even an older local database, which it refuses. It needs `kubectl`, and accepts only a Kind cluster named `forge-local`. There is no apply command yet ([ADR 0004](docs/decisions/0004-local-deploy-and-release.md)).
- Container instructions are examples; Kubernetes apply, scanners, monitoring and complete evidence contracts are not part of v1.0. No cloud operations are implemented.
- This is not a sandbox for hostile source, not an independent security audit, and not a claim of production readiness. Keep the state directory private.

See the [foundation notes](docs/v1-foundation.md) and the architecture docs. Report security problems as the [security policy](SECURITY.md) describes.

## License

Forge Core is licensed under the [Apache License 2.0](LICENSE) (SPDX: `Apache-2.0`). See [NOTICE](NOTICE), [third-party notices](THIRD_PARTY_NOTICES.md) and the [licensing decision](docs/decisions/licensing.md).

## Working with coding agents

- [Shared engineering instructions](AGENTS.md) and [Claude instructions](CLAUDE.md)
- [Project state](docs/PROJECT-STATE.md) and [engineering roadmap](docs/ROADMAP.md)
- [Agent startup prompts](docs/runbooks/agent-startup.md)
- [Parallel development runbook](docs/runbooks/parallel-development.md) and [handoff template](docs/handoffs/TEMPLATE.md)
- [Contract versioning and test dependency decision](docs/decisions/0001-contract-versioning.md)

## Release archives

From a clean, committed checkout with Go 1.27.5, Git and Python 3.10+ installed, run:

```sh
go run ./cmd/forge-release --out dist/release-a
go run ./cmd/forge-release --out dist/release-b
python tests/release/verify.py dist/release-a --compare dist/release-b --scan --smoke
```

Create the `dist` parent directory first; each output directory must be new. Four unsigned ZIPs target Windows/Linux on amd64/arm64, with `SHA256SUMS`, the exact committed license and notices, source revision and toolchain metadata, and `SBOM.spdx.json`, an SPDX 2.3 bill of materials for the binary. The build uses a fresh local clone of the commit, ignores user and system Git settings, and compares every source file with the commit, so ignored files, hooks and filters cannot change it. It refuses Git older than 2.32, a dirty checkout, missing license, unexpected binary metadata or an existing destination. On failure the partial output is left in place without a completed checksum manifest; use a new directory for another attempt. CI rebuilds on Ubuntu, from a checkout with an extra local Git tag, and compares hashes. With the *same* archives it then follows the whole quickstart on Linux and Windows, on amd64 and arm64, and checks that data from the published `1.0.0-rc.1` still works. A separate job plans a deployment against an empty, disposable Kind cluster, and checks that the list of namespaces, deployments and services stays the same. Python with SQLite remains a separate prerequisite. On `main`, after all other jobs pass, a separate job creates GitHub attestations for the archives and checksums, and verifies them. Only that job may write attestations or request an identity token. The release workflow uploads short-lived CI artifacts only, never tags or publishes a GitHub release. Reproducibility is checked under the same runner/toolchain and checkout; it is not a signing or cross-host reproducibility promise. `--scan` runs `govulncheck` on the four binaries taken from the archives, as CI does; it needs network access and finds only vulnerabilities known on that day. Maintainer approval to publish remains a release gate. `deploy apply` is outside v1.0.
