# /simplify — CYC1

Reviewer: Claude Opus 5.5 (integrating session), over three Sonnet cleanup passes (reuse, simplification,
efficiency and altitude) of the whole diff.

## Applied

- `candidate_run.api` gets a 60 s timeout, and `OSError` and `TimeoutExpired` become a reported problem. Before, a
  hung `gh` stalled the criterion until its outer cap, and a missing `gh` escaped `check()` as a traceback.
- Rule G-4 accepts one exact command, `CANDIDATE_CHECK`, compared after `strip()`, instead of a regex with optional
  parts. The accepted shape, the error message and the G4-3 test now come from one constant. The plan and the gate
  header were changed before the freeze to say so.
- `candidate_problem` tests the cheap, pure case first: if the criterion is present, it returns before any git call.
- `tree_problems` compares untracked files in two batched calls (`git hash-object --stdin-paths`,
  `git ls-tree -r <sha> -- <paths>`). Before, it made two subprocesses per file. The code review then replaced both
  with one comparison through a temporary index (`GIT_INDEX_FILE`, `git add -A`, `git diff --cached <sha>`). That
  comparison counts new, modified and deleted files alike. The batched version still refused a new file whose bytes
  matched the head (review, round 1).
- `test_the_real_base_predates_this_block` passed silently when the commit was absent, as in a shallow clone. It is
  reduced to the commit id's shape. The gate's `structure` criterion checks that CYC1 is absent from the base.
- Layout:
  - the blank lines around the G-4 block are fixed;
  - the `ci.yml` note moved above `jobs:`, so it no longer splits the `ci-image` job from its comment.

## Set aside

- **A shared test library for the gate fixtures** (one `without_g4`, one gate loader). `without_g4` has three copies,
  one per fixture that runs a copy of `gate.py` on disk, and five loaders set `candidate_problem` to a no-op. These
  test files run under `unittest` by path, with no package, so sharing code needs a path loader of its own. Factoring
  the seven gate-loading fixtures is beyond this block. The `assert` in `without_g4` fails loudly if `def main(argv):`
  moves.
- **Turning G-4 off by a seam, and a missing base meaning « not applicable »** (a `rules=` argument, an environment
  switch). Each would be a bypass the real runner also has. The specification review asked that a missing base
  refuse.
- **A legacy list file instead of `CANDIDATE_RULE_BASE`.** The review rejected it: the list lives under `gates/`, and
  a block can add itself to it.
- **`exempt` loaded at module level, or moved into `gate.py`.** A module-level load would make every fixture that
  copies `gate.py` also copy `candidate_run.py`. Instead, the load stays inside `candidate_problem`, after the cheap
  returns, and the rule keeps one definition, in the checker.
- **Parallel `gh` calls and memoised `changed_files`.** A gate has one or two runs, so seconds at most.
- **The inline run checks of the frozen gates** (CI3f, CI3g, CI3gr, WK1b, FM1b-4j2b …). Frozen gates are never
  edited. New gates use the shared checker.
- **The other git wrappers** (`code_mutants.git`, `inventory`, `block_done`). They have different contracts (raise,
  `-C`), and unifying them is outside this diff.

## Verified

- 89 Python tests pass: the 8 of `candidate_run_test.py` (CR-1 … CR-6, two CR-4 cases, the lot name), the 8 of
  `gate_candidate_rule_test.py` (G4-1 … G4-7, the base's shape), and the gate runner's existing tests with G-4
  isolated in their fixtures. `gate-selftest.py` passes.
- 12 hand mutants were each killed by a named test. Every check of the rule and of the checker was removed or widened
  once:
  - the untracked listing;
  - the exact command;
  - the legacy check;
  - the missing base;
  - the call in `run()`;
  - every-job-success;
  - the `docs/protocol/` exception;
  - the lot-scoped exemption;
  - the temporary-index comparison (without `git add -A`; with `-f`, which adds ignored files);
  - `run_attempt`;
  - job pagination.

  The script is `/tmp` only, not committed.
- `lint:claude-md` and `inventory` are green.
- `pregate` (base guard) required 18 entries in `gates/guard-overrides.json` for the gate machinery this block
  changes. Each entry was read against its file: the G-4 rule, its tests, the two new `test:py` files, and the
  fixtures' G-4 isolation. Decision: `docs/objectif-en-cours.md`, as for the 286 earlier entries. `pregate` is then
  green.
- After `/code-review` (REVIEW.md, Code): the ledger exemption, the `-z` bytes read and the CLAUDE.md reason are
  surgical and reuse the existing rules (`gate.LEDGER` as in `candidate_digest`, `os.fsdecode` as there); nothing to
  simplify. 126 + 555 Python tests and `lint:claude-md` pass.
- After the first gate run (REVIEW.md, Code): `run()` lists G-4 first, a one-line reorder with nothing to simplify.
