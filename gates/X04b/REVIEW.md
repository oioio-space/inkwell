# X04b pre-freeze review

Standard tier: blind Opus reviews with the method's checklist, 2026-12-03, three rounds on two designs.

- Round 1 (event-based design): the cause is confirmed (`DocHandle.js:214` hard-codes `source: "change"`, so
  `normalize.ts:73` always returned); findings: the writer election was not deterministic with a third device, the
  single-device fork was left uncorrected, the heading was re-found by title, X-04 asks for an e2e. Applied.
- Round 2: a major finding: the election writes zero corrections when bundling hides the conflict (A < B; B is not the
  writer and types; A receives B's level and that typing together, skips). Under the method a major finding is a design
  decision: the integrator switched to a state-based convergent design (`docs/autonomous-decisions.md`, 2026-12-03).
- Round 3 (state-based design): convergence and idempotence confirmed on real Automerge 3.5.0; findings applied: P1
  calls the shipped rule, the fix's history message names its cause, a cost bound with benchmarks B1-B3, exact level in
  X04b-E1, tests red by assertion, two more mutants. Then an integrator decision: a run is in conflict only when it is
  longer than any writer's own run, so a hand-fixed heading in an existing document is never rewritten (no X04c).

Freeze run on main, 2026-12-03: vitest, code-mutants, bench and e2e-x04 red (named tests, catalogue and spec absent),
e2e-webkit green (98 s), fe-check green, simplify-report red (no report), inventory red only on main's then-red run.
The plan is over the standard two pages: it cannot be split, since enabling the watch without the rule would turn on
a correction that writes zero or two fixes.
