# QT1 freeze

Freeze set: `docs/plans/2026-12-29-qt1-live-quotas.md`, `gates/QT1.toml`, this file and the QT1 row of
`docs/objectif-en-cours.md`. The implementation: `scripts/quotas.py`, `scripts/quotas_test.py`,
`scripts/testdata/quotas/`, deletion of `scripts/quotas.{sh,toml}`, `mise.toml` (tasks `quotas` and `test:py`),
`.env.reference`, `docs/executors.md`, the « où » of W110 in `docs/exigences.md`, three guard overrides (plan, « Guard »).

Revised 2026-12-29 after review round 1 (REJECT, M1-M5, S1-S6, N1, N2, N4, N5 applied) and round 2 (REJECT, M6, M7,
S7, S8, N9, N10 applied).

## Caps (G-1)

Single runs of 2026-12-29 (base: the `inkwell-QT1` tree at 5633ddce plus the freeze set; witness: a clone outside the
tree with the implementation applied), each command verbatim with `bash -c` from the toml.

| Criterion | Expect | Cap (s) | Base | Witness |
| --- | --- | --- | --- | --- |
| plan | pass | 20 | 0 s, exit 0 | 0 s, exit 0 |
| structure | red | 20 | 0 s, exit 1, red_because matches | 0 s, exit 0 |
| behaviour | red | 120 | 0 s, exit 1, red_because matches | 0.6 s, exit 0 |
| live | red | 60 | 0 s, exit 1, red_because matches | 0.1 s, exit 0 |
| readers | red | 150 | 0 s, exit 1, red_because matches | 0.3 s, exit 0 (8 tests, mutant fails) |
| no-key | red | 90 | 0.1 s, exit 1, red_because matches | 0.8 s, exit 0 |
| lint-env | pass | 60 | 0.3 s, exit 0 | 0.2 s, exit 0 |
| lint | pass | 400 | 11.7 s, exit 0 | 3.9 s, exit 0 (19.5 s first run) |
| inventory | after-candidate | 60 | | |
| github | after-candidate | 180 | | |
| simplify-report | after-candidate | 20 | | |

Sum 1 180 s <= max_minutes 20 (1 200 s), counted by `scripts/gate.py` `criterion_caps`.

## Also measured

- `live` passes on the witness under `TZ=UTC` and `TZ=Europe/Paris` of the gate process.
- `lint:clock`, `lint:claude-md`, `gate-guard.py --self-test`: exit 0 on the witness (`lint:clock` after the
  `clock-data:` marks of QT1-9).
- The readers on this machine's real logs and on the captured answers of the single probes: Antigravity 100 % weekly,
  back 2027-01-05 22:05 reset; Codex exhausted, back 2027-01-16 06:29; Grok refused 402 on 2026-12-21; OpenRouter
  0.35 $ of credit left; Groq 99/100. (Measured with the witness before the review; no new request since.)
- Weakened variants X1-X15, X1b, X4b, W1-W12, Y1-Y7 (plan, « Mutants »); X0, the untouched witness, passes all five.
