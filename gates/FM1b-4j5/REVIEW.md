# FM1b-4j5 — reviews

## Specification

Reviewer: Claude Opus (blind, separate Orca worker, standard-tier checklist) and Codex gpt-6-luna (cross-family, Orca worker)

Round 1, both REVISE. Opus: 4 major (rule (a) judged in o's past instead of the folded set, with a counter-example
against §4.9 rule 3(a) and `fold.go` adminAt; rule-4 part untested; vector bytes unpinned; mutant replacements
unconstrained) and 6 minor. Codex: the structure criterion checked strings, not behaviour; the protected-path check saw
only tracked diffs. All fixed: behaviour proven by named tests and mutants only, SHA-256 pins of both corpus files,
freeze guard over diff, index and untracked files.

Round 2. Codex: REVISE, rule-4 survival must be kept, not dropped; the integrator decided to keep it, fully specified.
Opus: REVISE, degenerate mutants still accepted (R1) and three minors; fixed with exact derived replacements for every
mutant. Rule-4 sub-clauses then got their own subtests and mutants (`rsurviveeq`, `rsurviveself`).

Final pass. Opus: ACCEPT with three minors and a nit (git calls fail closed, §4.11.8 scope clause, B senior in
`demoted-admin`, the 1025 distinct ops), all applied. Codex: REVISE asking for a distinct full-survival mutant killed
by `rule4-demotion-beats-grant` alone: already the case (`rsurvive`, its frozen killer and per-killer verdict);
rebutted with the gate lines.

Verdict: ACCEPT

## Code

Reviewer: Claude Opus (blind, separate Orca worker) and Codex gpt-6-luna (cross-family, Orca worker), after /simplify,
before the candidate run

Round 1, both REVISE. Opus: rule (b) cut on a Remove the op sees, against §4.9 rule 3(b) and `fold.go` decide (a
re-admitted admin refused), and the scope sentence ignored exits; Codex and Opus: the stands/survives recursion had no
progress guard (a role-op cycle overflows the stack). Fixed (SIMPLIFY.md).

Confirmation. Codex: ACCEPT (the guard is stack-scoped, so a diamond is not taken for a cycle). Opus: both findings
resolved; one sentence of §4.11.8 overclaimed what the runner detects (only a cycle fails it), rewritten as Opus
proposed; the hand-replayed « precedes » mutant is recorded in SIMPLIFY.md.

Verdict: ACCEPT
