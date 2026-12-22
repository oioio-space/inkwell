Reviewer: Claude Opus 5.5 (integrator session)

Scope: the implementation diff over the freeze 6d5fc30e: `scripts/gate.py` (the `wall` seam, `read_wait`,
`write_result`, `run_until`'s deadline check) and `gates/guard-overrides.json` (16 entries). Four angles: reuse,
simplification, efficiency, altitude.

## Applied

- [done] Altitude: the fix is at the root, the runner's own clocks become the module's seams (`clock`, `wall`) that the
  tests replace, instead of wider margins or retries in the tests; the deadline check's read order is fixed in the
  runner, where the race lived, not worked around in the fixture.
- [done] Reuse: `write_result` uses the existing `clock` seam (the deadline's) rather than a third clock; only the wait
  file, written by heavy.sh in epoch seconds, needs its own (`wall`).
- [done] Consistency: the virtual clock's directory, `FAKE_CLOCK`, is declared in `.env.reference` (lint:env), like
  every variable the code reads.

## Set aside

- Python tests elsewhere that still assert real elapsed time (candidate_run CR-7, heavy_cap and eight more), outside
  this block. → TB2

## Verified

- The diff equals the reviewed witness byte for byte (`cmp`); `python3 scripts/gate-guard.py --base main`: pass.
- Rehearsal of the freeze: 0 findings (gates/FR1b/REHEARSAL.md).
