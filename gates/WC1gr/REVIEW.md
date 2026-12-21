# WC1g reviews

## Specification

Reviewer: Claude Opus (blind, separate instance, checklist; standard tier)

Round 1, REVISE, twelve findings:
- the deadline is shared per subtest, not per process;
- the deadline is capped by t.Deadline() - 30 s;
- the bounds regexes accept const and typed declarations and skip comments;
- the scan covers every wc1native file, and closeDeadline is allowed only on the EndSession step;
- two bounds that were proofs: the goodbye clearing is now checked by its cause (goodbye, not Presence's 45 s
  pruning), and the 2026-11-23 notice bound is superseded by a decision row;
- the `lost` tests must assert the message and the elapsed time;
- CI runs them;
- the warm-up is capped;
- contended counts failures itself;
- the statistics wording is honest;
- the budget is derived from a passing subtest;
- latency is owned by scripts/perf/native_input.py.

Round 2, REVISE:
- the CI check could pass on a grouped pattern that never runs the tests; it now fullmatches the extracted `-run`;
- the goodbye-cause check is enforced in bounds;
- the deadline-margin form is anchored to Deadline().

Confirmation of the round-2 fixes:

Verdict: ACCEPT

## Code

Reviewer: Claude Opus (blind, separate instance, checklist; after /simplify, before the candidate run)

Five minor findings, all applied (see SIMPLIFY.md, « Verified »):
- goodbye and pruning counts, with the cause checked inside the poll;
- a final scan before an expiry;
- the span starts with the subtest;
- an explicit message when the -timeout leaves no budget;
- the product change reviewed: listeners are registered once per Presence entry, with no leak.

The scope of the page-wide counts is recorded.

Verdict: ACCEPT

Cross-family reviewers (Orca workers, read-only, on the diff against main):
- Codex (gpt-6-luna): REVISE on one finding, the page-wide goodbye counts (another document's goodbye could stand
  for the sheet's); fixed with per-document counts and a vitest that fails on a page-wide mutant (SIMPLIFY.md); the
  re-review of the fix found no remaining finding: ACCEPT.
- Antigravity (Gemini Hydrogen): ACCEPT with three minor findings; the final scan on exit and the projection read
  through the reopened process are applied; the EndSession bound is the frozen W-4 contract, set aside.

Verdict: ACCEPT

## Supersession (WC1gr)

Reviewer: Codex gpt-6-luna (cross-family, Orca worker)

Verified the WC1g failure (`contended/walk.log`: « Expected an existing absolute evidence directory »), diffed WC1gr
against WC1g with the names mapped back (only the `mkdir -p "$out/walk"` line differs in behaviour), and ran
`candidate_run.py WC1gr` on this tree: pass. The G-4 exemption reasoning holds.

Verdict: ACCEPT
