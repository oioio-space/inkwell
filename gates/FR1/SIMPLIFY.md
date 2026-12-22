Reviewer: Claude Opus 5.5 (worker)

Scope: the whole uncommitted diff of block FR1 against its freeze commit 7b98591c (`git diff HEAD` plus the untracked
files): `scripts/gate.py` (rehearsal, rule G-5, wait accounting, `--check-freeze`, `--preflight`,
`--rehearse-fixtures`, `--prune-rehearsals`), `scripts/heavy.sh` (wait file), the runner tests' G-5 stubs,
`scripts/gate_rehearse_test.py`, `scripts/gate_rehearse.mutants.toml`, `.githooks/pre-commit`, `mise.toml`,
`.claude/hooks/gate-freeze.sh`, the new-gate skill, `docs/plans/2026-11-08-spec-executable.md`,
`gates/guard-overrides.json`, `docs/autonomous-decisions.md`, `scripts/commit_target_test.py`,
`scripts/gate-selftest.py`. Four angles: reuse, simplification, efficiency, altitude. The frozen gate
(`gates/FR1.toml`, `gates/inventories/FR1.toml`, the plan) is untouched, and each of the 33 mutant anchors still
matches `scripts/gate.py` exactly once after the changes below (checked by script, then by the mutants criterion).

## Applied

- [done] Reuse, `scripts/gate.py` `preflight()`: it re-listed G-1..G-4 by hand (`candidate_problem`,
  `deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`) next to `preflight_problems`, which already holds that
  list for `rehearse` and the fixtures; it now calls `preflight_problems(...)` plus `freeze_problem(..., logs=False)`,
  so the G-1..G-4 list lives in one place (`run()` keeps its own chain: the structure criterion reads it verbatim).
- [done] Reuse, `scripts/gate.py` `gate_lot(path)`: `staged_gates` sliced `gates/<lot>.toml` twice per path and
  `preflight` matched the same path with its own regex then sliced it again; one helper parses the path for both.
- [done] Simplification, `scripts/gate.py` `rehearse_root(root)`: `prune_rehearsals` reached the logs' root through
  `rehearse_logs(root, "x").parent` (a dummy lot) and `rehearse_tree` through `rehearse_logs(root, lot).parent`; the
  root is now named once and `rehearse_logs` builds on it.
- [done] Simplification, `scripts/gate.py` `rehearse_phase`: the run lambda bound `c`, `deadline`, `credit` and
  `waited` through default arguments, which guard against late binding only when a closure outlives its iteration;
  `write_result` calls it synchronously within the iteration, so it now reads them directly (anchors of
  `deadline-counts-wait` and `wait-extension-unbounded` unchanged).
- [done] Simplification, `scripts/heavy.sh`: `cleanup` closed an open `queued` line with its own copy of
  `report_wait`'s write (`echo "$$ $wait_s"`); `report_wait` now ends at `t_run` or, when the job never ran, at now,
  and `cleanup` calls it, so one function writes the closing line.
- [done] `gates/guard-overrides.json`: the four FR1 overrides of `scripts/gate.py` and `scripts/heavy.sh` are keyed on
  the finding's content, so the two edits above changed their ids; the ids are replaced, the reasons unchanged (they
  still describe the diff exactly).

- [done] `scripts/gate_rehearse.mutants.toml` names the file it mutates (`file = "scripts/gate.py"` on each of the 33 entries): `lint:mutants` (`scripts/code_mutants.py --check`) requires it; the frozen `mutants` criterion reads only `id` and `kill`, so its result is unchanged.

## Set aside

- `usable_reason(c)` and the `red_because` check in `rehearsal_findings` both test `re.search(reason, "")`: merging
  them would move the anchor of mutant `empty-reason-accepted` (`if re.search(reason, "") is not None:`), and the
  second also reports *why* (empty match or not a regex), which the first collapses into None. Kept.
- `fixture_findings` judges a base run with its own condition instead of `result_findings`: a fixture's `red_because`
  comes from the inventory run, not from the gate's criterion, and a fixture has no trailer (no `seconds`, `waited`,
  `cap`); routing it through `result_findings` would need a synthetic trailer. Kept, at its depth.
- `run()` keeps its `candidate_problem(...) or ... or freeze_problem(...)` chain instead of `preflight_problems`: the
  frozen structure criterion requires `run()` to contain `freeze_problem(lot, config, root)` and
  `candidate_problem(lot, config, root)` literally.
- The G-5 stub (`freeze_problem = lambda lot, config, root: None`) is repeated in five runner tests, beside the
  existing G-4 stub and the three copies of `without_g4`: a pre-existing duplication of the runner tests' fixture
  set-up, not introduced by FR1; a shared test helper belongs to a coherence block, not to this lot (CLAUDE.md,
  « Discipline de modification »).
- Efficiency, pre-commit: `--check-freeze` adds one Python start and one `git diff-index` per commit, plus a G-5 check
  only for a commit that adds a gate; pregate's `--preflight` adds one `changed_files` call and G-5 without logs.
  Measured: `--preflight` on this tree, well under a second. Nothing to cut.
- Altitude: G-5 sits beside G-1..G-4 in `run()`, `check_freeze` and `preflight` with no special case in the shared
  runner; `run_until`'s `extension` is optional and leaves legacy callers unchanged; the wait file is read by the
  runner, never parsed from criterion output. No change.

## Verified

Each criterion command run verbatim from `gates/FR1.toml` (through its own `timeout` and `scripts/heavy.sh`) on the
final code, 2026-12-22:

- `py`: exit 0 (20 tests, 27.6 s).
- `heavy-cap`: exit 0 (6 tests, 28.1 s).
- `runner-tests`: exit 0 (89 tests, 10.7 s).
- `fixtures`: exit 0 (13 fixtures, none failed, 32.3 s).
- `mutants`: exit 0 (control run green, 33 of 33 mutants killed by a failure of their named test, 163.3 s).
- `python3 scripts/gate.py --base-guard`: exit 1 before the override ids were updated (the four content-keyed ids of
  the edited `gate.py` and `heavy.sh`), exit 0 after (`gate guard: pass`).
- `timeout 60 python3 scripts/gate.py --preflight` (the rewritten `preflight()`): exit 0.
