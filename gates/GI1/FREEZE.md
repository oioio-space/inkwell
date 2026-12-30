# GI1 freeze

Base: 5cbdffbd. The implementation follows the freeze in a witness commit (the FR1 rule, § 4.4 of
`docs/plans/2026-12-21-fr1-freeze-rehearsal.md`): the pass and red criteria are green on the witness tree before the
freeze.

## Freeze set (the specification)

- `docs/plans/2026-12-30-gi1-freeze-guard-hygiene.md`, `gates/GI1.toml`, `gates/GI1/PROBE.md`, this file,
  `gates/GI1/REVIEW.md`.
- `docs/objectif-en-cours.md` (GI1 row), `PROGRESS.md` (GI1, FC1 and TB2c lines).
- `gates/guard-overrides.json` (written by the integrator).

## Witness set (the rest of `git status --short`)

- Hooks: `.claude/hooks/gate-intact.sh`, `.claude/hooks/git-guard.sh` (new), `.claude/hooks/pre-commit-simplify.sh`,
  `.claude/settings.json`, `.codex/hooks/codex-guard.sh`, `.githooks/pre-push`.
- Scripts, in `scripts/`: `block_done.py`, `candidate.sh`, `gate.py`, `guard_reid.py`, `objective_row.py` (new).
- Tests, in `scripts/`: `block_done_test.py`, `candidate_test.py`, `ci_image_test.py`, `commit_target_test.py`,
  `gate_pkgs_rule_test.py`, `gate_rehearse_test.py`, `guard_reid_test.py`, `git_guard_test.py` (new),
  `intact_hook_test.py` (new).
- `mise.toml`, `CLAUDE.md`, `docs/executors.md`, `gates/legacy-no-gate-pkgs.txt`.

`gates/GI1/SIMPLIFY.md` is a record of the block, not a prototype file.

## Caps (G-1)

Three runs of 2026-12-30, each command verbatim with `bash -c` from the toml (SHA-256 64c4d13f…), from the worktree
root, on the witness tree (load average 3.6 to 10.1 on 20 CPUs, a push with `ci:core` running on the main tree). Times
are wall clock around the whole command, any wait for a heavy slot included.

| Criterion | Expect | Cap (s) | Three runs on the witness |
| --- | --- | --- | --- |
| plan | pass | 20 | exit 0: 0.1 / 0.1 / 0.1 s |
| tests | red | 120 | exit 0, 16 passed: 204.9 / 4.7 / 4.8 s |
| self-test | pass | 60 + 60 | exit 0: 22.4 / 7.3 / 7.4 s |
| clock-lint | pass | 60 | exit 0: 9.1 / 11.0 / 10.8 s |
| inventory | after-candidate | 60 | not measured here |
| github | after-candidate | 180 | after-candidate |
| simplify-report | after-candidate | 20 | after-candidate |

The first `tests` run waited for a slot (two heavy jobs were running); its duration is mostly that wait, and the cap
(`heavy.sh --timeout`) is passed to the command that starts once the slot is free. The `self-test` runs print
« --exclusive inside a shared heavy slot would wait for itself » and exit 0. Sum of the caps 580 s <= `max_minutes`
10 (600 s).

`tests` on the base alone (`git archive HEAD` of 5cbdffbd, `MISE_TRUSTED_CONFIG_PATHS` set on that export): exit 1 in
15.4 (slot wait) / 0.4 / 0.4 s, `red_because` matched in all three. Reason: the 16 named tests are absent, none failed,
and `test:py` wires neither `intact_hook_test.py` nor `git_guard_test.py`.

## Preflight (G-1 to G-4)

`gate.preflight_problems("GI1", <parsed gates/GI1.toml>, <tree root>)`, imported from `scripts/gate.py`: `[]`.

Not run here: `gate.py --rehearse`, `--check-freeze`, the gate guard, any GitHub job.
