# Patchwork audit — inkwell (read-only, 2026-12-21)

Auditor: Orca worker (Opus 5.5, effort high), task `task_0f09f930eacb`. Main tree at `6d8441f4`. No tracked file was
edited; scratch data in `~/nc-scratch/pw-*` (git log extracts, CI run list, failed-run logs, one CI artefact).

Definition used (CLAUDE.md, « règle d'or »): a zone where fixes pile up (blocks born one from another, supersessions
`r/s/t/b/2/3`, « réparation de main ») or where repeated failures with a common cause were fixed one instance at a
time instead of one reformalization.

## 0. Sources and method

| Source | What was extracted |
|---|---|
| `git log --since=2026-11-01` | 966 commits; subjects with a block scope `type(ID)` |
| `git log --since=2026-11-15 --name-only` | 135 `fix(<block>)` commits mapped to the files they touch |
| `gates/*.toml` | 47 gates that declare they supersede another; the reason written in each header |
| `PROGRESS.md` | « né de », « remplace », « réparation de main » entries (lines 55-97 mainly) |
| `docs/plans/` | root-cause sections of the plans of each chain |
| `gh run list --workflow ci.yml --limit 150` | runs 2026-12-08 → 2026-12-21; failing jobs and steps (`gh run view --json jobs`), failing tests from `--log-failed`; artefact `desktop-walk-logs` of run 50870727486 |

Limit: `gh run list` shows the conclusion of the **last attempt**; a run that went green on a rerun (e.g. DW1's
50021514903) is counted green. The CI failure counts below are therefore lower bounds.

## 1. Summary — zones ranked by cost of recurrence and impact on R1

| Rank | Zone | Chain (blocks) | Common cause | Reformalized? | Status |
|---|---|---|---|---|---|
| 1 | **Gate freeze defects** (meta, every block) | 25 of the 47 superseding gates | a gate is frozen without its criteria being run verbatim on the real tree; static rules G-1…G-4 added one incident at a time | partly (G-1…G-4, `FREEZE.md` prose since 2026-12-17) — **not machine-checked** | **active** (WC1gr, 2026-12-21) |
| 2 | **Native window-close walk** | WC1 → WC1 fix → CI5 → TMP2 → WC1f → DW1 (+DW1b) → WC1g → WC1gr → WC1h | the walk's oracle is wall-clock waits on probe events, never derived from `WindowClose.tla`; each block fixed one subtest | WC1g reformalized the *timing* only | **active, still red after WC1gr** (run 50870727486) |
| 3 | **Candidate-run evidence tooling** | CYC1 → CYC1r → CYC1b → CG4 → CG5 → CG6 (+MQ1, GE1, GG1b side blocks) | « code vs evidence » decided by a closed list grown per incident, called from 3 sites with 3 different contexts | CG5 unified 2 of 3 call sites | **active** (CG6 open) |
| 4 | **Wall-clock bounds in tests and gates** (cross-cutting) | TC1, E2E3er, DEP4r/p/s, E2E4a→a2→a3, MR3, MR4, WC1g, TC2 | bounds written without a measurement on the slowest target (CI under load) | TC1 method (counts, not clock) exists, never generalised | **active** (TC2 open 2026-12-21) |
| 5 | **e2e WebKit races (test side)** | E2E3a…j, E2E4a…h, FM1a2/FM1a4, L3F1→L3F1r, MR1, MR2(+MR2b, HA1, E2E5), ED1u, FM1b-4j2b (UX-L2-4) | (a) CI-only environment, (b) tests asserting before establishing the state they read | (a) yes: CI4b + CYC1 — `main` 10/10 green since; (b) no | (a) closed, (b) active |
| 6 | **netsim C5 judge** | C5 sound → BK6 → NC1 (+NC1m, NC1n) → NC2 → NC2b → NC2c | the judge recomputes the level from inputs measured differently from the app's; each block aligned one more input | converging (NC2c logs the app's own check instant and PTO) | in progress (NC2/NC2c unmerged) |
| 7 | `main` repair chain | MR1 → MR2 → MR3 → MR4 (2026-12-17 → 19) | merges without a candidate run in an environment the local machine does not reproduce | **yes, CYC1** (2026-12-20) | **closed** (residuals MR2b, HA1, E2E5, E2E4h, PVC1 open) |

The headline is a meta-finding: the three zones the coordinator already knew about (WC1, CYC1/CG) are instances of
two causes that recur everywhere, **unrehearsed freezes** (zone 1) and **unmeasured time bounds** (zone 4). Fixing the
two named chains one more time without those two blocks would leave the generator in place.

## 2. Lineage graph — every chain of length ≥ 3

### 2.1 Gate supersession chains (from the header of each `gates/*.toml`)

47 gates declare a supersession. Chains of length ≥ 3:

| Chain | Dates | Reason of each step (quoted from the gate header) | Kind |
|---|---|---|---|
| ED1 → ED1r → ED1s → ED1t (→ ED1u) | 12-03 ×3, 12-21 | r: « freeze defect … ED1-T13's title »; s: 3rd code review, 1 blocking + 6 major « with four shared causes »; t: coherence map K1-K11 | freeze defect, then design reformalization (t) |
| EX0c3 → r → s → t | 11-25, 11-28 ×2 | r, s, t: « Freeze defect », « Second freeze defect », « Third freeze defect … found with 11 of 12 criteria green » | **pure freeze defects** |
| FM1a → FM1ar → FM1ar2 | 12-13 | ar: control run of the unmutated copy « red before any mutant »; ar2: blind review found 4 defects | freeze defect, then review |
| FOC1 → FOC1r → FOC1s | 11-29, 11-30 | checker H-10/H-7 measured the wrong area (root cause measured) | checker reformalization (legitimate) |
| UX1-0a → UX1-0ar → UX1-0as | 11-29 | ar: `structure` required « UX1-1 », which `block_ids` can never return; as: pins 58 measured findings | freeze defect, then measurement |
| DEP4 → DEP4r → DEP4p / DEP4s | 12-07 | r: `-race` under go test's default timeout « which no project run does »; p/s: cap « copied from OBS1 without measuring » | **freeze defects** |
| NI2b → NI2br → NI2bw | 12-08, 12-09 | « on the owner's word »: design changes of the restart/epoch rule | design iteration (legitimate) |
| HP1 → HP1b; HP1r → HP1r2; HP1n…HP1n5 | 11-23 | contract changes after mutant runs; `docs/plans/2026-11-23-hp1-reformalize.md` | **already reformalized** (2026-11-23) |
| CI3e→er, CI3g→gr, CI3l→lr, CI4a→ar, CI4b→br | 11-30 → 12-07 | gr: criterion « could not pass on a correct run »; lr: « could not pass »; ar, br: search scope / `-coverpkg` semantics | freeze defects inside the CI3/CI4 family |
| WC1g → WC1gr | 12-21 | `contended` never created its evidence dir; « the freeze measured the walk by hand instead of running the command as written » | **freeze defect** |
| CYC1 → CYC1r | 12-20 | `/code-review` found the exempt list unsound | design defect |

Classification of all 47 superseding gates (from the headers; OP1r2 states it in prose): **25 are « the frozen gate could
never pass on a correct tree »** (24 events: DEP4p and DEP4s replaced DEP4r together) — CI3er, CI3gr, CI3lr, CI4ar, CI4br, DEP3r, DEP4r, DEP4p/s, E2E3er, E2E4f2b, ED1r, EX0c3r, EX0c3s, EX0c3t,
FM1ar, FM1b-2c2, FM1b-4f3b2, FM1b-6b2, I18N1ar, I18N1br, PQ1d2c4br, PQ1f1b, UX1-0ar, WC1gr. The other 22 are design
or contract changes found by review or measurement (ED1s/t, FM1ar2, FM1b-2d2/2d3, FOC1r/s, HP1b/n5/r2, IV1r, NI2br/bw,
OP1r2, PC1b2, SB1b, UX1-0as, CYC1r, SP1/SP1b, W58a, FM1b-2e), which is the method working as intended.

### 2.2 PROGRESS « né de » / « réparation de main » chains

| Chain | Evidence (PROGRESS.md line, commits) |
|---|---|
| WC1 → … → WC1h (9 links) | see § 4.2 |
| CYC1 → CYC1r → CYC1b → CG4 → CG5 → CG6 (+MQ1) | PROGRESS l. 59 (CYC1, CYC1b, CG4, GE1, GG1b, CG5, CG6, MQ1 entries); commits `0814fd66` … `6d8441f4`, 19 commits on 2026-12-20/21 |
| MR1 → MR2 → MR3 → MR4, residuals MR2b, HA1, E2E5, E2E4h, PVC1 | PROGRESS l. 59: MR3 « réparation du push de MR2 », MR4 « la CI de `main` après MR2 et MR3 »; HA1, E2E5 « né du `/simplify` de MR2 »; E2E4h « né de MR1 »; PVC1 « né du diagnostic de MR4 » |
| E2E4 → E2E4a → E2E4a2 → E2E4a3 | PROGRESS l. 59: a « a échoué à sa mesure … run 48975597054 », a2 « a échoué à son tour sur l'écart entre shards … run 48993016495 », a3 done |
| E2E4d → E2E4f → E2E4f2 (« réparation de `main` ») → E2E4f2b; E2E4d → E2E4e; E2E4f → E2E4g | PROGRESS l. 59, all 2026-12-16 |
| FM1b-5 → E2E4d → E2E4f → E2E4g | « né de FM1b-5 », « né du parcours d'E2E4d », « né d'E2E4f » |
| ES1 → ES2, ES3 | « né d'ES1 », « né du `/simplify` d'ES1 » (upstream Automerge bug, legitimate) |
| NI5 → NI6; P2PT1 → P2PT2 | residuals with unproven causes (PROGRESS l. 83, l. 59) |
| C5 sound → BK6 → NC1 → NC2 → NC2b → NC2c | plans `2026-11-09-c5-sound.md`, `2026-11-16-bk6-netsim-c5.md`; commits `2a72843c` (BK6), `e650e051` (NC1), `efcb436d` (NC2), `3ebccc72` (NC2c, « supersede NC2b ») |
| CI1 → CI1b → CI2 → CI3 (a…n, 14 ids) → CI4a/ar/b/br → CI5 → CYC1 | 42 commits 2026-11-09 → 12-12 with a `CI[0-9]` scope; CI3's own entry: « five defects were seen only after the push » |
| TMP1 → TMP2; CA1a → CA1b → CA1c | heavy.sh / cache tooling |

### 2.3 Block families by commit count (git log since 2026-11-01)

| Family | Commits | Span | Ids |
|---|---|---|---|
| CI | 42 | 11-09 → 12-12 | CI1 CI1b CI2 CI3 CI3a-h CI3l CI3lr CI3n CI4a/ar/b/br CI5 |
| E2E4 | 40 | 12-12 → 12-17 | a a2 a3 b d e f f2 f2b g |
| WC1 + DW1 | 22 | 11-21 → 12-21 | WC1 WC1f WC1g WC1gr DW1 |
| E2E3 | 19 | 11-22 → 12-03 | a b c d e er g i j |
| FM1a | 19 | 12-12 → 12-14 | FM1a ar ar2 a2 a2r a3 a4 a4r |
| CYC1 + CG | 19 | 12-20 → 12-21 | CYC1 CYC1r CYC1b CG4 CG5 |
| NI2 | 15 | 12-08 → 12-09 | a b bn br bw |
| MR | 14 | 12-17 → 12-19 | MR1-MR4 |

## 3. Hot spots — files touched by ≥ 4 distinct fix blocks since 2026-11-15

From the 135 `fix(<block>)` commits (bookkeeping files PROGRESS.md, `docs/autonomous-decisions.md`,
`docs/objectif-en-cours.md`, `docs/exigences.md`, `CLAUDE.md` left out: they are touched by every block by rule).

| Fix blocks | File | Blocks |
|---|---|---|
| 51 | `gates/guard-overrides.json` | almost every block (872 hash-keyed overrides; 174 commits since 11-15) |
| 15 | `mise.toml` | CI3 CI3a CI3c CI3d CI3e CI3g CI3h DEP1 FM1b-4a FM1b-6b GE1 MT1 ORC2 PF1 TMP1 |
| 10 | `scripts/netsim/mutants.toml` | BLOB1 E2E3b FM1a2 FM1a4 FOC1 MT1 OP1r PAL1 RT1 SB2b-1g |
| 10 | `docs/ux/elements/static.json` | E2E4d E2E4f2 E2E4g ED1 FM1b-4j2b FM1b-6a FM1b-6b MR2 N29f WK1b |
| 9 | `frontend/src/workspace/workspace.svelte.ts` | DW1 E2E1 E2E3b FM1a2 FM1b-3 FM1b-6a FM1b-6b RT1 WC1 (28 commits overall) |
| 7 | `.env.reference` | CI3 CI3c CI3g CI3h EX0 ORC2 TMP1 |
| 7 | `frontend/src/workspace/files.svelte.ts` | FM1a2 FM1a3 FM1b-3 FM1b-4f3 FM1b-6a FM1b-6b OP1r |
| 6 | `cmd/inkwell/wc1_native_test.go` | CI5 DW1 TMP2 WC1 WC1f WC1g (11 commits) |
| 6 | `scripts/heavy.sh` | CI3 CI3c CI3d DW1 GE1 TMP1 |
| 6 | `frontend/src/App.svelte` | E2E2 EX0 FM1b-4j2b N29f WC1 WK1b |
| 6 | `internal/transport/p2p/node.go` | E2E3e MF3 NC1 NI5 P2PT1 QB1 (17 commits overall) |
| 5 | `frontend/e2e/history.spec.ts` | E2E3 E2E3j ED1 MF1 MR2 |
| 5 | `frontend/src/workspace/observe.ts` | CL1 E2E1 E2E2 E2E4e FM1b-3 |
| 4 | `frontend/src/workspace/nativeCloseProbe.ts` | DW1 TMP2 WC1f WC1g |
| 4 | `scripts/wc1-webkit.sh` | CI3 DW1 TMP2 WC1g |
| 4 | `scripts/gate.py` | CG4 CI3a CI3c CYC1 (13 commits overall, rules G-1…G-4 each added by one block) |
| 4 | `scripts/worktree.sh`, `docs/pitfalls.md`, `docs/protocol/spec.md`, `frontend/src/editor/setup.ts`, `frontend/src/editor/amSync.ts`, `frontend/src/ui/history/history.svelte.ts`, `frontend/src/history/log.test.ts`, `frontend/e2e/ex0.spec.ts`, `frontend/pnpm-lock.yaml`, `.github/workflows/ci.yml`, `scripts/tla-check.sh`, `protocol/testdata/limits.json` | 4 each |

Per Go package (fix blocks since 11-15): `internal/transport/p2p` 13, `internal/app` 11, `cmd/inkwell` 9 — then a
sharp drop (`internal/project` 4, `internal/sidecar` 4, `protocol/*` ≤ 4 each, several at 0; § 6).

Reading: the frontend workspace files (`workspace.svelte.ts`, `files.svelte.ts`, `observe.ts`) are touched by many
blocks of **planned** feature slices (FM1a/FM1b) as well as fixes; they are a size/ownership smell (283 kB chunk
`workspace.svelte-*.js` in the CI build log) more than a patchwork chain, and COH1a/COH1c already own that.

## 4. Zones in detail

### 4.1 Zone 1 — gate freeze defects (meta-patchwork)

**Evidence.** 25 superseding gates whose header says the frozen gate could not pass on a correct tree (§ 2.1), from
2026-11-25 (EX0c3r) to 2026-12-21 (WC1gr), in 15 different block families. The fixes went one incident at a time:

- static rules in `scripts/gate.py`, each named after the incident that produced it: G-1 (PC1a, 11-15, deadline),
  G-2 (CI3a, 11-24, protocol tests), G-3 (CA1b, 12-11, suite packages), G-4 (CYC1, 12-20, candidate run);
- bullets appended to `.claude/skills/new-gate/SKILL.md` naming their incident (« FM1b-4j4 (2026-12-20) lost one review
  round to each », CA1a, CA1b, CYC1, CG4, CG5);
- five integrator memories about freezing (« freeze runs commands verbatim » after WC1g, « measure gate caps » after
  DEP4, « freeze checks gate rules » after FM1b-2c, « freeze without manifest », « freeze keeps main green »);
- `gates/<lot>/FREEZE.md` since 2026-12-17 (33 files): a **prose** record of verbatim runs. No tool reads it
  (`grep FREEZE.md scripts .githooks .claude/hooks` finds only two test fixtures). WC1g's `FREEZE.md` claims
  « contended: … both measured runs … failed » and « Passable: the contended walk's cost was measured », yet WC1gr
  records that the criterion « could never pass » because the command was not run as written.

**Common cause (proven by the headers):** the freeze has no executable check that each criterion, run verbatim in the
gate's own runner, (a) runs at all, (b) is red on the base for the declared reason, (c) fits its cap on the slowest
target, and (d) writes where it says. Every defect above violates one of (a)-(d).

**Cost.** 25 extra gates, each with its review round; at least 7 needed an owner decision (« on the owner's word »:
CI3lr, DEP4r, DEP4p/s, PQ1d2c4br, FM1b-2c2, FM1b-6b2, E2E4f2b).

**Replacement block — « FR1, freeze rehearsal » (standard, tooling).**
- Scope: `scripts/gate.py --rehearse <lot>` runs every criterion of `gates/<lot>.toml` exactly as the gate would
  (same runner, same env, same `heavy.sh` caps) on the base tree, writes `gates/<lot>/FREEZE.json` (toml hash, per
  criterion: exit, duration vs cap, declared outputs present, first failure line), and `gate-freeze.sh` refuses the
  freeze commit unless `FREEZE.json` matches the toml hash. Optional field per criterion `red_because = "<regex>"`.
  `FREEZE.md` becomes generated.
- Rule to state (one place, `docs/plans/2026-11-08-spec-executable.md`): « a gate is frozen only after a machine
  rehearsal of every criterion verbatim; a cap is ≥ 1.5 × the rehearsed duration under the CI quota ». G-1…G-4 stay,
  as static pre-checks of the rehearsal.
- What to prove: replay the 25 historical defective gates (frozen tomls are in git) through `--rehearse` on their
  base commits; the gate of FR1 requires that it flags each of them (the history is the mutant set), and passes on 5
  recent good gates (e.g. CG5, GE1, ED1u, MR4, ORC2).

### 4.2 Zone 2 — native window-close walk (known; still red)

**Chain (commits):** WC1 `64d1ec0d` (11-21) → `8bb57785` « native recovery cases wait for the product's own deadline
event » (11-23) → CI5 `902309b0`, `584d2d6a` (12-12, walk on GitHub, language pin) → TMP2 `138ead99` (12-12, under
heavy.sh) → WC1f `d865988c` (12-13, judge a forced close by the stored text) → DW1 `60d9261e` (12-17, hold the full
disk until the banner; residual DW1b open, cause « non prouvée ») → WC1g `a2aa2c9e`, `2a4b834d` (12-20, one deadline
per subtest, goodbye per document) → WC1gr `382f2fc7`, `c53d3cd4` (12-21, freeze defect) → branch `WC1h` at `main`'s
head, no commit, **no PROGRESS entry** (`grep WC1h PROGRESS.md` empty — an `inventory` gap to check).

**CI evidence:** 5 of the 24 failing runs are `desktop-walk`, each a different subtest:

| Run | Date | Branch | Subtest |
|---|---|---|---|
| 48927400879, 48935374284 | 12-12 | candidate/ci5 | `TestWC1NativeClose/SAV-03b` |
| 50599175407 | 12-20 | candidate/fm1b4j2b | `TestWC1NativeRecovery/FullDiskRetry` |
| 50649762940 | 12-20 | candidate/cyc1b | `TestWC1NativeRecovery/CrashedRendererForce` |
| 50870727486 | 12-21 18:34 | candidate/dep5 | `TestWC1NativeRecovery/StoppedRendererRetry` |

The last run's head `ef047cf1` **contains WC1g and WC1gr** (`git merge-base --is-ancestor` true for `a2aa2c9e`,
`2a4b834d`, `c53d3cd4`), and DEP5 touches no Go or frontend code of the walk. Its artefact (`desktop-walk-logs`,
`native.jsonl`) shows a failure WC1g's diagnosis (« a slow but correct app ») does not cover: `native process 18154
did not exit, 240.011s after the subtest started`; the last probe events are `gtk-close-request`,
`wails-close-vetoed`, `native-state 3`, `close-failed`, `native-state 13`, `native-state 12`, `native-state 1`, a second
`gtk-close-request` … `close-failed`, `native-state 13`, `close-failed`, then nothing for the rest of the 240 s. That
is a stall after the retry, not slowness. Cause **unproven** (product retry path after a stopped renderer, or the
walk's resume of the renderer); it must not be filed as one more timing flake.

**Common cause of the chain:** the walk judges a state machine (`WindowClose.tla`, 222 lines, 19 mentions of
retry/stopped/renderer/force) through wall-clock waits on probe events, and each block patched the subtest that went
red. `git log -- docs/protocol/tla/WindowClose.tla`: one commit, `02475f6f` (11-21) — **the model was never revisited
across eight later blocks.** WC1g reformalized time (one 240 s budget per subtest, plan
`2026-12-20-wc1g-walk-liveness-budget.md`, « Root cause: … unmeasured per-step wall-clock bounds »), not the oracle.

**Replacement block — « WC2, the walk is a conformance check of WindowClose » (standard).**
- Scope: the probe emits the close state machine's states and transitions by the model's names; the walk checks each
  trace against `WindowClose.tla`'s next-state relation (trace validation), and liveness
  as « reaches a terminal state of the model within the one budget ». Faults (stop, crash, hang, full disk) are
  injected at a named model state, not after a delay.
- First, prove the cause of 50870727486 (StoppedRendererRetry stall) from its artefact; if it is a product defect,
  the model must catch it (a mutant of the model that allows it), then the fix.
- What to prove: the four historical signatures replayed as traces are classified (conformant-but-slow vs
  non-conformant); 20 walks under CPUQuota 25 % in the CI image, all green; a model mutant per fault mode killed by
  trace validation. Folds DW1b and WC1h in.

### 4.3 Zone 3 — candidate-run evidence tooling (known)

**Chain:** CYC1 (`0814fd66`, 12-20) → CYC1r (`9b7bd556`, supersedes CYC1: exempt list unsound after `/code-review`)
→ CYC1b (`a5356a92`, pre-push) → CG4 (`594911aa`, 12-21, exempt other gates' evidence) → CG5 (`4a0cb65c`, pre-push
mode same filter) → CG6 (open: pre-push still over-exempts `gates/L.toml` and `gates/L/**` of a range lot) and MQ1
(open: throughput). Side blocks born the same two days: GE1 (git env leak), GG1b (`SCRIPT_REF` regex). 6 blocks and
19 commits on `scripts/candidate_run.py`/`scripts/gate.py` in 2 days.

**Common cause (read in the code, 2026-12-21):** one predicate, `exempt(path, lot, has_gate)` in `scripts/gate.py:466`,
called from three sites with three different notions of « which gates exist »:
- `scripts/gate.py:490` — the gated working tree (`(root / "gates" / f"{l}.toml").is_file()`);
- `scripts/candidate_run.py:133` — the run's head (`at_head`, CG5);
- `scripts/candidate_run.py:223` — `exempt_for(p, lots)` with **no** `has_gate`, which is exactly CG6's defect.
The closed list itself grew by incident (CYC1 → CYC1r: every `*.md`, then a closed list; CG4: other gates'
evidence; CG5: pre-push mode).

**Reformalized?** Partly: CG5 made two of three call sites share one filter; the third remains.

**Replacement block — CG6 widened into « one evidence classifier » (light).**
- Scope: one pure function `classify(path, lot, gates_at(ref)) → own-evidence | other-evidence | bookkeeping | code`,
  the only caller of the list, used by the three sites; the reference tree is an explicit argument, never implied.
- Rule: « the gate mode and the pre-push mode give the same verdict for the same (tree, run head) pair »; the list is
  a table in the plan, one row per path class, with its reader (who reads that path in CI) as justification.
- What to prove: a property test over generated (mode, lots, path) asserting mode equivalence; CG6's three probe cases
  (a) `gates/ORC2.toml`, (b) `gates/ORC2/x.py`, (c) `gates/Q.toml` + `gates/Q/x.py` as named red cases. MQ1 stays
  separate (throughput, not patchwork).

### 4.4 Zone 4 — wall-clock bounds (cross-cutting cause)

| Block | Date | Bound | Proven cause |
|---|---|---|---|
| TC1 | 11-16 | fold cost by clock | « by counts, not the clock » (plan `2026-11-16-tc1-fold-cost-by-counts.md`) |
| E2E3er | 12-01 | go-p2p package cap 480 s | « without a measurement »; measured 562 s |
| DEP4r / DEP4p / DEP4s | 12-07 | bench cap 1200 s | « copied from OBS1 without measuring »; run takes ≈ 25 min |
| E2E4a → a2 → a3 | 12-12 | shard caps | two shards don't fit 20 min on a slow runner; then 1.27× slower machine |
| MR3 | 12-19 | Vitest default 5 s | 25 of 34 ES1 tests fail at 10 % CPU |
| MR4 | 12-19 | PRV-11 real time | fixed with `testing/synctest` |
| WC1g | 12-20 | ≈ 25 per-step literals | « unmeasured per-step wall-clock bounds » |
| TC2 | 12-21 (open) | `WriteProjection` ≤ 25 ms | 26.7 ms under push CI; « même cause que TC1 » |

45 Go test files call `time.Since` or `time.Now().Sub` (top: `internal/transport/p2p/upgrade_sim_test.go` 22, `internal/instance/
instance_test.go` 9). TC2 itself proposes the census; it is filed as a light test block, which repeats the TC1 pattern.

**Replacement block — « TB1, time bounds policy » (standard, test).** Rule: a test asserts a wall-clock bound only as
a liveness bound taken from a measured p99 on the CI image under the CI quota, times a stated margin, declared in one
table (like `protocol/testdata/limits.json`); a cost claim is asserted by counts (TC1) or `testing/synctest`
(MR4); a gate cap follows FR1's rehearsal. Prove: census of every clock assertion (Go `time.Since`/`time.After` in
tests, Vitest/Playwright explicit timeouts, gate caps), each classified; a lint in `pregate` that refuses a new
undeclared bound; TC2 absorbed.

### 4.5 Zone 5 — e2e WebKit races

**CI evidence:** 14 of the 24 failing runs have an e2e (Playwright/WebKit) job red. Named causes in the plans are
diverse and partly real product defects: FM1a2 (node published before its document), E2E4d (N29: reconcile aborts
completion, vendored `amPatches.ts`), WK1b (WebKit bug 242740, fixed in WebKitGTK 2.54), E2E4f2 (three regressions of
E2E4f), MR2 (merge status). Others are test-side, with one cause: **the test reads a state it has not established** —
MR1 (« measures in the first frame after `setViewportSize` »), ED1u (« Root cause: the test does not establish the
state whose bytes it asserts »), L3F1 (stale `data-errors`), MR2/E2E5 (state left by a previous test on shared
instances).

**Reformalized?** The environment half, yes: CI4b put the jobs on a pinned image and CYC1 made a green candidate run a
gate rule. Measured effect: `main` runs created after 2026-12-20 14:00 UTC (CYC1r's green manifest is 15:26 UTC): **10 of 10 green**; the 80
`main` runs before it in the window had 10 failures and 15 cancellations. The test half, no: E2E4h (31 direct `setViewportSize` calls in 15 specs),
E2E5 (one document per test) and HA1 are open, each scoped to one helper.

**Replacement block — merge E2E4h + E2E5 into « e2e state discipline » (standard).** Rule: a spec waits on an
app-published readiness signal before reading, never on a frame or a fixed delay, and owns its document. A
repository check (script in `fe:check`) refuses raw `setViewportSize`, `waitForTimeout` and shared-document use
outside the helpers. Prove: the check red on `main` (31 calls), green after; touched specs 20× under the CI WebKit.

### 4.6 Zone 6 — netsim C5 judge

C5 sound (plan 11-09) → BK6 (`2a72843c`, 11-16, loss truth counts every packet) → NC1 (`e650e051`, 12-06, replay
the level on every figure, companions NC1m/NC1n) → NC2 (`efcb436d`, end-to-end loss from quic-go's qlog) → NC2b →
NC2c (`3ebccc72`, « judges each figure by the check instant and PTO it was … », supersedes NC2b). Six blocks on
`scripts/netsim/c5model.py`; CI red on C5 in run 50689858781 (12-20). Common cause: the judge recomputes what the
app should show from inputs measured differently from the app's (sampling instant, loss source, PTO); each block
aligned one input. NC2c moves to the right form (judge by the app's own logged inputs). Recommendation, not a new
block: NC2c's gate should state C5 as two checks — exact replay of spec §8.5.5 over the app's logged inputs, and a
separately stated statistical tolerance of those inputs against the qdisc truth — so the next mismatch lands in one
of two named places.

### 4.7 Zone 7 — `main` repair chain (closed)

MR1 (12-17, run 50008036093) → MR2 (12-19, run 50104514768) → MR3 (« réparation du push de MR2 ») → MR4 (run
50522354876, « aucun fichier Go n'a changé »): four repairs in three days. CYC1's plan names the cause with numbers
(« 7 of the last 40 GitHub runs were red on `main` … four of the six show only in the CI environment ») and CYC1
removed it; the 10/10 green `main` runs since are the proof. Open residuals with unproven causes: MR2b, DW1b, NI6,
P2PT2, LPV2 — each waits for a recurrence (« quand la CI montre de nouveau l'échec »). That « wait for it to recur »
pattern is acceptable only with the trace capture in place; it is for WC2 (zone 2) in DW1b's case.

## 5. Other watch items (not chains yet)

- `gates/guard-overrides.json`: 872 hash-keyed entries, 174 commits since 11-15, touched by 51 fix blocks; every edit
  of a guarded file needs a new justified entry (`docs/pitfalls.md` « Gates »), and a review fix needs a rekey
  (`2a079e2f` « rekey the two wc1_native_test.go overrides after the review fix »). An append-only ledger by design,
  but its friction scales with blocks; worth measuring in MQ1 (a) (per-phase durations).
- Session liveness rules: spec rules H-15 … H-21 and P-15 … P-18 were added one per incident (HP1 family 11-22/23,
  NI2 family 12-08/09, NI5 H-21 12-14, NI6/P2PT2 open). Each comes with a TLA+ model and mutants (e.g. NI5's
  `SessionMove`, 8 mutants) and HP1 was reformalized (`2026-11-23-hp1-reformalize.md`), so this is spec growth under
  proof, not patchwork; watch NI6 and P2PT2, both « non prouvé ».

## 6. Not patchwork — solid areas, with evidence

- **Protocol core.** `protocol/trust`, `sig`, `linkproof`, `blob`, `repo`, `syncack`, `admit`, `directup`,
  `attestwant`: 0-2 fix blocks each since 11-15 (`protocol/cmd` 4 and `protocol/vectors` 4 out of 39 and 33
  commits, mostly new vectors). Every change goes through vectors, TLA+/Alloy with mutants and gremlins ≥ 95 %.
- **Hot-path and identity packages.** `internal/transport/mux` and `frame` 0 fixes, `internal/blob` 1,
  `internal/identity` 0, `internal/trust` 0, `internal/i18n` 0, `internal/filelock` 0.
- **The merge rule.** `main` is 10/10 green since CYC1 (§ 4.5); the four candidate reds after it (cyc1b, wc1g,
  ge1main, dep5) were all caught before `main`. Two of the four are the WC1 walk (zone 2).
- **Planned decompositions.** PQ1 (`2026-12-05-pq1-post-quantum.md`, `2026-12-07-pq1d2c-switch.md`) and FM1b
  (`2026-12-14-fm1b-blobs-on-join.md`) are numbered slices from a plan, not repair chains; FM1b's 5 supersessions
  split 2 legitimate (2d2/2d3, a real BN-5 gap) and 3 freeze defects (2c2, 4f3b2, 6b2, counted in zone 1).
- **Already reformalized chains.** HP1 (11-23), ED1t (coherence map, 12-03), FOC1s (checker measured), CI → CYC1.

## 7. Recommended order (cost of recurrence, impact on R1)

1. **FR1 freeze rehearsal** — generator of 25 superseding gates in four weeks (11-25 → 12-21), hits every block on the way to R1.
2. **WC2 walk as model conformance** (first: prove 50870727486's stall) — 2 of the last 4 candidate reds, each a
   GitHub rerun (≈ 21 min) under G-4; may hide a real close/retry defect, which R1's « never lose what was typed »
   depends on.
3. **CG6 as one evidence classifier** — small, closes the tooling chain; blocks pushes when wrong.
4. **TB1 time bounds policy** (absorbs TC2) — cross-cutting cause of MR3, MR4, E2E3er, DEP4*, E2E4a*, WC1g.
5. **e2e state discipline** (E2E4h + E2E5 + HA1's test half).
6. NC2c with the two-check C5 statement (in progress, no new block).
