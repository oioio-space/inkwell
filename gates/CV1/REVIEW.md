# CV1 — reviews

## Specification

Reviewer: Codex gpt-6-luna (cross-family, Orca worker) and Claude Opus (blind, separate Orca worker)

Codex round 1, REVISE: `structure` matched tokens, so a dead import or a renamed reader passed; failure messages were
not checked. Applied: a go/ast checker with rules R1-R6 and structure mutants, `TestLoadVectorsFailures` with
execution mutants.

Codex round 2, REVISE: aliased or wrapped reads escape the checker; a dead assigned result; path checks on listed
readers. Integrator decision: the checker targets accidental regressions, not deliberate evasion (scope written in the
plan); three points were rebutted on the code by the drafter (a never-read assigned result does not compile, `_ =` was
already rejected, `os.ReadFile` and `filepath.Join` were handled), rebuttals replayed and confirmed by Opus.

Opus blind review, REVISE: F1 a whole test file was exempt (exempt by function now, mutant S11); F2 `rawVectors`
unconstrained (R3, S12); F3 the checker ran only in this gate: `TestVectorsReadOnlyThroughLoader` now runs it from the
module's `go test`, so CI catches a later hand-written read (proven by adding one to `lobby2_test.go`); F4-F7 applied;
caps set from measurements.

Opus round 2, after replaying every criterion in fresh copies: F1-F7 resolved; two nits (the plan's R6 list, fixed at
the freeze; two caps counting queue time, fine under an exclusive gate).

Verdict: ACCEPT

## Code

Reviewer: Claude Opus (separate Orca worker, /simplify and correctness read of Claude Sonnet's implementation) and Codex
gpt-6-luna (cross-family, Orca worker), after /simplify, before the candidate run.

Opus: every runner keeps its assertions (shapes and tags identical, the count checks kept, two runners gain an
empty-file check), every loader failure names the file; the eight local criteria rerun verbatim, exit 0. Codex: no
correctness defect in assertion preservation, subtest execution, file-naming errors, the loader test's concurrency or
FM1b-4j5's anchors.

Verdict: ACCEPT

Delta (loadercheck in-package tests, see SIMPLIFY.md): Codex gpt-6-luna, no behaviour regression (CLI contract, sort key
and exit codes preserved; tests name their rule and assert exact lines). Verdict: ACCEPT
