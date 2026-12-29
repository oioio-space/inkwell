# LOB2 — /simplify

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), on the witness over the freeze commit
4f20249c (`git diff` plus `protocol/cmd/vectors/internal/loadercheck/`); the four angles (reuse, simplification,
efficiency, altitude) reviewed in one pass, without subagents.

## Findings

The altitude is right: one package called in-process removes the cause of the three symptoms. The cleanups are all in
`check.go`, whose moved code repeated itself; rules R1-R6, their messages and their order are unchanged.

## Applied

All in `protocol/cmd/vectors/internal/loadercheck/check.go` (468 lines, now 446).

- A1 Reuse: `Run` formatted each finding itself, as `CheckDir` does; it now prints the lines of `CheckDir`.
- A2 Reuse: `isSelCall`, `isCallTo` and `isLoad` had the same body; one `isCallTo(e, pkg, name)` remains and `isLoad`
  is two calls of it.
- A3 Simplification: `ast.Inspect` closures setting a `found` flag became `ast.Preorder` loops that return at the first
  match (`literalHas`, `testdataArg`, `callsIn`, `mentions`, `usesLoader`) or `continue` (`checkCorpusUse`,
  `checkReads`, `checkReadVectors`).
- A4 Simplification: `checkRawVectors` carried a call expression and a flag that only restated « is an expression
  statement »; both removed.
- A5 Simplification: the names of the loader functions were written twice in `checkDeclarations`; one `loaderFuncs`
  list serves both uses, and the nested condition is an early `continue`.
- A6 Simplification: `usesLoader` tested « an identifier other than the blank one » twice; `isNamed` does it once.
- A7 Efficiency: `checkReads` resolved the name of each call twice; once now.
- A8 Comments: rule comments split between a function's head and its body are one doc comment, and the exit code left
  the package comment, since `Run` documents it.

## Set aside

- N1 `check_test.go`, `lines`: it repeats the format of `CheckDir`. The file is pinned by digest (`structure`).
- N2 `checkPaths` keeps `ast.Inspect`: it prunes import specs, which `ast.Preorder` cannot do.
- N3 `checkRunners`: `slices.IndexFunc` for the search loop. It would take the first declaration of a name where the
  loop takes the last; the result differs when a method shares the name.
- N4 `checkDir`: `cmp.Or` of three comparisons for the concatenated sort key. The order could differ, and the lists hold
  a few findings.
- N5 `scripts/block_done.py`, `nothing_to_mutate`: folding it into `void_measurement`. That function names what makes a
  run void; a package without mutant is valid, so the separate predicate is the clear form.
- N6 `loader_test.go` and `testdata/loadercheck/main.go`: already minimal.

## Verified

After the fixes, on the final code:

- `structure`, `moved` (52 cases), `cache`, `catches`, `cv1-replay` (13 mutants rejected) and `step6` of
  `gates/LOB2.toml`, verbatim: exit 0 each. `slow-build` was not rerun by this review.
- `cd protocol && ../scripts/heavy.sh timeout 600 go test ./cmd/vectors/...`: both packages `ok`.
- `python3 -I -m unittest discover -s scripts -p block_done_test.py` through `heavy.sh`: OK.
- gremlins v0.6.0 on the package: 78 killed, 0 lived, 1 not covered, 0 timed out, efficacy 100 %.
- `mise run lint`: exit 0.

2026-12-29, after the code review: S1 comment of `Run`, S2 wording of step 6; no behaviour change.
