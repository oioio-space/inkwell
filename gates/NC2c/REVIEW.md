# NC2c — reviews

## Specification

Reviewer: Claude Opus (blind, separate Orca worker, effort high) and Codex gpt-6-luna (cross-family, Orca worker,
effort high)

Round 1: Codex ACCEPT; Opus REVISE, replayed in its own copies. Main finding: `readOut` read the connection's PTO
before taking `pc.mu` and the instant after it, so a bracket rebuilt from qlog updates could miss a PTO drop during a
lock wait or a stall, the very post-stall decay NC2c targets. Root fix applied: the product logs the PTO it compared
(one value for `OutboundData` and the step, under the lock) beside the check instant. Also applied: the ε = 0 mutant now
killed by a test, the plan's bracket formula aligned with the gate, four nits.

Round 2: both ACCEPT. Opus replayed `checkinstant`, the reducer, both named tests and NC2b's model (0/0/0, M4 killed)
in a copy without git; six Python and three Go mutants each killed by a named test or criterion. Four non-blocking nits
applied before the freeze (`s.Checked`/`s.CheckedPTO` pinned in `structure`, logged PTOs counted in `pto_max`, case 5
on the millisecond grid, NC2b's `py` run inside one held `heavy.sh` slot so its frozen cap counts only the tests).

Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (cross-family, Orca worker, effort high), after /simplify (Claude Opus, separate worker),
before the candidate run; the integrator (Claude Opus) read the Go diff.

No correctness defect: the logged check instant and PTO are the exact arguments of the `OutboundData` call whose step
3.6 check produced the figure, carried through the display-only figure log under `pc.mu`; the judge brackets the
logged pair as `[check − pto, check + 1 ms]`, falls back all-or-none to NC2b's bracket for logs without them, and counts
the logged PTOs in a hidden sample's reach.

Verdict: ACCEPT
