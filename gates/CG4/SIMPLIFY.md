# CG4 — /simplify

Reviewer: Claude Opus 5.5 (separate Orca worker, effort medium), applied fixes checked by the integrator

Scope: scripts/gate.py, scripts/candidate_run.py, scripts/candidate_run_test.py, scripts/gate_candidate_rule_test.py,
gates/guard-overrides.json, .claude/skills/new-gate/SKILL.md, docs/pitfalls.md.

## Applied

1. **Simplification, scripts/candidate_run_test.py**: `test_cg4_2` repeated `companion()`'s whole sequence (write a
   gate file, add, commit, rev-parse, record run 7) to add `gates/x.y.toml`, i.e. two commits and two recorded runs
   where one is enough. `companion(self, *more)` now commits `gates/<name>.toml` for `M`, `inventories` and each extra
   name; `test_cg4_2` calls `companion("x.y")` (−5 lines). Same head content (M, inventories, x.y gate files), same
   run id, same subtests and assertions; mutant D (needs `gates/x.y.toml` in the head) is still killed on
   `path='gates/x.y/R.md'`.
2. **gates/guard-overrides.json**: the override bound to the old content of candidate_run_test.py
   (`7d02e540…8fc2`) rebound to the new content's id `a8995cd5…e0d2` reported by `python3 scripts/gate.py
   --base-guard` (reason and decision unchanged); the guard passes again.

## Set aside

- **Reuse**: nothing re-implemented. `evidence_of` already reuses `NAME` (checked before `has_gate`, so the lot name
  put into the `git cat-file` revspec and into the filesystem path is always `[A-Za-z0-9_-]+`) and `is_report`;
  `candidate_run.py` keeps `_gate().exempt`, no second list. `range_lots`/`exempt_for` serve `--pre-push`, whose
  rule is unchanged by design (gate comment and plan), so they are not the place for `has_gate`.
- **The two `has_gate` lambdas** (`candidate_problem`: file in the working tree; `tree_problems`: blob in the run's
  head): they look alike but answer the question for two different trees, which is the rule as frozen
  (« the tree the rule compares against »). Merging them into one helper would need a tree parameter that is a path in
  one case and a commit in the other: more code, no gain. Kept as is.
- **`evidence_of` parsing as one regex** (`gates/([^/]+)(?:\.json|/[^/]+\.md)` then `NAME`): shorter, but drops the
  explicit reuse of `is_report`, which is the definition `.gitignore`/`reset_evidence` already share and which the gate
  text names; the split form is three clear cases. Kept.
- **Efficiency, one `git ls-tree` instead of one `git cat-file -e` per path**: `at_head` runs only for a differing
  path that is evidence-shaped, of another lot, with a valid name (the closed list and `evidence_of` short-circuit
  first), so a typical run makes 0 to ~3 calls of a few ms each, next to `gh api` calls of hundreds of ms. A
  `ls-tree` would cost one subprocess on every run, plus parsing, and a `functools.cache` would only save repeats of the
  same lot. No measurable gain, and either would rebind the candidate_run.py override; kept.
- **`at_head = lambda …` (PEP 8 E731)**: the project runs no Python linter that flags it and scripts/ already assigns
  lambdas the same way (gate-guard.py:199, 401, 414, 535); kept.
- **`exempt(path, lot, has_gate=None)`**: the default keeps `exempt_for` (pre-push) and the mutants' `*args/**kwargs`
  wrappers working; the `bool(other and has_gate and has_gate(other))` form is already minimal.
- **Altitude**: the fix sits where it should, in the one `exempt` definition in gate.py that both G-4 and
  candidate_run.py use, with the tree-dependent fact (`has_gate`) injected by each caller; no caller-side special case.
- **Docs** (SKILL.md, pitfalls.md): each says what CG4 changed in one place, no duplicate rule; nothing to cut.

## Verified

Commands taken verbatim from gates/CG4.toml (extracted with tomllib, run from the worktree root), after the change:

| Criterion | Result | Exit |
|-----------|--------|------|
| `py` | Ran 22 tests, OK | 0 |
| `structure` | no problem reported | 0 |
| `mutants` | A, B, C, D, E killed, each by the expected test (and subtest path for C, D, E) | 0 |
| `python3 scripts/gate.py --base-guard` | `gate guard: pass` | 0 |

Not run here (outside the asked set): `runner-tests`, `inventory`, `github`, `simplify-report`; the integrator replayed `runner-tests` and `inventory` verbatim (exit 0).
No git write command was run;
gates/CG4.toml and gates/CG4/ untouched.

## Delta after the rebase on GG1b

The rebase on `ce7bf5b5` only merged two registers by keeping both sides: the GG1b and CG4 rows of
`docs/objectif-en-cours.md` and both blocks' entries of `gates/guard-overrides.json` (`gate.py --base-guard` passes).
No code of the reviewed diff changed.
