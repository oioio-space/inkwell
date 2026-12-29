# TB2a — /simplify review of the implementation

Scope: the diff of `scripts/clock_bounds.py` (the Python scanner `PyScan`, `py_sites`, `py_scope`, `py_ms`,
`py_comments`, the `py` entries of `SLICE`) and `scripts/clock_bounds_test.py` (`PyCensus`), against the frozen gate
`gates/TB2a.toml` (commit 0604f569) and the frozen mutant catalogue `scripts/clock_bounds_py.mutants.toml`, whose 91
anchors must each stay present exactly once in the scanner. Four angles (reuse, simplification, efficiency, altitude),
read by a blind Orca worker (Opus, medium; report in the integrator's scratchpad, `tb2a-simplify/report.md`), each
proposal re-read and replayed by the integrator before being applied.

## Applied

- Reuse: `func_at(line)` holds the one position rule that `func_of` and `py_sites` both used; `PY_FLIP` is built on the
  Go/TS flip table (`CMP_FLIP`) instead of repeating it; `PY_HANG_S` derives from `HANG_MS`; `block_of(stmt)` replaces
  the two body/orelse/finalbody lookups of `fails_after` and `deadline`; `deadline` and `sleep` call `header()` and
  `account()` instead of re-reading a loop's test.
- Simplification: `compare_ops` no longer carries the dead `names` branches of `is_subject` (the parameter stays as
  `_: None`, anchored by P40) and its docstring no longer promises a median/max/min following that no longer exists;
  the unreachable `"in"` entry of `PY_FAILING` is gone (the one of `PY_FLIP` is reached through `bound()`);
  `head_end` reuses `header()` for every statement but `def`, `class` and `with`; `shape` is gone, `bound()` reads the
  two booleans; `bound(ops)` is computed once per branch and both branches of `scan_elapsed` take the same `if`
  shape; the empty-list/dict initialization test is `ast.unparse(s.value) in ("[]", "{}")`; guards that could not
  matter are gone (`ast.While` beside `ast.stmt`, `IndentationError` beside `SyntaxError`, `hasattr(n, "lineno")`);
  `py_sites` reads a file once with one `try/except/else`.
- Efficiency: the tree is walked once per file (`self.nodes` in `__init__`, read by `collect_aliases`, `scan` and
  `scan_tokens`; the two walks quoted by anchors P24/P55 and P35 stay), `shared()` reads a set of `global`/`nonlocal`
  names built once. Measured by the reviewer on the 80 scanned files: `py_sites` from 0.56 s to 0.40 s (median of 7)
  of a 6.2 s census; applied for the shorter code, the gain being small.
- Tests: one blank line before `def py` made two; a whitespace-only last line removed from a fixture (no site moves).
- Correctness observations of the review, fixed with a case each (`PyCensus`
  `test_async_headers_account_their_own_line_and_a_huge_literal_is_no_duration`): `py_ms` catches `OverflowError`
  (`time.sleep(10**400)` is a sleep of no literal value, not a crash); `header` and `head_end` read `async with`,
  `async for` and `try … except*` like their plain forms, so a site in such a header accounts for its own line, not
  the whole body.

Late change, after the code review (commit « fix(gate-guard) », 2026-12-29), read on the four angles by the
integrator: `scripts/gate-guard.py` learns that a criterion writing fixtures under its own temporary tree names them
inside strings (`in_strings_only`). Reuse: `quoted_literal_only` kept for designed absences (a whole literal, GG1's
rule) and the new test beside it, because the fixture forms (`"scripts/a_test.py:5"`, `"!scripts/tool.py"`, two paths
in one string) are not whole literals; the `tempfile` marker and the string test are shared by `dependencies` and
`unresolved` through one helper. Simplification: the `unresolved` condition rewritten as two guards (skip, then
problem) instead of one compound boolean. Efficiency: one `rfind` per mention, nothing else. Altitude: the rule
lives in the guard (the root), not in an edit of the frozen gate nor in a per-gate exemption.

## Set aside

- A `py_census(body)` test helper (22 edits for 25 characters each, just before the correctness review).
- Merging `func_of` with the Go/TS `innermost` (different line fields; an adapter costs more than the five lines).
- Blocked by frozen anchors, to take up when the mutant catalogue is next revised (a superseding gate): the
  « enclosing functions, then the module » list written twice (P51); `is_log(names)` always receiving one name (P33,
  P82, P83); the `ok &= on_site` loop of `scan_defaults` as an `all(…)` (P18); the redundant `scope is self.tree and`
  of `stamp` (P79, P91); `later in self.ancestors(stmt)` for `stmt in self.statements(later)` (P71); the `"in"`
  marker carried through `PY_FLIP`, `compare_ops` and `elapsed_class` instead of a separate « other use » flag (P88,
  P89); the two `handed` comprehensions of `is_log` as one flatten (P87, and a flatten would reach deeper nesting: a
  rule change); `binds`/`binders`/`own_binders`/`shared` as a hand-made scope analysis where `symtable` gives each
  scope's own bindings (P66, P76-P79, P84, P91; a block of its own with a new mutant list, and `symtable` gives no
  binding nodes or lines, which `deadline_of` and `stamp` read).
- `func_of` scanning every function per node: not among the 28 costliest profile entries; an index would be code
  without a gain.
- Correctness observation 1 of the review: `deadline_of` stops at a scope whose *nested* function binds the deadline's
  name (`binders`, anchored by P80, where the plan says « binds the name itself »), so `def deep(end)` nested two
  levels down turns an outer deadline's poll interval into a plain sleep. It errs on the refusing side (the site is
  refused, never hidden); the fix is the `own_binders` call the anchor forbids until the catalogue is revised. Filed
  under TB2c's exit criteria (`PROGRESS.md`).

## Verified

After the edits (and again after the code review's fixes, `REVIEW.md` « Code », 60 tests): `PyCensus` 59 tests OK (`python3 -I scripts/clock_bounds_test.py`); the 91 mutants killed by their
named test after a green control (`mutants` criterion's own run); `census-py` 217 fixture sites and `tree-census` 90
real sites, both identical to the frozen measurements; the real-tree census identical site by site (the reviewer's
comparison on 6013 sites, then the integrator's own run); the ledger regenerated last and `clock_lint.py --check` at
0 problems; `gate-guard` pass with the override ids recomputed.

Reviewer: Claude Opus (Orca worker, /simplify four angles, effort medium), report applied and replayed by the integrator (Claude Fable 5.1), 2026-12-29
