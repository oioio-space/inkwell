# TM1 /simplify review

Reviewer: four Sonnet reviewers (reuse, simplification, efficiency, altitude), findings consolidated and the result
re-read by the Opus integrator, 2026-12-08

Diff: `scripts/metrics.py`, `scripts/metrics-lib.sh`, `scripts/metrics_test.py`, `scripts/metrics_hooks_test.py`
(new); `scripts/heavy.sh`, `scripts/qpush.sh`, `scripts/block_done.py` (one event each), `mise.toml` (task `metrics`,
`test:py` list), `.env.reference` (`INKWELL_METRICS_DIR`), `gates/guard-overrides.json`.

## Applied

- A1 Concurrency: `collect` takes a non-blocking `flock` on `collect.lock` (a second collect exits at once); every
  unit is written with `mkstemp` + `os.replace`, so a reader never sees half a file.
- A2 Altitude: units keep raw facts (folder, branch, matched block-id tokens, per slice of at most 10 minutes) and one
  `Resolver` attributes at report time (commits on the slice's branch, then worktree or branch name, then tokens).
  A better rule re-attributes the whole history without re-reading a transcript. Events carry `cwd`.
- A3 Active time per block is the union of intervals (wall clock), with summed agent and subagent time as separate
  fields; the clamp that hid overlaps is gone.
- A4 Efficiency: a live transcript resumes from its byte offset (an unfinished last line is left for the next pass);
  one `index.json` holds source signatures; a substring check runs before `json.loads`. Incremental collect: 0.4 s.
- A5 `heavy.sh` writes its event from its single EXIT trap (with `outcome`, `load_timeout` when the exclusive wait
  gives up); `here=${BASH_SOURCE[0]%/*}` replaces two `dirname` forks; `qpush.sh` finds the failing task with a bash
  regex instead of a `grep` pipeline.
- A6 `block_done.py`: `must` keeps its signature; one `with timed(...)` per step, preflight included.
- A7 Tidy-ups: shared `in_window`, `collect_files`, `merge_by_id`; one sha256 `digest`; `gate.LEDGER` reused to name the
  obligation ledger; gh and Orca collected concurrently, gh not re-read within 2 minutes of its last refresh.

## Set aside

- The `Sources` dataclass is kept: it names each collector's input once and the tests build it directly.
- `inventory.py`'s git and gh helpers are not imported: they shell out per call with other formats; metrics needs one
  `git log` with its own fields.
- `inventory.ID` is not adopted for block ids: worktree, branch, gate and commit-scope spellings differ in case and
  suffix; the looser `BLOCK_ID` is commented where it is defined.
- A Claude Code SessionStart hook to collect is not added: `--report` collects first (`--no-collect` skips it), and
  qpush starts a detached collect after each attempt; a hook would add start-up latency to every session.
- `deferred_records` still reads the obligation ledger leniently (a broken line is passed over, never fatal): metrics must never
  fail on another tool's file.
- Residuals → TM1b: suite_cache hits and OpenRouter cost are not collected; attribution of integrator time in the main
  checkout (68 ks of 539 ks unattributed) and of opencode sessions (12 %, no branch or tool-call tokens).

## Verified

- All twelve criteria of `gates/TM1.toml` rerun after the fixes; `metrics_test.py` (21) and `metrics_hooks_test.py`
  (7) pass under `heavy.sh`.
- Real data: first collect 9.7 s (cap 90), incremental 0.4 s (cap 30), report 1.9 s; 78 % of active time attributed
  (claude 82 %, claude-subagent 77 %, codex 75 %, orca 40 of 45 workers), up from 11 % before A2.
- Hook cost: `metrics_event` is builtins only on the happy path (no fork, no lock); the `hook-overhead` criterion
  passes. `store-no-secret` passes: no prompt, message, diff or log text in the store.
- Opus re-read of the shell hooks: heavy.sh keeps the job's exit code (`capped "$@" || status=$?; exit "$status"`),
  qpush.sh's `finish` exits with the attempt's code, `timed` records `fail` on `sys.exit`, and `emit` swallows every
  error.
