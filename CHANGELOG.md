# Changelog

## Unreleased

## 1.0.0

- The program works the same as in 1.0.0-rc.1; only its version number changed.
- A guide to installing, upgrading and removing Forge, and a clearer security policy.
- GitHub attestations for release files built from `main`.
- The release build refuses Git older than 2.32.
- The release build ignores Git tags, so tagging a release no longer changes the checksums of a rebuild.

## 1.0.0-rc.1 (pre-release, 2026-12-24)

- Initial CLI, manifest validation, SQLite registry, approved HTTP scaffold.
- Bounded embedded verification, durable run state, evidence export and status.
- Windows/Linux build and test workflow; release gates remain open.
- Recovery of interrupted runs and a plan-only local deployment.
- Reproducible, unsigned release archives with license notices, a bill of materials and a vulnerability scan.
