# DC1 — reviews

## Specification

Reviewer: Codex gpt-6-luna (medium)

Round 1 REVISE: the `fixture` criterion's `python3 -m unittest scripts/deadcode_test.py` was said to fail with an
ImportError, and the witness removes 13 baseline lines where the block names six. Re-check: the command runs in the
witness (4 tests OK; `scripts/` imports as a namespace package, PEP 420; on main the test file is absent, the expected
red); the 13 lines are the six stale names and the seven comment lines that justified exactly those names; the
x/tools analyzer pin stays v0.54.0; no other entry removed.

Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (medium) and Claude Opus 5.5 (medium), blind, as Orca workers

Round 1, both REVISE. No defect in the real path (the analyzer's exit status is fatal, jq's sort is by codepoint,
the six removed lines are exactly what main's baseline replay names stale), but: an empty report read as "no
findings" and a non-array report accepted silently (fail-open through `--report`); an option without its value
stopped on an unbound variable instead of the usage line; and the tests let 5 of 10 mutants survive (trim-before-select
order, the baseline `unique`, the analyzer's `null` output, `realpath`, the stderr hint). Codex also asked for proof
that each removed line is stale: the `replay` criterion is that proof (main's baseline fails, exactly the six named).

Fixes: the report is read with `jq -n` and `input` (empty, truncated, non-array or multi-value is an error; `null`
means no findings); `usage()` on a missing value, exit 2; the root comes from the script's own location, so relative
paths resolve from the caller's directory. Tests grow from 4 to 8: indented comment and whitespace-only line,
duplicated stale line named once with the hint on stderr, sorted order within each kind, `null` report, unreadable
reports (`""`, truncated, `{}`, `false`, `[] []`), options without a value, relative paths.

Re-checks: Codex ACCEPT (8 tests, live check, usage exit 2). Opus first REVISE on one fixture (a non-array report that
failed for another reason, so the type-check mutant survived), then ACCEPT: 18 of 20 mutants killed; the two
survivors are an equivalent one (root from the working directory, equivalent under the test seam) and the hint
shown when only new names are found, now asserted absent in DC1-2.

Verdict: ACCEPT
