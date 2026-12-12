# LPV1 — review of the gate and plan before the freeze (2026-12-12)

Standard tier; Gemini quota exhausted, so one blind Opus review with a checklist (root cause from the code, which
errors are verdicts, the subtests against mutants, G-1, the set-aside reasoning).

| # | Finding | Outcome |
|---|---|---|
| 1 | `handleLinkProof` reports `errServerOpened` behind the same `IsClosed` guard: the same race can drop it | fixed in the block: same rule (verdict always, once per connection) |
| 2 | No subtest fixes a verdict while the node stops; `io-error-node-stopped` must use an open connection to catch a mutant dropping the `ctx` check | added `verdict-node-stopped`, `io-error-node-stopped` on an open connection, and `reported-once` (two paths can now report) |
| 3 | `ErrInvalid` is also returned for malformed local inputs, now logged as a refusal on a closed connection | named in the plan: the louder failure |
| 4 | `io.ErrUnexpectedEOF` stays a loss though spec §8.8.4 calls a short proof a violation | residual → LPV2 (measure each transport first) |
| 5 | Sentinels must be wrapped as production wraps them, so `errors.Is` is what is tested | the test wraps them |
| 6 | « Red on main » is first red for a missing test | the header says so; the red run shows the verdict cases failing |

Checked OK: the root cause; the verdict list (`ErrInvalid`, `ErrUnexpectedKey`, `errTrailingBytes`; everything else
local or I/O); a cut connection never surfaces as a verdict sentinel; G-1 (670 s, 710 s with the kill margins, under
900 s); the set-aside reasoning.
