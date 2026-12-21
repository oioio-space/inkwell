# NC2b — freeze notes

Base: NC2 (`ff6a69cd`, stacked; one candidate run for both once CG4 lands). Plan:
`docs/plans/2026-12-21-nc2b-c5-real-window.md`. NC2b replaces the C5 judge's window model: windows replayed from the
figure log, qlog PTO as round-trip bound, unknown accepted exactly where spec 8.5.5 step 5 makes the figure unknown,
host stalls back in the statistics.

## Red on the base, for the right reason

Every criterion was run verbatim on the base and, where the verdict side can run alone, on a prototype outside the
repository:

| Criterion | Base exit | Why on base (red for the right reason) | Prototype exit |
|---|---|---|---|
| `structure` | 1 (0.1 s) | the four functions `replay_windows`, `unknown_allowed`, `crossing_excess` and `pto_of` are missing, so neither `trace` nor `cmd_verdict` reaches them; no `pto_ms` from `recovery:metrics_updated`; `stall_p` ≠ 0.5; `simulate_run` passes no `stall=`; the C5S R2 row is not updated. `set -e` stops before lint and pregate. Lint was 12 s in revision 1 and is unchanged since: text only. Pregate, run on its own after these edits, exits 0 with 0 unfiled items. | n/a: needs the implementation (module functions, reducer, stall draw) |
| `reducer` | 1 (0.1 s) | `pto_of` is missing for all six `linkprobe-pto*` vectors; `pto_ms` is None, want `[null, 75, 5026, 8126, 166]` | n/a: the reducer is not prototyped |
| `replay` | 1 (3.5 s) | NC2's frozen `replay` passes verbatim (guard). The fixture is refused « no figure » with no `unknown`/`short`. The sweep is wrong in 46 steps (each also carries 112.22). M2 is refused. The gap burst is refused by the judge itself. The dead prober is refused « no figure » (90 steps missing from `unknown`). The CI fixture has no `short`/`unknown` keys. | **0** (3.6 s, verbatim Python on the shim) |
| `model` | 1 (44.9 s) | honest 11/240 and CI magnitude 4/240 refused; `judge_run` takes no `notes`. Both M4 batches have refusals, the base's own, all « outside », so they are not flagged. | not verbatim: the prototype judge is not `judge_run`. On the same draws via scratch scripts: honest 0/240; CI magnitude 0/240; M4 3/240 on each draw, all « outside » after the stall |
| `py` | 1 (77.2 s) | `test:py` is green (126 + 579 tests OK). The six named tests are missing (`AttributeError`, 6 errors). | n/a: the named tests are written with the code |
| `companion` | 1 (0.0 s) | no `gates/NC2m.json`: NC2m runs after this code | n/a |
| `candidate` | 1 (0.1 s) | no `gates/NC2b/GITHUB.md` run line: no candidate run yet | n/a |
| `artefact` | 1 (0.0 s) | no run named, same cause | n/a |

G-1 to G-4: no problem. Caps 1940 s within `max_minutes = 45`. Timings still to confirm on the implemented tree, by the
plan's own rule: `c5model_test.py` and `scale`, `model` within 540 s, `py`'s named tests within 270 s; a miss goes
back to review, never to a margin.

## Residual

A prober that dies after P2's first judged step (about 100 s) passes C5: its unknowns are accepted, since the qlog
traces give only a lower bound on a sample's hand-over delay and cannot prove that spec 8.5.5 required a figure; C4
does not see it either, a direct link falling back to QUIC's smoothed RTT (`internal/transport/p2p/links.go:297-303`).
Filed as LPO1 (PROBE/ECHO outcome counters, then C5 requires a figure once they prove accepted PROBEs).

## Drafting and reviews

Drafted by an Orca worker (Claude Opus, effort high); four review rounds in `REVIEW.md`.
