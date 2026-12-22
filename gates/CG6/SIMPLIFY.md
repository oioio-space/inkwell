Reviewer: Claude Opus 5.5 (integrator session)

Scope: the whole uncommitted diff of block CG6 against its freeze commit 70c9f6d5 (`git diff HEAD` plus the untracked
`scripts/evidence_classifier_test.py`): `scripts/gate.py` (`classify`, `candidate_problem`, `freeze_delta`,
`candidate_digest`), `scripts/candidate_run.py` (`code_paths`, `tree_paths`, `tree_problems`, `needs_run`,
`push_problems`), the three test files, `mise.toml`, the new-gate skill, `docs/pitfalls.md`,
`docs/autonomous-decisions.md`, `gates/guard-overrides.json`, `PROGRESS.md`, `docs/exigences.md`. Four angles: reuse,
simplification, efficiency, altitude. The frozen gate (`gates/CG6.toml`) and the plan are untouched.

## Applied

- [done] Altitude, the block itself: three evidence filters (`gate.exempt` called with three `has_gate` contexts, and
  `candidate_run.exempt_for` taking a union over lots) are one classifier, `gate.classify(path, owner, gated)`, with the
  owner and the reference tree named at every call site; `exempt` and `exempt_for` are gone, not kept beside it.
- [done] Simplification, `candidate_run.tree_problems`: the index-copy enumeration moved unchanged into `tree_paths`, so
  both modes (tree, pushed tip) end in the same `code_paths` call.
- [done] Tests, from the Opus code review: CG6-3 gains the subtest « second lot, base evidence », the only one that
  kills `needs_run` ignoring the base (M9) and trying only the first range lot (M12); measured on a copy of
  `scripts/`, the unmutated copy passing.
- [done] Docs, from the same review: `docs/pitfalls.md` and the new-gate skill name `classify()` instead of the removed
  `exempt()`, and the CG6 sentence is English, after the CG5 one, with the owner rule and the companion's `GITHUB.md`;
  D6 and the MQ1 close / MQ2 filing are logged in `docs/autonomous-decisions.md`; one guard-override reason named the
  wrong tests.

## Set aside

- Efficiency, `gate.candidate_problem`: `git merge-base HEAD main` runs twice (once inside `changed_files`). One extra
  subprocess per gate start; changing `changed_files`' return for every other caller costs more than it saves.
  [obsolete: negligible, no change]
- Efficiency, `candidate_run.code_paths`: `gated(L)` runs one `git cat-file` per evidence path, unmemoized, and
  `needs_run` repeats it per range lot. Only paths of the evidence grammar reach it (a handful per push), so a cache
  would add state for no measurable gain. [obsolete: negligible, no change]
- A second companion frozen after the same shared run (plan, Residuals). → CG6w
- MQ1 (c) and the local CI of `candidate/*` pushes (plan, « MQ1: measurement and decision »). → MQ2

## Verified

- Every pre-existing caller of the removed `exempt`, `exempt_for` and `tree_problems(…, lots)` is rewritten
  (`grep -rn "exempt(" scripts/` finds only history comments); the gate's `structure` criterion pins the signatures.
- Blind code reviews: Codex ACCEPT; Opus REVISE (tests and docs, no soundness hole), its findings applied above.
- `python3 scripts/gate-guard.py --base main`: pass, with the overrides recomputed after the last code change.
