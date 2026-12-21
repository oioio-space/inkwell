Reviewer: Claude Opus 5.5 (worker)

# /simplify — block CG5

Scope: `git diff HEAD` on top of the freeze `4ba7b05a` (scripts/candidate_run.py, docs/pitfalls.md,
.claude/skills/new-gate/SKILL.md) and the frozen named tests scripts/candidate_push_test.py (read only). Four angles:
reuse, simplification, efficiency, altitude; every change keeps the regexes of the frozen `structure` criterion.

## Applied

- Simplification, `tree_problems`: `sorted({p for p in paths if ...})` becomes `sorted(p for p in paths if ...)`. Both
  sources list each path once (`git diff --name-only` in either mode), so the set deduplicated nothing.
- Altitude, `tree_problems` docstring: the narrative of the refused push of 2026-12-21 (ORC2's evidence, GE1's run)
  is replaced by a pointer to the plan docs/plans/2026-12-21-cg5-prepush-evidence.md, which records it (proof § and
  run 50809666233). The docstring now says what the function does and why `has_gate` reads the run's head; it still
  names CG5 (structure criterion).

## Set aside

- Efficiency, `functools.cache` on `at_head` (Opus nit): measured on the replay case (GE1, head dfc1dd01, tip
  a5d51dda, 4 changed paths): one `at_head` call in all, 7 ms for the whole `tree_problems`; one `git cat-file -e`
  costs 1.7 ms. `at_head` runs only for another lot's evidence path (gate.evidence_of), at most `len(lots) + 1` times
  per such path; with the one or two lots of a push it stays a few milliseconds inside the 150 s network budget. A
  cache adds an import and a wrapper for no measurable gain.
- Reuse: `exempt_for` already delegates to `gate.exempt` (G-4's closed list, has_gate included) and the gate-mode
  `has_gate` lives in `gate.candidate_problem` with a different tree (working tree, not a commit), so no helper to
  share; a common `has_gate_at(root, rev)` in gate.py would touch scripts/gate*.py (base guard override) for two
  one-line lambdas reading different sources. Not worth the override.
- `push_problems` calls `exempt_for(p, lots)` without `has_gate` to decide whether a run must be checked at all: another
  lot's evidence then counts as code and leads to `check`, which applies the full filter. Conservative (one extra
  check, never a wrong acceptance), outside CG5's rule (plan, scope); left as is.
- Lint findings of the user-level ruff config (no project ruff config, no `lint:py` task): 13 findings on
  scripts/candidate_run.py both at HEAD and after this diff (PLW1510, FURB167, ISC004, EXE001, all on lines the block
  only moved or did not touch); none new. scripts/candidate_push_test.py is frozen.

## Verified

Commands of gates/CG5.toml run verbatim from the worktree root after the cleanups (2026-12-21):

| Criterion | Exit | Seconds | Result |
|-----------|------|---------|--------|
| py | 0 | 3.2 | 15 tests OK (CG5-1..3, PP-*) |
| mutants | 0 | 6.6 | A, B, C, E killed, each by its named test failure |
| replay | 0 | 0.07 | the pushed tip a5d51dda matches GE1's run head dfc1dd01 outside exempt paths |
| runner-tests | 0 | 10.1 | 118 tests OK |
| structure | 0 | 0.04 | every wiring regex holds |
| ruff check (scripts/candidate_run.py, user config) | 1 | 0.6 | 13 findings, identical count at HEAD: none introduced |

Not run here: `inventory`, `github`, `simplify-report` (integrator's full gate).
