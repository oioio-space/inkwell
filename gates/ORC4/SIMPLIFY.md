# ORC4 — /simplify

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), blind, on `git diff HEAD` over the freeze
commit 82ebcda2 plus `scripts/orca/run.sh` and `scripts/orca_tools_test.py`; the four angles (reuse, simplification,
efficiency, altitude) reviewed in one pass, without subagents; fixes applied by the reviewer.

## Applied

- A1 `scripts/worktree.sh`: `orca_status` wrapped a single `echo` in braces; dropped, as in `candidate.sh`. The braces
  of `orca_run` stay: they belong to mutant C's anchor.
- A2 `scripts/worktree_test.py`: `FAKE_ORCA_LOG=…` was repeated in four calls; it is set once in `setUp`.
- A3 `scripts/worktree_test.py`: the « absent » case of ORC4-2 removed a fake CLI that was never written (first case);
  the dead branch is gone.
- A4 `scripts/worktree_test.py`: the foreign-`orca` test wrote its own fake inline; it reuses `FAKE_ORCA_OK` under the
  name `orca`. The comment above the fakes said each one logs its calls; only the working one does.
- A5 `scripts/orca_tools_test.py`: `repo_with_worktree(block, run_id=None)` had one combination of arguments in use,
  and the test repeated its `git worktree add` for B2. Now `git`, `add_worktree` and `repo_with_recorded_run`; the run
  file is written at its known path instead of through a `git rev-parse` call.
- A6 `scripts/orca_tools_test.py`: `sh(script, …, cwd=…)` always ran `run.sh` from the main tree; now
  `run_script(*args)`.
- A7 `PROGRESS.md` (ORC4 entry): gave the Run's objective as « <bloc> : <titre> »; the code and the plan write
  `inkwell block <bloc>`. Wording only.

## Set aside

- N1 A shared shell helper for the CLI name, the bound and the warning, used by the three scripts: the frozen gate
  patches `:-orca-ide}` in each script (mutants H, I, J) and ORC4-7 reads each script's own calls.
- N2 The `command -v "$orca"` tests before `timeout`: `timeout` alone would fail too, but would print a second line,
  and the rule is one warning line per missing action.
- N3 Running `run-create` and `worktree set` in parallel in `worktree.sh`: two short calls after a preparation that
  dominates; ordering the warnings would cost more code than it saves.
- N4 `candidate.sh`: detecting a linked worktree by « `.git` is a file » would save a git call but hide the intent; the
  comparison of the git folder with the common one stays.
- N5 `run.sh`: building the run file's path as `.git/worktrees/inkwell-<block>/orca-run` would save a git call, but git
  may give the metadata folder another name; asking git stays right.
- N6 The temporary-repository setup and `LOCAL_GIT_VARS`, repeated across the tooling tests: existing pattern of
  self-contained test files; a shared module touches files (and frozen gates) outside this block.
- N7 `candidate.sh`: the push line repeats `push_to`; it predates the block.

## Verified

- `./scripts/heavy.sh timeout 300 python3 -m unittest scripts/worktree_test.py scripts/candidate_test.py scripts/orca_tools_test.py`:
  `Ran 34 tests in 1.434s`, `OK`, exit 0.
- `shellcheck scripts/worktree.sh scripts/candidate.sh scripts/orca/run.sh`: no finding, exit 0.
- The `mutants` command of `gates/ORC4.toml`, run verbatim with `TMPDIR` on a scratch folder: `mutant A killed` to
  `mutant J killed` (10 of 10), exit 0.
- 2026-12-29, after the code review: S1, S2, N1 applied; tests, shellcheck, mutants rerun: `Ran 34 tests`, `OK`;
  `shellcheck` exit 0; `mutant A killed` to `mutant J killed` (10 of 10), exit 0.
- 2026-12-29, after the code review (N3): the `worktree.sh` and `worktree_test.py` reasons in `gates/guard-overrides.json` reworded to name ORC4-5 and the `setUp` changes; the ids were recomputed on both bases after the S1, S2, N1 edits (guard pass on `main` and on the freeze commit).
