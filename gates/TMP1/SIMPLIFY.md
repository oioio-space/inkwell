# Diff: 8da5d83.. (working tree of the main checkout, uncommitted)

Reviewer: Opus (block session), 2026-11-29, `/simplify` with four read-only angle agents (reuse, simplification,
efficiency, altitude; Sonnet), findings checked and applied by Opus. Scope: `scripts/heavy.sh`, `scripts/scratch.sh`,
`scripts/tmp-usage.sh`, `scripts/scratch-lib.sh` (first named `reclaim-unheld.sh`), `scripts/scratch_test.py`, `scripts/heavy_tmpdir_test.py`.

## Applied

- Reuse / simplification / altitude (three agents, same finding): the unheld-folder reclaim loop (open, `flock -n`,
  `rm -rf`) was copied in heavy.sh and scratch.sh; now one sourced function, `scripts/scratch-lib.sh`
  (`reclaim_unheld <find arguments>`), as `scripts/pinned-path.sh` is sourced.
- Simplification: heavy.sh's legacy `/tmp` sweep built an array and a second `find`; now two `reclaim_unheld` calls,
  the `/tmp` one skipped when the parent is `/tmp` (no folder is listed twice).
- Simplification: `--app`'s check after `mkdir` + `export` could not fail; removed. The `set +e; wait; status; set -e;
  exit` tail is `wait "$child"` alone (set -e carries its status, the EXIT trap removes the folder).
- Efficiency: `$(id -u)` forks replaced by bash's `$UID` in the new code.

## Skipped

- Shared test `setUp` between `scratch_test.py` and `heavy_tmpdir_test.py`: about ten lines, different env keys; a
  shared module across test files is not used elsewhere in `scripts/`.
- Usage text by `sed -n '2,18p' "$0"`: same idiom as heavy.sh; kept for consistency (range checked).
- The pre-child `trap 'exit N'` lines: not redundant. Before the command starts, an untrapped TERM would kill bash
  without running the EXIT trap and leave the folder.
- Throttling or dropping `tmp-usage.sh` from heavy.sh: it costs one `df` and `stat` per job, a few milliseconds,
  against jobs of seconds to hours; heavy.sh is where every agent's test passes, so that is where the report is seen.
  Moving it to `pregate` only would hide a leak for days.
- Dropping the legacy `/tmp` sweep: folders left by pre-TMP1 heavy.sh in other worktrees would stay in RAM until
  reboot; the sweep is two `find` calls on `/tmp`'s top level.
- `time.sleep(0.2)` after `killpg` in a test: the folder's lock is released by the kernel when the group dies; the
  sleep is a short margin for reaping, the assertion after it is exact.
- Altitude: set `TMPDIR` to the disk root for the whole Claude session (`.claude/settings.json` env). It would cover
  hand-made scratch, the residual, but `/tmp/claude-<uid>/…/scratchpad` is chosen by the harness, not by `TMPDIR`,
  and changing the session configuration is the user's call. Filed as the TMP1 residual under CI3 in `PROGRESS.md`. → CI3
