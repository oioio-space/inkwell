# MB1 freeze

Freeze set: `docs/plans/2026-12-22-mb1-member-budget-test.md`, `gates/MB1.toml`, this file and the mutant catalogue
`internal/invite/mb1.mutants.toml` (its anchors are in `internal/invite/flow.go` and `protocol/invite/budget.go`, which
MB1 does not change), plus the filing of the two open points the reviews found (MB2, MB3) in `PROGRESS.md` and
`docs/architecture/coherence.md` §5. The implementation is test-only: `internal/invite/mb1_test.go` (new) and the last
block of `TestHostV2MemberBudget` in `internal/invite/lobby2_test.go`.

Revision 1 (2026-12-22, after two blind reviews, Opus and Codex): the cause's evidence is the discriminating
reproduction (Carol's signature fails: `main` serves 1 in 50 runs out of 50, mutant F1 serves 2 in 50 out of 50; plan,
« Cause »), the rate explanation is rewritten, §8.2.1 is quoted, `TestMB1_2` runs in a synctest bubble, F2's and F4's
kill reasons are written down. No criterion command, `expect` or `red_because` changed; every command was replayed.

## How it was run

Base: a shared clone of branch MB1 at 508f2a32 (main), `HEAD` and `main` pinned there, files from `git archive`,
plus the freeze set (untracked or modified, as in the block worktree) and the ignored inputs `mise.local.toml` and the
sidecar archives `internal/sidecar/bin/linux_amd64/{typst,tinymist}.gz`: `~/inkwell-scratch/mb1-r1-base`, built by
`~/inkwell-scratch/mb1-stage/build_trees.sh` the way `scripts/gate.py --rehearse` builds its base tree. Witness: the
same plus the implementation, `~/inkwell-scratch/mb1-r1-wit`; both are git checkouts, so `gate_pkgs.py` diffs them
against `main` like the gate. Each criterion command run verbatim with `bash -c` by
`~/inkwell-scratch/mb1-stage/run_gate_r1.py`, with `MISE_TRUSTED_CONFIG_PATHS` set to the tree (what the rehearsal
sets), which judges each result as rule G-5 does: on the base, `pass` exits 0, `red` exits non-zero, not killed (124,
137), its log matching `red_because` (`re.search(…, re.M)`); on the witness, exit 0. Sequential, 2026-12-22 between
10:31 and 10:47 CET, machine shared with two other sessions' heavy jobs (times include the wait for a `heavy.sh`
slot). Logs: `~/inkwell-scratch/mb1-logs/r1base-*.log`, `r1wit-*.log`, `rev1-run.log`.

Not run: `scripts/gate.py --rehearse MB1` itself. It takes the freeze delta from the index (`git diff-index --cached
HEAD`), so the freeze set must be staged first, which this revision's worker may not do; the integrator runs it
before the freeze commit (rule G-5), on the same commands and expectations measured here.

## Expected on the base, and measured

| Criterion | Expect | Base exit | Base log (reason) |
| --- | --- | --- | --- |
| plan | pass | 0 | plan sections present (0 s). |
| named | red | 1 | `MB1 named: exit 0, not passed ['TestMB1_1SupersededAskNotCharged', 'TestMB1_2StreamingWelcomeHoldsReservation'], failed []` (27 s); matches `red_because`. |
| repeat | red | 1 | `MB1 repeat: exit 0, passes {'TestHostV2MemberBudget': 50, 'TestMB1_1SupersededAskNotCharged': 0, 'TestMB1_2StreamingWelcomeHoldsReservation': 0}, failures 0` (211 s); matches. |
| structure | red | 1 | `internal/invite/lobby2_test.go still claims two served of four concurrent requests`, and `mb1_test.go` absent (0 s); matches. |
| go-mutants | red | 1 | `F1: TestMB1_1SupersededAskNotCharged did not run …` and the same for F2-F5: anchors found, mutated files built, the named tests do not exist (5 s, warm cache); matches. |
| tests | pass | 0 | 145 s; `gate_pkgs.py` selected every package (no testlog for 55 packages). The base still carries the 1-in-300 flake MB1 removes, so a rehearsal can see this red once in about 300 runs of the invite package. |
| inventory | after-candidate | 1 here, 0 in the worktree | in the scratch clone `gh run list` cannot find a GitHub remote (`ci: 1`, environment only; `requirements`, `residuals`, `skips` … 0). In the block worktree, with the freeze set and its real remote: `inventory: 0 unfiled item(s)` (exit 0, 2026-12-22 10:43). |
| github | after-candidate | 1 | no `run:` line in `gates/MB1/GITHUB.md` yet. |
| simplify-report | after-candidate | 1 | `gates/MB1/SIMPLIFY.md` not written yet. |

## Witness

| Criterion | Cap (s) | Runs (s) | Note |
| --- | --- | --- | --- |
| plan | 20 | 0, 0, 0 | |
| named | 240 (heavy.sh) | 9; before revision 1: 8, 11, 6 | the four named tests pass under `-race`. |
| repeat | 600 (heavy.sh) | 248; before: 212, 210, 214 | 50 passes each, no failure; 248 s < 600 / 1.5 = 400 s. |
| structure | 20 | 0 | |
| go-mutants | 660 | 6 (warm); before: 96 (cold), 4, 3 | F1-F5 killed, each for its reason (plan, « Mutants », replayed with `-v` in revision 1). |
| tests | 900 (heavy.sh) | 152 | every package selected, all ok. |

Caps sum to 20 + 240 + 600 + 20 + 660 + 900 + 60 + 180 + 20 = 2 700 s <= 2 700 s (max_minutes 45). G-rules
(`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem`) on the revised toml: all None.

## Evidence for the plan's cause and mutants (revision 1)

- `TestMB1ReproSignatureFails` (`~/inkwell-scratch/mb1-repro`, `main`'s code, Go 1.27.5, `scripts/heavy.sh`,
  `-count=50 -v`): on `main` 50 FAIL, each `served 1, reset without a write 3, list len 2`
  (`~/inkwell-scratch/mb1-logs/rev1-repro-main.log`); with mutant F1 through `-overlay` 50 PASS, each `served 2, reset
  without a write 2, list len 2` (`rev1-repro-F1.log`). The earlier reproduction, whose Carol's signature succeeds,
  fails 20 out of 20 even under F1 (`rev1-reproold-F1.log`): it is confounded and no longer cited.
- Each mutant overlaid on the witness, its named tests run with `-v` (`rev1-mutant-reasons.log`): F1 `:88` « answered
  2 times » and `:91`; F2 `:88` « answered 0 times » and `:91` « a request that was not answered was charged »; F3
  `panic: deadlock: all goroutines in bubble are blocked`; F4 `:129` « a third was not reset: the streaming one holds
  no reservation »; F5 `:53` and `:120` « a full bucket served more than B / total = 1533 Welcomes ».
- F4's mutated `budget.go` against the original (`rev1-F4.diff`): `57d56 < b.missing += want` and `71c70 <
  b.missing = max(b.missing-refund, 0)` / `> b.missing = min(b.missing+r.reserved-refund, budgetCapacity)`: no charge
  at the decision, the written bytes charged when the stream ends.
