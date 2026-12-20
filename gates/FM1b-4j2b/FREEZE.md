# FM1b-4j2b — freeze

Gate `gates/FM1b-4j2b.toml`, written on main 81e0d057 in worktree `inkwell-FM1b-4j`, branch `FM1b-4j2b`; plan
`docs/plans/2026-12-20-fm1b4j2b-one-root-presence.md`. Tier standard. It is frozen only after the review of this gate
(« ## Specification » of `REVIEW.md`, blind Opus with a checklist, plus Gemini if its quota allows). Round 1 rejected
the first draft and round 2 left one major finding; both are resolved below, and round 3 is due.

## Criteria and caps (rule G-1: 1 400 s ≤ 1 500 s, max_minutes 25)

| Criterion | What it proves | Cap |
|-----------|----------------|-----|
| structure | `sharedPresence.ts` exports `leasePresence` and `rootPresence` and holds the only `new Presence` in `frontend/src`; App.svelte calls `rootPresence`, imports no `Presence`; `editor/presence.ts` and `ui/sheet/presence.ts` call `leasePresence`; none of the three stops or starts a presence (`…presence….stop(` / `.start(`); the named test file uses `vi.useFakeTimers`, `SimNet`, `rootPresence`, `presenceSync`, `sheetPresence`, `pauseClosePresence` and builds no Presence of its own; the 13 ids of `fm1b4j2b.mutants.toml`; `code_mutants.py --check`; `e2e/ux/l2.spec.ts` and `e2e/fm1b4j2-place.spec.ts` unchanged since the merge-base | 60 |
| vitest | `vitest related` on the 7 changed sources, all passed, ≥ 700 tests; FM1b4j2b-P1..P7 passed | 240 + 20 |
| types | Biome, svelte-check | 120 |
| code-mutants | 13 mutants each killed by its named test (P1 `mplace mname mapp`; P3 `mrelease mdouble`; P4 `mlast mreuse mpaused`; P5 `mtwice`; P6 `mcursor mnofile`; P7 `msheet mchannel`), control run green first; FM1b-4j2's harness apart from paths; one-line descriptions frozen in the criterion's comment | 320 |
| e2e-place | UX-L2-4, FM1b4j-A4c on Chromium, first attempt, none skipped or flaky | 120 + 300 + 20 |
| github | ci.yml `workflow_dispatch` with `run_attempt` 1 on `candidate/fm1b4j2b*` (`scripts/candidate.sh fm1b4j2b-1 <commit>`), head = this tree's `frontend` and `mise.toml`, carries 81e0d057; run success; jobs ci, ci-frontend, ci-e2e-1..4 (WebKit) success in `/attempts/1/jobs`; in the four `e2e-report-<shard>-1` JSON artifacts, UX-L2-4 and FM1b4j-A4c each exactly one WebKit test with one result, `passed`, retry 0 | 120 |
| inventory | `mise run inventory` | 60 |
| simplify-report | SIMPLIFY.md (Applied, Set aside, Verified, names `leasePresence`, `Reviewer:`); REVIEW.md Specification and Code, each `Verdict: ACCEPT` and `Reviewer:`; Code has one line « `<id>: confirmed` » per mutant (its anchor and replacement do what its frozen description says) | 20 |

## Choices the gate fixes (the plan left them open)

- **Names.** Module `frontend/src/editor/sharedPresence.ts` (`leasePresence`, `rootPresence`), test file
  `sharedPresence.fm1b4j2b.test.ts`, catalogue `frontend/src/editor/fm1b4j2b.mutants.toml`. The catalogue is
  committed **with the code**, as FM1b-4j2's was (430d34d7). Its anchors are the new code's, and `lint:mutants`
  (in `pregate`) refuses an anchor it cannot find, so it cannot come with the freeze.
- **The test harness.** It uses `Kit.peer` over `SimNet` (`src/net/testkit.ts`): two real Repos and the real
  `WailsNetworkAdapter`, so presence goes through the admission adapter. Fixtures must be valid G node ids (32 hex):
  an invented `file` is refused by PF-1, and the probe first failed vacuously on exactly that. The sheet is driven
  with a stub `SheetController`, since only its cursor drawing reads it, under happy-dom because the sheet uses
  `window`.
- **WebKit.** Fedora runs no Playwright WebKit natively (`mise run e2e:webkit` needs the CI image under podman). The
  WebKit proof is the `github` criterion, launched only once its run is done.
- **First try on CI.** `frontend/playwright.config.ts:69` retries once in CI, so job success is not enough. ci.yml
  uploads each shard's JSON report as `e2e-report-<shard>-<attempt>`, and the criterion reads attempt 1's.

## Measured on main 81e0d057 (this machine; another session's `fe-check` and netsim were running)

| Criterion | Measured | Cap |
|-----------|----------|-----|
| structure | 0.2 s | 60 s |
| vitest (`related` on the 7 sources: 78 files, 723 tests, all passed) | 12-29 s | 260 s |
| types | 27 s | 120 s |
| code-mutants | cannot be measured (no catalogue on main). Estimate: 19 tree-copy runs (13 mutants, 6 controls) of one test file at ≈ 1 s of vitest each, plus the copy and the slot. FM1b-4j2's 15 mutants with this harness took 23 s | 320 s |
| e2e-place (build 6 s + 2 tests) | 26 s | 440 s |
| github (API calls + download of the 4 reports, dry run on run 50590563965) | 6 s | 120 s |
| inventory | 4.6 s | 60 s |
| simplify-report | < 1 s | 20 s |

G-1, G-2, G-3 (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`): None ×3 (caps 1 400 s).

## Replay on the base (red for the right reason)

- **The defect, executable.** A throwaway probe (kept outside the tree, `.task/fm1b4j2b/probe.test.ts.txt`) uses
  P1/P2/P7's harness on main's code, with the late `stop()` in both orders:
  - root: an App-like `new Presence`, then `presenceSync`;
  - csv: the real `sheetPresence`, then `presenceSync`.

  In all four cases, Bob has **no** `file` for Alice at all 140 samples (100 ms apart) of the 14 s after the hand-over.
  Control: one instance that changes its `file` keeps Bob's view at every sample, and its single `stop()` erases it.
  The harness is therefore not vacuous, and the defect is the second instance's goodbye, on the root and on a csv.
- `structure` (18 problems): no `sharedPresence.ts`. App.svelte, `editor/presence.ts` and `ui/sheet/presence.ts`
  construct, stop and start their own Presence and take no lease, and App.svelte imports `Presence`. There is no
  named test file and no catalogue. `code_mutants.py --check` and the e2e-unchanged check pass.
- `vitest`: exit 0, 723 tests pass, none of FM1b4j2b-P1..P7 exists.
- `code-mutants`: no catalogue (ids []).
- `e2e-place`: **green on Chromium** on main (UX-L2-4 10.1 s, FM1b4j-A4c 4.6 s). The race needs WebKit's timing to
  pass the test's 15 s wait, so this criterion guards against regressions and is not the red proof.
- `github`, dry run against run 50590563965: not a dispatch, branch `main`, conclusion failure, job ci-e2e-3 (attempt 1)
  failure, and from the artifacts « UX-L2-4: webkit [failed retry 0, failed retry 1] ». The same reports show
  FM1b4j-A4c as one WebKit result `passed` retry 0, accepted as the criterion requires. So the pattern finds both tests
  in the real reports.
- `simplify-report`: no SIMPLIFY.md, no REVIEW.md, no mutant confirmed.

## Blind review round 1, resolved

| # | Finding (severity) | Resolution |
|---|--------------------|------------|
| 1 | The App's own code went untested; P1/P2/P6 drove an App-like lease built in the test (major) | The App's logic moves to `rootPresence(handle, me, onPeople)` in `sharedPresence.ts`, and App.svelte only calls it. P1/P2/P6 drive the real `rootPresence`. structure requires the call, forbids a `Presence` import and any `…presence….stop(`/`.start(` in App.svelte, and forbids a Presence built in the test file. Mutant `mapp` (rootPresence's cleanup stops instead of releasing) is killed by P1 |
| 2 | github accepted a retried or re-run pass (major) | `run_attempt == 1`, jobs read from `/attempts/1/jobs` (gates/SB2b1g.toml:160). UX-L2-4 and FM1b4j-A4c must be one WebKit result each, `passed`, retry 0, in the `e2e-report-*-1` JSON artifacts. Checked on run 50590563965: the pattern sees UX-L2-4 failed on retries 0 and 1, and A4c passed on retry 0 |
| 3 | The same race on non-root documents, csv grid↔text (major) | One Presence per (peer, handle) for every handle. `presenceSync`, `sheetPresence` and `rootPresence` all lease, and structure allows `new Presence` only in the lease module. New P7 (csv grid→text and text→grid), red on main in the probe in both orders. Mutant `msheet`. The plan's « unchanged » line and the code surface are updated, and the sheet's `pagehide` goodbye moves to the lease module |
| 4 | Nothing proves a mutant does what its name says | The one-line descriptions are frozen in the code-mutants comment. simplify-report requires « `<id>: confirmed` » for each in REVIEW.md « ## Code » |
| 5 | A lease could restart an instance paused by closePublisher | Rule written in the plan (§3). P4 tests it: a lease taken while paused sends nothing, and resume brings it back. Mutant `mpaused`; `mreuse` stays meaningful because a joining lease never starts an instance |
| 6 | A rename during a hand-over could be lost | A joining lease reconciles `name` and `file` (plan §3). P1 joins with a new name and requires it at Bob from 1 s. Mutants `mname`, `mplace` |
| 7 | PF-2 case of P6 (shown csv with no node) | P6 also requires that Alice is left without `file` and that Bob's `presenceSync` on main draws no stale cursor of hers. Mutant `mnofile` |

## Blind review round 2, resolved

| # | Finding (severity) | Resolution |
|---|--------------------|------------|
| 1 | A non-last release withdrew the released holder's cursor by name. On a csv, the sheet and `presenceSync` both write `anchor`/`head`, so the grid → text hand-over would erase the text editor's live cursor (major) | Design rule (plan §3, « Channels per holder »): each lease records the value it last set per channel, and the announced state is, per channel, the most recent holder's value. A non-last release restores each channel from the remaining holders and withdraws a channel (stop/start on the one instance) only when none of them has it. This replaces the file-only and cursor-by-name wording. P7 now also requires that Bob still has the remaining holder's `anchor`/`head` after grid → text and text → grid. New frozen mutant `mchannel` (a release withdraws the shared cursor channels instead of restoring them), killed by P7. `mcursor` is reworded to the same rule (keeps `anchor`/`head` that no remaining holder has, P6). code-mutants cap 300 → 320 s |
