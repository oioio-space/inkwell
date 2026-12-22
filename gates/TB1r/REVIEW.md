# TB1r — reviews

## Specification

TB1r's delta (the census on Python 3.12: `glob_regex`, its truth table and mutants; the gate's lot paths):

Reviewer: Codex gpt-6-luna (high)

Round 1 REVISE: a middle `**` matched `a//b` unlike `glob.translate`; the equivalence test skipped on 3.12, so the CI
image never checked `glob_regex`; a `*` crossing `/` was not killed. Re-check: the non-empty-segment form and the stated
domain (normalized patterns, file paths) resolve the mismatch; the recorded table runs on 3.12; the new nested paths
kill the slash-crossing mutants; 61 tests replayed through `heavy.sh`.

Verdict: ACCEPT

TB1's specification, unchanged apart from the delta above:

Reviewer: Codex gpt-6-luna (high)

Round 1 REVISE: the p99 × 3 rule did not follow from the evidence; the census was syntax-based and could not claim
every site (`time.Until`, helper-carried waits, timer promises); class boundaries (count-poll against interval,
`AfterFunc` by form); broad slices with no proof that the ledger reaches zero. Round 2 REVISE: an unresolved relay
could escape; test calls into shared product modules were out of scope; the completeness claim needed a bounded
statement. Round 3: `relay-uncalled` is unattributed (plan, census, regression test), product wait functions are relay
sources (Go and TypeScript tests), census and the 31 unit tests replayed through `heavy.sh`.

Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high)

Round 1 REVISE, 12 findings: bounds passed through helper parameters (373 call lines); missed shapes (`SetDeadline`
family, `.Sub()` bands, `.Seconds()` comparisons, `timer.Reset`, `WithTimeoutCause`, `setInterval`, imported sleepers)
and test-only helper files out of scope; implicit runner defaults with no site; the slicing contradicted the ratchet;
shared rows did not match a measured p99; no host-to-runner factor in the margin; a base ledger diverging from
`scripts/guard-bases.sh`; never-refused classes too easy to fall into; count-poll, non-literal and derived bounds;
rows accepted without measured evidence; no nesting invariant; a misread source (go.dev/issue/61266). Round 2 REVISE:
9 resolved, 2 partly; new: `vi.waitFor`/`vi.waitUntil` (67 calls, an implicit 1 s bound) not sites; T2 prose against
the gate; a per-file virtual proof flipped by one line; α counted per row. Round 3 REVISE: those resolved; new: T3
admitted any new unattributed token (N5); `toPass`'s default misstated (N6). Round 4: T3 capped at the base file's
tokens (`census(..., as_real=...)`, refused case `git-t3-new-token` beside `git-t3-flip`), `toPass` default 0 bounded
by the test timeout; 32 unit tests, census, G-1..G-4 and the criteria replayed.

Verdict: ACCEPT
