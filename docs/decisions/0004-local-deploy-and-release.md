# ADR 0004: Local deployment plan and release artifacts

Status: design **merged** in PR #21, 2026-12-23. For issue #7. Part 1 is merged in PR #24. Part 2 is implemented in PRs #27–29; the maintainer published v1.0.0-rc.1 at `33f8761` after independent RC review. PR #31 resolved the prior release P2 findings. Further hardening and stable-release review remain open. **The maintainer decided on 2026-12-23 that part 3, `apply`, is not in v1.0.**

## Problem

The architecture asks for an optional deployment to a dedicated local Kind cluster, with a plan before any change, and for release files with checksums. Issue #7 also asks for proof that any other cluster is refused. Using a live cluster needs the maintainer's approval.

## Decision

The work is split so that everything except the last part can be built and tested without a cluster. Claude owns part 1 and Codex owns part 2.

| Part | Needs a cluster | Needs approval beyond the merge |
|---|---|---|
| 1. `forge deploy plan` | No | No |
| 2. Release build with checksums | No | Only to publish |
| 3. `forge deploy apply` | Yes | **Yes, before any live use** |

### 1. `forge deploy plan --service NAME --environment local`

The command never contacts a cluster and does not change registered data or migrate the database. It prints a plan as JSON and exits 0, or refuses.

- **Service.** It must be registered, and its project must match the approved template.
- **Local state.** Forge reads its database without write access. It never creates or upgrades a database, and refuses if it is missing or has another schema version. Forge uses SQLite's default rollback journal; in an externally enabled WAL mode, SQLite may create `-wal` and `-shm` sidecars even on read-only access. Codex reproduced this on disposable state without changing database bytes; this is a documented limitation, not permission to modify records.
- **Target.** Only one context name is accepted, `kind-forge-local`, which Kind gives a cluster named `forge-local`. The name is built in. There is no option to change it, and the current context is ignored.
- **Context check.** Forge reads that one context with a fixed `kubectl config view` command, which only reads local files and hides credentials. It refuses unless all of these hold:
  - the context, cluster and user are all named `kind-forge-local`
  - the server is `https` on a loopback IP address
  - certificate checks are on, and there is no proxy
  - the user has no command or plugin that supplies credentials
  - the entries hold nothing else that Kind does not write, so an unknown setting is refused too
- **Resources.** A fixed list from a template inside Forge: one namespace, one Deployment and one ClusterIP Service. The pod runs as a non-root user with a read-only root file system, no added privileges, no host mounts, no service account token, and CPU and memory limits. The image is local only and is never pulled.
- **Names.** A service ID over 57 characters, or one that ends in a hyphen, is refused, because Kubernetes would not accept the names.
- **Plan ID.** The SHA-256 of the plan's compact JSON: the target, server address, template digest, resources and expiry time. Any change gives another ID.

Plans are not stored yet. Storing them and recording approval belong to part 3, because only `apply` uses them.

### 2. Release build

- A Go program in the repository builds Windows and Linux binaries for amd64 and arm64 with `-trimpath`, then writes `SHA256SUMS`.
- Each binary ships in an archive with the repository's license and notice files, which issue #22 adds. The build fails if a file is missing. The checksums cover the archives.
- A CI job builds twice and compares the results, checks the checksums, and runs `forge version` and `forge doctor` from the unpacked archive on Windows and Linux.
- The job keeps read-only permissions and uploads the files as CI artifacts. **It never creates a tag or a GitHub release.** The maintainer publishes.

### 3. `forge deploy apply --plan ID` (after v1.0)

This gets its own design, after parts 1 and 2. It must check the target again, accept only an unexpired and approved plan, and remove only what it created.

## What the context check does not prove

A name and a loopback address do not prove that a cluster is Kind or disposable. A tunnel to a remote cluster could look the same if someone gave it the reserved name. The check stops mistakes, not a person who edits their own configuration to defeat it. `apply` will need a further check inside the cluster.

## Scope

New `internal/infrastructure/`, a release program and CI workflow, one command in `cmd/forge/`, README, tests and a handoff. Storage gains a read-only lookup beside the existing one. No change to evidence, the executor, contracts or dependencies. `kubectl` is needed only for `deploy plan`.

## Alternatives

- **Kubernetes Go client.** A large runtime dependency, while Forge has none today.
- **Reading kubeconfig in Forge.** It is YAML, which the standard library cannot read, and merging several files correctly is easy to get wrong.
- **Letting the operator choose the context.** More flexible, but one typing mistake could then reach a real cluster.
- **Leaving deployment out of v1.0.** The architecture calls it optional. If the maintainer prefers this, part 2 stands alone.

## Tests required

On Windows and Linux, with a stand-in for `kubectl`: every refusal above, one at a time; a current context that points elsewhere; missing, slow, failing or oversized `kubectl` output; a changed project; the same input giving the same ID and any change giving another; and proof that only the one read-only command is ever run. No test uses a real cluster.

## Open before a stable release

- Issue #22 licensing and #18 interrupted-run recovery are integrated. SPDX SBOM and packaged binary scans were added in #29. #31 resolved the prior P2 ambient Git hook/filter and Unicode 17 notice findings for the RC.
- Claude retains minimum supported Git enforcement and SPDX schema-validation follow-ups; verify a fresh candidate and require separate maintainer publication approval for stable release. ARM64 runtime coverage and signing remain limitations; no live apply or production-readiness claim.
