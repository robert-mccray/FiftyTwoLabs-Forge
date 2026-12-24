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
- **Left for the next change:** a software bill of materials, scanning the final files, and the standard-library notices.

## Bill of materials, notices and binary scan

- **Branch and base:** `feat/claude-7-release-inventory`, from `637aef1` (PR #28 merged).
- **Bill of materials:** each archive carries `SBOM.spdx.json` (SPDX 2.3) for its binary: Forge at the commit, and the Go standard library. The build already refuses a binary with any third-party module. The date is the commit time, so rebuilds stay identical.
- **Notices:** `docs/licenses/go-stdlib-notices.txt` holds the notices that compiled standard library files carry besides the Go license. `TestStandardLibraryNotices` compares it with the pinned toolchain, for all four targets.
- **Scan:** `verify.py --scan` runs `govulncheck` v1.11.0 on the binaries taken from the archives. The release workflow runs it.
- **Checks on Linux amd64, Go 1.27.5:** all Go tests; vet for Linux, Windows and darwin; tidy, module verification and the source scan; two builds with identical archives; the scan and the native smoke test. `spdx-tools` 0.8.3 accepted all four documents (run by hand, not in CI).
- **Checks that the new checks fail when they should:** a binary built with Go 1.23.12 is reported by the scan; a missing notice line or file name fails the test; a bill of materials from another archive is refused.
- **Limits:** the notices test looks for copyright and public-domain wording, so it does not cover data without such a line, such as the Unicode tables. This is not legal advice. The scan knows only the vulnerabilities published on the day it runs.
- **Still open before a release:** independent review, and the maintainer's approval to publish.

## Version 1.0.0-rc.1 and the fixes from Codex's review

- **Branch and base:** `feat/claude-7-rc1`, from `e9c7bb1` (PR #30 merged).
- **Finding on PR #28 (Git hooks and filters):** all Git calls of the build, and those Go makes, now ignore user and system configuration, the default attributes file and every `GIT_*` variable. The clone has hooks turned off. `verifySource` then compares every file with the commit, byte for byte, so the result does not depend on that isolation.
- **Finding on PR #29 (Unicode data):** archives carry the Unicode License V3, and the bill of materials lists the Unicode Character Database 17.0.0, plus the CLDR time zone names on Windows. The license text comes from the `unicode-org/icu` repository. `verify.py` now checks components, licenses, relationships, both digests and the namespace.
- **Version:** `1.0.0-rc.1` in `cmd/forge` and `cmd/forge-release`; a test compares them. Evidence v1 and its schema are unchanged.
- **Checks on Linux amd64, Go 1.27.5:** all Go tests; vet for Linux, Windows and darwin; tidy, module verification and the source scan; the binary scan and native smoke test; `spdx-tools` 0.8.3 on all four documents, by hand. A build with a synthetic hook, filter and attributes file set for the user gave the same archives as a clean build.
- **Limits:** the isolation needs Git 2.32 or later; with an older Git, only the comparison protects the build. Someone who controls the machine, the Go toolchain or Git itself can still change a build. The archives are unsigned, and arm64 is not run.
- **Still open before a release:** Codex's review of this change, and the maintainer's approval to merge, tag and publish.

## Pre-release v1.0.0-rc.1

- **Published** by the maintainer on 2026-12-24 at 05:50 UTC, from `33f8761` (PR #31 merged), after Codex's review passed: <https://github.com/robert-mccray/FiftyTwoLabs-Forge/releases/tag/v1.0.0-rc.1>
- **Checked afterwards on Linux:** the tag points to that commit. The five public files are identical to a local build, whose checksums match the hosted build. `verify.py --compare --scan --smoke` passed on the downloaded files.
- **Follow-up on `fix/claude-7-git-minimum`:** the build refuses Git older than 2.32, which would silently ignore the isolation settings. Codex's review found that the first version checked too late, after `git status`. The check now comes before every other Git command, and a stand-in Git in the tests records the calls.
- **SPDX schema, on `test/claude-7-spdx-schema`:** `TestSBOMMatchesSPDXSchema` checks the bill of materials for all four targets against the official SPDX 2.3 schema, with the existing test-only validator. The schema checks structure, not whether identifiers exist or licenses are valid; `verify.py` checks the exact components and relationships.
- **Open:** builds from `main` still report `1.0.0-rc.1`, so a development build looks like the pre-release; the next version needs a maintainer decision.

## Archive tests for v1.0.0

The maintainer approved a checklist for the stable release on 2026-12-24; the issue lists all eight items. This change covers four of them, on `test/claude-7-archive-quickstart` from `dd2e44a`:

- **Quickstart from the archives:** `verify.py --smoke` now follows the README's quickstart with the native archive, outside the repository, and checks that the sanitized export does not name the service, owner or path.
- **arm64:** the smoke job also runs on `ubuntu-24.04-arm` and `windows-11-arm`.
- **Upgrade:** `--upgrade-from` creates data with the published `1.0.0-rc.1` archive, whose checksums are pinned, and compares what the new build reads.
- **Real cluster:** a separate job creates an empty Kind cluster named `forge-local`, runs `deploy plan`, asks the API server to check the planned resources without storing them, compares the cluster before and after, and deletes it. The maintainer approved this for CI only.
- **Limits:** the job uses the Kind and kubectl versions of the GitHub image, so they change with it. The dry run uses the `default` namespace, because the planned one does not exist.

## User docs and attestations for v1.0.0

- **Docs:** `docs/INSTALL.md` covers installing, upgrading, removing and known limits. `SECURITY.md` names the supported version and a private way to report problems, which needs GitHub's private vulnerability reporting switched on. The Linux commands were run with the public `1.0.0-rc.1` files.
- **Attestations:** a job in `release-build.yml` attests the four archives and `SHA256SUMS`, then verifies them. It runs only on pushes to `main`, after all other jobs, and only it has `id-token: write` and `attestations: write`. The maintainer approved both permissions on 2026-12-24.
- **Limit:** the job cannot run on a pull request, so its first real run is after the merge. Release files must be the exact files from that run, or a rebuild with the same checksums.

## The v1.0.0 commit

The version is `1.0.0` in the CLI, the release tool and the verifier. Nothing else in `cmd/forge`, `internal`, `contracts` or the modules changed since `1.0.0-rc.1` (`33f8761`), so there is no second release candidate. The upgrade test still starts from the published rc.1 files. Publishing needs an independent review of the exact release commit and the maintainer's approval.

**Tags changed the build.** After `v1.0.0-rc.1` was tagged, a rebuild of `main` in a clone with tags gave other checksums than hosted CI, whose checkout has none. Go stamps a module version made from the tags. The release tool now clones without tags. The published rc.1 files are not affected; rebuild that version from a clone made with `--no-tags`.

**Codex's review of `932993d`** (PR #38) found no problem in the program. Fixed since: the attestation command in `docs/INSTALL.md` now names the release workflow; `RELEASE-INFO.txt`, the README and the cluster check say exactly what is true for a stable release; CI makes its second build from a checkout with an extra local tag. The maintainer has switched private vulnerability reporting on: on 2026-12-24 the GitHub API reported `enabled: true`. The integration owner updates `PROJECT-STATE.md`, `ROADMAP.md`, `v1-foundation.md` and ADR 0004, which still describe the pre-release.
