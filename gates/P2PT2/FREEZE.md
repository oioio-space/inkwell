# P2PT2 freeze record

Every criterion of `gates/P2PT2.toml` run verbatim on the final draft (round 3), 2026-12-21; base results per named test
in `docs/plans/2026-12-21-p2pt2-forget-on-last-disconnect.md` (evidence table: the node-level tests red on the base for
the right reason, the resurrected address).

| Criterion | result | seconds | cap |
|---|---|---:|---:|
| named (12 tests) | green, 12/12 | 6.5 | 120 |
| stress (-count=20 -cpu=1,2,4) | green | 25.5 | 150 |
| go-p2p (full -race suite) | green (ok, 957.7 s of tests) | 959 | 30 + 2000 |
| go-mutants (G1-G14) | 14/14 killed | 49.6 | 120 |
| inventory | green | 4.5 | 60 |
| candidate / simplify-report | expected red (integrator's steps) | — | — |

G-1 to G-4 (deadline, spec tests, gate packages, candidate): none reported.
