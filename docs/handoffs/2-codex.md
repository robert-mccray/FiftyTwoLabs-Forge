# Issue handoff: 2 / Codex — acceptance implementation

- Issue: https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/2
- Draft PR: https://github.com/robert-mccray/FiftyTwoLabs-Forge/pull/9
- Branch: `feat/codex-2-cli-ci`; approved upstream main `ad4e43a6c77456c538b933b978de04a197e9a9ac`. Published prior PR head `31b40014d62db47a6e1319d517f5927ef0e0ecf3` has that exact parent and tree `7618100303a5df975749fc4a092456e5571ddbf3`, matching local mirror head `3b5cbf6a119b3fef9736dae8e7d8831e080ff88c`. Local fetch remains blocked by DNS. Never push reconstructed mirror ancestry; publish only a verified tree atop the actual remote PR head with an expected-head check, without force.
- Status: acceptance implementation and local verification complete; hosted CI and independent review pending on the updated revision. Do not close issue or merge without maintainer approval.
- Scope: `cmd/forge/main.go`, `cmd/forge/main_test.go`, existing `.github/workflows/ci.yml`, coordinated CLI-only `README.md`, this handoff. No contract, module, storage, shared state docs or runtime enforcement edits.
- Doctor probes Python 3.10+ and SQLite without opening or creating Forge state, reports supported schema and `state_inspected: false`; help/version remain dependency-free. Invalid command shapes and service IDs are rejected before storage opens. State command parsing is performed once. Exit codes 0 (success), 1 (operational/verification failure), 2 (usage error) and stdout/stderr behavior are documented and tested with a compiled binary.
- Regression tests cover help aliases, malformed arguments, empty state path, pre-existing synthetic non-database file, missing Python and no-state diagnostics, plus existing golden path including tamper denial. The existing verification behavior remains intact.
- CI uses full SHA pins for checkout v4, setup-go v5 and setup-python v5 (resolved via their upstream Git tag refs). Explicit Windows 2022/Ubuntu 24.04 images and Python 3.10/3.13 matrix; Go 1.23.x selects the latest patch in the existing minimum minor, avoiding exact 1.23.0 selection if #3 normalizes go.mod. Formatting checks LF-normalized tracked Go source without changing shared .gitattributes; uncached Go tests include executable smoke; Python sample tests and build are explicit gates. Read-only contents permission, checkout credential persistence disabled, bounded job timeout.
- Coordination: issue #3 comment https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/3#issuecomment-7989380210 explains CI Go selection and requests Claude review. Claude retains go.mod/go.sum, contracts and validator choice; README dependency claim is unchanged pending verified selection. No toolchain directive or minimum released Go version change.
- Runtime: unique temporary FORGE_HOME and build path, tests use temporary synthetic fixtures and OS-assigned loopback port. No Docker, Kind, cloud, GPU, shared database or fixed port lease.

## Verification (2026-12-23)

Local Windows, Go 1.26.5 windows/386, Python 3.14.4 / SQLite 3.50.4. Tested source equals the scoped changes to the verified prior PR tree; remote final tree and CI result will be recorded in the PR.

| Command | Result |
|---|---|
| LF-normalized tracked Go bytes compared with `gofmt` output | Passed (9 files) |
| `go vet ./...` | Passed |
| `go test -count=1 -v ./...` | Passed (7 tests, including compiled executable smoke) |
| `python -B -m unittest discover -s internal/scaffold/sample -v` | Passed (1 test) |
| `go build -o <temporary-exe> ./cmd/forge` | Passed |
| `<temporary-exe> doctor` | Exit 0, valid diagnostic, absent FORGE_HOME remains absent |
| `git diff --check` | Passed (Git warns about checkout CRLF conversion, not formatting defects) |
| `git fetch origin` | Blocked: DNS cannot resolve github.com; GitHub API verifies upstream and PR ancestry instead |

Prior PR-head hosted run 51309227627 succeeded with the earlier workflow; it is not verification of the updated CI. Local Linux, Go 1.23.x, and Python 3.10/3.13 were not independently exercised locally; wait for the new hosted matrix. Schema contract suites are Claude's #3 scope and are not present in this branch. No release/production readiness claim.

Next: verify the new remote commit and full CI matrix, resolve any findings, request independent review, then await maintainer approval. Only after #2 is approved/integrated and #3 dependency gate clears may the next eligible issue be claimed. No automatic merge.
