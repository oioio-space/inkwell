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

## Code

Blind review of the implementation diff (freeze commit → working tree after `/simplify`), by an Orca worker that
read the scanner and PyCensus and ran about fifty fixtures of its own through the census CLI, without the suite,
the mutants or the gate (`tb2a-code-review/report.md`, then `tb2a-review2/report2.md`).

- Round 1: REJECT, 1 MUST-FIX, 8 SHOULD, 10 notes. M1: a module-level `def` or `class` (or a `def` in a `match`
  case) named in an elapsed's operand crashed the whole census (`func_of` read the line of a parent that has none),
  stopping the lint for every language → `func_of` climbs to a positioned ancestor. Applied too: S1 the bound of a
  sum is the sum of its literals plus the deadline's own x; S2 a deadline rebound inside its loop's body, or a
  `global`/`nonlocal` one bound elsewhere in the file, no longer bounds the sleep; S4 a `not` around a comparison
  reverses its reading; S5 a stored elapsed is judged at its first comparison by position, and a second value
  stored under the name makes each store a cost; S6 a `return` in a nested loop leaves the counted loop, an
  `async for`'s `break` does not; S7 `py_ms` refuses a power (`9**9**9` hung the census) and a per-file error names
  the file; S8 the async-headers test asserts the accounted lines, with a site in the `except*` header. Set aside:
  S3 (a module-level class body's names read as the module's) sits on the frozen anchor P84 → filed in `PROGRESS.md`
  under TB2c with the catalogue revision; the degenerate literals of S7 (`range(…, 0)`, a 4300-digit number, a
  1500-deep expression) stop the lint naming the file; the notes stay notes (N10 `tool.time.sleep` filed with TB2c).
- Round 2 (the fixes): ACCEPT, 0 MUST-FIX, 2 SHOULD, 6 notes; both applied: S1b a deadline plus an unknown name has
  no value; S2b a rebinding in the loop's `else:` (run once, after it) keeps the poll interval. N4 applied as well
  (`RecursionError`/`MemoryError` at parse time make an `unparsable` site). Every new shape is a case of
  `PyCensus.test_the_code_review_shapes_classify_without_a_crash` (and the S8 assertion); the 91 anchors are each
  present once, replayed by the reviewer and by the integrator.

After the fixes: 60 tests OK, 91/91 mutants killed, census-py 217 fixture sites, tree-census 90 sites, the ledger
regenerated last (`clock_lint.py --check`: 0 problems), `gate-guard` pass.

Verdict: ACCEPT
Reviewer: Claude Opus (Orca worker, blind, effort medium), report.md and report2.md, 2026-12-29
