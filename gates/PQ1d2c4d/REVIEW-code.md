# PQ1d2c4d: code review (2026-12-11)

Cross-family review after the smoke: NVIDIA Nemotron 3 Ultra (free, OpenRouter through opencode, read-only), on the
block diff after `/simplify`. Verdict « merge », 12 minor findings (raw: `review-nemotron-code.md`); 9 to 12 confirm the
privacy rule, the coded refusal (no `== errLeaving` anywhere), the CSS fix and the empty row. Triage by the integrator
(Opus), who also reviewed the diff before `/simplify` (no correctness defect; mutants and anchors checked).

| # | Finding | Verdict | Evidence |
|---|---|---|---|
| 1 | The holds timer runs while the dialog is closed | rejected | One `setTimeout` per hold expiry (at most one armed), not a tick: negligible, and the wait it ends is still true when the dialog reopens |
| 2 | `holds` never purged | rejected | One entry per peer that refused or stayed silent in this session: a handful at most; `holding()` reads the end, so a stale entry has no effect |
| 3 | `rename()` swallows `SetVisibleName` errors | rejected | The only error is `errNoProject` (no project, so no host and nothing served); the next `SetVisible` takes the name anyway (spec §8.9.1, « Go decides ») |
| 4 | `TestNearbyFollowsRename` uses real mDNS and time | rejected | Deliberate: the one two-runtime test of the chain (rule 16: real network for environment assumptions), a skip fails; the rule itself is T1-T3 on the fake clock |
| 5 | « Visible jusqu'à » may drift from Go's end | rejected | Pre-existing, unchanged by this block; Go is the authority |
| 6 | `now` written from two places | rejected | Both write `Date.now()`; the reviewer says no fix needed |
| 7 | No concurrent Rename/SetVisible race test | rejected | `Rename`, `SetVisible` and `visibleName` all take `h.mu`; `go-named` runs the invite tests with `-race` twice and `regression` runs the packages under `-race` |
| 8 | Sibling sentinels uncoded | known | Filed by step 1 as a coherence block (PROGRESS) |
| 9-12 | Confirmations | — | — |

No change.
