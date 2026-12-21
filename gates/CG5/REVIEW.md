# CG5 review

## Specification

Blind reviews of the plan `docs/plans/2026-12-21-cg5-prepush-evidence.md`, `gates/CG5.toml` and `gates/CG5/FREEZE.md`
before the freeze, each replaying the criteria it relied on.

Reviewer: Codex gpt-6-luna (high)
Round 1: REVISE, one minor: CG5-2 covered changed and added paths only; deleted evidence, deleted and renamed gate files
were added as subtests. Round 2: the coverage gap is resolved, `py` (15 tests) and `mutants` (A, B, C, E killed by their
named subtests) replayed; deferring the pre-existing residual to CG6 is acceptable.
Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high, then medium)
Round 1: REVISE, two majors: (1) a pre-existing pre-push hole, a range lot exempts its own frozen gate and `gates/L/**`
after its run, reproduced on base and prototype: stated in the plan and filed as block CG6 (not the cause of the refused
push; `gate.exempt` is shared with the gate mode); (2) mutant E (has_gate reads the working tree) survived: subtest
`untracked_gate` added, E joined the mutants loop. Minors applied (CG5-3 text, D equivalent on the verdict only, replay
precondition). Round 2: every round-1 finding resolved, but `inventory` red on two untagged CG6 mentions, and one
inaccurate sentence on the lot-free `""` (it also exempts `gates/.toml` and `gates/.json`): both fixed by the
integrator. Round 3: inventory replayed (0 unfiled), both fixes checked.
Verdict: ACCEPT

## Code

Blind review of the implementation diff (`scripts/candidate_run.py`, `docs/pitfalls.md`, the new-gate skill,
`SIMPLIFY.md`) against the frozen gate, the criteria `py`, `mutants`, `replay`, `structure` and `runner-tests` replayed
verbatim (all exit 0; A, B, C, E killed; 118 runner tests).

Reviewer: Codex gpt-6-luna (high)
Round 1: REVISE on one major, the pre-push exemption of a range lot's own `gates/L/**` code: the residual reproduced on
the base and filed as CG6 before the freeze, outside the frozen gate's rule. Round 2, scoped to CG5's rule and compared
with the base (`HEAD~1`): CG5 introduces or widens no bypass; the range-lot exemption is the base's, left to CG6.
Verdict: ACCEPT
