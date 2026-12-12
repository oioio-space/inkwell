# L3F1r — why L3F1's gate is replaced (2026-12-12)

L3F1's first full run (logs: gates/L3F1/) passed `waits`, `own-output` and `biome`, and ran UX-L3-6 five times green
(`[e2e:webkit]   5 passed (11.0s)`), but `ux-l3-6` failed: its grep wanted the summary at the start of the line and
`mise run` prefixes every line with « [e2e:webkit] ». The same prefix made its `! grep … (failed|flaky)` unable to ever
match, so the criterion could not have caught a failing run either. L3F1r strips the prefix first, requires exactly one
summary line « 5 passed », and refuses failed, flaky, interrupted and did-not-run counts. Checked before the freeze on
the first run's log (passes) and on a forged log with « 1 failed » (refused). Nothing else changes: the criteria, caps
and the review of gates/L3F1/REVIEW.md carry over.
