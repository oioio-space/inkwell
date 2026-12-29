# TB2a — blind reviews

## Specification

Seven blind reviews of the plan, the gate and the mutant catalogue before the freeze (Opus, Orca workers, high
effort; briefs and reports in the integrator's scratchpad, `tb2a-spec-review/brief1-7.md`, `report1-7.md`; the
decisions log records what each round changed, `docs/autonomous-decisions.md`, 2026-12-29, « TB2a's Python scanner
reads the syntax tree » and its follow-ups):

- rounds 1-2: the line reader lost bounds behind strings and continuations → a syntax-tree reader;
- round 3: a hand-rolled statement walk skipped class bodies, decorators, defaults, `match` cases, lambdas → one
  `ast.walk`, a per-token completeness oracle in the gate;
- round 4: the never-refused classes were granted by searching for counter-uses → positive proofs over every load of
  a plain local name; the real tree moved by one kind on one site;
- round 5: the proofs read one function's assignments and loads below the stamp → every store and load of the
  name's whole scope, an attribute by its last component, calls hidden in log arguments;
- round 6: the proofs read only `Store` contexts and any depth of expression → the « Catalogue of bindings » (every
  binder of the `ast` grammar), `+`/`-` arithmetic only between a name and its elapsed;
- round 7 (final, under method v2 rule 3 made a hard stop the same day): ACCEPT, 0 MUST-FIX, 5 SHOULD, all applied
  before the freeze (fixture P: one case per catalogue row; a scope's own bindings; an order on a plain name only;
  a deadline rebound before its loop; `self` by keyword in a log; a membership test beside zero; a chained alias).

Frozen: `gates/TB2a.toml` (fixtures A-P, 217 sites; the tree-census oracle; the lint, ledger, structure and mutants
criteria), `scripts/clock_bounds_py.mutants.toml` (P1-P91), the plan's table, catalogue and « Out of reach », all
rehearsed with 0 findings. The real tree: 90 sites, identical from round 5 on.

Verdict: ACCEPT
Reviewer: Claude Opus (Orca worker, blind, effort high), report7.md, 2026-12-29
