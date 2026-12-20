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
