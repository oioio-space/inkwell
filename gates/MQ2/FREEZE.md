# MQ2 — criteria run verbatim before the freeze (2026-12-22, revision 3)

Base: branch `MQ2` at 81df2ab5 (main after CG6) plus the freeze files (this gate, the plan, the named tests
`scripts/prepush_plan_test.py`, `gates/MQ2/MEASURE.md`), revised to the lean rule after Opus's re-check of revision 2.
Each command was run exactly as written in `gates/MQ2.toml`, from the worktree's root (`bash -c <command>`), by the
specification worker (Opus 5.5). The machine rehearsal (rule G-5, `gate.py --rehearse`) is the integrator's and
replaces this record's verdicts.

| Criterion | Expect | Exit | Time | Log excerpt (matches `red_because`) |
|---|---|---|---|---|
| named-tests | red | 1 | 36.0 s (5.9 s run, 30 s waiting for a heavy slot) | `Ran 7 tests`, `FAILED (failures=6)`, no error. `FAIL: test_mq2_1_…`: `['ci'] != ['ci:core']` (today's hook runs the selector on the pushed range, which holds code); `FAIL: test_mq2_3_…`: `[('ci', '')] != [('ci:publish', <tip>)]`; MQ2-4 « push_verdict raises », « prepush_plan.py crashes », « unknown task »: `0 != 1 : netsim: run (scripts/x.py)` (today's hook runs the CI); MQ2-7: `mise.toml has no task scan:secrets:pushed`. MQ2-2 (every case), MQ2-4 « code after the run » and « deletions only », MQ2-5 (ci.yml's netsim job) and MQ2-6 (exempt paths inert) already pass |
| regression | pass | 0 | 23.9, 141.0, 30.0 s (three runs; the second waited 115 s for a heavy slot and ran 25.9 s) | `OK` |
| differential | pass | 0 | 18.3, 18.1, 19.9 s | `MQ2 differential: 970 files rewritten, deleted and renamed; 40 netsim packages unchanged; control seen` |
| mutants | red | 1 | < 0.1 s | `missing scripts/prepush_plan.py` |
| structure | red | 1 | 0.1 s | `MQ2 structure: ['missing scripts/prepush_plan.py', …, 'candidate_run.py: no def push_verdict(root, local, remote)', …, "CLAUDE.md step 8 does not say that the clean copy is GitHub's run, which proves the netsim", 'CLAUDE.md step 8 still promises that the push reruns `mise run ci` on a clean copy']` (19 items) |
| inventory | after-candidate | 1 | 5.2 s | only `ci: run 51129591782 on main (failure): … netsim`: `main` is red (CG6's push), not MQ2's doing; the plan's open items carry `[MQ2]`; executable |
| github | after-candidate | 1 | 0.1 s | `gates/MQ2/GITHUB.md names no « run: <id> » line`: executable |
| simplify-report | after-candidate | 1 | < 0.1 s | `gates/MQ2/SIMPLIFY.md: ## Applied` … (no report yet): executable |

Rules G-1..G-4 on this gate (`gate.deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem`):
`None` each (caps 1 480 s ≤ 1 500 s).

Caps:
- regression 120 s: heavy.sh caps the run, not the slot wait. That is ≥ 4.6 × the longest run time (25.9 s). The full
  gate has the machine to itself.
- differential 120 s: ≥ 6 × 19.9 s.
- named-tests 180 s, and mutants 600 s with 180 s per mutant run: set before any green run. The implemented MQ2-1..4
  clone the tooling and run the hook about twenty times, and MQ2-7 runs gitleaks three times. The rehearsal on the
  witness measures them; each cap stays ≥ 1.5 × the rehearsed time, or the gate is revised before its freeze.

Able to pass: the witness is the implementation; the specification worker wrote no prototype (task scope).
Feasibility was checked piece by piece:
- gitleaks with `--log-opts="<sha> --not --remotes=origin"` finds a token in a commit no ref names (exit 1), where the
  full-history scan misses it (exit 0).
- The differential is green on today's selector, and its positive control is seen.
- MQ2-5 and MQ2-6 pass on today's `ci.yml`, `affected.py` and `gate.py`.

Each red criterion fails on a missing interface (`scripts/prepush_plan.py`, `push_verdict`, `ci:publish`,
`scan:secrets:pushed`, the hook's contract, the rewritten rule texts) or on the hook's current choice of task.
