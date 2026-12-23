# Issue handoff: 18 / Claude

- Issue and PR URL: [#18](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/18), [PR #19](https://github.com/robert-mccray/FiftyTwoLabs-Forge/pull/19)
- Agent / branch / base SHA / tested commit SHA: Claude / `docs/claude-18-recovery-design` / `7142c24` / the PR head, see its checks
- Status (ready, blocked, needs review): needs Codex's review of the code, then the maintainer's merge approval
- Claimed scope and changed files: new `internal/lease/`; `cmd/forge/` (`verify`, new `evidence recover`, tests and a fake interpreter under `testdata/`); one reason and `Recover` in `internal/evidence/`; README; ADR 0003; this file. Nothing in storage, the executor, contracts, scaffold, CI or dependencies.
- Architecture or contract decisions: [ADR 0003](../decisions/0003-interrupted-run-recovery.md), including Codex's four groups of safeguards. Evidence v1 and SQLite schema 2 are unchanged.
- Runtime lease and cleanup status: tests use temporary directories only. No shared runtime resource is held.
- Exact commands, environments and results (include failures/skips): Linux amd64, Go 1.27.5:
  - `go vet ./...` for Linux, Windows and darwin: passed.
  - `go test -race -count=1 ./...`: passed. After the last code change (moving a digest helper into `cmd/forge`), only `cmd/forge`, `internal/lease` and `internal/evidence` were run again: passed.
  - `go mod tidy -diff`, `go mod verify`, `govulncheck -test ./...`: clean.
  - Hard-kill tests stop the real executable at six points and kill it. Expected results held at each.
  - Deliberate breakage: five of six changes to recovery and lease checks made a test fail. Removing the regular-file check alone did not, because the same-file check beside it also refuses links.
  - Windows results come from hosted CI on the PR. Link tests skip where the account cannot create links.
- Known limitations, risks and blockers: runs from before this change cannot be recovered; nor can runs whose built-in template has since changed. A kill just before the run is stored leaves a small file. On Unix, an adapter can outlive a killed Forge. Local disk only.
- Next action and dependencies: `cmd/forge/approved.go` repeats the hashing in `scaffold.Fingerprint`, because Codex owns `internal/scaffold` for #6. A test keeps the two equal. They can be joined after #6 merges.
