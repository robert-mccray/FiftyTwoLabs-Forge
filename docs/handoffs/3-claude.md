# Issue handoff: 3 / Claude — contract gap assessment

- Issue: https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/3. PR: none.
- Branch: `feat/claude-3-contracts` (from PROJECT-STATE.md; not verified, see Limitations). Base/tested commit SHA: not determined.
- Status: **assessment complete; implementation blocked** on upstream integration (PRs #1 and #8) and an ownership claim.
- Changed files: this file only. No schemas, fixtures, tests or code were added. Nothing was committed, pushed or posted to GitHub.
- Runtime lease: none. Runtime checks used temporary `FORGE_HOME` directories in a separate Linux container, not this machine.

## Upstream state (read 2026-12-23)

- Issue #3 is open, unassigned and has no comments. It says to start only when setup is integrated.
- PRs #1 (`db25a91`) and #8 (`559df90`) are open with no reviews. `main` is `ae7e815` and has no Go code.
- Issue #5 (executor and evidence) depends on these contracts and is also unclaimed.

## Coverage against issue #3

| Deliverable | Present | Missing |
|---|---|---|
| Service manifest | `contracts/service-v1.schema.json`; strict Go reader | Fixtures, documentation, a test tying schema to reader |
| Adapter request | Nothing versioned; stdin is `{"app","tests"}` source text | Entire contract |
| Adapter response | Unversioned `{"outcome","metrics"}` | Entire contract |
| Evidence outcome | `forge.evidence/v1` emitted by a Go struct | Schema, permitted state/outcome pairs, fixtures |
| `examples/`, `tests/contracts/` | Neither exists | Both |

## Findings

### G1. Evidence already claims v1 without a schema (high)
`cmd/forge/main.go` writes and stores `forge.evidence/v1`. A v1 schema must accept that shape or existing records become invalid. Architecture section 5 also calls for job ID, source revision, test mode, units, limitation and artifact hash; none are emitted as distinct fields.

### G2. Contradictory evidence can be stored (high; owner issue #4/#5)
The storage bridge constrains `state` only. Direct probes of `finish` accepted `succeeded/banana`, `failed/passed`, `succeeded/skipped` and `running/passed`. It rejected an unknown state. The current CLI does not produce these pairs, but nothing below it prevents them. Pairs the CLI code can produce:

| State | Outcome |
|---|---|
| running | pending |
| succeeded | passed |
| failed | failed, skipped, error |
| cancelled | error |

### G3. Adapter response is parsed leniently (high; contract here, enforcement in issue #5)
`runner.Verify` accepted unknown metric fields, wrong-case keys and values of 1e300. There is no schema version, adapter ID or run ID to match a response to its request. An adapter cannot report `skipped` or `error`; a self-reported skip becomes a generic invalid result. Unknown fields were dropped, not stored.

### G4. Adapter request omits required context (high)
Architecture section 6 requires operation, source revision, run ID, bounded configuration, timeout and expected result. Today the timeout (30 s) and output cap (1 MiB) are Go constants.

### G5. Error causes are collapsed (medium)
By code reading, timeout, output overflow, crash and malformed output all get the reason `adapter runtime or contract failure`. A stable reason code is needed.

### G6. Schema and Go manifest reader mostly agree (medium)
16 cases compared, 13 agreed. The differences:
- Duplicate keys: Go rejects; ordinary JSON parsers discard the duplicate before schema validation.
- Files over 16 KiB: Go rejects; JSON Schema cannot express file size.
- Name with a trailing newline: Go rejects; Python `jsonschema` accepts because of Python's `$` semantics. This is a validator difference, not necessarily a schema defect.

The first two need documenting as reader rules. The schema also lacks `$id`.

### G7. Architecture example is not a valid v1 manifest (medium)
The section 6 example is YAML with `source` and three other adapters. As JSON, both schema and reader reject it. That document is labelled proposed design; v1 docs should say so explicitly.

### G8. Export and registration shapes are undocumented (low)
- The export wrapper has no `schemaVersion`. Its digest depends on Go field order; it was reproduced from Python for one sample only.
- `service register` output adds `root`, so it is not a valid `forge.service/v1` manifest and exposes a local path.

### G9. `gofmt -l` flags every Go file in this checkout (low; shared file)
The working files have CRLF endings. The LF foundation commit is clean. `.gitattributes` could set `*.go` and contract JSON to LF; that needs coordination.

## Proposed implementation, once unblocked

1. `contracts/`: add `adapter-request-v1`, `adapter-response-v1` and `evidence-v1` schemas plus a README covering reader rules, the outcome table and versioning policy. Keep the service schema's accepted values unchanged.
2. `examples/contracts/`: synthetic valid and invalid fixtures for each schema, each invalid one failing for a single stated reason.
3. `tests/contracts/`: Go tests, which existing CI would run through `go test ./...` with no CI or `go.mod` edit. Go's standard library has no JSON Schema validator, so this needs a small test-only validator that fails on unsupported keywords.
4. Cross-check manifest fixtures against `catalog.Read`, and evidence from a built CLI against the evidence schema.

Runtime enforcement stays with issues #4 and #5.

## Decisions needed from the maintainer

1. **Evidence v1 scope.** Recommended: describe today's shape as v1 and put the missing architecture fields in v2. Alternative: add them to v1 as optional.
2. **State when an assertion fails.** Today it is `failed/failed`. Architecture section 5 separates job lifecycle from outcome, which could imply `succeeded/failed`. Recommended: keep today's mapping in v1.
3. **Test approach.** Recommended: Go tests with the small validator. Alternative: Python `jsonschema`, which adds a dependency and a CI change.

## Checks

Environment: Linux amd64 container, Go 1.27.5, Python 3.13.18, jsonschema 4.26.0, on a copy of this worktree's files. Apart from line endings, application files differ from `db25a91` only in `cmd/forge/main.go`.

| Command | Result |
|---|---|
| `gofmt -l .` | Listed all 9 Go files (CRLF); clean on LF `db25a91` |
| `go vet ./...` | Passed |
| `go test -count=1 ./...` | Passed: cmd/forge, catalog, runner; scaffold and storage have no tests |
| `go build -o /tmp/forge ./cmd/forge` | Passed |
| Built binary: init, register, verify, export, status | Passed; edited sample gave `failed/skipped`, exit 1 |
| Service schema against the draft 2020-12 metaschema | Passed |
| Temporary manifest, adapter and storage probes | Results above; probes were not kept |

Not run: Windows checks, hosted CI, contract tests (none exist).

## Limitations

- This worktree's Git metadata lives in `Forge-Integration`, which was not accessible. The `.git` pointer is present, but branch, HEAD and clean status were not confirmed.
- G5 is from code reading. Cancellation was not exercised.

## Next action

Maintainer: review and merge PRs #1 and #8, and answer the three decisions. Then Claude claims issue #3, reconciles this branch with `origin/main` and starts step 1.

---

# Addendum 1 — maintainer decisions (2026-12-23)

The assessment above is unchanged. Where they differ, this addendum takes precedence. Status is still **blocked, not started**.

## Decisions

1. **Evidence v1** stays compatible with current CLI-generated records. The additional architecture fields go in **evidence v2**.
2. **Assertion failure** keeps `failed/failed`.
3. **Contract tests** are in Go, preferably with a maintained, standards-compliant, test-only JSON Schema validator. Coordinate with Codex before changing `go.mod` or `go.sum`. This replaces the small in-repo validator proposed in step 3 above.
4. Runtime enforcement stays in issues #4 and #5. Issue #3 covers schemas, synthetic fixtures, contract tests and associated documentation.
5. No implementation until upstream integration is complete and issue #3 is claimed.

Resulting change to the plan: add `evidence-v2` schema, fixtures and documentation. Nothing emits v2 until later runtime work adopts it.

## Validator proposal for Codex review

Recommended: `github.com/santhosh-tekuri/jsonschema/v6` at `v6.0.3`.

| | santhosh-tekuri v6.0.3 | google/jsonschema-go v0.4.4 |
|---|---|---|
| License | Apache-2.0 | MIT |
| Draft 2020-12 | Yes | Yes |
| Minimum Go in its `go.mod` | 1.21 | 1.23.0 |
| Extra modules compiled into the tests | `golang.org/x/text` v0.14.0 | None |
| 16 manifest cases | Expected result for all | Same results |
| Schema with an invalid `type` value | Rejected | Accepted |
| Schema with a misspelled keyword | Accepted | Accepted |
| Linked into the `forge` binary | No | No |

The first is preferred because it rejects malformed schemas; the second is the fallback if avoiding another module matters more. Neither catches misspelled keywords, so invalid fixtures must exercise each constraint. The trailing-newline difference in G6 does not occur with either Go validator.

Tested in a scratch copy with Go 1.27.5, using tagged source through local `replace` lines because the Go module proxy was unreachable. `go vet ./...` and `go test ./...` passed with each. Not tested: Go 1.23, Windows, `go.sum` generation, a vulnerability scan, or the libraries' own test suites.

## To settle with Codex and the maintainer

- Issue #3's acceptance criteria say "No changes to Go module or CLI", and `go.mod` is in issue #2's scope. Decision 3 needs that criterion amended, or the dependency landed by Codex.
- `go mod tidy` removes a requirement nothing imports. Suggested: `go.mod` and `go.sum` change in the contract PR, with Codex's agreement recorded on the issue first.
- README (Codex's lane) says there are no third-party Go dependencies in this iteration; it would need a "test-only" qualification.

## Upstream check

`main` is still `ae7e815`, without the PR #1 or PR #8 commits. Issue #3 has not been claimed by Claude.

---

# Addendum 2 — validator verification (2026-12-23)

Earlier sections are unchanged; this one takes precedence. Status is still **blocked, not started**. The dependency is **not finalized**.

## Maintainer conditions

The test-only validator approach is approved subject to verification. Issue #3's scope may be amended to allow `go.mod` and `go.sum` changes for contract-testing dependencies only, after coordination with Codex. Also required: no committed scratch `replace` directives, no disabling of Go checksum verification, and no increase to Forge's minimum Go version without a separate architecture decision.

## Results

| Condition | santhosh-tekuri/jsonschema v6.0.3 | google/jsonschema-go v0.4.4 |
|---|---|---|
| Go 1.23.12, Linux amd64: all tests and `go vet` | Passed | Passed, after the `go` line change below |
| Forge `go` line | Stays `1.23` | Must become `1.23.0` |
| Windows amd64 and 386 | Compiles; **not run** | Compiles; **not run** |
| External modules in the `forge` binary (Linux and Windows amd64 builds) | None | None |
| Modules compiled into the tests | Validator, `golang.org/x/text` v0.14.0 | Validator only |
| Known advisories (vulndb `f764e30`) | Two on x/text v0.14.0 | None for it or `go-cmp` |
| `govulncheck` | **Not run** | **Not run** |
| Checksum-verified download, `go.sum` | **Not done** | **Not done** |

### golang.org/x/text

- GO-2026-5970 (CVE-2026-56852), `unicode/norm`: fixed in v0.39.0.
- GO-2026-6629 (CVE-2026-56851), `secure/precis`: fixed in v0.41.0.

Neither affected package is in the import graph of Forge or its tests, so the vulnerable code is not reachable. However, v0.39.0 and v0.41.0 both declare Go 1.25.0, and v0.28.0 is the last release declaring 1.23. The advisories therefore cannot be cleared under the Go 1.23 constraint, and module-level scanners may keep reporting them.

### The google/jsonschema-go `go` line

Go orders `1.23` before `1.23.0`, so the toolchain refuses to build until Forge's line reads `1.23.0`. Every released Go 1.23 still qualifies; only pre-releases are excluded. Two side effects to handle:
- Automatic updating may also add a `toolchain` line, which should not be committed.
- CI uses `go-version-file: go.mod`. An exact `1.23.0` may make `setup-go` install that patch release rather than the latest 1.23.x. Codex should check this.

## Revised recommendation

Use `github.com/google/jsonschema-go` v0.4.4, provided the maintainer accepts `go 1.23.0`. It avoids `x/text` altogether. Its weakness, accepting malformed schemas, can be closed in the tests: validating each schema against the draft 2020-12 metaschema rejected invalid `type` and `required` values, including nested ones. Misspelled keywords still pass, so invalid fixtures must exercise each constraint.

If the `go` line must stay exactly `1.23`, use santhosh-tekuri v6.0.3 and record the two unreachable advisories as an accepted exception.

## Method and limits

- The Go module proxy, checksum database and vulnerability service are blocked in both available environments. No bypass was used.
- Go 1.23.12 was built from the official `golang/go` tag. Libraries came from their GitHub tags through scratch-only `replace` lines, so their **checksums were not verified**.
- Correction to Addendum 1: that scratch run set `GONOSUMDB=*` and `GOPROXY=off`. It downloaded no modules, so no check was skipped, but the setting should not have been used. This run did not set it. Nothing from either scratch run is in this worktree.
- Advisories were matched by hand against the official database, and reachability by package imports. This does not replace `govulncheck`.
- The libraries' own test suites were not run successfully.

## Remaining gates before finalizing

On a machine with normal Go network access and default checksum settings, once implementation is unblocked:

1. `go get github.com/google/jsonschema-go@v0.4.4`, then `go mod tidy` and `go mod verify`. Confirm there is no `replace` or `toolchain` line.
2. `go vet ./...` and `go test -count=1 ./...` with Go 1.23.x on Windows and Linux.
3. `govulncheck -test ./...`, recording the tool, database and Go versions.
4. `go version -m` on the built binary; confirm there are no `dep` lines.

---

# Addendum 3 — implementation (2026-12-23)

Earlier sections are unchanged; this one takes precedence.

- Status: **contracts, fixtures, documentation and tests ready for review; validator dependency not added.**
- Branch `feat/claude-3-contracts`, base `ad4e43a6c77456c538b933b978de04a197e9a9ac` (current `main`; contains the PR #1 and PR #8 commits). Tested commit: `c3066f297302b294e4166d19b409c198ef9ca5c8`. Only this handoff changes after it.
- Issue claim, push and PR: **not done from this session**. GitHub returned 403 because the Claude GitHub App has no access to the repository. Codex's claim on issue #2 states that Claude retains issue #3.
- Runtime lease: none. Temporary `FORGE_HOME` directories only.

## Delivered

- Schemas: adapter request v1, adapter response v1, evidence v1, evidence v2 (draft). `service-v1` gained only `$id` and `description`; what it accepts is unchanged.
- 89 synthetic fixtures with an index: 21 valid, 66 schema-invalid, 2 reader-only.
- 225 single-change edge cases in `tests/contracts/testdata`.
- `contracts/README.md`: reader rules, state/outcome table, trust boundary and versioning.
- Four contract tests on the standard library, which run under the existing `go test ./...`.
- Five schema-evaluation tests behind the `contractschema` build tag.

Not changed: `cmd/`, `internal/`, README, CI, `go.mod`.

## Choices for the reviewer

1. Every schema rejects unknown fields, so any addition needs a new version.
2. In v2, `synthetic` is the only test mode, and `sourceRevision` is required only for `succeeded/passed` and `failed/failed`.
3. Limits chosen here: timeout 100 ms to 300 s, output up to 1 MiB, 16 options, 32 measurements.
4. Adapters report three reason codes; Forge assigns the others.

## Checks on the tested commit

| Check | Result |
|---|---|
| `gofmt -l .` | Clean |
| `go vet ./...` and `go test -count=1 ./...`, Go 1.23.12, Linux amd64 | Passed |
| Tagged tests, Go 1.23.12 and 1.27.5, Linux, scratch copy | Passed: all nine contract tests |
| Tagged `go vet`, Windows amd64 and 386, Go 1.23.12 | Passed; **tests not run on Windows** |
| Python `jsonschema` 4.26.0 as a second validator | All 87 schema fixtures and 225 edge cases as expected |
| Removing each schema constraint in turn (252) | 228 detected; the other 24 are covered by another rule or by the non-object test |
| Trial merge with `origin/feat/codex-2-cli-ci` at `31b4001` | No conflicts; `go test ./...` passed |

The scratch copy used `go 1.23.0` and a local `replace` to the validator's `v0.4.4` tag. Neither is committed.

## Dependency gates still open

`proxy.golang.org`, `sum.golang.org` and `vuln.go.dev` are blocked in this session. On a machine with default Go settings, from this branch:

1. `go mod edit -go=1.23.0`
2. Remove the `//go:build contractschema` line and the comment about it from `tests/contracts/schema_test.go`.
3. `go get github.com/google/jsonschema-go@v0.4.4`, then `go mod tidy` and `go mod verify`. Confirm `go.mod` has no `toolchain` or `replace` line.
4. `go vet ./...` and `go test -count=1 ./...` on Windows and Linux with Go 1.23.x.
5. `govulncheck -test ./...`; record versions and output.
6. `go build ./cmd/forge`, then `go version -m` on the binary; confirm there are no `dep` lines.

Until then, hosted CI does not evaluate the schemas. Running `go mod tidy` earlier would add the dependency, because it considers tagged files.

## Limitations

- Emitted v1 records were checked for passed, redacted and skipped. The running, failed, error and cancelled fixtures come from reading `cmd/forge/main.go`.
- Nothing enforces these schemas at runtime. Contradictory records can still be stored (G2) until issue #4.
- ADR 0001 still names the first validator candidate; the maintainer's later approval of evaluating the Google one is on issue #3.

## Next action

Maintainer: post the claim, publish the branch, open the PR and arrange independent review. Then complete the dependency gates.

---

# Addendum 4 — published (2026-12-23)

- Claim: https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/3#issuecomment-7989741362. PR: https://github.com/robert-mccray/FiftyTwoLabs-Forge/pull/10. This replaces the "not done from this session" note in Addendum 3.
- Hosted CI run 51314077328 on `8baa9b7` passed on Windows and Linux, both with Go 1.23.12. The four standard-library contract tests ran on both. The five tagged schema tests do not run in CI.
- Trial merge with PR #9 at `39beb0e`: no conflicts; `go vet` and `go test` passed on Linux.
- Codex's CI change selects Go `1.23.x` explicitly, so a `go 1.23.0` line will not pin CI to that patch once PR #9 merges.
- Status: ready for review. The dependency gates in Addendum 3 are all still open.

---

# Addendum 5 — validator added (2026-12-23)

Earlier sections are unchanged; this one takes precedence.

- Status: **validator added and all nine contract tests run in CI. One maintainer decision is open: the `govulncheck` result below.**
- Tested commit: `1cfdfe96497547d69b39d788030bd8d02d7a4dbe`. Only this handoff changes after it.
- Dependency: `github.com/google/jsonschema-go` v0.4.4, test-only. `go.sum` also lists `google/go-cmp` v0.7.0, which only the validator's own tests use.
- `go.mod` now says `go 1.23.0`, as approved on issue #3. It has no `toolchain` or `replace` line.
- The `contractschema` build tag is gone.

## Gates

| Gate | Result |
|---|---|
| Download with default `GOPROXY` and `GOSUMDB`; `go mod verify` | Passed: all modules verified |
| `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`, Go 1.23.12, Linux amd64 | Passed |
| Hosted CI run 51319095874, Windows and Linux amd64, Go **1.23.0** | Passed; all nine contract tests ran on both |
| `go version -m` on Linux and Windows `forge` builds | No `dep` lines: the validator is not in the binary |
| Trial merge with PR #9 at `39beb0e`, Go 1.23.12, Linux | No conflicts; vet, Go tests and the Python fixture test passed |
| `govulncheck ./...`, Go 1.23.12 | Passed: 0 reachable |
| `govulncheck -test ./...`, Go 1.23.12 | **Exit 3: 3 reachable, all in the Go standard library** |
| `govulncheck -test ./...`, Go 1.27.5 | Passed: exit 0 |

govulncheck v1.11.0, database updated 2026-12-16 21:59 UTC. The database has no entries for `google/jsonschema-go` or `google/go-cmp`.

## The three reachable advisories

| Advisory | Package | First fixed in |
|---|---|---|
| GO-2025-4010 | `net/url` | Go 1.24.8 |
| GO-2026-4601 | `net/url` | Go 1.25.8 |
| GO-2026-6218 | `net/url` | Go 1.25.13 |

- They are in Go 1.23's own `net/url`, which the validator calls when it resolves a schema's `$id`. No Go 1.23 release fixes them.
- They are new with this change: the same scan of `main` at `ad4e43a` reports 0 reachable.
- Only test code reaches them, and the only URLs it parses are in schemas committed to this repository or shipped with the validator.
- Switching validator does not help: a minimal test using santhosh-tekuri/jsonschema v6.0.3 reports the same three on Go 1.23.12.

The issue #3 condition is not to accept a dependency with known reachable vulnerabilities, so this needs an explicit maintainer decision. Recommended: accept these three as a test-only exception, and review it when the minimum Go version next changes.

## For Codex and the integration owner

- Until PR #9 merges, CI on this branch reads the version from `go.mod` and tests with Go 1.23.0. PR #9 selects the latest 1.23 patch, so merging it first is preferable.
- The README line about no third-party Go dependencies needs a "test-only" qualification.
- ADR 0001 still names santhosh-tekuri v6.0.3 as the candidate.

## Not done

- `govulncheck` was run on Linux only, and is not part of CI.
- The validator's own test suite was not run.

---

# Addendum 6 — Go version decision and handover to issue #11 (2026-12-23)

Earlier sections are unchanged; this one takes precedence.

- Decision: the maintainer rejected an exception for the three `net/url` advisories and approved the latest stable Go 1.27 patch, 1.27.5. The validator and contract tests stay.
- Codex owns the upgrade under issue #11, on a separate integration branch. **PR #10 therefore keeps `go 1.23.0`, and on its own still reports the three advisories.** They clear only with the issue #11 change.
- I pushed the same upgrade here as `cb5952d` before seeing the issue #11 claim, then reverted it. The branch tree went back to `8d70788` before this addendum was added.

## Results on Go 1.27.5, from `cb5952d`

| Check | Result |
|---|---|
| `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`, Linux amd64 | Passed |
| `go vet ./...` for Windows amd64 and 386 | Passed |
| Hosted CI on Windows and Linux | Passed; the Windows log shows Go 1.27.5 and all nine contract tests |
| `go mod verify` | Passed |
| `govulncheck -test ./...`, v1.11.0, Linux | No vulnerabilities found |
| `go version -m` on Linux and Windows builds | No `dep` lines |
| Trial merge with PR #9 at `39beb0e`, Linux | No conflicts; vet, Go tests, the Python test and `govulncheck -test` passed |

## Next action

- Codex: complete issue #11. Claude: review it.
- Maintainer: do not merge PR #10 to `main` without the issue #11 change ready to follow.
- PR #9 review: https://github.com/robert-mccray/FiftyTwoLabs-Forge/pull/9#pullrequestreview-6478333524
- Next assignment: issue #5 is prepared but not claimed or started, because the contracts it depends on are not merged.

---

# Addendum 7 — Go 1.27.5 stays on PR #10 (2026-12-23)

This replaces the ownership and `go 1.23.0` statements in Addendum 6. Its test results still apply.

- Codex's reply on issue #3 crossed with the revert: PR #10 keeps `go 1.27.5`, ADR 0002, the ADR 0001 pointer and the CONTRIBUTING line. They are restored exactly as in `cb5952d`.
- Codex updates CI and README on PR #9, and uses issue #11 for integration evidence and the `AGENTS.md` pointer.
- PR #10 no longer reports the three advisories.
- Codex's contract review finding is addressed: the README and the request schema's descriptions now say that a plain token can still hold a secret or a command name, and that issue #5 must enforce per-adapter options. What the schema accepts is unchanged.
- Checks on this change, Go 1.27.5, Linux: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`, `go mod verify` and `govulncheck -test ./...` passed.

---

# Addendum 8 — integration with the updated PR #9 (2026-12-23)

- PR #9 at `c121579` addresses the review; no blocking findings remain. Second review: see PR #9.
- PR #10 at `ad89ecf`: hosted CI passed on Windows and Linux.
- Trial merge of both, Go 1.27.5, Linux: no conflicts. Format, vet, all Go tests, the Python test, `go mod verify`, `go mod tidy -diff`, the binary dependency check and both `govulncheck` scans passed.
- The merged tree has not run in hosted CI. That is part of issue #11.
- Both PRs wait for maintainer approval. Issue #5 stays unstarted until the contracts merge and its owner is agreed.
