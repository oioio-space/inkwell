# FM1b-4j4 — reviews

## Specification

Reviewer: Claude Opus (blind, standard tier; plan, gate, FREEZE.md and the Go and TypeScript code they rest on)

Round 1: REJECT, 2 major and 6 minor findings, all fixed before the freeze:

| # | Finding | Outcome |
| --- | --- | --- |
| 1 | `TestListV3Vectors` reads only `hybrid.json`, so `list-sealed` could never run in it and `gseal` could never be killed | fixed: `v3_vectors_test.go` reads `hybrid_seal.json` too, changed with the code (the file does not exist at the freeze); structure requires it |
| 2 | A vector that is not required at the step passes silently in `TestCorpus` | fixed: structure requires `enforce` at or below the current step for both |
| 3 | The « none » key could be any device's | fixed: keys are A, B, C in order, C's is `none` |
| 4 | The duplicate could be a second genesis, refused for another reason | fixed: the copy is of a SetRole after the genesis and the 32 Adds |
| 5 | Go checks a held op before the seal; a reference that checks the seal first passes S1 and S3 | fixed: S2 re-applies a held op to the sealed list; mutant `tsealfirst` (killer S2) |
| 6 | Go's `known()` covers waiting ops; the §6.1 sentence should say so | fixed: plan and structure (« attente ») |
| 7 | code-mutants cap below 7 runs × 90 s | fixed: 9 runs × 60 s, cap 600 s |
| 8 | The vitest cap is not measured; C1 also runs the sealed list | recorded in FREEZE.md; measured by the implementation |

Round 2: all eight fixes confirmed, and three minors. Two of them are now fixed before the freeze:

| # | Finding | Outcome |
| --- | --- | --- |
| 1 | The exemption for `v3_vectors_test.go` lets the runner itself be weakened | fixed: structure checks the diff (at most the `for` line removed, every added line names `hybrid_seal.json` or FM1b-4j4) |
| 2 | `tsealfirst` is equivalent if S2 looks only at the list | fixed: S2 checks one op's verdict (`held` vs refused); FREEZE.md |
| 3 | The vitest and per-run caps are not measured | kept: FREEZE.md revisits the vector shape, never the cap |

Verdict: ACCEPT

## Code

Reviewer: Claude Opus (blind, standard tier; the code was written by a Sonnet agent after two Codex runs stopped without
changes)

Round 1: REJECT, 2 major and 2 minor findings:

| # | Finding | Outcome |
| --- | --- | --- |
| 1 | `admit` swept the whole list for every op (O(n²) to fill it): S1 and C1 timed out at the 5 s default when run alone | fixed at the root: each op sweeps only its causal closure; S1 2.3 s, C1 3.6 s; the remaining cost is about 1024 composite verifications, so the sealed-list tests and C1 get an explicit 30 s budget with the measurement in a comment (as `url.test.ts`) |
| 2 | `list-demoted-admin`'s « never admin » op was C's op under Q's key, refused by K-1, not by the role rule | fixed: C's op under its own key is refused for `key` (K-1), and Q, never admitted, for `role` |
| 3 | `refList.stands` (rule 3(a), test-side reference fold) ordered by (lamport, hash), and its scope was unstated | fixed: the order is ≺ (lamport, author, hash), and the comment says these scenarios' role ops all stand |
| 4 | S1 replayed the vector twice | fixed: S1 compares its own outcomes to the vector's flags, and C1 runs `reference` |

Round 2: all four fixes confirmed. The 30 s budgets are judged legitimate: the cost is linear and set by the spec's bound, not
a defect hidden by them.
mutants: tcurrent confirmed, tdup confirmed, tseal confirmed, tsealoff confirmed, tsealfirst confirmed (killers D1, S1,
S1, S3, S2).

Verdict: ACCEPT
