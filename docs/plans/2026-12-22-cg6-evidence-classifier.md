# CG6 — one evidence classifier for rule G-4 (2026-12-22)

Tier: light (tooling, coherence). Gate: `gates/CG6.toml`. Born from CG5's specification review (« Known residual
(block CG6) », `docs/plans/2026-12-21-cg5-prepush-evidence.md`), widened by the patchwork audit (W116,
`docs/plans/2026-12-21-patchwork-audit.md` § 4.3: CYC1 → CYC1r → CYC1b → CG4 → CG5 each closed one hole of the same
filter). It absorbed MQ1; MQ1's measurement and decision are here (§ « MQ1 »), its implementation is block MQ2.
Revision 1 (same day) answers two blind reviews (Codex, Opus), both REVISE; § « Revision 1 » maps each finding.

## Problem (replayed on the base)

Base: `main` 508f2a32. The reviewer's probe, run as the gate's `probe` criterion (through the real
`scripts/candidate_run.py` as a process, on the `candidate_push_test.py` fixture): lot ORC2 is on `main`; block GE1 has
a green run whose head is its code commit; one more commit of the pushed range changes a gate path. Result on the base,
exit 1, six cases not refused:

```
pre-push (a): ['gates/ORC2.toml'] pushed without refusal
pre-push (b): ['gates/ORC2/x.py'] pushed without refusal
pre-push (c): ['gates/Q.toml', 'gates/Q/x.py'] pushed without refusal
pre-push (own): ['gates/GE1/x.py'] pushed without refusal
gate mode (own): ['gates/GE1/x.py'] accepted without refusal
pre-push (lot-free): gates/.toml and gates/.json pushed without refusal
```

Case (b) is refused by the gate mode on the same tree (`candidate_run.py GE1` exits 1 naming `gates/ORC2/x.py`) and
accepted by the pre-push mode: the two modes disagree on the same (tree, run head, lot).

## Root cause (read in the code, `main` 508f2a32)

One predicate, `gate.exempt(path, lot, has_gate=None)` (`scripts/gate.py:466`), is called from four sites, each
with its own implied context, and a fifth site, the resume digest, repeats one of its clauses by hand:

| Site | Owner(s) | `has_gate` |
|---|---|---|
| `gate.candidate_problem` (`gate.py:490`), G-4 at the gate's start | the gated lot | the working tree |
| `gate.freeze_delta` (`gate.py:827`), G-5's freeze delta | the frozen lot | none |
| `candidate_run.tree_problems` (`candidate_run.py:133`), run check, both modes | the lot **and every range lot** (`lots`) | the run's head (CG5) |
| `candidate_run.push_problems` (`candidate_run.py:223`), « does the push need a run » | every range lot, per path, then `""` | none |
| `gate.candidate_digest` (`gate.py:173`), resume digest | the lot's whole `gates/<lot>/**` minus reports, by hand | — |

Three defects follow, each shown by the probe:
1. **Self-exemption through `range_lots`.** `range_lots` makes `L` a lot of the push as soon as a changed path is
   `gates/L.toml`, `gates/L.json` or `gates/L/**` with `gates/L.toml` at the tip; `tree_problems(…, lots)` then
   exempts that path for `L`. The change that should be checked selects the exemption that hides it (cases a, b, c).
   CG4's rule (« gate files stay code for every lot but the gated one ») holds in gate mode only.
2. **The owner's whole tree.** `exempt` gives the owner `gates/<lot>/**`, wider than what `.gitignore` tracks
   (`/gates/*/*`, `!/gates/*/*.md`): a force-added `gates/GE1/x.py` is exempt in both modes (case own). The resume
   digest skips the same files (`gate.py:173`: `ls-files --exclude-standard` never lists ignored files, so the clause
   only ever skips force-added non-`.md` files), so `gate -- --resume` would reuse results after such a file changed.
3. **The lot-free call.** `exempt_for` adds the lot `""`, so `exempt(p, "")` owns `gates/.toml` and `gates/.json`
   (case lot-free; CG5's plan noted it).

Why the earlier fixes did not converge (audit § 4.3): each fixed one call site's context; none made the context an
explicit argument, so the next site kept its own.

Evidence that the range lots' exemption is never needed by a real push: the `replay` criterion compares the run head and
the pushed `main` tip of the last ten blocks and of GE1, with the lot as the only owner; all eleven give no problem on
the base (output in `gates/CG6/FREEZE.md`; the Opus review checked each run's `head_sha` with `gh api` and each pair's
diff: only `PROGRESS.md`, the lot's manifest and `GITHUB.md`, plus `gates/ORC2/GITHUB.md` for GE1). Evidence that
narrowing the owner to the tracked grammar changes no existing gate: `git ls-files gates` holds, under `gates/<dir>/`,
only one-level `*.md` files and `gates/inventories/*.toml` (no `gates/inventories.toml`), and the same scan over every
local branch finds no other shape (2026-12-22).

## Decisions

### D1. A companion gate frozen after a shared run

Question (PROGRESS, CG6): a companion gate `C`, frozen after the candidate run `R` it shares with its parent `P`, needs
its own files exempt, and `gate.exempt` is shared with the gate mode.

Options:
1. **Range freezes own their files** (any `gates/L.toml` new since the base is exempt): the gate mode would have to
   exempt it too (one rule), which contradicts CR-3 and G4-2 (another lot's new `gates/M.toml` is code) and CG4's
   rule. Set aside.
2. **Sharers**: every lot whose `gates/L/GITHUB.md` names `R` owns its files in every check of `R`. It reads the
   compared tree, so both modes would agree, but it is a new mechanism for a case the history never had: the one
   companion so far, NC2m, was frozen with its parent in one commit (559aff51, 2026-12-21), because rule G-1 is
   checked at the freeze (`gate.py --rehearse`, `--preflight`), so a split companion is born at its parent's freeze,
   before any run. Set aside; reopened only by the « second companion » case below.
3. **The companion's own check** (chosen). `C` records the shared run in `gates/C/GITHUB.md` (`run: R`, as
   `scripts/candidate.sh` prints it). `candidate_run.py C` checks `R` with owner `C`: `gates/C.toml` and C's evidence
   are own, P's evidence is evidence (`gates/P.toml` in R's head). At the push, any lot's check that passes proves the
   tip (`push_problems` already returns on the first passing lot), so `C`'s check carries the push. P's own check
   refuses `gates/C.toml`, as today (CG4): P's gate runs before C's freeze is committed, or C is frozen before the run.
   No new mechanism; the exemption stays the owner's.

Scope of option 3: it carries a companion whose freeze adds only its gate file and evidence. A real freeze also carries
its plan (`docs/plans/…`, code since CYC1r; all 20 freezes on `main` since 2026-12-15 do), and the plan is code for
every owner, so a companion frozen after the run with its plan needs a new run, in both modes and under every option
above. Option 3 removes no path a real companion had; it states the rule for the plan-less case and keeps it equal in
both modes.

### D2. PP-12 is rewritten (a stricter verdict, accepted by the integrator)

PP-12 (CYC1b) asserts that a push carrying A's code, A's green run on the tip's code, and B's freeze committed
**after** A's run passes. Gate mode on the same (tree, run head, lot A) refuses B's new `gates/B.toml` (CR-3, G4-2,
CG4-2: another lot's gate file is code). One classifier with one owner per run check cannot give both verdicts, so one
test must change. CG4's rule, restated in PROGRESS for CG6 (« les fichiers de porte restent du code pour tout lot sauf
celui de la porte »), decides: PP-12's case is refused, naming `gates/B.toml` (CG6-1, case `freeze_after_run`). PP-12
keeps its id with B's freeze committed **before** A's run (in the run's head), which passes, and CG6-1 adds the
companion form (B's `GITHUB.md` names A's run: passes on B's check). Cost in practice: none seen, for the reason D1
gives (a real freeze carries its plan, already refused after another block's run). This is a verdict made stricter,
not a test weakened: the old scenario is still asserted, now refused. Recorded under method v2's rule on contract
changes in `docs/autonomous-decisions.md` (« CG6: PP-12's post-run freeze is refused at the push »), part of the freeze
set; the integrator accepted it on 2026-12-22.

### D3. The lot-free call

The owner is a lot or `None`. `None` owns nothing; `gates/.toml` and `gates/.json` are code (`evidence_of` already
rejects the empty name, `NAME` needing one character).

### D4. Which tree `gated` reads: the reference, named by the caller

`gated(L)` is « `gates/L.toml` exists in the reference tree », the tree the compared tree is checked against:
- the run check, both modes: the run's head (CG5, unchanged);
- « does the push need a run »: the push's base (the remote tip, or `merge-base(origin/main, tip)`);
- G-4 at the gate's start: the block's merge-base with `main` (was the working tree).

The last change keeps one rule (no working-tree predicate left, the one CG5's mutant E guards against) and gives the
same verdicts: by CG5's reason 2, a gate file that differs between the reference and the compared tree is itself a
compared path, and it is code unless it is the owner's own, in which case the owner's evidence is own anyway. Only the
listed paths can differ, never the verdict; CG4-3 and G4-* hold. Example (CG6-4): `gates/OLD.toml` committed at the
merge-base and deleted in the working tree, `gates/OLD/REPORT.md` changed: the refusal names `gates/OLD.toml` (the
deletion) alone; the report stays evidence.

### D5. Own is the gate file plus the evidence grammar; the resume digest follows

`own` = `gates/<owner>.toml`, or a path whose `evidence_of` is the owner (`gates/<owner>.json`,
`gates/<owner>/<name>.md`). Nothing the gate runner writes is lost: its other outputs are git-ignored and never
compared (the gate mode compares the tree as `git add -A` records it; a push carries commits). Only force-added files
change class, and they are code by CG4's standard. `freeze_delta` takes the same definition: a force-added
`gates/<lot>/x.py` enters the freeze delta and is rehearsed (no such file exists today, so no recorded delta changes).

`candidate_digest` answers another question (« what did a criterion's result depend on », rule FR1's resume), so it
does not call `classify`: it must keep the lot's gate file and its reports in the digest (both are inputs of a
criterion) and skip only what the runner writes after the criteria start, the manifest `gates/<lot>.json` and the
ledger. Its hand-written « `gates/<lot>/**` minus reports » clause is the owner-whole-tree variant of defect 2; it is
removed (the runner's other outputs are git-ignored, so only force-added files were skipped). CG6-4 pins it (subtest
`what='digest'`), mutant H restores it.

### D6. « Does the push need a run »: one owner per verdict

What D6 decides, exactly: a push needs no candidate run when, for some single owner, every path of the range is not
code under `classify(·, owner, gated at the base)`; the owners tried are the range lots, one at a time, or `None` when
the range has none. Today the test is per path (each path exempt for some lot, not necessarily the same one).

Consequences, each pinned by CG6-3:
- PP-1's lone freeze (`gates/L.toml`, `gates/L/FREEZE.md`, bookkeeping) passes with no run: owner L.
- A lone edit of a merged gate, `gates/ORC2.toml` with nothing else, passes with no run and no `gh` call: the path is
  own for owner ORC2. This is today's verdict too, and it is intended: G-4 asks whether CI tested the code, and a gate
  file's CI readers (`lint:mutants`, `codex_guard_test.py`) rerun on the pushed tree in the pre-push `ci:core`. Editing
  a frozen gate is refused by other guards (`.claude/hooks/gate-freeze.sh`, `gate-intact.sh`, `scripts/gate-guard.py`
  through `pregate --base-guard`), not by G-4.
- What changes: a push whose exempt paths need two owners, a new freeze `gates/A.toml` + `gates/A/FREEZE.md` and that
  edit of `gates/ORC2.toml`, with no code, now needs a run (each owner sees the other's gate file as code) and is
  refused naming `gates/ORC2.toml`; today it passes. One owner per verdict is the run check's shape; pushing each block
  on its own stays the rule (CLAUDE.md, step 8).

`range_lots` stays, as a selector of the lots tried; it exempts nothing.

## Rule (one classifier)

`gate.classify(path, owner, gated) -> "bookkeeping" | "own" | "evidence" | "code"`, in `scripts/gate.py`, the only
classifier; `owner` is a lot name or `None`, `gated` a predicate on lot names or `None`. First matching row:

| Class | Path | Condition | Why it is not an input of the run (its readers) |
|---|---|---|---|
| bookkeeping | `PROGRESS.md`, `docs/exigences.md`, `docs/autonomous-decisions.md`, the ledger `gate.LEDGER` | — | read by no CI test; `inventory` reruns in `pregate` (CYC1r, CYC1b) |
| own | `gates/<owner>.toml`, `gates/<owner>.json`, `gates/<owner>/<name>.md` (one level) | `owner` is not `None` | the gated lot's gate and evidence; gate files are read in CI by `lint:mutants` and `codex_guard_test.py`, both rerun on the pushed tree by the pre-push `ci:core` (`test:py`, `lint:mutants`) |
| evidence | `gates/L.json`, `gates/L/<name>.md`, `L` a `NAME` | `gated(L)` | CG4: `lint:mutants` (existence of `gates/L.json`), gitleaks, syft; deterministic, tree-only, rerun by `pregate` and `ci:core` |
| code | everything else, `gates/L.toml` of any other lot, `gates/guard-overrides.json`, `gates/inventories/*.toml`, nested or non-`.md` paths under `gates/L/` | — | read in CI or not declared |

Sketch (prototyped, « Able to pass »):

```python
def classify(path, owner, gated):
    if path in (LEDGER, *BOOKKEEPING):
        return "bookkeeping"
    lot = evidence_of(path)
    if owner is not None and (path == f"gates/{owner}.toml" or lot == owner):
        return "own"
    if lot is not None and gated is not None and gated(lot):
        return "evidence"
    return "code"
```

Call sites (each names its owner and its reference):

| Site | Paths | Owner | `gated` reads |
|---|---|---|---|
| `candidate_problem` | merge-base → working tree | the gated lot | the merge-base |
| `freeze_delta` | freeze commit (or index) → parent | the frozen lot | `None` (another gate's evidence stays in the delta) |
| run check, gate mode (`candidate_run.py <lot>`) | run head → working tree (`tree_paths`) | the checked lot | the run head |
| run check, `--pre-push` | run head → pushed tip (`changed`) | the checked lot | the run head |
| « needs a run », `--pre-push` (`needs_run`) | base → pushed tip | each range lot in turn, or `None` | the base |

`candidate_run.py` binds `classify = _gate().classify` and calls it from one helper,
`code_paths(root, paths, owner, ref)`; `tree_paths(root, sha)` holds the gate mode's enumeration (the temporary index,
moved out of `tree_problems` unchanged); `needs_run(root, paths, lots, base)` holds D6;
`tree_problems(root, lot, sha, target=None)` and `check(root, lot, target=None)` lose their `lots` parameter. `exempt`
and `exempt_for` are removed. These names and signatures are pinned (criterion `structure`) because the mutants and the
`replay` criterion call them.

**What « the modes agree » means.** For one owner and one run, the gate mode (`check(root, lot)`, working tree) and
the pre-push run check (`check(root, lot, tip)`) name the same paths for the same (tree, run head): path-classification
equivalence, per owner and per run (CG6-5). The push's verdict is an aggregation over lots (`range_lots`, `needs_run`,
the first passing lot) and differs on purpose from any one lot's gate mode: with a companion (D1) the push passes on
C's check while `candidate_run.py P` refuses. That aggregation is pinned by named cases (CG6-1, CG6-3), not by the
property.

## Tests (unittest; each docstring starts with its id; methods `test_cg6_<n>_…`)

- **CG6-1** (`scripts/candidate_push_test.py`): the probe cases at the push, each in a subtest `case='…'` on a fresh
  fixture, each refused naming its paths: `a` (`gates/ORC2.toml` edited), `b` (`gates/ORC2/x.py` force-added), `c`
  (`gates/Q.toml` and force-added `gates/Q/x.py`), `own` (force-added `gates/GE1/x.py`), `freeze_after_run`
  (`gates/B.toml` and `gates/B/FREEZE.md` committed after GE1's run: refused naming `gates/B.toml`); and `companion`
  (the same freeze with `gates/B/GITHUB.md` naming GE1's run: passes on B's check). PP-12 rewritten as in D2.
- **CG6-2** (`scripts/candidate_run_test.py`), the gate mode: a force-added `gates/L/x.py` after the run is refused;
  `gates/L.toml`, `gates/L.json` and `gates/L/R.md` are accepted; the companion: with `gates/L.toml` in the run's head,
  `gates/C.toml`, `gates/C/R.md` and `gates/C/GITHUB.md` naming run 7 after the run: `candidate_run.py C` passes,
  `candidate_run.py L` refuses naming `gates/C.toml`.
- **CG6-3** (`scripts/candidate_push_test.py`), « needs a run » (D3, D6): with no lot in the range, `gates/.toml` alone,
  then `gates/.json` alone (subtests `path='…'`), is refused naming it; a lone edit of the merged `gates/ORC2.toml`
  passes with no `gh` call (`d6='lone merged gate edit'`); the new freeze of A with that edit is refused naming
  `gates/ORC2.toml` (`d6='two owners'`).
- **CG6-4** (`scripts/evidence_classifier_test.py`), the table and the `gate.py` callers: one assertion per row and per
  « code » example above, with `owner` `None` and a lot, `gated` `None`, true and false (`what='row'`);
  `candidate_problem` reads `gated` at the merge-base (`what='candidate_problem'`: a block that changes only
  `gates/OLD/REPORT.md`, `gates/OLD.toml` committed at the merge-base, needs no criterion; `gates/OLD.toml` then deleted
  in the working tree is refused with « changes code (gates/OLD.toml) », the report not listed); `freeze_delta` puts a
  force-added `gates/T/x.py` in the delta and leaves `gates/T/FREEZE.md` and `PROGRESS.md` out
  (`what='freeze_delta'`); the resume digest does not change with `gates/T.json` and changes with a force-added
  `gates/T/x.py` (`what='digest'`).
- **CG6-5** (`scripts/evidence_classifier_test.py`), property, path-classification equivalence of the two modes of
  `check`, seeded (`random.Random(seed)`, seeds `0 … N-1`, `N = INKWELL_CG6_SEEDS` or 40; a failing subtest names its
  seed). Each seed builds, in a fresh repository without `.gitignore` (so every row is seen), a base, a run head `H`
  and a tip `T` (random adds, edits and deletions over a vocabulary covering every row: the bookkeeping files,
  `notes.md`, `scripts/x.py`, `gates/{A,ORC2,Q}.{toml,json}`, `gates/{A,ORC2,Q}/{GITHUB.md,R.md,x.py,sub/R.md}`,
  `gates/x.y.toml`, `gates/x.y/R.md`, `gates/guard-overrides.json`, `gates/inventories.toml`,
  `gates/inventories/S.toml`, `gates/.toml`, `gates/.json`), an owner among `A`, `ORC2`, `Q` whose `GITHUB.md` in `T`
  names run 7 (head `H`, fake `gh`), then a working tree holding exactly T's files in mixed index states: part of
  `H → T` committed on top of `H`, the rest staged, staged then edited, unstaged or untracked, deletions staged or
  not, and unchanged files removed from the index only (CG5's index case). Property: `check(root, owner)` names the
  same paths as `check(root, owner, T)`.
- **CG6-6** (`scripts/evidence_classifier_test.py`), property, the table (same generator, clean trees): the pushed-tip
  comparison `tree_problems(root, owner, H, T)` names exactly an oracle's code paths of `H → T`, the oracle written in
  the test from the table above, independently of `gate.py`, with the gates of `H`; and `candidate_problem` for the
  owner (`main` at the base, `HEAD` at `T`) refuses exactly when the oracle finds code in `base → T` with the gates of
  the base.

Kept as they are, no assertion weakened: PP-1 … PP-11, CR-*, CG4-*, CG5-*, G4-*, FR1-*. PP-12: D2.

## Mutants (criterion `mutants`)

A-E and H wrap a function of a copy of `scripts/gate.py` (appended: `_real_X = X`, then a new `X`); F and G replace a
function of a copy of `scripts/candidate_run.py`, inserted before its main guard (the push tests run it as a process);
the copies sit beside a copy of `scripts/`, so `candidate_run.py` and the tests load them. The named test must fail with
a failure (not an error, not « no tests ran »), its `FAIL:` line matching `want`:
- A « the owner's whole gate tree » (`gates/<owner>/**`, CYC1r): CG6-2.
- B « a gated lot owns its gate files » (the range-lot defect, with `gated` as the selector): CG6-1, `case='a'`.
- C « no owner owns `gates/.toml` and `gates/.json` » (the old `exempt(p, "")`): CG6-3, `path='gates/.toml'`.
- D « evidence without `gated` »: CG6-6 (the oracle).
- E « a gate file absent from the reference is a freeze » (PP-12 as CYC1b wrote it): CG6-1, `case='freeze_after_run'`.
- F « no run needed when each path is exempt for some lot » (the per-path union D6 replaces): CG6-3,
  `d6='two owners'`.
- G « the gate mode reads `gated` in the working tree » (the reference the old `candidate_problem` used; D4 gives
  both modes the run's head): `code_paths`, called from `tree_problems` without a target, classifies against the gate
  files on disk. CG6-5. It is P1's own mutant, measured on the witness against the four test files: CG6-5 fails (14
  of 40 seeds: a tip that adds or deletes a gate file beside that lot's evidence), no other test does; the push mode
  (CG6-1, CG6-3, CG6-6) is untouched, and CG6-2's companion is refused naming `gates/C.toml` either way. The first
  candidate, « the gate mode enumerates with `git diff <head>` plus untracked files », was dropped: CR-4 (CG5's index
  case) and PP-10 kill it too, so it did not show what P1 adds.
- H « the resume digest skips the owner's whole gate tree » (D5): CG6-4, `what='digest'`.

Each runs only its killing test (`-k`); caps measured on the witness (`gates/CG6/FREEZE.md`).

## MQ1: measurement and decision

Per-phase durations of the last ten blocks (2026-12-20 → 22; local times from the push events of the metrics store
`~/.local/state/inkwell/metrics/events.jsonl` written by `scripts/qpush.sh`, GitHub times from
`gh run list --workflow ci.yml`), in minutes:

| Block | A: local CI, candidate push | B: GitHub candidate run | C: gate + merge | D: local CI, push to `main` | E: GitHub CI of `main` |
|---|---|---|---|---|---|
| DEP5r | 17 | 20.4 | 4 | 17 | 20.0 |
| FR1 | 20 | 20.8 | 5 | 17 | 22.4 |
| WC1h | 21 | 28.2 | 5 | 17 | 19.7 |
| RDV1 | 21 | 27.2 | 5 | 20 | 20.7 |
| P2PT3 | 23 | 19.8 | 14 | 22 | 22.2 |
| P2PT2 | 24 | 26.0 | 14 | 21 | 21.0 |
| CG5 | 21 | 27.4 | 2 | 18 | 20.9 |
| ED1u | 31 | 21.8 | 7 | 26 | 22.9 |
| CG4 | 22 | 23.2 | 4 | 17 | 22.7 |
| GG1b | 23 | 19.9 | 33 | 18 | 20.2 |
| **mean** | **22.3** | **23.5** | **9.3** | **19.3** | **21.3** |

Raw evidence kept: the run list (`gh run list --workflow ci.yml --limit 120 --json …`) and the push events, extracted
on 2026-12-22 to the integrator's scratch (`nc-scratch/cg6-runs.json`, `nc-scratch/cg6-mq1-events.txt`); MQ2's plan
copies them into its gate directory.

Findings:
- The chain A → B → C → D is strictly serial and takes 74 min on average per block; the next block's A starts after
  the previous D (every pair above). E overlaps the next block.
- The same tree is tested four times: A (local, the candidate push goes through `qpush.sh`, so through the pre-push
  CI), B (GitHub, on the same head), D (local, on the head plus the lot's evidence), E (GitHub, same as D). A and D are
  41.6 min of local CI per block, 56 % of the chain, on trees B or the candidate check already proved.
- A Zuul-style speculative queue (MQ1 (b)) overlaps B of block n+1 with C and D of block n: at most 9.3 + 19.3 min per
  block, for a scheduler (discard and restart on failure, a window), a second branch per block and GitHub runs that
  may be thrown away. It also needs two candidates verifying at once, which method v2's rule 1 does not allow (« one
  block implementing, one candidate verifying »).
- Skipping D when the tip differs from the run's head only by own, evidence or bookkeeping paths (MQ1 (c)) saves about
  17 min per block. It removes no proof only if every check D runs is either in B (same tree, CI environment) or is a
  check of the exempt paths' readers, rerun locally: CG4's and CG6's soundness rests on `ci:core` rerunning
  `lint:mutants`, `test:py` (`codex_guard_test.py`), gitleaks and syft on the pushed tree. So D becomes « those readers
  only », not « nothing ». It also needs a proof that `ci.yml` runs every `ci:core` task (a job-to-task map), and the
  hook must know that the candidate check passed by a run, not by « no run needed ».
- A for a `candidate/*` push duplicates B on the same head (22 min). Dropping it changes what the pre-push hook
  promises for non-`main` refs; it is listed for MQ2, not decided here.

Decision (accepted by the integrator): MQ1 (c), and the question of A, do not fit a light block: they change the
pre-push hook and `qpush.sh`, need the job-to-task map and their own tests and gate (standard tier). CG6 delivers the
predicate they rest on (« the tip is the run's head outside own, evidence and bookkeeping »). New block **MQ2**
(standard, tooling, after CG6): skip the pre-push `ci:core` on a push to `main` proven by a candidate run, keeping the
exempt paths' readers; decide on A for `candidate/*` pushes with its own measurement. MQ1 (b) is set aside (rule 1).
MQ1 closes with CG6 (measured, decided); CG6 files MQ2 in `PROGRESS.md` when it is done (→ CG6).

## Residuals

- A second companion frozen after the same shared run: both companions' checks see the other's `gates/C.toml`. No
  case so far (D1). Trigger: the first such pair; remedy then: option 2 (sharers) with its own gate. → CG6, which files it as a
  watched item in `PROGRESS.md` when it is done.
- Two lot grammars: `candidate_run.LOT` admits `x.y`, `gate.NAME` does not, so a lot `x.y` owns only `gates/x.y.toml`
  and could never pass its own check. Unreachable (`gate.py` refuses such lots before running), so not changed here. [obsolete: unreachable, `gate.py`
  refuses such lots before any check]
- MQ2 (above). → CG6, which files MQ2 when it is done.

## Guard override

`scripts/gate.py`, `scripts/candidate_run.py`, `scripts/candidate_push_test.py`, `scripts/candidate_run_test.py` and
`scripts/gate_candidate_rule_test.py` are named by the criteria of earlier gates (CYC1r, CYC1b, CG4, CG5, FR1). The
integrator adds their entries to `gates/guard-overrides.json` once the code is final, one per file, each reason
starting « CG6 — one evidence classifier (gate.classify) for every G-4 site »; the decision is this plan. The earlier
gates' `mutants` and `structure` criteria name `exempt`, `exempt_for` and `tree_problems(…, lots)`: they are history,
superseded by CG6's criteria for the same rule (not rerun by this gate).

## Documentation

- `.claude/skills/new-gate/SKILL.md` (rule G-4 paragraph) and `docs/pitfalls.md` (« Candidate runs »): since CG6 one
  classifier, `gates/L.toml` of another lot is code at the push too, the owner's files are its gate file and evidence
  grammar, and a companion frozen after the shared run names the run in its own `GITHUB.md`.
- `PROGRESS.md`: CG6 done, MQ1 closed by CG6, MQ2 added after CG6.
- `docs/autonomous-decisions.md`: D2 (PP-12) in the freeze set; D1, D6 and MQ2 with the code.
- `.env.reference`: `INKWELL_CG6_SEEDS` (read by `scripts/evidence_classifier_test.py`), in the freeze set.
- `mise.toml` `test:py`: `scripts/evidence_classifier_test.py`.

## Able to pass

Every criterion was run verbatim on the base plus the freeze files, and on a witness: a clone of the base in
`~/inkwell-scratch/cg6-witness` (outside the worktree) holding a prototype of the code and the named tests
(`gates/CG6/FREEZE.md` records both runs and the caps measured on the witness). The worktree holds no code: the
implementation starts from the frozen gate, the prototype being one way to pass it.

## Revision 1 (2026-12-22, blind reviews: Codex REVISE, Opus REVISE)

| Finding | Disposition |
|---|---|
| Opus 1: D6 claimed a refusal its rule does not give, and D6 had no test or mutant | D6 rewritten to say exactly what it decides (a lone merged-gate edit passes, as today, and why); CG6-3 pins the three cases; mutant F (the per-path union) killed by CG6-3 `d6='two owners'` |
| Opus 2, Codex 1: P1 narrower than its label, single index state, no mutant of its own | Named path-classification equivalence per owner and per run, with the push's aggregation pinned by CG6-1 and CG6-3 (« What the modes agree on »); asserted at `check()` level with the fake `gh`; mixed index states; the oracle moved to CG6-6; mutant G (the gate mode reads `gated` in the working tree) is killed by CG6-5 and by no other test (measured), the naive enumeration being dropped as a candidate because CR-4 kills it too |
| Opus 5, Codex 2: textual structure checks | `structure` reads the syntax tree: one `classify` definition, no `exempt`/`exempt_for` defined or called, callers and pinned signatures; comments and docstrings are free |
| Opus 3: `candidate_digest` keeps the owner-whole-tree variant | D5: the clause is removed (justified: the digest is another question, so it does not call `classify`); CG6-4 `what='digest'`, mutant H |
| Opus 4: D1 serves plan-less companions only | D1 « Scope of option 3 » |
| Opus 6: CG6-4 ambiguity | the refusal names `gates/OLD.toml` alone (D4 example, CG6-4) |
| Opus 7: `INKWELL_CG6_SEEDS` | declared in `.env.reference` (freeze set) |
| Opus 8: rule 1 misquoted | quoted as written |
| Opus 9: two lot grammars | unreachable, not changed (« Two lot grammars », end of the plan) |
| Opus 10, Codex 3: caps estimated; outer cap counts slot waits | measured on the witness, recorded in `gates/CG6/FREEZE.md`; the slot-wait note there |
| Codex: PP-12 under the contract-change rule | logged in `docs/autonomous-decisions.md`, in the freeze set |

## Sources

- Zuul, « Project Gating »: the dependent pipeline tests queued changes speculatively, each « as if they had been
  tested one at a time », discards and restarts the builds behind a failure, and bounds the work with a window
  (https://zuul-ci.org/docs/zuul/latest/gating.html; also https://docs.openstack.org/infra/zuul/gating.html).
- GitHub, « Managing a merge queue »: `merge_group` builds, build concurrency between 1 and 100, the throughput lever
  of a hosted queue (https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue).
- Graydon Hoare's « not rocket science » rule and bors (test the exact merge before it lands), as summarized by Jane
  Street, « Making never break the build scale » (https://blog.janestreet.com/making-never-break-the-build-scale/),
  and Graphite, « bors, Google TAP and merge queues » (https://graphite.com/blog/bors-google-tap-merge-queue): the
  serial queue is bounded by test time, which is MQ1's measured cost.
- Bazel, hermeticity (declared inputs; CG4's closed-list principle): https://bazel.build/basics/hermeticity.
- git-diff(1) `--name-only -z --no-renames`, git-cat-file(1) `-e`, gitignore(5) (re-including a file under an excluded
  directory is impossible, hence the one-level evidence grammar): https://git-scm.com/docs.
- Python `ast` (the `structure` criterion reads definitions and calls, not text): https://docs.python.org/3/library/ast.html.
- In the repository: plans of CYC1b, CG4, CG5, FR1 and the patchwork audit; method v2 (rule 1); `scripts/gate.py`,
  `scripts/candidate_run.py`, their tests; runs `gh run list --workflow ci.yml` of 2026-12-20 → 22; the metrics
  store's push events.
