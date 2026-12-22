# WC1h — measurements before the freeze (2026-12-21, revised four times on 2026-12-22)

Tree: branch WC1h at `6d8441f4` (main), Go 1.27.5.

**Round 1** (Opus, Codex): the evidence names the wait that rejected and the attempt's budget, and never a document
name. The GTK view records each render (`native-view`). The walk's exit wait probes `native-state`. The model gains:
- the in-flight write's attempt;
- the notice left only through its dialog;
- `NoticeSeenBeforeLeft`;
- two more mutants.

**Round 2:**
- H2 is in the design: TLC proves the flaw on the pre-WC1h design.
- The probe records `native-state-asked`. « probe unanswered » and « probe never asked » are symptoms, with their
  possible causes listed in the plan, § 5.
- `TestWalkExitReadsEvents` races no clock.
- `wc1-tla.sh --timeout N` gives each suite a TLC budget that excludes `heavy.sh`'s slot waits, and its logs go to a
  folder per worktree.

**Round 3 (the integrator's decisions):**
- *H2's fix is exact by construction.* The second round's global detach dropped writes the hold had not started:
  another document's autosave, a sync state, a blob, a claim, a sync point. The rule now:
  - a hold still awaits every write;
  - a rejection is excused only when it is a document save of D and a later save of D has succeeded;
  - every other rejection fails the hold.
  The adapter attributes writes from automerge-repo's storage keys (plan § 5, item 1, with the evidence). The model
  has `stale` and `StaleSettles`. The Vitest spec has five cases.
- *H3's sequence is scripted per probe.* An expiry reports the last probe's fate.
- *A probe's EPIPE comes before the exit*, as in the walk, and the wait goes on to the exit or the deadline.
- *The model criterion keeps no outer timeout* (Opus 4, accepted). Slot waits are outside the TLC budgets by design,
  and the gate's `max_minutes` bounds the criterion like every other.

**Round 4 (the integrator's decisions):**
- *The model states the code's rule.* A stale save's failure is excused only once the later save of its document has
  succeeded; while that save is in flight, nothing is decided (`StaleSucceeds`, `StaleFails`, `StaleDecided`,
  `StaleLogged` replace `StaleSettles`). A later save may stall for good (`WriteHangs`, `hung`): the hold then ends at
  its deadline, which `CloseResolves` already checks. New action properties `ExcusedOnlyWhenSuperseded` and
  `StaleFailsOnlyUnsuperseded`; new mutants `ExcuseInFlight`, `FailAtOnce` and `HungNoExpire`. `StaleHoldFails` is
  still killed, and the sound model is green.
- *The Vitest pair.* « a retry waits for a later save in flight, then resolves once it succeeds » and its twin « …
  then fails once it fails » replace « a save whose later save fails too still fails the retry ». Both need a request
  that fails on its own while another is in flight, so `FakeGoStore` gains `parking` and `answerParked` (a test
  helper, in the freeze set).
- *H2's residual* is named in the plan (§ 5 item 1, § 8): an earlier save with the same content does not excuse a
  failed one, and the retry may fail spuriously. That is safe and rare. It is accepted with no follow-up block, for
  the reason given there.

Every criterion command was run verbatim: `bash -c`, from the worktree root, through (scratch)/runall.py. Durations
are wall-clock. `lint`, `pregate` and `done` were not run here; they are the integrator's.

The freeze set:
- the plan, `gates/WC1h.toml` and this file;
- the model: `docs/protocol/tla/WindowClose.tla`, `WindowClose.cfg`, `WindowCloseCrashed.cfg`, `README.md`, and
  the mutant cfgs `mutants/WindowCloseAbortWithoutNotice.cfg`, `WindowCloseStaleHoldFails.cfg`,
  `WindowCloseRetryWithoutNotice.cfg`, `WindowCloseForceWithoutNotice.cfg`, `WindowCloseExcuseInFlight.cfg`,
  `WindowCloseFailAtOnce.cfg`, `WindowCloseHungNoExpire.cfg`;
- `scripts/wc1-tla.sh`;
- the Go tests: `cmd/inkwell/wc1h_evidence_test.go`, `wc1h_walkexit_test.go`, `wc1h_nativeview_test.go`;
- the Vitest files: `frontend/src/workspace/closePage.test.ts`, `frontend/src/store/GoStorageAdapter.wc1h.test.ts`,
  and the test helper `frontend/src/store/fakeStore.ts` (`parking`, `answerParked`);
- `.env.reference`, `PROGRESS.md`, `docs/exigences.md`.

The implementation set, outside the freeze:
- the diagnostic in `cmd/inkwell/window_close.go`, `desktop_close.go`, `main.go` and `wc1_native_test.go`: `observe`
  takes a value; `close-failed` carries reason, site, elapsed time and cuts; `files` was dropped on 2026-12-22;
- the probe's `native-state-asked`, which goes into `wc1_native_test.go`.

## H2, proved by the model on the pre-WC1h design

The design before WC1h is the fault `staleHoldFails`: any stale failure fails the hold. TLC kills it by
`FailureFromCurrentHold`, with this trace:
1. Type, Request (1);
2. Prepare (`pending` 1), SaveFailed, Render;
3. Request (2), Prepare (`stale` 1, `pending` 2);
4. `StaleFails` fails the hold with `cause = [page, from 1]` in attempt 2.

Round 2's first proof (scratch h2proof/proof.log, TLC exit 12, 550 distinct states) used the earlier encoding, in
which `pending` stayed 1.

The code: `saveForClose` awaits `storage.pendingWrites()`, which fails on any rejection among the writes in flight,
those of an aborted hold included. A write is never sent again. So `ClosePage` replies `failed` for the retry, and
drops the aborted hold's own failure.

H2 is a candidate cause of 50870727486, not a proven one.

## The freeze keeps main green (freeze set only)

The four diagnostic files are replaced by `main`'s through `go -overlay` (`git show main:<file>`), so the tree is the
freeze set on `main`.

| Check (no tag, no `WC1H_SPEC`) | Result | Duration |
| --- | --- | --- |
| `heavy.sh --timeout -k 10 800 go build ./...` | exit 0 | 1.8 s (192.6 s in round 3, a cold cache) |
| `heavy.sh --timeout -k 10 800 go vet ./cmd/inkwell` | exit 0 | 0.3 s |
| `heavy.sh --timeout -k 10 800 go vet -tags wc1native ./cmd/inkwell` (the walk's build: the two walk files need `wc1hspec` too) | exit 0 | 0.3 s |
| `heavy.sh --timeout -k 10 800 go test -count=1 ./cmd/inkwell` | exit 0, `ok` | 3.8 s |
| `vitest run src/workspace/closePage.test.ts src/store/GoStorageAdapter.wc1h.test.ts` (as `fe:check` runs them) | exit 0, « 1 passed, 9 skipped » | 0.8 s |
| `vitest run` of the 13 files that use `FakeGoStore` (its `parking` is new) | exit 0, « 99 passed, 6 skipped » (the 6 are WC1h's guarded cases) | 4.5 s |
| `svelte-check --tsconfig ./tsconfig.json` | 1 106 files, 0 errors, 0 warnings | 6.5 s |
| WC1gr's frozen `bounds` (scans every `wc1native` file, the two new ones included) | exit 0 | 0.0 s |

With the spec tags, the freeze set alone does not build: `vet -tags 'wc1native wc1hspec'` reports
`wc1h_evidence_test.go:42:26: cannot use func(event string, value any) … as func(string) value`.

## Each criterion (red for the right reason)

The full tree is the freeze set plus the diagnostic. Load was under 2 (round 4, 02:41). A criterion stops at its first red check (`set -eu`), so the freeze set alone gives the same exits
and reasons; the test steps it does not reach are listed after the table.

| Criterion | Exit, duration | Why red |
| --- | --- | --- |
| evidence | 1, 0.0 s | « 12 of 12 abortLocked call(s) pass no cause constant », « fewer than 10 distinct causes: [] », « close-failed is not recorded with a closeFailure value » |
| page-error | 1, 1.9 s | 7 of the 9 guarded cases fail. The two bounds of the excuse pass on `main`, as they should (see below). |
| walk-reads | 1, 0.0 s | `scripts/wc1-webkit.sh -run '^(TestWC1Native(Close\|Recovery)\|TestWalkWait(Lost\|Late))$' does not run ['TestWalkExitReadsEvents', 'TestWC1NativeViewEvidence']`; « the native-state probe does not record native-state-asked before InvokeSyncWithResult ». The second is the intended red (Codex's round-3 remark): `native-state-asked` is code in `wc1_native_test.go`, the implementation set's. |
| model | 0, 111.3 s | green: the model and its mutants are spec, frozen with it (below) |
| guards | 1, 0.0 s | the three Go files keep `wc1hspec`, both Vitest files keep `WC1H_SPEC`, `.env.reference` keeps its entry |
| inventory | 0, 4.3 s | 0 unfiled (H2's residual is filed → WC1h) |
| claude-md | 0, 0.1 s | — |
| github | 1, 0.0 s | `gates/WC1h/GITHUB.md names no « run: <id> » line` (no candidate run yet) |
| simplify-report | 1, 0.0 s | no `SIMPLIFY.md`, no `REVIEW.md` yet |

The 7 page-error cases that fail on `main`, with their reasons:
- « a retry's wait does not fail on a superseded save »: « promise rejected "StreamClosedError: store stream closed"
  instead of resolving ». This is the model's interleaving on the real adapter.
- « a superseded save's rejection is excused and logged by its error name only »: the same reason.
- « a retry waits for a later save in flight, then resolves once it succeeds » and « … then fails once it fails »:
  « expected true to be false » at the check that the wait has not settled while the later save is in flight; `main`
  fails the retry as soon as the first save is refused.
- « a failed save reports its error name »: the reply lacks `error` and `wait`.
- « a close wait's rejection names the wait »: `TypeError: awaitCloseWaits is not a function`.
- « a hold's failure after its abort is logged under its own attempt »: « expected "warn" to be called once, but got 0
  times ».

The test steps the criteria do not reach, run alone with the criteria's commands:

| Test step | Freeze set + diagnostic | Freeze set alone |
| --- | --- | --- |
| `go test -tags wc1hspec -run '^TestWC1W4FailureEvidence$'` | exit 1: the 14 cases fail on the evidence's format, as in the first freeze set (`cuts` is a map, then « close-failed recorded 0 times ») | does not build under the tag (`observe`, above) |
| `go test -tags 'wc1native wc1hspec' -run '^TestWalkExitReadsEvents$'` | does not build: `p.awaitExit undefined`, the API the test specifies | the same, plus the evidence file's `observe` error |

### The specs can be satisfied, and each new case is needed

Review sketches live in (scratch) and never in the tree.

**H2, adapter.** The sketch is (scratch)/h2sketch/apply3.py, applied to `GoStorageAdapter.ts`, which was then copied
back; `git status` shows it unmodified. It:
- numbers the writes;
- records the document of each save whose key is `[D, "incremental" | "snapshot", h]`;
- records the highest successful save of each document;
- in `pendingWrites()`, excuses a rejected document save once a later save of D has succeeded, after waiting for the
  later saves still in flight (it decides nothing while one is), and logs
  `console.warn("store: a superseded document save failed:", name)`.

With it, the 6 cases pass 6 of 6 (round 4). Each wrong rule is killed (`apply3.py <variant>`, the adapter restored
after each run):
- `failatonce`, deciding at once (fail unless a later save of D has already succeeded): both « a retry waits for a
  later save in flight » cases fail, « expected true to be false » (the wait settled before the later save did);
- `anylater`, excusing once any later save of D exists, without waiting for its outcome: the same two cases fail, the
  same way (it also logs « superseded » before the later save has succeeded);
- `anyoutcome`, waiting for the later saves, then excusing whatever their outcome: « … then fails once it fails »
  fails, « promise resolved "undefined" instead of rejecting »;
- `anydoc`, excusing on any document's later success: « an unrelated document's save rejecting during the retry still
  fails it » fails;
- `nodoc`, treating every `Save` as a document save of `key[0]`: « a write that is not a document save still fails the
  retry » fails, by D's sync state.

**H2, page.** The `ClosePage` case is round 2's, and so is its sketch: a `console.warn` when the hold's signal is
aborted, 1 of 1.

**Walk-exit.** The sketch is (scratch)/stub.go, a 70-line `awaitExit`. It:
- scans, and probes on start and after each `close-failed` when no probe is outstanding;
- tracks `native-state-asked` per probe;
- ignores a probe's write error;
- reports the last probe's fate on expiry;
- polls every 5 ms.

With it, the test passes 3 runs of 3, 1.8 s each. Each wrong variant is killed:
- an `awaitExit` that reports the last value it saw (« native-state 13 ») fails both H3 cases;
- one that ends on the probe's write error, unless `exited` is already closed, fails both EPIPE cases.

**`TestWC1NativeViewEvidence`** is round 1's, in the real walk:
- with the diagnostic: exit 1 in 1.4 s, « no native-view {attempt 1, notice} … events: [] »;
- with three `observeClose(ctx, "native-view", …)` lines in `close_view_gtk.go`: pass in 1.2 s.

## Model (spec, green at the freeze)

`scripts/wc1-tla.sh sound --timeout 240`: `WindowClose`, `WindowCloseHealthy` and `WindowCloseCrashed` each give
« no error (exhaustive, liveness checked) ».

`WindowClose` with round 4's rule has 1 404 656 distinct states (5 986 940 generated), in 100 s of TLC at load 2
(sound 102 s in all). For comparison: 1 924 128 in round 3, 1 593 824 in round 2, 1 663 044 in round 1, and 821 216
on `main`. Encodings tried in round 4, each a scratch run:
- a stall wherever the hold's own write is in flight, `own` ∈ {none, flight, hung, ok}: over 3.0 M distinct states
  when TLC's budget ran out (240 s), stopped;
- the stall limited to a later save that a stale save waits on, `own` reset at an abort: 2.44 M with 0.3 M still
  queued at the budget's end;
- `own` replaced by `hung` (the later save has succeeded exactly when `pending` = 0, since a stale save always leaves
  something to write): 2 957 056, 220 s of TLC at load 6 to 8, green but too close to the budget; without the stall
  at all, 2 288 128;
- that encoding, plus the last attempt's abort forgetting the writes in flight (no `Prepare` can follow, and only a
  `Prepare` or a draining hold reads them, so the cut is exact): 1 404 656, the frozen one. Its first run found that
  `ExcusedOnlyWhenSuperseded` read that forgetting as an excuse; the property now requires the hold to go on
  observing the write, as `StaleDecided`'s excuse does.

`scripts/wc1-tla.sh mutants --timeout 60` kills 17 of 17, in 17 s of TLC at load 2 (1 s each, 2 s at most):
- `WindowCloseAbortWithoutNotice` by `NoticePresented`, a non-vacuity check (no render for `attempt > 1`);
- `WindowCloseStaleHoldFails` by `FailureFromCurrentHold`, with the trace above;
- `WindowCloseRetryWithoutNotice` and `WindowCloseForceWithoutNotice` by `NoticeSeenBeforeLeft`: TLC reports
  « Action property … is violated ». The trace is Request, ClockElapsed, Expire, then Request or ChooseForce with
  `view` FALSE;
- `WindowCloseExcuseInFlight` (excused while the later save is in flight) by `ExcusedOnlyWhenSuperseded`, and
  `WindowCloseFailAtOnce` (the hold failed then) by `StaleFailsOnlyUnsuperseded`;
- `WindowCloseHungNoExpire` (no expiry while the later save is stalled) by `CloseResolves`: the deadline is what ends
  a stalled hold, and the existing property covers it.

The model has one document per window, so a stale save always leaves something to write and the hold always starts
its later save. The bounds of the rule (another document, a non-save write, a later save that fails) are Vitest's.

**Caps.** Each TLC run is capped by `heavy.sh --timeout -k 10 <budget left>`, which counts from when its slot is
taken. The runner times each run with `$EPOCHREALTIME`, through a helper file, because `systemd-run` expands `${…}` in
a `bash -c` argument. A wait for a slot is never counted.

The budgets are 240 s for sound and 60 s for the mutants:
- about twice the quiet measurement (round 4: 102 s, 17 s), since a full gate has the machine alone;
- above every loaded measurement (round 3's larger encoding: 155 s at load 7.6, 31 s at load 18).

The criterion has no outer timeout: the gate's `max_minutes` bounds it (Opus 4, accepted). The logs are in
`~/.cache/inkwell/tla/logs/inkwell-WC1h-10b7aaff`, which the runner prints at its start.

## Rules G-1 to G-4

```
python3 -c "import tomllib,sys;sys.path.insert(0,'scripts');import gate,pathlib; c=tomllib.loads(open('gates/WC1h.toml').read()); [print(f,getattr(gate,f)('WC1h',c,pathlib.Path('.'))) for f in ('deadline_problem','spec_tests_problem','gate_pkgs_problem','candidate_problem')]"
```

All four return `None`: `deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem` and `candidate_problem`. The caps
sum to 1 300 s against `max_minutes` = 25 (1 500 s). That is 20 s less than round 2, since page-error's static check
is gone. The integrator moved `contended` (1 840 s) to WC1h3. Round 4 changes no cap: the model criterion's
budgets (240 s, 60 s) stay, and its quiet measurement fell from 125 s to 119 s of TLC.
