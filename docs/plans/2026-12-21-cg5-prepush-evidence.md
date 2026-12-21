# CG5 — the pre-push check exempts another gate's evidence too (2026-12-21)

Tier: light (tooling). Gate: `gates/CG5.toml`. Born from the push of GE1 (PROGRESS.md, entry CG5). Follows CG4
(`docs/plans/2026-12-21-cg4-g4-gate-evidence.md`), whose rule this block applies to the second caller.

## Need

CG4 made rule G-4 exempt another frozen lot's evidence: `gates/L.json` or a one-level report `gates/L/<name>.md`, with
`L` a `NAME` and `gates/L.toml` present (`gate.exempt(path, lot, has_gate)`). `scripts/candidate_run.py` passes
`has_gate` in the gate mode only. In `--pre-push` mode `tree_problems(…, target, lots)` filters with
`exempt_for(p, (lot, *lots))`, without `has_gate`, so another lot's evidence that changed between the run's head and
the pushed tip is code.

Proof (2026-12-21): pushing `main` `a5d51dda` (GE1 merged) over `origin/main` `89371af1` was refused:

> run 50809666233: the pushed tip a5d51dda differs from the run's head dfc1dd01 in gates/ORC2/GITHUB.md

`git diff --name-only dfc1dd01 a5d51dda` is `PROGRESS.md`, `gates/GE1.json`, `gates/GE1/GITHUB.md` and
`gates/ORC2/GITHUB.md`. The last one changed on `main` in `89371af1` (« GITHUB.md names the run of ORC2 rebased on
CV1 »), after GE1's run and outside the pushed range. So ORC2 is not a lot of the range (`range_lots` reads only the
pushed range), and no lot of `lots` exempts its evidence. `gates/ORC2.toml` exists both in the run's head and at the
tip.

Root cause: CG4's plan held that « the `--pre-push` mode does not have the problem: it already exempts every lot of the
pushed range ». The premise is false. The comparison in `tree_problems` is between the run's head and the tip, a
wider span than the pushed range whenever `main` moved after the run (a rebase). Any lot whose evidence `main` took in
that span is invisible to `range_lots`. The fix gives the pre-push comparison the same `has_gate` as the gate mode,
so it no longer depends on `range_lots` for evidence.

## Rule (one for both modes)

`tree_problems(root, lot, sha, target=None, lots=())` compares a tree with the run's head `sha`: the working tree
(gate mode) or the pushed tip `target` (pre-push). Both modes now filter the differing paths with one expression:

```python
at_head = lambda l: git(root, "cat-file", "-e", f"{sha}:gates/{l}.toml").returncode == 0
differ = sorted({p for p in paths if not exempt_for(p, (lot, *lots), at_head)})
```

`exempt_for(path, lots, has_gate=None)` passes `has_gate` to `gate.exempt` for each lot (and the lot-free `""`). In
gate mode `lots` is empty, so the expression is the gate mode's current `exempt(p, lot, at_head)`. The lot-free `""`
adds BOOKKEEPING and the ledger, which `exempt(p, lot, …)` already gives, plus the dot-named `gates/.toml` and
`gates/.json`, which no reader uses (CG6 rewrites `exempt` for the lot-free call). Only the source of `paths` and the
wording of the message differ by mode.

`push_problems` keeps `code = [p for p in paths if not exempt_for(p, lots)]` over the pushed range. There, another
lot's evidence with `gates/L.toml` at the tip already makes `L` a lot of the range (`range_lots`), which exempts it.

One evidence rule for both modes, but not one exemption: in pre-push, `lots` (CYC1b) still exempts each range lot's
whole gate tree (`gates/L.toml`, `gates/L.json`, `gates/L/**`), wider than CG4 allows another lot. This is a
pre-existing residual, filed → CG6 (« Known residual » below); CG5 neither causes nor widens it.

### Which tree `has_gate` reads in pre-push: the run's head

Options: the run's head `sha`, the pushed tip `target`, both, or the pushing checkout's working tree.

Chosen: the run's head, for three reasons.
1. **One definition.** The gate mode reads the run's head (CG4: « the tree the rule compares against »). Reading the
   same tree keeps one `at_head`, defined once, before the two branches of `tree_problems`. No second predicate can
   drift.
2. **Same verdict as the alternatives.** Suppose `gates/L.toml` differs between head and tip: it was added, removed or
   edited. Then that path is itself in the compared paths. `exempt` never exempts another lot's `gates/L.toml`; only
   `L`'s own gate file is exempt, when `L` is the lot or a lot of the range, and then all of `gates/L/**` is exempt
   anyway. So such a push is refused, or fully exempt for `L`, whatever tree `has_gate` reads. Suppose instead that
   `gates/L.toml` is the same in both trees: the head, the tip and « both » give the same answer. So the three
   options never give different verdicts; the problem list may differ (CG5-3: reading the head also lists
   `gates/P/REPORT.md`, reading the tip drops that line), so they are equivalent on the verdict, not on the output.
   The choice is about code shape only, and test CG5-3 pins this case.
3. **The tested tree.** A gate file in the run's head was frozen when CI ran. So the evidence's CI readers
   (`lint:mutants` checks whether `gates/L.json` exists, CG4 plan « What reads gate evidence ») ran with `L` as a
   gate. Those readers are deterministic and tree-only, and `pregate` and `ci:core` run them again on the pushed tip.

Set aside:
- **The tip.** It needs a second predicate (`{target}:gates/…`), and by reason 2 it adds nothing.
- **Both.** It costs two `git cat-file` per evidence path, for the same verdict.
- **The working tree** (`(root / "gates" / f"{l}.toml").is_file()`, what `gate.candidate_problem` reads for G-4 at
  the gate's start). In gate mode it would be equivalent: the working tree is the compared tree, so a gate file there
  and not in the head is itself a refused path. In pre-push it is not: the pushing checkout is not the pushed tree. An
  untracked draft `gates/N.toml` (this very worktree held one while CG5 was drafted) would exempt `gates/N/REPORT.md`
  that `main` took after the run with no `gates/N.toml` in head or tip. A refactor that « unifies the two
  predicates » is the likeliest regression, so CG5-2 pins it (subtest `untracked_gate`) and mutant E proves it.
- **Widening `range_lots` to the run's span** (head → tip): it would also exempt the other lot's `gates/L.toml` and
  any `gates/L/**`, code that CG4 keeps (`gates/inventories/*.toml`, nested and non-`.md` files). The same wideness
  already exists inside the pushed range (residual → CG6); CG5 does not extend it to the run's span.
- **Exempting the push by commit message or by lot age**: unbounded, not tree-based.

## Named tests (unittest; each test's docstring starts with its id)

`scripts/candidate_push_test.py`, methods `test_cg5_<n>_…`, so the `mutants` criterion selects them with `-k test_cg5`:

- **CG5-1**, the exact refused case. `main` holds lot ORC2 (`gates/ORC2.toml`, `gates/ORC2/GITHUB.md`,
  `gates/ORC2.json`). Block GE1's green run has a commit on that `main` as head. `main` then takes new ORC2 evidence
  only: a new `gates/ORC2/GITHUB.md` and a new `gates/ORC2.json`. GE1 rebases onto it and adds its manifest. The push
  of GE1's tip over that `main` passes. On the base it is refused with « differs from the run's head … in
  gates/ORC2/GITHUB.md », the message of 2026-12-21.
- **CG5-2**: CG4's refused list, at the push. Same fixture. `main` takes, each alone in a subtest, one change after
  the run; the push is refused and names the path:
  - `gates/ORC2.toml`;
  - `gates/guard-overrides.json`;
  - `gates/inventories/S.toml`, with `gates/inventories.toml` in the head;
  - `gates/ORC2/x.py`;
  - `gates/ORC2/sub/R.md`;
  - `gates/N.json` and `gates/N/REPORT.md`, with no `gates/N.toml`;
  - `gates/x.y/R.md`, with `gates/x.y.toml` in the head.

  The same test covers the other shapes of `git diff --name-only --no-renames`, each in its own subtest:
  - `main` deletes `gates/ORC2.toml`: refused, the deleted path named (`deleted='gates/ORC2.toml'`);
  - `main` renames `gates/ORC2.toml` to `gates/ORC3.toml`, same bytes: `--no-renames` gives a deletion plus an
    addition, and both paths are refused and named (`renamed=…`);
  - `main` deletes ORC2's evidence, `gates/ORC2/GITHUB.md` or `gates/ORC2.json`, with `gates/ORC2.toml` in the run's
    head: the push passes (`deleted_evidence=…`). On the base it is refused, like CG5-1.

  And the tree `has_gate` reads: `main` takes `gates/N/REPORT.md` after the run, with no `gates/N.toml` in head or
  tip, while `gates/N.toml` sits untracked in the pushing checkout (written after the rebase, removed after the push):
  refused, the report named (`untracked_gate='gates/N.toml'`).
- **CG5-3**: the `has_gate` tree. Lot P is frozen and closed on `main` after the run: `gates/P.toml` and
  `gates/P/REPORT.md` are new at the tip, absent from the head. The push is refused and names `gates/P.toml` (and
  `gates/P/REPORT.md`, P having no gate in the head); the test asserts the first. Reason 2 above: reading the tip
  would drop the report line, same verdict.

Kept, no assertion weakened: PP-1 … PP-12, CR-*, CG4-1 … CG4-3, G4-*.

The real refused case is also replayed on the repository itself (criterion `replay`). The replay calls `tree_problems`
on `dfc1dd01` (GE1's run head, branch `candidate/ge1`) and `a5d51dda`, with the lots `range_lots` gives for
`89371af1..a5d51dda`. It must give no problem. It reads local git only; a missing head is fetched by
`tree_problems` itself (the replay calls it, so it needs no fetch of its own). Precondition: `dfc1dd01` is local or
still reachable on `origin` (branch `candidate/ge1`); GitHub serves `git fetch origin <sha>` only for a reachable
commit, and the gate runs in the main repository's object store, which holds it.

## Mutants (criterion `mutants`)

Each mutant redefines `exempt_for`. It is inserted before the `if __name__ == "__main__":` line of a copy of
`scripts/candidate_run.py`, beside a copy of `scripts/`. It is not appended at the end: the tests run the script as a
process, and code after the main guard would never run. The CG5 tests must fail on each mutant with a test failure,
not an error, and not « no tests ran ».
- A, « pre-push without `has_gate` » (the defect): `exempt` without the predicate. Killed by CG5-1.
- B, « every name is a gate » (`has_gate` replaced by `lambda l: True`). Killed by CG5-2, subtest
  `path='gates/N/REPORT.md'`.
- C, « every gate path of a gated lot »: exempts `gates/L.toml`, `gates/L.json` and `gates/L/**` when `has_gate(L)`,
  as `range_lots` does for the range. Killed by CG5-2, subtest `path='gates/ORC2.toml'`.
- E, « `has_gate` reads the working tree » (`(pathlib.Path.cwd() / "gates" / f"{l}.toml").is_file()`, the tests
  running the script from the checkout). Killed by CG5-2, subtest `untracked_gate='gates/N.toml'`.

The deletion, rename and untracked subtests take other keyword names (`deleted`, `renamed`, `deleted_evidence`,
`untracked_gate`), so the
`want` patterns of B and C (`path='…'`) still name the subtest that pins each rule element; they are unchanged.

Survivor, equivalent on the verdict by reason 2 (the listed paths may differ): D, « `has_gate` reads the tip ». It is
not in the loop. CG5-3 shows the case where head and tip differ on `gates/L.toml`, and the verdict comes from the
`.toml` path itself.

## Known residual (block CG6)

In `--pre-push`, a lot of the pushed range exempts its own gate files even in commits after its run. `range_lots`
makes `L` a lot of the range as soon as a changed path matches `gates/L.toml`, `gates/L.json` or `gates/L/.+` with
`gates/L.toml` at the tip, and `tree_problems(…, lots)` then exempts `exempt(p, L)`, all of `gates/L/**` included.
This contradicts CG4 (« gate files stay code … for every lot but the gated one »). Reproduction (specification
review, same fixture as `candidate_push_test.py`): after GE1's green run, a GE1 commit in the pushed range that
(a) edits `gates/ORC2.toml`, (b) adds `gates/ORC2/x.py`, or (c) adds `gates/Q.toml` and `gates/Q/x.py`: each push
exits 0, on the base `a748b7a2` and with CG5 alike. Not fixed here: it is not the cause of the refused push, and
`gate.exempt` is shared with the gate mode, so the fix is a design question (a companion gate frozen after a shared
run needs its own files exempt). Filed → CG6: « pre-push exempts a lot's own frozen gate and `gates/L/**` code after
its run; only the evidence grammar should be exempt », with the reproduction as its red test.

## Guard override

`scripts/candidate_run.py` and `scripts/candidate_push_test.py` are named by gate criteria (CYC1b, CG4). The integrator
adds their entries to `gates/guard-overrides.json` once the code is final, one per file. Each reason starts « CG5 —
pre-push exempts another frozen gate's evidence (has_gate at the run's head) ». The decision is this plan.

## Documentation

- `docs/pitfalls.md` « Candidate runs »: the CG4 line says the push applies the same rule since CG5.
- `.claude/skills/new-gate/SKILL.md`: the CG4 sentence says the same.
- The CG4 plan keeps its text. Its sentence « `--pre-push` is unchanged » is history; this plan says why it was wrong.

## Able to pass

Every criterion was run verbatim on the base `a748b7a2` and on a prototype in the block's worktree (uncommitted); see
`gates/CG5/FREEZE.md`.

## Sources

- git, githooks(5), « pre-push »: the hook reads `<local ref> <local sha> <remote ref> <remote sha>` lines on stdin
  (https://git-scm.com/docs/githooks#_pre_push).
- git-cat-file(1), `-e`: exit 0 when the object exists, the test behind `has_gate`
  (https://git-scm.com/docs/git-cat-file).
- git-diff(1), `--name-only -z --no-renames`: the path list both modes compare (https://git-scm.com/docs/git-diff).
- CG4's plan and gate: the rule, the evidence readers and the mutant style reused here.
- Run 50809666233 and commits `dfc1dd01`, `89371af1`, `a5d51dda`: the refused push.
