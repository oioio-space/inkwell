# MB3 freeze

Freeze set: `docs/plans/2026-12-29-mb3-synctest-supersede.md`, `gates/MB3.toml`, this file, the mutant catalogue
`internal/invite/mb3.mutants.toml` (its anchors are in `internal/invite/flow.go`, which MB3 does not change) and the
MB3 row of `docs/objectif-en-cours.md`. The implementation is test-only: `TestNewerRequestSupersedes` in
`internal/invite/admission_test.go` and the rewritten ledger `testdata/clock-bounds-legacy.json`.

Revision 1 (2026-12-29, after the blind Opus review, round 1: REJECT, M1 and M2): `structure` checks the shape with
comments stripped (one bubble, `synctest.Wait()` followed by an exact fatal check of `DecisionsWaiting`, no `time.`,
loop or yield, the IV-3 assertions present) instead of substrings; a `go-mutants` criterion requires
`TestNewerRequestSupersedes` alone to kill MB1's F1 and F3; the `repeat` comment states what 50 runs prove; the plan
names the admission lock as a bubble channel, releases Carol on every exit (S3) and corrects its sources and
attributions (N6-N8).

## Caps (G-1)

| Criterion | Cap (s) | Measured, 2026-12-29 (worktree `inkwell-MB3` at main 61490f1c + freeze set, idle machine) |
| --- | --- | --- |
| plan | 20 | 0 s, exit 0 |
| named | 240 | 5 s under `-race` on the base, 2 s on the witness (heavy.sh slot included), exit 0 |
| repeat | 300 | 4 s for 50 runs under `-race` (base and witness), exit 0 (« MB3 repeat: 50 passes ») |
| structure | 20 | 0 s; exit 1 on the base, 0 on the witness |
| go-mutants | 150 | witness 1.5 s (« F1 killed by TestNewerRequestSupersedes », « F3 killed by … »), exit 0; base: F3 hangs to its 60 s cap (see below) |
| clock-ledger | 60 | 0 s red on the base (the ledger check fails first); witness 6 s (`clock_lint.py --check`, 0 problems), exit 0 |
| lint | 600 | 12 s, exit 0 |
| inventory, github, simplify-report | 60, 180, 20 | after the candidate |

Sum 1 650 s <= max_minutes 28 (1 680 s).

## Red on the base, for the right reason

- structure, exit 1: `MB3 structure: ['admission_test.go: TestNewerRequestSupersedes is not one synctest.Test bubble',
  'admission_test.go: no synctest.Wait() followed by an exact fatal check of DecisionsWaiting', 'admission_test.go:
  TestNewerRequestSupersedes still uses a clock, a loop or a yield']` — matches `red_because` (the base keeps the
  IV-3 assertions, so those checks pass there).
- go-mutants, exit 1 (61 s): on the base's test, F1 is killed (the older request is answered) but F3 makes the older
  request wait forever, so the run hits its 60 s cap with a run event and no fail event: `F3 survived:
  TestNewerRequestSupersedes did not fail` — matches `red_because` (measured by the rehearsal of 02:48).
- clock-ledger, exit 1: `MB3 clock-ledger: testdata/clock-bounds-legacy.json still lists
  internal/invite/admission_test.go deadline [{"file": "internal/invite/admission_test.go", "lang": "go", "class":
  "liveness", "kind": "deadline", "expr": "10 * time.Second", "count": 1, "block": "TB1c"}]` — matches `red_because`.

Each command was run verbatim with `bash -c` from the gate's toml (G-1..G-4 checked: `deadline_problem`,
`spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem` all None). The rehearsal (`scripts/gate.py --rehearse
MB3`) runs on the staged freeze set with the implementation in the tree, before the freeze commit; its record is
`gates/MB3/REHEARSAL.md`.
