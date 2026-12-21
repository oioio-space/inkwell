# NC2 — freeze notes

Base: `a40360d2` (main, CMD1 merged). Plan: `docs/plans/2026-12-21-nc2-c5-host-drops.md`. Companion gate: `gates/NC2m.toml`
(run first; NC2's `companion` criterion checks its green manifest against this tree).

## Red on the base, for the right reason

Each light criterion was run on the base with the gate's own commands (record in `nc-scratch`, revisions 3 to 5; the
fixtures are under `scripts/netsim/testdata/`):

| Criterion | Exit | Time | Reason |
| --- | --- | --- | --- |
| structure | 1 | < 1 s | 13 links missing (c5-sound R2 and R2q rows, `QLOGDIR` on a tmpfs, spec `e2e`/`--horizon`/`qlog_bytes`/`zero_ms`, `NETSIM_C5_INJECT` read and declared, c5model « no end-to-end truth »/`transport:packet_received`/`R2q`/`HORIZON_S`, ci.yml `netsim-c5` upload); every pin against main's module silent |
| reducer | 1 | 1 s | no `e2e` subcommand; the same text passed a prototype reducer and refused its counting, number-only, no-lifetime and no-coverage variants |
| replay | 1 | 1 s | main's judge ignores e2e: H = 48/43/53 refused by R2, the file alone not refused for « no end-to-end truth », the hidden loss refused by R2 rather than R2q alone |
| companion | 1 | 0 s | no `gates/NC2m.json` |
| py | 1 | 75 s | `test:py` passes (126 + 579); the 7 named tests are absent |
| netsim | not run | — | heavy; red by construction (no `NETSIM_C5_INJECT`, no e2e) |
| candidate | 1 | 0 s | no `run:` line (rule G-4) |
| artefact | 1 | 0 s | `gates/NC2/GITHUB.md` names no run |

G-rules (G-1 to G-4): none reported. `gate-guard.py --self-test` passes. Caps sum 2670 s within 2700 s.

## Fixture note

The two qlog traces are real quic-go v0.64.1 traces with their `stateless_reset_token` values replaced by zeros of
the same length (gitleaks reads them as keys; no criterion and no reducer rule reads them); the SHA-256 pins are of the
zeroed files.

## Freeze preconditions still to measure

Written in the plan before any measurement, measured on the implemented tree with the machine alone: every criterion
timed; the qlog cost (seeds 1-3, with and without `QLOGDIR`, ≥ 3 runs per arm) within the written marks; N/N trace
pairs settled; no idle direct connection making the connection rule « ambiguous ». A missed mark sends the design back
for review (a new gate), never to a margin or a raised cap.

## Order (rule G-4 with a companion gate)

Candidate run R1, then NC2m (its `GITHUB.md` names R1), its manifest committed, candidate run R2, then NC2 (its
`GITHUB.md` names R2). Block CG4 (first named COH-G4) proposes the exemption that would remove the second run.

## Drafting and reviews

Drafted by Orca workers (Claude Opus), integrated by the Claude session; reviews in `REVIEW.md`.

## Freeze preconditions, measured (2026-12-21)

All rows passed on the machine alone; the two per-run qlog-cost marks failed with no qlog at all (main against main)
and were replaced, tolerances kept, by pooled comparisons, all met (plan « Revision 7 », reviewed by Opus and Codex).
Times against caps: injection smoke 335 s / 450, scenarios 1-2 58 s / 250, scale 3000 590 s / 700, model suite
594 s / 900, three scenario-5 seeds 1005 s. A main defect found on the way (C5 « no figure » after a 15.8 s figure gap
at P1>P2) is block NC2b, fixed before NC2's full gate.
