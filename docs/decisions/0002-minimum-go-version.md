# ADR 0002: Minimum Go version

Status: maintainer approved, 2026-12-23. Amends ADR 0001, which ruled out a minimum Go version change.

- `go.mod` requires Go 1.27.5, the latest stable Go release on that date.
- Reason: `govulncheck -test` on Go 1.23.12 reports three reachable advisories in the standard library's `net/url` (GO-2025-4010, GO-2026-4601, GO-2026-6218), through the contract tests' JSON Schema validator. No Go 1.23 release fixes them. The maintainer chose to raise the version instead of accepting an exception.
- The full patch number is deliberate. `go 1.27.0` would still allow builds with patches that lack later fixes.
- Contributors need Go 1.27.5 or later. With default settings, Go 1.21 and later download it automatically.
- CI must test with Go 1.27.5 or a later 1.27 patch.
- No `toolchain` line, `replace` line, vulnerability exception or disabled checksum verification is approved. The validator remains test-only.
- Raise the patch when a Go security release affects Forge. Moving to a new Go minor version needs its own decision.
