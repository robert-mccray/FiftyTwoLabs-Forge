# Parallel development runbook

## Worktree creation (Windows PowerShell)
Run these commands in your normal terminal, inside the **existing primary checkout**. Commit or otherwise preserve your own local changes first; never reset another checkout. Verify origin points to this repository. The examples use a clean, synchronized main; after setup is merged:

```powershell
git status --short --branch
git remote -v
git fetch origin
git worktree list
# Replace issue numbers/slugs with the actual assigned issues:
git worktree add -b feat/codex-123-example ../repo-Codex origin/main
git worktree add -b feat/claude-124-example ../repo-Claude origin/main
```

Use distinct sibling paths. Never reuse an existing path/branch without checking its status and ownership. If the primary checkout is clean and on main, it may be updated with `git pull --ff-only`; do not switch it automatically. Open each actual worktree in the relevant agent/IDE; cloud Codex can instead use its own remote branch. Do not launch both agents in the primary checkout. After approved merge and clean worktree, use `git worktree remove <path>` (no --force), then create a new task branch from origin/main. Keep unmerged work.

## Runtime resource lease
Write an issue comment listing proposed ports, Compose project, container names, data/volume paths, Kubernetes context/namespace, database, and whether GPU/Ollama is needed; check for existing leases. Static examples are not reservations. Check Windows listeners with `Get-NetTCPConnection -State Listen`. Allocate an unused port per task and bind localhost where possible; do not expose dev services publicly.

- Compose: use unique `docker compose -p <repo>-<agent>-<issue> config` then inspect host ports, explicit container_name, external networks/volumes and bind mounts. A distinct project name does not isolate fixed host ports, explicit names or external volumes. Adjust via a task-local override before starting. Never run down -v or prune shared resources. Stop only resources you own.
- Databases: separate local instances/databases/volume paths per task; do not copy real user data. Do not point test migrations at a shared or production database. Worker/D1: use isolated local state and no remote flags.
- Kubernetes: check context with kubectl config current-context; use explicit approved local Kind context and unique namespace for namespaced workloads; never change shared context. Cluster-wide operations require exclusive approval; do not delete shared clusters.
- Ollama/GPU: shared by default; coordinate model loads and benchmark windows. Never stop shared service or delete models.
- Secrets: each checkout uses its own ignored environment file; use placeholders or synthetic credentials for local tests. Do not copy or log secrets. No live cloud/production deployment or paid resource creation without specific approval.

## Review and release
Create a task-specific PR; include exact checks and a unique handoff. Reviewer checks diff, contracts, regression tests, security and unresolved findings. Maintainer merges only approved work, then integration checkout fetches/pulls main and reruns relevant checks. Update PROJECT-STATE once integrated. If usage limit approaches, commit scoped work and post handoff with next action. No need to relay entire chat histories.
