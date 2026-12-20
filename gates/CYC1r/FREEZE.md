# CYC1r — freeze

CYC1r supersedes gates/CYC1.toml, which never went green. The owner's `/code-review` of CYC1 found:
- an unsound exempt list: `frontend/src/extensions/commands.test.ts` reads `docs/design/spec.md`;
- a crash of every gate once merged: `gate.sh` runs the merge-base's `gate.py` without `candidate_run.py` beside it;
- a `structure` regex that could match one call order only.

The plan's « Revision (CYC1r) » gives the new design. Every check of CYC1 is kept, the exemption is narrowed to a
closed list, and CR-7, G4-8 and G4-9 are added.

## Red on base (main at 76c93019), criterion by criterion

| Criterion | Exit | Why |
|---|---|---|
| py | 1 | `missing CR-1`: the named tests do not exist |
| gate-tests | 0 | the G-2, G-3 and runner tests pass on main; they guard against regressions |
| structure | 1 | eleven gaps, starting with « run() does not call candidate_problem », « no exempt(path, lot) » and « scripts/candidate_run.py is missing » |
| claude-md | 0 | guards against regressions |
| inventory | 0 | guards against regressions |
| github | 2 | `scripts/candidate_run.py` does not exist |
| simplify-report | 1 | no `gates/CYC1r/SIMPLIFY.md` and no `gates/CYC1r/REVIEW.md` |

## Able to pass (checked on the intended code before the freeze)

This is the lesson of CYC1, whose `structure` check was proven red only.
- `structure` exits 0 on the worktree's code.
- `py` exits 0: 19 tests.
- Rules G-1 to G-4 return None for CYC1r.
- Eight hand mutants of the new rules each fail the named tests:
  - G-4 loading `candidate_run.py`;
  - `*.md` exempt again;
  - the ledger, or then BOOKKEEPING, dropped from the list;
  - no deadline on `gh`, then none on `git fetch`;
  - `superseded:` lines counted as runs;
  - `ls-files` without `-z`.

Deadline (G-1): 940 s of timeouts against 1 200 s.
