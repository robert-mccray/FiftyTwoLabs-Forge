# Issue handoff: 7 / Claude

- Issue and PR URL: [#7](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/7), part 1 of [ADR 0004](../decisions/0004-local-deploy-and-release.md); the PR is linked from the issue
- Agent / branch / base SHA / tested commit SHA: Claude / `feat/claude-7-deploy-plan` / `281f6d4` / the PR head, see its checks
- Status (ready, blocked, needs review): merged in PR #24 as `170e312`
- Claimed scope and changed files: new `internal/infrastructure/`; `forge deploy plan` in `cmd/forge/`, with tests and a stand-in for kubectl; a read-only lookup in `internal/storage/`, agreed with Codex on the PR; one README bullet; status lines in ADRs 0003 and 0004; this file
- Architecture or contract decisions: ADR 0004. No dependency, schema, contract, executor or CI change. The existing storage path is unchanged.
- Runtime lease and cleanup status: no cluster, container or port was used
- Exact commands, environments and results (include failures/skips): Linux amd64, Go 1.27.5:
  - `go vet` for Linux, Windows and darwin; `go test -count=1 ./...`; `go mod tidy -diff`; `go mod verify`; `govulncheck -test ./...`: passed.
  - `go test -race` for `cmd/forge` and `internal/infrastructure`: passed.
  - By hand, with the real kubectl v1.38.0 and a synthetic configuration: the Kind entry gave a plan although the current context pointed elsewhere; an added proxy and a missing configuration were refused.
  - By hand, with the Kubernetes Go types in a throwaway module: all three resources decode strictly, and the pod passes the `restricted` Pod Security checks.
  - Windows results come from hosted CI on the PR.
  - Codex's review of `ebdfce2` found that the first version created or upgraded the local database, even when it refused. Tests now compare every state file before and after: with no state, on success, on refusal, and with an older database.
  - `TestRealKubectl` uses the installed kubectl with a synthetic configuration, and skips where there is none.
- Known limitations, risks and blockers: the resources have never run on a cluster. A name and a loopback address do not prove that a cluster is Kind.
- Next action and dependencies: Codex builds part 2, the release build, after #22. Part 3, `apply`, is not in v1.0, by the maintainer's decision of 2026-12-23. A later release needs its own design and approval before any live use.

## Follow-up to the release build (PR #27)

- **Problem:** the review of PR #27 found that files Git ignores, such as `sample/__pycache__`, could get into a release binary. The PR was merged before the fix.
- **Fix:** the build uses a fresh local clone of the commit, the embed line names its three files, and only Go settings that say where to find and check modules are taken from the caller.
- **Tests:** `TestCheckoutHasOnlyCommittedFiles`, `TestOnlyApprovedFilesAreEmbedded`, and a release workflow that does its second build with ignored files present and compares the hashes.
- **Still open before a release:** a software bill of materials, scanning the final files, and the standard-library notices.
