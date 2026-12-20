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
