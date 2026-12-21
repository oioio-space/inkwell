# ED1u: freeze record

Tree: worktree ED1u on main a748b7a2, change uncommitted (frontend/e2e/ed1.spec.ts, the plan, this gate). Each
criterion was run verbatim (its command extracted from gates/ED1u.toml), on 2026-12-21. « Base » is main's
frontend/e2e/ed1.spec.ts put back in place of the change for the run, then restored (byte-compared).

Rules G-1 to G-4 (`scripts/gate.py`: deadline_problem, spec_tests_problem, gate_pkgs_problem, candidate_problem):
no problem. Caps: 20 + 620 + 620 + 1240 + 60 + 180 + 20 = 2 760 s <= 2 820 s (max_minutes 47).

| Criterion | Base (main) | Change | Measured on the change |
|-----------|-------------|--------|------------------------|
| structure | red: no tagOf, no presence awaited by either side, no quoted bytes asserted on either disk, ED1-E2E-3 not from the quoted bytes, a minimal `C,7` expectation left | green | < 1 s |
| e2e-webkit | green, 5/5 (see below) | green, ED1-E2E-1 and 3 passed 5 times each, exit 0 | 85 s |
| e2e-chromium | green, 5/5 (see below) | green, 5 times each, exit 0 | 71 s |
| mutant | red: ED1-E2E-1 asserts the quoted bytes 0 times, need 2 | green: killed 3 of 3 in WebKit and in Chromium, each at Alice's disk (line 98 of the mutant), diff `- C,7` / `+ C,"7"` | 204 s |
| inventory | green | green, 0 unfiled items | ~5 s |
| github | not run: needs the candidate branch's GitHub run (integrator, after the commit) | — | — |
| simplify-report | red (absent) | red until the /simplify review of step 3 | — |

The e2e criteria are not red on main locally, and cannot be made so: the defect is a race that only CI timing showed
(run 50819475902, WebKit, twice on the same bytes). On this machine, with main's spec, Bob types before his grid
has heard Alice's presence, so his write is minimal and main's expectation `C,7` holds 5/5 in each browser. The same
machine with the change, which waits for the name tags, writes `C,"7"` 5/5 in each browser, and the mutant (the
change with main's minimal expectation) fails 3/3 in each: the bytes depend on presence and the wait makes them
deterministic. The gate is red on main for the right reasons through `structure` and `mutant`; the e2e criteria keep
the new exact expectations green, repeated, without retry, in both engines.

Verdict pattern fixed before freezing: the mutant's first verdict looked for `Expected:`/`Received:` lines, which
Playwright does not print for strings (it prints a line diff, CR LF kept); the 3/3 kills were already there in both
browsers. The pattern now reads the diff and the `>` marker of the failing line; the criterion was rerun verbatim.
