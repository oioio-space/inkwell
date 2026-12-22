# CG6 — reviews

## Specification

Reviewer: Codex gpt-6-luna (high) and Claude Opus 5.5 (high), blind, as Orca workers

Round 1, both REVISE; both confirmed the root cause by replaying the six-case probe on main 508f2a32 (the pushed range's
lots exempt the very paths that select them; gate mode refuses case b on the same tree) and found the one-classifier
design, the PP-12 flip (stricter, no proof removed) and the MQ1 → MQ2 split sound. Codex: the equivalence property
proves path-classification equality, not the end-to-end pre-push decision; the structure criterion's textual bans
over-constrain the code; two caps were estimates. Opus: D6 claimed a refusal its own rule does not give (a lone edit of
a merged gate is own for its lot and passes) and its one-owner rule had no test or mutant; P1 had no mutant only it
kills and exercised one index state; candidate_digest (gate.py:173) kept the owner-whole-tree variant; CG6-4
ambiguity, INKWELL_CG6_SEEDS missing from .env.reference, a misquote of rule 1.

Revision 1: D6 stated exactly, with test CG6-3 and mutant F; P1 renamed path-classification equivalence, tested at the
check() level over mixed index states, with mutant G killed only by CG6-5 (measured over 14 seeds); an AST structure
criterion (one classifier definition, no live legacy predicate or call path) instead of the textual bans;
candidate_digest under D5 with mutant H; caps measured on the witness prototype (py: 43 tests, 16.1-16.3 s, cap 120;
mutants 0.07-3.8 s each, loop 9.4-11.1 s, caps 60/540; max_minutes 23); the small fixes; PP-12 logged in
docs/autonomous-decisions.md.

Re-check: Codex ACCEPT; Opus ACCEPT (every criterion replayed on the tree and the witness, mutants A-H each killed as
wanted, runner-tests 125 OK; non-blocking note: mutant G inspects the caller frame, on pinned names only).

Verdict: ACCEPT
