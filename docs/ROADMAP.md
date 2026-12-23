# Engineering roadmap

This queue is a plan, not shipped functionality. PR #1 delivered the initial development foundation; gap-check existing code before implementing remaining work. Issue #2 owns CLI/CI hardening; issue #3 owns contract schemas, fixtures, tests and the narrowly coordinated test-only dependency exception. Issues are authoritative for live status and ownership. Complete independent tasks in parallel; do not start blocked tasks.

| Priority | Issue | Proposed owner | Dependencies |
|---|---|---|---|
| P0 | [Bootstrap Go CLI and CI foundation](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/2) | Codex | None; other lanes must not edit these files. |
| P0 | [Define versioned service and adapter contracts](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/3) | Claude | None; publish contract PR before schema-consuming work. |
| P1 | [Implement registry and SQLite persistence](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/4) | Codex (completed) | CLI foundation and contracts |
| P1 | [Implement bounded verification executor and evidence](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/5) | Claude (completed) | Contracts; agree catalog integration |
| P2 | [Scaffold synthetic service and verify end-to-end](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/6) | Codex | Registry and executor |
| P1 | [Recover interrupted verification runs](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/18) | Claude | Registry and executor; coordinated lifecycle design and review |
| P2 | [Optional local deploy and release candidate](https://github.com/robert-mccray/FiftyTwoLabs-Forge/issues/7) | Unassigned | End-to-end verification; resolve or explicitly disposition #18 before stable release; owner approval for live cluster |

## Release gates
- Review and integrate shared agent setup first.
- Claim only unblocked tasks; verify scope against current code.
- Integrate through approved PRs, rerun relevant checks, and record evidence and limitations.
- No live resource changes without specific approval.
