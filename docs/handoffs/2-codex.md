# Issue handoff: 2 / Codex - implementation in progress

- Issue: https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/2
- Branch: `feat/codex-2-cli-ci`; approved upstream base `ad4e43a6c77456c538b933b978de04a197e9a9ac`. Local mirror baseline `56749d68c844da1097d45651dbb274ff9946e61e` has the identical tree `608457910e604444ee49db4683a67b0ce5ed7661`; local remote fetch is blocked by DNS. Do not push the mirror ancestry.
- Status: implementation started, not ready to close issue #2. Scoped edits: `cmd/forge/main.go`, `cmd/forge/main_test.go`.
- Diagnostic `doctor` probes Python 3.10+ and SQLite without opening Forge state; reports supported schema and `state_inspected: false`. Help includes `-h`. Invalid command shapes fail before storage opens. Existing storage operations and contract schemas are unchanged.
- Regression test proves diagnostics and malformed command shapes leave an absent FORGE_HOME absent. Existing golden path still passes. Runtime uses isolated temporary state and synthetic loopback fixture; no Docker/Kind/cloud or GPU lease.
- Windows Go 1.26.5 (386), Python 3.14.4: `gofmt -w cmd/forge/main.go cmd/forge/main_test.go`, `go vet ./...`, `go test -count=1 ./...`, `go build -o <temporary-exe> ./cmd/forge`, `go run ./cmd/forge doctor` (asserted no state creation), and `git diff --check` passed. Linux and hosted CI for these changes not yet verified.
- Remaining #2 work: executable exit-code/smoke verification across platforms, formatter and CI action pinning, review dispatch parsing for consolidation, and coordinate README wording with issue #3 once its test-only dependency is verified. No `go.mod`, `go.sum`, schemas or runtime enforcement changes; those are separate lanes. Do not auto-merge.
