# CYC1b review

## Specification

Reviewer: Claude Opus (blind subagent, medium effort), two rounds on docs/plans/2026-12-20-cyc1b-push-check.md and
gates/CYC1b.toml before the freeze.

Round 1 (REVISE), six findings:
- major: two `pre_push_hook_test.py` tests pushed `refs/heads/main` with a sha absent locally, which the new rule
  rightly refuses; they now push a non-main ref, and PP-10 proves a refused push never reaches the CI;
- major: a lot counted only through its GITHUB.md or manifest, so freeze-only pushes and decision-log commits were
  refused; a lot is now any changed `gates/L.toml`, `gates/L.json` or `gates/L/**`, and
  `docs/autonomous-decisions.md` joins BOOKKEEPING (no CI reader, grep of 2026-12-20);
- minor: `gates/guard-overrides.json` made a pseudo-lot; a lot needs `gates/L.toml` at the tip;
- minor: a remote sha missing locally now refuses, fail-closed (PP-11);
- minor: only remote ref `refs/heads/main` is checked, `HEAD:main` tested (PP-5);
- minor: the job-key parse and multi-lot pushes were open; both are now fixed in the spec (PP-12), and edits to job
  steps are a stated residual.

Round 2: all six closed. One new minor finding: the BOOKKEEPING check in `structure` was loose, and is now an
anchored regex that fails when the line is missing.

Verdict: ACCEPT

## Code

Reviewer: Claude Opus (blind subagent, medium effort), after /simplify and before the candidate run, on the whole
block diff.

The reviewer replayed the real CYC1r merge push (e8cd97a6 over 76c93019) against the real `gh`: it was accepted in
3 s. CYC1's superseded record failed, and CYC1r's run 50638026348 tested the tip outside its gate files and
PROGRESS.md. The tests, the hook order, the shared stdin, the budget and non-ASCII paths were all checked.

Three nits:
- `job_keys` ended the `jobs:` block at a column-0 comment. Fixed: only a top-level key ends it. PP-8 adds a
  commented `ci.yml` case, which kills the old parsing.
- A freeze commit carrying a plan is now refused if pushed to `main` alone. The new-gate skill now says such a freeze
  is pushed with its block.
- The checker assumes the remote is `origin`, which is the project's only remote. Recorded in SIMPLIFY.md
  « Set aside ».

Verdict: ACCEPT
