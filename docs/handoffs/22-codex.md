# Issue 22 — Codex licensing handoff

2026-12-23. Maintainer explicitly selected Apache-2.0 for Forge Core. Branch `feat/codex-22-apache-license`, actual base `719167736f82f95f2c8ccffe90f2dc5bda7dc548`. Coordinated with Claude in PRs #19/#21; release build work under #7 remains separate. No code, dependency, CI, release, cluster, or permission changes.

## Implementation
- Exact official Apache-2.0 `LICENSE` from https://www.apache.org/licenses/LICENSE-2.0.txt; SHA-256 `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30` verified against downloaded and staged bytes.
- `NOTICE`, README, contributor licensing terms, and `docs/decisions/licensing.md` record maintainer decision and project contributor attribution (no assertion of incorporated entity or trademark registration). Existing security policy retained.
- `THIRD_PARTY_NOTICES.md` inventories the pinned Go runtime and current module graph; original Go license/patents, test validator MIT and go-cmp BSD-3-Clause notice files copied and compared byte-for-byte to the pinned cache. Separate interpreter/container and additional standard-library notices remain for release artifact review; no comprehensive SBOM or legal audit is claimed.

## Verification
Windows/386 Go 1.27.5: `go mod verify`, `go mod tidy -diff`, `go vet ./...`, `go test -count=1 ./...`, sample Python unittest, `go build ./cmd/forge` and compiled metadata check passed. Both pinned govulncheck v1.11.0 scans (`./...`, `-test ./...`) reported no vulnerabilities. No Go sources changed. Relative README, contribution and third-party documentation links checked; staged source license and notices matched upstream bytes; `git diff --check` passed. Local run is not substitute for hosted CI (Windows link tests may skip where symlink privilege is unavailable). Hosted CI and independent review pending. Maintainer must approve merge; no release or tag created.

## Release follow-up
Package LICENSE, NOTICE, THIRD_PARTY_NOTICES.md and the applicable upstream texts preserving links, verify resolved dependency/standard-library licenses and SBOM for actual deliverables, verify artifact checksums. Handle any redistributed Python/container separately. Apache-2.0 permits commercial proprietary derivatives subject to its terms; private lab assets are outside the license scope.
