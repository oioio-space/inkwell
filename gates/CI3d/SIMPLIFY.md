# Diff: working tree of the CI3d worktree (uncommitted)

Reviewer: Sonnet 5.5 (block session), `/simplify` by hand on `scripts/heavy.sh`, `scripts/heavy_scope_test.py`, `mise.toml`,
`gates/guard-overrides.json`. Light tier (tooling).

## Applied

- One `cleanup` function, one `trap … EXIT` at the top level, replacing the TMPDIR-only trap of `job_tmpdir`: scope stop and
  folder removal share a single exit path (INT, TERM, HUP only `exit` with 130/143/129, so the EXIT trap does the work).
- The job runs in the background and is waited for: bash defers a trap until a foreground child ends, so a signal to heavy.sh
  would otherwise not stop the scope until the command finished. stdin is kept with `<&0`.
- Scope stopped right after the command too (`stop_scope`), so the exclusive measurement's "after" sample and its jsonl record
  are taken with nothing left running.
- Mechanism: `systemctl --user stop <unit>` on a named scope (systemd.kill(5): all processes of the unit's control group are
  killed); `--collect` alone only garbage-collects a unit already dead, it does not kill members.

## Dismissed

- A shared helper for the test's process lookup: one user, kept local.
- Killing by process group in the trap: misses children that called `setsid`, the exact case.
