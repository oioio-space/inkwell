# TMP1 — temporary folders that outlive their run (2026-11-29)

Rigour: light (tooling). Tests: `scripts/scratch_test.py`, `scripts/heavy_tmpdir_test.py` (class `DiskParent`).

## Incident

`/tmp` is a 16 GB tmpfs (RAM). It filled up: a blind reviewer's shell calls failed with "disk quota exceeded".
The session scratchpad (`/tmp/claude-1000/…/scratchpad`) held 9.4 GB in 1683 entries older than a day:

| Entry | Size | Created by (session transcripts) |
|---|---|---|
| 19 × `pc1b-paul-XXXXXX` (+ `pc1b-alice-*`) | 131 MB each | a `ux-tester` agent's hand-written `lib.mjs`: `mkdtempSync(join(tmpdir(), \`pc1b-${label}-\`))`, no removal; it also pointed `XDG_CACHE_HOME` into the folder, so each profile re-extracted the ~130 MB of sidecars |
| `deskrun-first-dark-<ms>` | 163 MB | another ux driver: `` `${SP}/deskrun-${Date.now()}` `` + `mkdirSync`, no removal |
| `proof` | 778 MB | a shell command: `git clone --shared $W $S/proof` plus copied sidecars, for a perf reference build |
| `aa-new`, `aa-old` | ~220 MB each | perf A/A run outputs written to the scratchpad |

A gremlins run of the BLOB1 gate also copied the module (2.6 GB) under heavy.sh's job folder, which lived in `/tmp`.

## Root cause (one, shared)

Scratch was created without an owner that removes it, on a RAM-backed file system, and nothing reported the
growth. The repository had a lifecycle for one class only: heavy.sh's per-job TMPDIR (CI3), removed on exit and
reclaimed after a kill. Every other need (a profile to launch the app outside Playwright, a clone, a run's output)
had no helper, so each agent rewrote one with `mkdtemp`/`mkdir` in the scratchpad that the harness recommends, and
none removed it; the static rules of `scripts/scratch_guard_test.py` only see tracked files, not these drivers.
Even the owned class was on the tmpfs: heavy.sh put its folder under `${TMPDIR:-/tmp}`, so a large running job
(gremlins) took RAM. The four leaks above are four instances of this one cause, not four bugs.

## Fix

- `scripts/scratch.sh [--app] <name> <command>`: the one way to get scratch that outlives a single process. The
  folder is on disk (`/var/tmp/inkwell-scratch.<name>.XXXXXX`), locked by the command and its children, removed on
  exit, failure and INT/TERM/HUP (forwarded to the command); one left by a SIGKILL is removed by the next run once
  no process holds it, so a leak is bounded by one run. `--app` creates and checks the fresh profile CLAUDE.md
  requires (`INKWELL_DOCS`, `INKWELL_HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`) and keeps the
  user's `XDG_CACHE_HOME`: it holds only the sidecars, verified by SHA-256 before each launch.
- `scripts/heavy.sh`: the job folders move from `/tmp` to the same root, `/var/tmp/inkwell-slot.<N>` (the slot
  names are unchanged, so Go's test cache stays stable, CI3c); folders it used to leave in `/tmp` are reclaimed under
  the same lock rule. One disk root for all scratch (`scripts/scratch-lib.sh`: `scratch_root`, `reclaim_unheld`).
- Why `/var/tmp` and not `~/.cache/inkwell/scratch` (the first version, committed in c7d743c): tests bind Unix
  sockets under TMPDIR, and `sun_path` holds 103 bytes (`internal/instance`, `maxSunPath`). The deepest one,
  `<TMPDIR>/oi<n>/inkwell-<uid>/inkwell-<32 hex>.sock` (TestHandoffFallbackCreatedLate), took 116 bytes under
  `~/.cache/inkwell/scratch/heavy/inkwell-slot.1`: the instance code rightly dropped the candidate and four tests
  failed. Under `/var/tmp/inkwell-<uid>` it still took 107. `/var/tmp` is on disk (FHS; systemd-tmpfiles ages it
  out after 30 days) and as short as `/tmp`, so each slot keeps the same budget as before: 95 bytes, or 99 for a
  gate's `inkwell-job.*`. `heavy_tmpdir_test.py` checks the budget. It is shared like `/tmp`, so each folder is a
  0700 folder of its user (mktemp, or heavy.sh's slot checks), as it already was in `/tmp`.
- `scripts/tmp-usage.sh`, called by heavy.sh and scratch.sh: above 25 % of `/tmp` used (`INKWELL_TMP_WARN_PCT`) it
  prints the current user's five largest entries, session scratchpads included. It removes nothing.
- The rule is written where launches are described: CLAUDE.md « Pièges connus » and the `ux-walkthrough` skill.
  A clone that must outlive one command is a worktree (`scripts/worktree.sh`, tracked by `mise run inventory`).

Not chosen: a periodic `rm` of old entries (it deletes what a long run still uses and hides the creator); a quota
on the scratchpad (the harness owns that folder).

## Residual

- Scratch made by hand without `scratch.sh` is still possible; `tmp-usage.sh` makes it visible on the next heavy
  job, not impossible. → CI3
