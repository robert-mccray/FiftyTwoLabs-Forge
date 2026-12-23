# Issue 6 — Codex handoff

Updated 2026-12-23; branch `feat/codex-6-scaffold-e2e`, verified base `7142c24e553f5f86b4870773051065e5c2c16a2d` (PR #16 merged). Issue #6 owned by Codex; #18 recovery owned by Claude, no overlapping implementation files. No live resources or existing state used.

## Changes
- Scaffold pins the parent and newly created directory with Go `os.Root`, exclusively creates files, and refuses existing paths. Fingerprint checks file type, identity, size and exact approved content with bounded reads. The adapter still executes only embedded assets. No new dependencies or contract changes.
- Unit tests cover deterministic fingerprints, strict manifest, invalid/existing paths, file tampering and link refusal. A compiled CLI integration test covers read-only doctor, invalid/duplicate scaffold, registration, successful sample verification, tamper skip, durable list/status, sanitized export and digest, and missing-run refusal.
- This is not a sandbox against someone who controls the local parent directory or can mutate project files concurrently. Root confinement does not protect against all mount/device tricks or guarantee a snapshot of an actively modified directory. A failed partial scaffold is retained rather than destructively removed.

## Verification
Local Windows/386, Go 1.27.5: module download and verify, tidy check, formatting, `go vet ./...`, `go test -count=1 -v ./...`, sample Python unittest, `go build ./cmd/forge`, build metadata, production and test-inclusive govulncheck passed (no vulnerabilities found). Twelve SQLite tests and all contract tests passed. Windows denied symlink privilege, so two link tests skipped locally; require hosted Linux execution. Runtime tests used unique temporary Forge homes and loopback only. Hosted CI and Claude exact-head independent review pending at publication; maintainer approval required before merge.

## Coordination and next work
PR #16 merged at 7142c24 after Claude exact-head review and all four jobs passing; post-merge CI 51440904984 passed all four. Issues #4 and #5 closed; #17 superseded. Issue #18 is assigned to Claude; independently reviewed design PR #19 at 08ae8fc, conditional safeguards posted (lease identity, strict/bounded payload, safe cleanup/commit ambiguity, clock behavior, process lifetime limits and cross-platform tests). No architecture merge approved here. Issue #7 follows #6 and stable release must resolve or explicitly disposition #18.
