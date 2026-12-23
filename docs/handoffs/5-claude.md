# Issue handoff: 5 / Claude — bounded executor and evidence

- Issue: https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/5
- Branches: `feat/claude-5-verification-executor` (PR #13, base `694c6d0`), then `feat/claude-5-verify-cli` on top of it.
- Status: **ready for review.** The second branch makes `forge verify` and `evidence export` use the new packages.
- Changed in the first: `internal/policy/`, `internal/execution/`, `internal/evidence/`, `adapters/python/`, `tests/contracts/`, this file.
- Changed in the second: `cmd/forge/`, `README.md`, `contracts/README.md`, this file. It removes `internal/runner/verify.go`, which nothing uses now. The maintainer approved Claude making this change while Codex was away.
- Neither changes storage, the catalog, CI or modules.
- Runtime lease: none. Temporary directories and an OS-assigned loopback port only.

## What it does

- `internal/policy`: a fixed list of approved adapters. Each entry sets the options, workspace files, measurements, timeout and output limit. The one adapter, `sample-http@1`, takes no options.
- `internal/execution`: runs an approved adapter with fixed arguments and no shell, in a temporary workspace with a reduced environment. It stops the whole process tree when a run ends, whether by timeout, cancellation or a normal exit.
- `internal/evidence`: builds, validates and redacts evidence v1 records. A finished record cannot be finished again.
- `adapters/python/sample_http.py`: the existing sample check, using the v1 request and response contracts.

| What happens | State / outcome | Reason code |
|---|---|---|
| Pass with every expected measurement | succeeded / passed | none |
| Assertion fails | failed / failed | `assertion_failed` |
| Precondition not met | failed / skipped | `precondition_failed` |
| Adapter reports its own error | failed / error | `adapter_error` |
| Too slow | failed / error | `timeout` |
| Too much output | failed / error | `output_limit` |
| Non-zero exit | failed / error | `adapter_crashed` |
| Malformed, mismatched or unapproved response | failed / error | `invalid_response` |
| Could not start, or could not confirm that every process stopped | failed / error | `internal_error` |
| Operator cancels | cancelled / error | `cancelled` |

Policy refusals return an error before anything starts, and never repeat the rejected value.

## What changes in the CLI

- `verify` runs the approved adapter through the executor. Its records keep the same fields, order and text as before.
- When verification does not pass, stderr names the reason code, for example `verification did not pass: timeout`.
- SIGTERM now cancels a run as Ctrl+C does, and both leave a `cancelled/error` record. Storage calls are no longer interrupted by cancelling, so a run that was recorded as started also gets its result recorded.
- `evidence export` replaces scope or reason text that Forge did not write, and refuses unfinished or contradictory records. `list`, `show` and `status` still show whatever is stored.

## Choices for the reviewer

1. Evidence stays v1, so its reason text is the text the CLI writes today. The specific reason code is in the execution result, but v1 has nowhere to store it. Evidence v2 does.
2. Strict JSON parsing uses the standard library's `encoding/json/v2`. No dependency was added.
3. Process trees use a process group on Unix and a job object on Windows, called through the standard `syscall` package. On Windows the adapter starts suspended and runs only once it is in the job. On Unix it starts in its own group.
4. Measurement limits are policy: exactly 20 requests, a 95th percentile of at most 60 s, and at most 1,000,000 requests per second.
5. Redaction replaces any scope or reason text that Forge did not write itself.

## Checks

PR #13's packages, on Go 1.27.5, Linux amd64, before the first commit:

| Check | Result |
|---|---|
| `gofmt -l .`; `go vet ./...` for Linux, and for Windows amd64 | Passed |
| `go test -count=1 ./...` | Passed |
| `internal/execution` tests, four more times and once with `-race` | Passed |
| `go mod tidy -diff`; `govulncheck -test ./...` | No change; no vulnerabilities found |
| Deliberate breakage of seven safeguards | All seven caught by a test |

The CLI change, same environment, before its commit:

| Check | Result |
|---|---|
| `gofmt -l .`; `go vet ./...` for Linux, and for Windows amd64; `go test -count=1 ./...` | Passed |
| Signal test, five more times; `cmd/forge` and `tests/contracts` once with `-race` | Passed |
| `go mod tidy -diff`; `govulncheck -test ./...`; third-party modules in the binary | No change; none found; none |
| Passed and skipped records from the `694c6d0` binary and the new one | Same fields, order and fixed text |
| Export of a record written by the `694c6d0` binary, by both binaries | Byte-identical |
| Deliberate breakage of SIGTERM handling, recording after a cancel, and export redaction | All three caught by a test |

After Codex's review of `5260849`, two security findings were fixed:

1. `policy.Lookup` returned maps and slices shared with the approved list, so a caller could change the policy. The list is now built anew for each call.
2. On Windows, a failed job stop skipped stopping the adapter itself, and a failed final cleanup was ignored. Both are now attempted, a pass is never reported when cleanup is unconfirmed, and the job uses `KILL_ON_JOB_CLOSE`.

One hosted Windows job then failed once at `9b91c49` (PR #14): an adapter that exited very quickly was gone before it joined the job, so its result was `internal_error` instead of `invalid_response`. Starting the adapter suspended closes that gap, and `TestAdapterDoesNotRunBeforeItIsContained` covers it.

Codex also asked for a fix to process-group number reuse on Unix. The executor now waits for the adapter to exit without reaping it, stops the group, and only then reaps it, so the number cannot belong to anything else. The executor therefore builds on Windows, Linux and macOS only; macOS is vetted, not run.

Go readers and JSON Schemas agree on every adapter response v1 and evidence v1 fixture and edge case. Hosted CI results are on the PR.

## Limitations

- **This is not a sandbox.** Adapters run with the operator's permissions, so only compiled-in, reviewed code may be approved. On Unix, a process that starts its own session can leave the process group. If Forge is killed on Windows in the instant before the adapter joins its job, a suspended process can remain; it never runs any code.
- The signal test runs on Unix only. SIGTERM delivery on Windows has not been tested.
- If Forge itself is killed outright (SIGKILL or the Windows equivalent), the run stays `running`. On Windows the job object then stops the adapter; on Unix nothing does. Recovery of stale runs belongs to issue #4.
- The caller must supply approved files that match the source revision. The executor checks file names, not contents.

## Next action

1. Codex: independent review of both PRs, especially process handling on Windows.
2. Maintainer: merge PR #13 first, then the CLI PR.
3. Codex: issue #4 can reuse `evidence.ValidPair` and `evidence.Record.Validate`.
