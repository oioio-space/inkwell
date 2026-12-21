# NC2c — freeze notes

Base: NC2b's frozen tree (`c76d7221`) plus NC2b's uncommitted implementation, which becomes NC2c's starting point.
Plan: `docs/plans/2026-12-21-nc2c-figure-check-instant.md`. NC2c supersedes NC2b, whose gate stays frozen and is never
run: its `model` criterion (0 short steps) cannot pass with a correct implementation of its plan, because the figure
log did not record when a figure was evaluated and the 1 s log-delay bracket keeps the post-stall PTO spike (2 and 18
short steps measured; exact PTO updates alone still 1 and 14; the delay sweep 1.0 to 0 s gives 14 to 0). NC2c logs the
check instant and the PTO the product actually compared (`check=` and `pto=` beside each figure), and the judge
brackets each checked figure by them; logs without them fall back to NC2b's bracket.

## Red on the base, for the right reason

Every criterion was run verbatim on the base and on a prototype outside the repository:

| Criterion | Base exit | Why on base | Base time | Prototype exit | Prototype time |
|---|---|---|---|---|---|
| structure | 1 | NC2b's nested `structure` passes; NC2c's regexes fail (no instant and PTO in `do`, `readOut`, no `check= pto=` in the log line and the harness) | 35.2 s (slot wait) | 1, clone only | 8.7 s |
| reducer | 1 | `pto_updates` absent | 0.3 s | 0 | 0.3 s |
| replay | 0 | expected: NC2b's replay on NC2b's implementation | 7.4 s | 0 | 5.8 s |
| model | 1 | honest 2 and 18 short steps (want 0) | 80.1 s | 0 | 71.6 s |
| py | 1 | NC2b's `py` passes in the held slot (126 + 579 + 6 OK); NC2c's two named tests absent | 83.1 s | 0 | 79.1 s |
| checkinstant | 1 | `TestLinkFigureLogLine` does not expect `check=<Unix ms> pto=<ms>` | 1.0 s | 0 | 2.3 s |
| companion | 1 | no `gates/NC2m.json` | 0.0 s | 1 (same) | 0.0 s |
| candidate | 1 | no candidate run in `gates/NC2c/GITHUB.md` | 0.1 s | 1 (same) | 0.1 s |
| artefact | 1 | no candidate run | 0.1 s | 1 (same) | 0.0 s |

`structure` on the prototype fails only on inventory items of the scratch clone (no remote); NC2c's own checks, lint
and `lint:env` pass there. G-1 to G-4: no problem. Caps 2660 s of 3000 s.

## Drafting and reviews

Drafted by an Orca worker (Claude Opus, effort high); reviews in `REVIEW.md`.
