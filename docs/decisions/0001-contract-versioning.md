# ADR 0001: Evidence versioning and contract tests

Status: maintainer approved, 2026-12-23. Implementation and verification pending under issue #3.

Amended by [ADR 0002](0002-minimum-go-version.md): the minimum Go version is now 1.27.5. The validator chosen after evaluation is `github.com/google/jsonschema-go` v0.4.4, not the candidate named below.

- Evidence v1 describes records currently emitted by the CLI; missing architectural fields such as source revision and job ID belong to v2. Do not silently invalidate existing records.
- Preserve current v1 state/outcome pairs: running/pending, succeeded/passed, failed/failed, failed/skipped, failed/error, cancelled/error. Assertion failure stays failed/failed. Schema defines the pairs; storage and executor enforcement belong to #4 and #5.
- Go contract tests should use a maintained Draft 2020-12 JSON Schema validator. Candidate: github.com/santhosh-tekuri/jsonschema/v6 v6.0.3, Apache-2.0, subject to Go 1.23 and Windows/Linux checks, license/dependency review, and vulnerability analysis (including golang.org/x/text reachability and patched-version compatibility). The candidate is not final until these gates pass. Keep the dependency test-only; verify the production binary excludes it.
- Issue #3 alone may modify go.mod/go.sum for this test dependency and required transitive dependency resolution, after coordination with #2. No minimum Go version upgrade or runtime dependency is authorized. Do not commit local replace directives or disable checksum verification. Codex owns README/CI coordination; the contract PR should include only the agreed changes.
- Document duplicate-key and input-size manifest-reader rules separately from JSON Schema; treat the architecture manifest example as proposed, not a valid v1 sample. Adapter schemas define versioning, correlation and bounded results; implement runtime enforcement later.
