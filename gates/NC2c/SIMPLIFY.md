# NC2c — /simplify review (implementation diff of NC2b + NC2c)

Reviewer: Claude Opus 5.5 (claude-opus-5-5), effort medium, Orca worker task_6be2c6dbcd32, 2026-12-21. Tree:
the NC2b worktree (branch NC2b), `git diff HEAD` over the ten files named in the task.
Angles: reuse, simplification, efficiency, altitude.

## Applied

1. **Reuse — one qlog carry-forward reader** (`scripts/netsim/c5model.py`). `pto_updates` and `pto_series` each
   re-implemented the same loop (carry `smoothed_rtt`/`rtt_variance` forward, compute the PTO in whole ms from the
   first event with both). Extracted as `_pto_points(metrics, zero_ms)`; `pto_updates` dedups its points into changes
   (instant rounded to the µs, as before: `round(t / 1000, 6)` with `t = time − zero_ms`, the same arithmetic), and
   `pto_series` folds them into seconds unchanged. Behaviour proved identical against the pre-change file on 3000
   random metric traces (partial fields, equal instants, sub-µs gaps): `pto_updates` and `pto_series` outputs equal.
   Guard override rebound: `83c7be1f…` → `a0f0ff98452d9bf32a62066a3f7619a23fb6e49081fae9d7195ebb1df804d365`, reason
   extended (`/simplify: one carry-forward reader…`); `python3 scripts/gate.py --base-guard` → `gate guard: pass`.

## Set aside

- **Go `probeConn.do(now, pto, acts)` passes `0` for the PTO at nine call sites** (only `readOut`'s OutboundData can
  return a Figure). Alternatives (state on `pc`, a separate figure path, or the instant/PTO carried on
  `linkprobe.Action`) are worse: state on `pc` is redundant mutable state under the lock; changing `linkprobe.Action`
  touches the public `protocol` module for a display-only log. And the frozen `structure` regex pins
  `do(<instant>, <pto> time.Duration, <acts> []linkprobe.Action)`, `pc.ps.t0.Add(<instant>), <pto>,` in the Figure case
  and `pc.do(now, pto, pc.host.OutboundData(now, …, pto))` in readOut. Kept.
- **`pc.ps.t0.Add(now)` instead of reusing `time.Now()` for `Checked`**: pinned by the gate (synctest cannot tell them
  apart, so the source is fixed); it is also the right altitude: the instant the Host accepted the ECHO on the set's
  clock, not the log's. Kept.
- **`_s0_range(log, k)` computed twice per judged step** (`replay_windows` and `crossing_excess` inside
  `replayed_range`). Passing it through would change the signatures of `replay_windows`/`crossing_excess`, which NC2b's
  frozen gate and the named tests call with `(log, k)` / `(log, k, bound, rate)`; the work is two short bounded loops
  next to the many `truth()` window reads of the same step, so no measured gain to prove. Kept.
- **`FigureLog.rho_over`/`_rho_coarse` and `peak_rate` share the slice `[max(0, ceil(lo)) : max(0, floor(hi) + 2)]`**:
  two uses with different filters (`None` dropped in one); a helper would not shorten either. Kept.
- **`RttStats.series` and `updates` both map `pto_of` over the series**: model-side only, two short comprehensions
  over different shapes (per-second maxima vs changes); merging them couples two readers for no gain. Kept.
- **`cmd_verdict` fallback counting figures by instant when a step has no `figures` field** (O(steps × figures)): only
  for logs that predate NC1's numbering; the current harness always writes `figures`. Kept.
- **TS `figuresFor` spread `...(cond ? {} : { e, pto })`**: pinned by the structure regex
  (`e: (f.check - tZero) / 1000, pto: f.pto / 1000`), and the all-or-none rule lives in `FigureLog`. Kept.
- **Probe path allocations**: the diff adds two arguments and two struct fields to a display-only step; no new
  allocation on the probe path, and `internal/transport/p2p` is not in HOT_PATHS. Nothing to measure.

## Verified

Criteria of `gates/NC2c.toml` run verbatim (commands extracted from the TOML, run by `bash -c`), after the change,
log `(scratch)`:

| criterion | exit | time |
|---|---|---|
| structure (NC2b's frozen structure, then NC2c's regexes; lint and pregate inside, with the rebound override) | 0 | 18 s |
| reducer (NC2b's frozen reducer, then the exact `pto_updates` on the edited qlog pair) | 0 | <1 s |
| replay | 0 | 7 s |
| py (`test:py` through heavy.sh; the « fail » lines in the log are gate.py's own self-test fixtures) | 0 | 86 s |
| checkinstant | 0 | 3 s |
| model | 0 | 82 s |

Runner exit 0. Also: `python3 scripts/gate.py --base-guard` → `gate guard: pass` after the rebind; the refactor's
equivalence check (old vs new `pto_updates` / `pto_series`, 3000 random traces) passed. The pre-change file is kept at
(scratch) No Go, TS, gate or plan file was edited; nothing staged or committed.

## Rebase on NC2 (rebased on main d4dd9b44)

NC2b and NC2c restacked on NC2 after its rebase on main (GG1b, CG4). Conflicts only in PROGRESS.md and
docs/autonomous-decisions.md, resolved by keeping both sides; the stale GG1 and duplicate CG4 entries dropped (both are
done on main). No code file changed in the rebase.
