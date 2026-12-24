# Engineering roadmap

The GitHub issue queue is authoritative for live status and ownership. This snapshot is based on main `c3c8132` and its merged PRs. Claim only unblocked tasks, use isolated worktrees, and coordinate shared files before editing.

| Priority | Issue | Owner/status | Dependencies / next step |
|---|---|---|---|
| P0 | [CLI and CI foundation](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/2) | Codex — complete | Merged #9 |
| P0 | [Versioned service and adapter contracts](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/3) | Claude — complete | Merged #10 |
| P0 | [Go security toolchain](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/11) | Codex — complete | Go 1.27.5 minimum; merged #12 |
| P1 | [Registry and SQLite persistence](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/4) | Codex — complete | Merged #16; schema 2/backup compatibility |
| P1 | [Bounded verification executor and evidence](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/5) | Claude — complete | Merged #13/#14 |
| P2 | [Scaffold and end-to-end verification](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/6) | Codex — complete | Merged #20 |
| P1 | [Interrupted-run recovery](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/18) | Claude — complete, independently reviewed #19 | Legacy runs not recoverable; local-disk ownership only |
| P2 | [Apache-2.0 licensing](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/22) | Codex — complete | Merged #23; release notices reviewed separately |
| P2 | [Optional local deploy and release candidate](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/7) | Claude: deploy and release hardening/version; Codex: build, independent review and integration | Plan-only #24; release #27–29; disposition P2 Git isolation/Unicode notice, then RC verification and publication approval |

## Release gates
- Maintain approved scope: `deploy apply` is after v1.0; no live cluster action without specific approval.
- Review fixes against exact commits, run source, packaging, SBOM, binary scans and native smoke gates, record precise evidence and limitations. ARM64 is cross-built only; no production claims.
- Prepare the RC version as an approved PR; maintainer approves merge, tag and release publication separately. CI uploads unsigned time-limited artifacts only.
- See [project state](PROJECT-STATE.md) and [ADR 0004](decisions/0004-local-deploy-and-release.md) for current outstanding gates.
