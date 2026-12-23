# ADR 0003: Recovering interrupted runs

Status: **proposed**, 2026-12-23. For issue #18. Codex reviewed the design and accepted it with the safeguards below. It is implemented in PR #19 and takes effect only if the maintainer approves the merge.

## Problem

If Forge is killed outright during `forge verify`, the run stays `running` for good. Evidence v1 needs the template digest to close a run as `failed/error`, and today the digest is only in the memory of the killed process.

## Decision

1. **Each run holds an operating system lock on its own file**, `runs/<run id>.lock` in the Forge state directory. The system releases the lock when the process ends for any reason. If another process can take the lock, the owner is gone. No process ID, clock or age is involved.
2. **The file also stores the facts needed to close the run**: a format version, the run ID, service, start time, whether the project matched its registration (`met` or `failed`), and the verified template digest. The digest is required for `met` and forbidden for `failed`, so a lost digest cannot pass for a failed precondition.
3. **Recovery is an explicit command**: `forge evidence recover --id RUN`. No other command changes a stale run.

### Order of steps in `verify`

1. Check the project and compute the digest. This moves ahead of storing the run.
2. Create the file, take the lock, write the facts and flush them to disk.
3. Store the run as `running`.
4. Run the adapter and store the result.
5. Once the result is confirmed as stored, delete the file, then release the lock.

If the file cannot be made, `verify` refuses to run. If step 3 or 4 fails or its outcome is unclear, the file stays.

A crash before step 3 leaves a file but no run, and recovery reports that the run was not found. The file stays, because a storage process that outlived Forge may still be storing the run. A crash after step 3 can always be recovered.

### What `recover` does

| Situation | Result |
|---|---|
| Lock is held | Refused: the run is still active |
| Lock is free, digest stored | Closed as `failed/error` |
| Lock is free, no digest stored | Closed as `failed/skipped`, because nothing was going to run |
| File is missing or invalid, including every run from before this change | Refused: the run stays `running`, and the message suggests running `verify` again |
| File describes another run, service or start time, or a digest other than the embedded template's | Refused: the run stays `running` |
| Clock is earlier than the run's start | Refused: the message suggests checking the clock |
| Run is not found | Refused: the file stays, and trying again is suggested |
| Run is already finished | Refused: finished evidence never changes. A file left behind is deleted |

Recovery holds the lock while it works, never creates a missing file, and uses the existing storage rule that only a `running` run can finish. Two recoveries at once therefore cannot both succeed.

### Safeguards

- **Paths.** The run ID is checked before it becomes a file name. Files are opened inside the state directory only, and a link in place of the `runs` directory or the file is refused.
- **Contents.** At most 4 KiB, read with the strict decoder that rejects duplicate, unknown and trailing data.
- **Lifecycle.** A file is created exclusively and never replaced or reused. After taking the lock, Forge checks that the name still refers to the file it locked. Taking the lock never waits, and a held lock is reported differently from any other error.
- **Digest.** It is compared with the template built into Forge, never recomputed from the project, which may have changed.
- **No guessing.** Forge does not clean up files of runs it cannot account for.

## What a recovered record means

- It is never a pass, and it has no measurements.
- `finished` is when the run was closed, not when Forge was killed, which is unknown.
- The reason is a new fixed sentence: `interrupted before a result was recorded`. Evidence v1 allows any reason text, so its schema does not change. Export must recognize the sentence, or it would redact it.
- It says nothing about leftover processes. On Unix, an adapter can outlive a killed Forge. On Windows, the job object stops it, except for an adapter that was created suspended and had not yet joined the job; it never runs, but may remain.

## Scope

New `internal/lease/`; changes to `cmd/forge/`, one reason in `internal/evidence/`, README and tests. **No change to the SQLite schema, storage, the executor, evidence contracts, CI or dependencies.** Unix uses `flock`; Windows uses `LockFileEx` through the standard `syscall` package.

## Alternatives

- **Digest and owner in SQLite.** Keeps everything in one place, but needs schema version 3 and another migration, and still needs a lock to prove that the owner is gone.
- **Process ID and start time.** IDs are reused, and start times are read differently on each system.
- **Lease with a time limit.** A paused laptop looks the same as a crash.
- **Automatic recovery on every command.** Convenient, but read-only commands would then change evidence.

## Risks

- `flock` is unreliable on some network file systems. The state directory must be on a local disk. The lock proves nothing about an owner on another computer.
- After an upgrade that changes the built-in template, runs interrupted before it cannot be recovered.
- A kill in the short gap before the run is stored leaves a small file that nothing deletes.
- Restoring only the database loses the lock files, so its unfinished runs cannot be recovered. That is the safe outcome.
- Someone who can write to the state directory can forge a lock file, as they already can the database.
- Windows may release locks a moment after a process ends, so recovery can briefly report a run as active. Trying again is enough.

## Evidence so far

A small Linux experiment held a lock in a Go process that had started a child process, then sent SIGKILL to the Go process. In 10 of 10 tries the lock was held before the kill, and free after it while the child was still running. The tests below now cover both systems; results are in the [handoff](../handoffs/18-claude.md).

## Tests

On Windows and Linux, with the real executable: hard kill before and after the run is stored, and during the adapter; recovery refused while a run is active; two recoveries at once; a run from before this change; a damaged or mismatched file; a second recovery of the same run; export of a recovered run; and the file is gone after a normal pass, failure, skip and cancel.
