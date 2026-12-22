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


## Code

Reviewer: Codex gpt-6-luna (medium) and Claude Opus 5.5 (medium), blind, as Orca workers

Round 1, both REVISE. Codex: base detection failed open (an unchecked git call read as "no base"), and the evidence
schema was only partly validated. Opus: nesting was skipped when the census gives no enclosing timeout (wrapped
TypeScript test headers); `git cat-file -e` exit 128 and an unchecked `ls-files` made the base check fail open;
subjects were plain strings where the plan has `{file, test}` pairs; an evidence path outside the tree was accepted;
a missing pin file skipped the image rule; T2 was granted on a half-TB1 base; name lists were not NUL-delimited;
`--write-ledger` dropped reasons and slice blocks; nits.

Fixes (each with a test first seen red; scripts/clock_lint_test.py, 22 cases): every git call checked, NUL-delimited,
`--no-renames`; bootstrap only when both ledger and table are absent, a half-present base refused; the full evidence
schema; `{file, test}` subjects matched pair by pair; evidence paths normalised inside the tree; a missing pin or
CI_IMAGE refuses the row; a marked site whose enclosing timeout the census does not know is refused ("nesting
unproven"), the census gap itself being a residual for a census revision (the census is frozen); `--write-ledger`
keeps reasons and slice blocks and no longer lists declared sites.

Re-check 1: Codex REVISE (fractional `cpus` accepted; base ledger schema and digest unchecked), Opus REVISE (N1, a
fail-open: the header search read raw lines, so `test("x")` inside a string or `.test(` let a 60 s wait under a 30 s
default pass, replayed; N2 base ledger without a census digest granted T2; N3 a row's evidence runner never compared
with the site's language; N4 runner-config sites get no nesting check). Fixed: the header search runs on the census's
blanked text and refuses a preceding dot, word character or `$`; schema 1 and a 64-hex census digest required for the
tree ledger and every base ledger; a site whose language differs from its row's runner refused (58 unit tests). Set
aside: fractional `cpus` (the frozen plan bounds `cpus` as a `podman --cpus` quota, 0 < cpus <= 4, which accepts
fractions). Filed: N4 under slice TB1d.

Re-check 2: Codex ACCEPT; Opus ACCEPT (all criteria, 58 tests, gate-guard and a byte-identical `--write-ledger`
replayed; N1 refused in 7 evasion variants). One nit left: a real nested `test("inner")` call in a test body evades
the header search, but both runners throw on it at run time.

Verdict: ACCEPT

TB1r: the lint, its tests and the table are TB1's, reviewed above, byte-identical; the ledger differs only in its census digest (the census carries `glob_regex`, reviewed with the specification). Replayed in the CI image (Python 3.12.3): 61 tests OK, `clock_lint.py --check` 0 problems.
