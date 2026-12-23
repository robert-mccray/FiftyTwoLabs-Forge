# Issue #4 / Codex — registry and SQLite persistence

- Owner: Codex; branch `feat/codex-4-registry-storage`, genuine remote main base `694c6d0ae55453d6b6df4e0fc444a2879d0b10a9`.
- Prerequisites #2/#3/#11 merged and closed; main CI run 51324649758 passed all four jobs.
- Scope: internal/storage and this handoff. Existing catalog validation and service stable IDs preserved. No CLI, module, runner, executor or contract edits; no real state touched.
- Claude #5 owns CLI wiring, adapter/evidence package. Coordinated schema v2 diagnostic constant on issue #5; CLI doctor still reports 1 until coordinated wiring. No evidence contract version change.

## Implemented

- Strict service and evidence v1 boundary checks at the Python SQLite bridge, including exact fields, IDs, dates, state/outcome, required digest/metrics/reason, duplicate JSON keys, and identity immutability. Read paths verify payload matches indexed row fields.
- SQLite schema 2 stores outcome separately with checked state/outcome pairs; foreign keys and unique run/service IDs; terminal transition uses BEGIN IMMEDIATE and state guard. Registry create/read, run create/read/update only; no delete/overwrite semantics for immutable services/evidence.
- Existing v1 databases migrate transactionally after validating legacy rows and foreign keys. Online backup in the private database directory before schema replacement, no raw data logged. Backup is retained; invalid rows/future schema fail closed without rewriting them. On failure after backup, the v1 backup remains. Test restoration into a different private database, not an overwrite.
- Python integration tests executed through standard Go test gate, covering valid/invalid records, duplicates, FK, re-open, concurrent finish, all terminal pairs, existing evidence fixtures, migration backup/restore, rollback, unsupported versions and tampering. Existing CLI and contract fixtures remain intact.

## Verification

Windows Python 3.14.4: `python -B internal/storage/bridge_test.py` 9/9 PASS, `python -B -m unittest discover -s internal/scaffold/sample -v` 1/1 PASS. Initial test cleanup failed on Windows open SQLite connections; fixed by closing explicitly, reran successfully. `git diff --check` passed; LF/CRLF notices only. Go formatting applied. Exact Go 1.27.5 windows/386 downloaded using isolated GOPATH/GOMODCACHE/GOCACHE with normal checksum settings; module verification and tidy-diff passed. Initial isolated long sandbox cache path caused vet subprocess path failure; retry on short isolated C:\workspace path in progress. Hosted full matrix and production/test scans pending; no claim of pass until completed.

## Limitations / review

Hard-kill recovery remains intentionally incomplete: v1 running records lack a digest, and cancelled/error terminal records require a truthful verified digest. Do not infer a pass or invent a digest; need explicit coordination on persisted verified source fingerprint and ownership/lease evidence or a future contract change. No age-only auto-cancellation. SQLite v2 is local/private, not a tamper-proof security boundary; manual corruption refuses reads/migration. Legacy corrupt records need operator-controlled recovery from backup, not silent deletion. Backups may contain private registered paths; never commit/export them. No live database migration performed. CLI diagnostic schema version requires coordination with Claude before final integration; PR should remain draft until review and checks. Request independent review of migration and storage contract.
