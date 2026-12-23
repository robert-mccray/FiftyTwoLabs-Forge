# Forge contracts

JSON Schema (draft 2020-12) definitions for data that crosses a Forge boundary. Decisions are in [ADR 0001](../docs/decisions/0001-contract-versioning.md).

| Schema | Version string | Status |
|---|---|---|
| [service-v1](service-v1.schema.json) | `forge.service/v1` | In use: `forge.json` |
| [evidence-v1](evidence-v1.schema.json) | `forge.evidence/v1` | In use: records the CLI emits today; frozen |
| [adapter-request-v1](adapter-request-v1.schema.json) | `forge.adapter-request/v1` | Defined; nothing uses it yet |
| [adapter-response-v1](adapter-response-v1.schema.json) | `forge.adapter-response/v1` | Defined; nothing uses it yet |
| [evidence-v2](evidence-v2.schema.json) | `forge.evidence/v2` | Draft; nothing emits it yet |

**These files are not enforced at runtime.** The manifest reader applies the same rules in Go. Storage and adapter enforcement belong to issues #4 and #5.

Synthetic examples are in [`examples/contracts`](../examples/contracts), listed in `index.json` with the reason each invalid one fails.

## Rules a schema cannot express

Any reader must also apply these.

**Every contract**
- Reject duplicate keys. Most JSON parsers keep only the last one, so the schema never sees the conflict.
- Reject content after the JSON object.
- Limit size before parsing.

The current manifest reader does all three, with a 16 KiB limit. `runner.Verify` does not yet reject duplicate keys.

**Adapter request and response**
- Accept a response only if its `runId` and `adapter` equal the request's.
- Treat `passed` as passed only if every name in `expectedMeasurements` is present.
- Look `adapter` up in the approved registry. Matching the pattern is not approval.
- Enforce `timeoutMs` and `maxOutputBytes` in Forge; do not rely on the adapter.

**Evidence**
- `finished` / `finishedAt` must not be earlier than the start.
- Timestamps must be real dates. The schemas check the format only.
- A finished record must not change.

## State and outcome

Only these pairs are valid, in both evidence versions. No data is never a pass.

| State | Outcome | Meaning | v2 `reasonCode` |
|---|---|---|---|
| running | pending | Not finished | none |
| succeeded | passed | Ran and passed, with measurements | none |
| failed | failed | Ran; an assertion failed | `assertion_failed` |
| failed | skipped | Not run; a precondition was not met | `precondition_failed` |
| failed | error | No trustworthy result | `timeout`, `output_limit`, `adapter_crashed`, `invalid_response`, `adapter_error`, `internal_error` |
| cancelled | error | Stopped by the operator | `cancelled` |

An adapter reports only `assertion_failed`, `precondition_failed` or `adapter_error`. Forge determines the rest, because an adapter that timed out or crashed cannot report it.

## Adapter boundary

- A request has no dedicated field for a command, path, environment variable or credential. Configuration is at most 16 flat options: booleans, integers or plain tokens.
- **The schema cannot tell what a token means.** A secret or a command name can match the token pattern. The executor (issue #5) must allow only the option names and values each adapter defines, redact before storing, and never pass a token to a shell.
- A response has no free text, so raw output cannot enter evidence through it.
- `sourceRevision` separates a Git commit from a template digest.
- These limits reduce exposure. They are not a sandbox.

## Evidence v2

v2 adds the job ID, source revision, test mode, units, limitations, reason codes and artifact digests that the architecture calls for. It renames v1 fields to one consistent style. `synthetic` is the only test mode.

v1 records are not converted: they lack a job ID and source revision, and those must not be invented.

## Changing a contract

- Every schema rejects unknown fields, so even an optional new field breaks existing readers. Any change to what is accepted needs a new version and file.
- v2 may change in place only until something emits it.
- Update the fixtures, `index.json` and `tests/contracts` together.

## Not covered

- The wrapper around `evidence export --sanitized` and the `service register` output have no schema. The `evidence` object inside the wrapper is v1; `service` becomes `redacted`.
- The manifest example in section 6 of the architecture document is a proposal, not a valid v1 manifest. It is included as an invalid fixture.

## Tests

`go test ./tests/contracts` runs everything, with no build tags:

- `contracts_test.go` checks the fixture index, schema conventions, the Go manifest reader, and the fields the built CLI emits.
- `schema_test.go` evaluates the schemas. It checks each one against the draft 2020-12 metaschema, then runs the fixtures, the edge cases, every state/outcome pair and real CLI records through them.

Schema evaluation uses [`github.com/google/jsonschema-go`](https://github.com/google/jsonschema-go). It is a test-only dependency: do not import it from `cmd/` or `internal/`. Verification results are in the [handoff](../docs/handoffs/3-claude.md).
