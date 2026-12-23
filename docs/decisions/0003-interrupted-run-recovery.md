# ADR 0003: Recovering interrupted runs

Status: **proposed**, 2026-12-23. For issue #18. Not approved, and nothing here is implemented.

## Problem

If Forge is killed outright during `forge verify`, the run stays `running` for good. Evidence v1 needs the template digest to close a run as `failed/error`, and today the digest is only in the memory of the killed process.

## Decision

1. **Each run holds an operating system lock on its own file**, `runs/<run id>.lock` in the Forge state directory. The system releases the lock when the process ends for any reason. If another process can take the lock, the owner is gone. No process ID, clock or age is involved.
2. **The file also stores the facts needed to close the run**: a format version, the run ID, and the verified template digest. If the project did not match its registration, there is no digest, because nothing was going to run.
3. **Recovery is an explicit command**: `forge evidence recover --id RUN`. No other command changes a stale run.

### Order of steps in `verify`

1. Check the project and compute the digest. This moves ahead of storing the run.
2. Create the file, take the lock, write the facts and flush them to disk.
3. Store the run as `running`.
4. Run the adapter and store the result.
5. Delete the file, then release the lock.

A crash before step 3 leaves a file but no run, and recovery reports that the run was not found. A crash after step 3 can always be recovered.

### What `recover` does

| Situation | Result |
|---|---|
| Lock is held | Refused: the run is still active |
| Lock is free, digest stored | Closed as `failed/error` |
| Lock is free, no digest stored | Closed as `failed/skipped`, because nothing was going to run |
| File is missing or invalid, including every run from before this change | Refused: the run stays `running`, and the message suggests running `verify` again |
| Run is already finished | Refused: finished evidence never changes |

Recovery holds the lock while it works, never creates a missing file, and uses the existing storage rule that only a `running` run can finish. Two recoveries at once therefore cannot both succeed.

## What a recovered record means

- It is never a pass, and it has no measurements.
- `finished` is when the run was closed, not when Forge was killed, which is unknown.
- The reason is a new fixed sentence: `interrupted before a result was recorded`. Evidence v1 allows any reason text, so its schema does not change. Export must recognize the sentence, or it would redact it.
- It says nothing about leftover processes. On Unix, an adapter can outlive a killed Forge. On Windows, the job object stops it.

## Scope

New `internal/lease/`; changes to `cmd/forge/`, one reason in `internal/evidence/`, README and tests. **No change to the SQLite schema, storage, the executor, evidence contracts, CI or dependencies.** Unix uses `flock`; Windows uses `LockFileEx` through the standard `syscall` package.

## Alternatives

- **Digest and owner in SQLite.** Keeps everything in one place, but needs schema version 3 and another migration, and still needs a lock to prove that the owner is gone.
- **Process ID and start time.** IDs are reused, and start times are read differently on each system.
- **Lease with a time limit.** A paused laptop looks the same as a crash.
- **Automatic recovery on every command.** Convenient, but read-only commands would then change evidence.

## Risks

- `flock` is unreliable on some network file systems. The state directory must be on a local disk.
- Restoring only the database loses the lock files, so its unfinished runs cannot be recovered. That is the safe outcome.
- Someone who can write to the state directory can forge a lock file, as they already can the database.
- Windows may release locks a moment after a process ends, so recovery can briefly report a run as active. Trying again is enough.

## Evidence so far

A small Linux experiment held a lock in a Go process that had started a child process, then sent SIGKILL to the Go process. In 10 of 10 tries the lock was held before the kill, and free after it while the child was still running. Windows has not been tried.

## Tests required

On Windows and Linux, with the real executable: hard kill before and after the run is stored, and during the adapter; recovery refused while a run is active; two recoveries at once; a run from before this change; a damaged or mismatched file; a second recovery of the same run; export of a recovered run; and the file is gone after a normal pass, failure, skip and cancel.
