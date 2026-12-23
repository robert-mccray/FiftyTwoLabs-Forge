# Agent startup

For new sessions use the [copyable startup prompts](../AGENT-STARTUP-PROMPTS.md) and [parallel development](parallel-development.md). Check current GitHub issue/PR status before claiming work. The issue #2 and #3 sections below document the historical initial assignments, not a directive to reopen completed work.

Open your own task worktree after fetching the current main branch. Do not work in the integration checkout or another agent's checkout. Read AGENTS.md, docs/PROJECT-STATE.md, docs/ROADMAP.md, docs/runbooks/parallel-development.md and your issue before editing.

## Codex / issue #2

Claim issue #2 after confirming its status. Review the existing Go CLI and CI; close foundation gaps rather than rewriting working code. Own cmd/forge/, CI and the README. Coordinate the issue #3 test-only dependency and README wording; do not independently change the contract dependency files. Use isolated temporary FORGE_HOME and report exact checks. Add docs/handoffs/2-codex.md, open a scoped PR and request review.

## Claude / issue #3

Read CLAUDE.md (imports AGENTS.md) and docs/decisions/0001-contract-versioning.md. Claim issue #3 after confirming its status. Own contracts/, examples/, tests/contracts/ and the approved test-only go.mod/go.sum exception, coordinated with Codex. Preserve v1 compatibility, validate positive/negative examples, document reader-specific rules; leave runtime enforcement to issues #4/#5. Use isolated temporary FORGE_HOME. Preserve the per-issue handoff, open a scoped PR and request review.

Both lanes must wait for maintainer merge approval and must not push another agent's branch or make live resource changes.
