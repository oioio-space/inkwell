# L3F1 — review of the gate and plan before the freeze (2026-12-12)

Standard tier; Gemini quota exhausted, so one blind Opus review with a checklist.

| # | Finding | Outcome |
|---|---|---|
| 1 | `waits` read line by line: a call Biome splits over lines escapes it | fixed: the whole file, line from the match offset |
| 2 | An exact « 1 » can still be stale: UX-L3-5 leaves errors « 1 » (`absent.png`) on the same document | fixed: each source waits for its own French summary in the panel (`own-output`); exact counters kept as a second check |
| 3 | `ux-l3-6` is green on main too | stated in the gate and plan: a regression run; `waits` and `own-output` are the red criteria |
| 4 | Under `CI`, Playwright's github reporter may not print the list summary `ux-l3-6` greps | kept: the gate runs locally, where the reporter is `list` (`playwright.config.ts`) |

Checked OK: iteration 2's errors « 0 » and warnings « 1 » cannot be stale (only the font source gives a warning);
`ux-l3-6` cannot pass a failed run (`--retries 0`, non-zero exit); the panel's buttons are the problem entries, rendered
from the same store as the counter.
