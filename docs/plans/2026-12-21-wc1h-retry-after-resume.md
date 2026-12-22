# WC1h — the native walk as a conformance check of WindowClose (from the stopped-renderer Retry)

Tier: standard, in three slices, each with a gate of at most 45 min (WC1h's: 25 min) (method v2 rule 4: caps trigger re-splitting).
Block filed on 2026-12-21 from DEP5's candidate run 50870727486. Its scope was set the same day by the coordinator,
from the patchwork audit's zone 2 ((scratch)/patchwork-audit-report.md § 4.2). That run is the fifth `desktop-walk`
failure since 12-12, each on a different subtest, and each earlier block patched the subtest that went red (WC1 → DW1 →
WC1f → WC1g → WC1gr). The walk judges a state machine, `docs/protocol/tla/WindowClose.tla`, through wall-clock waits
on probe events, and the model has not changed since `02475f6f` (11-21). WC1h keeps its id and takes the audit's
replacement scope (« WC2 »). DW1b (the cause of DW1's `seed` timeout, never proved) folds in.

| Slice | Content | Gate |
|---|---|---|
| **WC1h** | evidence of every abort; the walk's exit wait reads events; the model gains what the walk observes (the presented notice, the abort's cause); the cause of 50870727486's stall once a failure names it, and if it is a product defect, a model mutant that allows it, then the fix | `gates/WC1h.toml` (freeze set ready) |
| **WC1h2** | the probe emits the close machine's steps by the model's names; the walk's trace is validated against `WindowClose`'s next-state relation; the historical failures are replayed and classified; one model mutant per fault mode is killed by trace validation | `gates/WC1h2.toml`, written at WC1h's merge |
| **WC1h3** | the walk acts on witnesses only: faults injected at named model states; liveness is « a terminal model state within the one budget »; every timed wait of § 3 is removed; the contended repeat (every subtest twice at 25 %, moved from WC1h) and 20 walks at 25 % in CI's image | `gates/WC1h3.toml`, written at WC1h2's merge |

## 1. The failure: a stall, not slowness

The diagnosis is in (scratch)/wc1-diag/report.md, the artefacts in (scratch)/dep5-walk/. Sequence (walk's read times):
- input accepted at +2.75 s, then `SIGSTOP`;
- close 1 at +2.77 s, `close-failed` at +7.77 s (W-4's 5 s);
- Escape, close 2, `close-failed` at +12.82 s;
- the notice at +12.83 s, then `SIGCONT` and Enter (Retry, attempt 3) with no witness between them;
- one more `close-failed`, the last event of the app's dump. The walk never read it, so its time is unknown.

After that, nothing for the rest of the 240 s, and the app stayed open. Facts the artefacts establish:

1. **The retry's notice was never presented.** On the CI runner (mutter 46), each presentation of the native notice
   logs `meta_window_set_stack_position_no_sync: assertion … failed` in `mutter.log`. The walk's 12 notices line up
   one to one with the 12 lines: `FullDiskRetry`, `HungStoreForce`, `HungRendererForce`, `CrashedRendererForce`,
   `StoppedRendererRetry` (18:40:40.598, 18:40:45.644, its first two failures) and `StoppedRendererForce`. Nothing is
   logged for the retry's failure until the next subtest at 18:44:40. W-6 promises a notice after every failed
   attempt. Either the GTK main loop never ran the render, or the abort came before the progress banner was rendered
   and the single render that replaced notice 2 by notice 3 logged nothing. In both readings the app is not « slow but
   correct ». The local mutter (51.1) logs no such line, so this marker exists on CI only.
2. **The page ran after `SIGCONT`.** Attempts 1 and 2 each logged `window closed before showing every open request`,
   from `drainOnClose` giving up after 2 s, 5.05 s apart like the failures. Attempt 3 logged nothing of the kind, so
   the page reported its open request handled within 2 s. The page was therefore executing, and Go recorded the
   abort. What stopped is at most the GTK presentation.
3. **The retry acknowledged nothing.** For attempt 3 the dump has no `save-ack-durable`, `goodbye-handed-off` or
   `close-authorized`, and no `renderer-crashed`, which excludes the `crashed` causes.
4. **The evidence cannot name the abort's cause.** `abortLocked` records a bare `close-failed`: no
   `closeFrame.Reason`, call site, elapsed time or progress. `cleanExit` reads no events while it polls.

Candidate causes: every `abortLocked` site.
- **Open:** `expire` and `late-report` (`timeout`); `page` (the page answered `failed`, and its error is lost unless
  it is `disk-full`); `prepare-send`, `detach` (`renderer`); `replaced`.
- **Excluded:** `crashed`, since there is no `renderer-crashed`; `quit` and `leaving`, which nothing triggers here.

Fact 1 favours a fast abort or a GTK stall over the `expire` timeout. The hypotheses:
- **H1** (the page still catching up when Enter starts a fresh 5 s attempt) explains a timeout, but not the missing
  notice.
- **H2:** an aborted earlier hold's shared waits (`repo.flush`, `pendingWrites`, `#autoProjectionFlush`; nothing
  cancels them) reject into the new hold. That gives a fast `page` abort. **A design flaw the model proved
  (2026-12-22), a candidate cause of 50870727486, not a proven one.** With `SaveFailed` reporting the attempt of the
  failing write (`from = pending`), TLC finds on the pre-WC1h design (an earlier write still in flight joins the new
  hold) the trace Type, Request (1), Prepare (`pending` 1), SaveFailed, Render, Request (2), Prepare (held, `pending`
  still 1), SaveFailed with `cause = [page, from 1]` in attempt 2, which violates `FailureFromCurrentHold` (exit 12,
  550 distinct states). The code has it: `saveForClose` awaits `storage.pendingWrites()`, which awaits every write in
  flight (`GoStorageAdapter.#writes`), those an aborted hold started included, and a write is never sent again, so
  its rejection (`StreamClosedError` on a dropped stream, a refused reply) rejects the retry's `Promise.all` and
  `ClosePage` replies `failed` for the retry's attempt, while the aborted hold's own failure is dropped
  (`if (!signal.aborted)`). WC1h fixes it whatever 50870727486's cause turns out to be (§ 5, item 1). Since the
  third review round, the model checks it as `WindowCloseStaleHoldFails`: the retry's `Prepare` keeps attempt 1's
  write as `stale`, and its failure fails attempt 2 (`cause = [page, from 1]`).
- **H3:** the GTK main loop stalls after the retry. The render never runs.

Rate: in the last 120 `ci.yml` runs, `desktop-walk` failed 3 times, and only once on this subtest. Locally (§ 6):
0 failures in 105 runs at 25 %, 100 % and 400 % of a core, which cannot show a rate of 1 in 120; in CI's own
image at its 4 vCPU, 0 in 500 (§ 6), where a rate of 1 in 120 would have shown a failure with 98.5 % probability.

## 2. Research

- **Trace validation against TLA+.** Cirstea, Kuppe, Loillier and Merz,
  [« Validating Traces of Distributed Programs Against TLA+ Specifications »](https://arxiv.org/abs/2404.16075)
  (2024). The implementation logs events, and TLC checks that some behaviour of the specification matches the log.
  Unlogged steps are allowed in between, so partial instrumentation suffices. Every program they tried showed
  discrepancies. Howard et al.,
  [« Smart Casual Verification of the Confidential Consortium Framework »](https://www.usenix.org/conference/nsdi25/presentation/howard)
  (NSDI 2025), apply it to production C++ in CI and found six bugs before production. Both show that a model plus
  traces is an oracle, where a timer is not. For this walk, the model already exists (`WindowClose.tla`, 10 mutants
  checked by `scripts/wc1-tla.sh`, sound runs in 29 s on `main`; 17 mutants with WC1h's view, cause,
  in-flight write and superseded-save rule, timed in `gates/WC1h/FREEZE.md`).
- **A stopped web process is alive to WebKit.** Its responsiveness timer only reports (about 3 s;
  [246330](https://bugs.webkit.org/show_bug.cgi?id=246330), [228147](https://bugs.webkit.org/show_bug.cgi?id=228147)).
  WebKit itself suspends cached web processes with `SIGSTOP` and `SIGCONT`
  ([262794](https://bugs.webkit.org/show_bug.cgi?id=262794), [279913](https://bugs.webkit.org/show_bug.cgi?id=279913)),
  and on resume the process drains the IPC queued meanwhile. Wails v3.1.0 streams share one poll per window
  (`pkg/application/stream.go`), so frames reach the page in order. A round trip after `SIGCONT` proves the stale
  frames were delivered, not that the work they started has settled.
- **Act on a witness; never use a settle time.** In Luo et al., FSE 2014
  ([« An Empirical Analysis of Flaky Tests »](https://huang.isis.vanderbilt.edu/cs8395/paper/flakytest.pdf)), Async
  Wait is the first category, and the usual fix waits on the event. dumb-init's job-control test does a round trip
  after `SIGCONT` ([shell_background_test.py](https://sources.debian.org/src/dumb-init/1.2.5-3/tests/shell_background_test.py)).
  Go's `TestNohup` shows settle times not converging ([golang/go#33174](https://golang.org/issue/33174)). Playwright
  waits for actionability and keeps one test-level timeout ([actionability](https://playwright.dev/docs/actionability)).
- **Timing contracts under controlled time.** Method v2 rule 16; W-4 is already proved under `testing/synctest`
  (`cmd/inkwell/wc1_close_test.go`). gnome-session asks for a `QueryEndSession` answer within 1 s
  ([ClientPrivate](https://gnome.pages.gitlab.gnome.org/gnome-session/re05.html)). That promise is about a reply path
  that does not block, and it is provable without a wall clock.

## 3. Inventory of the walk's waits (`main` at 6d8441f4)

The waits are classed **W** (a witness, with time bounding liveness only), **T** (a fixed bound decides the verdict),
**R** (a transient state, polled while it lasts) and **U** (an action without a witness). Each violation names the
slice that fixes it.

| # | Where | Class | Fix |
|---|---|---|---|
| 1 | `pollUntil`, `wait`/`until`, `ready`, `nativeState`, `closeFailed`, `focus` → `awaitNative(1)`, `inputCut`, `joinRestarting`, `RegisterClient`, the crash and Force paths, `renderersGone`, `awaitProjection` | W | — |
| 2 | `cleanExit` (`wc1_native_test.go:814`) reads no events while it polls | W, blind | WC1h |
| 3 | probe `waitFor` (`nativeCloseProbe.ts:27`): 10 s for `page-ready` and `input-accepted`, 20 s for `sheet` | T | WC1h3 |
| 4 | probe `durable` (`:82`), `AbortSignal.timeout(5000)` → `durable-failed` (DW1; DW1b's open timeout) | T | WC1h3 |
| 5 | `awaitNative(2)` (`:1330`), the saving banner, whose life is W-4's 5 s in the `store`, `hang` and `auto`-stop cases | R | WC1h (the model's view), WC1h3 (the walk) |
| 6 | `GNOMELogout`: `QueryEndSession` bound by `gnomeQueryEndSessionReply` = 1 s (`:1220`) | T | WC1h3 |
| 7 | `GNOMELogout`: `EndSession` bound by `closeDeadline` from the emit (`:1221`), while the app waits `closeDeadline` from receipt and then up to 0.8 s to reply (`session_logout_linux.go:57`, `:75`); the bound is shorter than the app's legitimate worst case | T | WC1h3 |
| 8 | `SIGSTOP` « inside automatic saving's one-second pause » (`:1296`), by timing | U | WC1h3 (the fault at a named model state) |
| 9 | `SIGCONT` → Enter (`:1357`) | U | WC1h (cause), WC1h3 (witness) |
| 10 | hang: `hang-armed`, then the busy loop as the page's next task (`:1286`) | W, by the event loop's order | — |
| 11 | absence checks: `assertProjection` once after `ready` (`:1054`, `:1131`, `:1394`) | open | WC1h2: a conformant trace ending in a terminal state settles it |

## 4. The rule (one, for the whole walk)

The oracle is the model:
- The walk's trace must be a behaviour of `WindowClose`.
- Liveness means reaching a terminal model state within the one `walkBudget`. The terminal states are each window's
  result (`approved` or `forced`), or `notice` with the notice presented.
- The walk acts only on a witness of the model state it needs. A transient state is a recorded step, never a polled
  presence.
- A fault is injected at a named model state, never after a delay.
- Time bounds liveness only. A product timing contract is proved under `testing/synctest`.

## 5. Design

### WC1h: prove the cause; the model sees what the walk sees

1. **Evidence, with no behaviour change.** Revised on 2026-12-22 after the two blind specification reviews (Opus and
   Codex): the first freeze set named why an attempt aborted but not why its
   notice was missing, which is fact 1, the anomaly that matters.
   - `abortLocked` records `close-failed` with a `closeFailure` value, which the probe writes as JSON:
     `{attempt, cause, reason, error, wait, elapsedMs, deadlineMs, prepared, cuts, sent, saved, presence}`, the last
     four counting the attempt's cuts and those sent a prepare, saved and handed off. These fields and no others: no
     document name (`closeFrame.Files`) reaches the evidence, and the test refuses unknown fields.
     - Each call site passes its own constant: `expire`, `late-report`, `page`, `prepare-send`, `approve-send`,
       `detach`, `replaced` (2 sites), `crashed` (2 sites), `quit`, `leaving`: 12 sites, 10 causes.
     - `elapsedMs` runs from the attempt's start, a new field, on the app's monotonic clock; `deadlineMs` is the
       attempt's whole budget (deadline − start). They differ from 5000 when a quit inherits the deadline of the
       attempt it replaces (`requestAllLocked`, W-4's one deadline from the first request).
   - The page's `failed` reply carries `error`, the thrown error's `name`, kept only if it matches `^[A-Za-z]{1,64}$`,
     and `wait`, the close wait that rejected (`flush`, `writes` or `projection`, the waits of `saveForClose`), kept
     only if it is one of the three; both are checked by the page and again by Go. They cross the local bridge only.
     `awaitCloseWaits(waits, pending?)`, moved from `saveForClose` into `closePage.ts`, awaits the waits and rethrows
     the first rejection, the same error tagged `closeWait` with its wait's name. A wait left over from an earlier hold
     no longer reaches a later one (next item).
   - **H2's design fix: a superseded save no longer fails a later hold** (revised after the third review round: a
     detach of every write started since the hold's mark, the second freeze set's rule, also detached writes the hold
     did not start, another document's autosave, a sync state, a blob, a claim, a sync point, which a close then no
     longer awaited). The rule, exact by construction:
     - a close hold still awaits every write in flight (`pendingWrites()`), as `main` does;
     - a rejected write is excused only when it is superseded: it is a document save of D, and a save of D started
       after it has succeeded (the retry's own `repo.flush` saves D again). While such a later save is still in
       flight, the failure is neither excused nor reported yet: the adapter waits for it, and its outcome decides
       (fourth review round). A later save that never settles keeps the hold waiting until the coordinator's deadline
       expires, as its own writes do: an expiry, never a hang;
     - every other rejection still fails the hold, under the attempt that observes it: a save of another document,
       of D's sync state, of an outbox record, a blob, a sync point, a projection, a claim; and a save of D whose
       later saves all failed too (or with no later save of D at all);
     - a superseded rejection is excused and logged by the adapter (`console.warn`, « superseded » and the error
       name only, never the key); when an aborted hold started it, `ClosePage` also logs that hold's late failure under
       its attempt (the attempt and the error name only), where it was dropped.

     **Attribution from the storage key.** automerge-repo's `StorageSubsystem` (2.5.6, read on 2026-12-22) saves a
     document only at `[documentId, "incremental", hash]` (`#saveIncremental`) and `[documentId, "snapshot", hash]`
     (`#saveTotal`), and its sync states at `[documentId, "sync-state", storageId]`. The other `save` callers use
     other keys: `files.svelte.ts`'s outbox records (`["inkwell-fm1b4b-kept", …]`) and marks
     (`["inkwell-op1-orphans-purged"]`, `["inkwell-op1r-scanned"]`, `["inkwell-op1r-held", id]`); the journal lives
     in `sessionStorage`, not in Go. A document save is therefore an `Op.Save` whose key has three parts, the second
     `incremental` or `snapshot`; nothing else is excused, and no ambient context is needed.

     **Residual of H2: a spurious failure.** Only a save started after the failed one counts. If an earlier save B of
     D stored the same content and succeeded, the retry's flush finds nothing new and issues no save of D, so the
     failed save A is not excused and the retry fails although nothing is lost. This is safe (no keystroke lost, the
     person sees the notice and can retry again, and that retry finds A settled) and rare (A must fail while B, a save
     of D started before it, succeeds, that is a per-request failure rather than a dropped stream, and with no edit of
     D since). Excusing it would mean comparing what A and B held, against the very rule that keeps the excuse exact by
     construction. No follow-up block is needed: the cost is one more Retry, on a path that only CI's walk has ever
     reached, and the evidence names it (`Cause` = `page`, the error name, `wait` = `writes`). It is accepted in
     this block (→ WC1h, § 8); should CI's evidence ever show it, WC1h2, which replays the walk's failures, takes it
     up.

     **Why the excuse is safe.** `#saveIncremental` and `#saveTotal` move D's saved heads only after the adapter's
     `save` resolves, so every save's base is the heads of a save that succeeded, and a save of D started after the
     failed one writes the document as it was then, a superset of what the failed one held; `SavedHeads` orders the
     updates by sequence (kept by FM1a3's patch). Once that later save has succeeded, the failed one's content is
     stored. Projections are written again by `#autoProjectionFlush` (`writeAll`), but a projection's failure is not
     excused: only document saves are.
   - The GTK view records `native-view {attempt, kind}` (`kind` = `none`, `progress` or `notice`) from inside each
     render it applies on the main loop (`close_view_gtk.go`, the `watchView` callback), through `observeClose`. A
     transcript then tells a notice the main loop presented from one it never ran (H3), and a skipped render (a view
     the coordinator never handed over) from both. This record was first planned for WC1h2, where it becomes the
     `Render` step of the trace.
   - The walk's exit wait becomes `awaitExit(span) error`: it scans the transcript while it waits, as `wait` does, so
     an expiry names the events read meanwhile and an app failure already in the transcript ends it, even past the
     deadline; `cleanExit` calls it. It sends `native-state` when it starts and after each `close-failed` it reads.
     The probe records `native-state-asked` when its stdin reader takes the command, before
     `InvokeSyncWithResult` runs it on the GTK main loop, so an expiry reports the last probe's fate, whatever came of
     the earlier ones: its answer, « probe unanswered » (asked, no answer) or « probe never asked » (no
     `native-state-asked`). H3's sequence is scripted per probe in the test: the first probe answered, a
     `close-failed`, then the second unanswered or never asked; an `awaitExit` that reports the last value it saw
     fails it. Each is a symptom,
     not a proven GTK stall. « Probe unanswered »: the main loop did not run the call (stalled, or busy past the
     budget), or the call blocked inside it. « Probe never asked »: the stdin reader is blocked, either in an earlier
     `InvokeSyncWithResult` (`native-state`, `terminate-renderer`) or on the `commands` channel (8 slots) that the
     proof page's loop drains, or the command was lost on its way. A probe whose write fails (`EPIPE`: the app's stdin
     is gone before `cmd.Wait` has reaped it, so the write error comes first) ends nothing: the wait goes on until
     `exited` or the deadline. No new time bound is needed (WC1g's `bounds` rule).
   - Tests (the freeze set, behind guards: § 7): `TestWC1W4FailureEvidence` (synctest, 14 cases over the 12 sites,
     one of them a quit that inherits a deadline: 2000 of 5000, then 3000 of 3000), the Vitest cases « a failed save
     reports its error name », « a close wait's rejection names the wait » and « a hold's failure after its abort is
     logged under its own attempt » (`closePage.test.ts`); in `GoStorageAdapter.wc1h.test.ts`, on the real adapter
     and `FakeGoStore` (a held write, the retry's `pendingWrites()`, a later save, then the stream drop), « a retry's
     wait does not fail on a superseded save » (the model's counterexample; on `main` it fails with « promise
     rejected StreamClosedError instead of resolving »), « a superseded save's rejection is excused and logged by its
     error name only » (superseded by a snapshot), and the bounds of the excuse, which pass on `main`: « an
     unrelated document's save rejecting during the retry still fails it » and « a write that is not a document save
     still fails the retry » (a blob, a sync point, D's sync state, an outbox record). Then, with a per-request
     failure (`FakeGoStore.parking`: attempt 1's save of D is refused while the retry's save of D is still in flight),
     the pair « a retry waits for a later save in flight, then resolves once it succeeds » and « a retry waits for a
     later save in flight, then fails once it fails ». Both are red on `main`, which fails the retry as soon as the
     first save is refused (« expected true to be false »: the wait settled before the later save did). A rule that
     decides at once, failing unless a later save has already succeeded or excusing before it has, fails both; one
     that waits, then excuses whatever the later save's outcome, fails the second; `TestWalkExitReadsEvents` (no case races the clock: the app's side of the probe writes the lines scripted for that probe to the transcript
     within the probe's write, and the 300 ms span is the deadline under test, asserted as reached; the failure case
     uses an expired span) and
     `TestWC1NativeViewEvidence` (the walk, Mutter session: a crashed renderer's failed close records
     `native-view {attempt, notice}`; run by CI's `desktop-walk`, the candidate run of criterion `github`).
2. **The model sees the view, the notice left only through it, and where a failure came from.** Spec phase, revised
   on 2026-12-22 (measured in § 6):
   - `WindowClose.tla` gains `view`, TRUE once the current attempt's failure notice is presented: a weakly fair
     `Render` sets it in `notice`, and the steps that leave the notice (`Request`, `ChooseForce`, `Force`) clear it.
   - The notice is left only through its presented dialog: `Request` from `notice` (Retry) and `ChooseForce` need
     `view`. The code does the same: while a failed attempt is current, `requestWindow` and `requestAll` start nothing,
     and `retry`, `force` and `dismiss` are the dialog's buttons. Without the guard, the first review's
     counterexample consented to loss on a notice never shown, and `NoticePresented` was vacuous whenever a step left
     the notice before `Render` (Codex). Dismissal (back to `idle`) is not modelled; it is a button of the same dialog.
   - Each window's record gains `pending`, the attempt of the hold's own write (0 once stored), and `stale`, an
     earlier attempt's write still in flight (one is kept: `Attempts = 2` allows no more), with its state
     `staleState` (`none`, `flight`, `failed`, `hung`). `Prepare` starts the hold's own write (`pending = attempt`)
     when there is something to write and keeps the earlier one as `stale`; `Write` settles the own write; `SaveAck`
     also needs `staleState = none`, since the hold awaits every write; an abort leaves both.
   - The code's rule, stated by the model (fourth review round): `StaleSucceeds` or `StaleFails` (weakly fair)
     settles the stale write; a failure a draining hold observes is then decided by `StaleDecided` only once the
     later save of the document, the hold's own save, has settled. It is excused once that save has succeeded
     (`pending = 0`); while it is in flight, nothing is decided and the hold keeps waiting; if it fails,
     `SaveFailed` fails the hold under this attempt. A failure no hold observes is logged and dropped
     (`StaleLogged`). The model has one document per window, so a stale save always leaves something to write and
     the hold always starts its later save; the writes with no later save (another document, a blob, a sync state)
     are Vitest's bounds of the rule (item 1). The fault `staleHoldFails` fails the hold on any stale failure,
     blamed on its attempt, the pre-WC1h design.
   - A later save that never settles: `WriteHangs` (not fair, `mixed` only) stalls the hold's own write for good
     while a stale save waits on it (`hung`). The hold then waits until the coordinator's deadline expires, as for
     its own writes: `Expire` ends it, an expiry and never a hang, and `CloseResolves` (`drain ~> ¬drain`) already
     covers it; the mutant `HungNoExpire` (no expiry while a save is stalled) shows that the deadline is what ends
     it. Only this stall is modelled: a stall wherever a write is in flight took the state space past 3 M distinct
     states before TLC's budget ran out (`gates/WC1h/FREEZE.md`), and any other stalled write blocks `SaveAck` the
     same way. The last attempt's abort forgets the writes still in flight (`pending`, `hung`, `stale`): no
     `Prepare` can follow it and only a `Prepare` or a draining hold reads them, so the cut is exact and removes
     the states that differ only there.
   - Action properties `ExcusedOnlyWhenSuperseded` (a stale failure is excused only once the later save has
     succeeded) and `StaleFailsOnlyUnsuperseded` (a stale failure never fails the hold while the later save is in
     flight or stalled), checked in `WindowClose.cfg`.
   - It gains `cause = [kind, from]`, what the notice reports: `Abort(kind, from)` sets it when it opens the notice,
     from `Expire` (`expire`), `SaveFailed` (`page`) and `RendererLost` (`renderer`), with `from` the attempt whose work
     failed: for `SaveFailed`, the attempt of the failing write (`pending`), for a stale failure the attempt that
     observes it (`cause.stale` marks it); the steps that leave the notice clear it. A
     revocation opens no notice and records none.
   - Encodings measured in the first pass: `view ∈ {"none", "progress", "notice"}` rendered from every phase tripled
     the state space (3.96 M distinct states, 4 min 47 s); `view` = the last presented attempt kept a value in every
     later state (3.26 M) and let the `AbortWithoutNotice` mutant run past its cap. The kept encoding with `pending`
     and the guards: 1.66 M distinct states against 0.82 M on `main`, sound runs 105.6 s; with H2's second-round
     design, 1.59 M and 74 s of TLC; with the superseded-save rule (`stale`), 1.92 M and 110 s; with the fourth
     round's rule (decided once the later save settles, a stalled later save) and the last-abort cut, 1.40 M and 100 s
     (`gates/WC1h/FREEZE.md`).
     No property reads the saving banner; WC1h2 adds it if the trace needs it.
   - Properties: `NoticePresented == (phase = "notice") ~> view` (every failed attempt's notice is presented) and
     `NoticeSeenBeforeLeft == [][phase = "notice" /\ phase' # "notice" => view]_vars` (an action property: the
     obligation outlives the notice). Both are checked in `WindowClose.cfg` and `WindowCloseCrashed.cfg`.
   - Invariant `FailureFromCurrentHold == cause.kind = "page" => cause.from = attempt`. The first version
     (`=> cause.held`) held by construction and missed H2 as stated, a rejection after the retry's own `Prepare`.
     With `from = pending`, the sound model on the pre-WC1h design violates it (H2, § 4): that violation is the
     model's proof of the design flaw, and the fixed design holds it.
   - Mutants, each killed (`scripts/wc1-tla.sh mutants`, 17 of 17):
     - `WindowCloseAbortWithoutNotice` (`Render` disabled for `attempt > 1`), by `NoticePresented`: a non-vacuity
       check of the property, not a reproduction of 50870727486 (its trace is a crash, which that run excludes, and
       `Attempts = 2` cannot reach that run's third attempt);
     - `WindowCloseStaleHoldFails` (H2, the pre-WC1h design), by `FailureFromCurrentHold`: attempt 1 prepares a
       write, fails, its notice is presented, Retry, attempt 2 prepares (held, joining the same write), and attempt
       1's write fails attempt 2 (`cause.from = 1`);
     - `WindowCloseRetryWithoutNotice` and `WindowCloseForceWithoutNotice`, by `NoticeSeenBeforeLeft`: a retry, or the
       choice to force, on a notice never presented.
     - `WindowCloseExcuseInFlight` by `ExcusedOnlyWhenSuperseded`: a stale failure excused while the later save is
       still in flight; `WindowCloseFailAtOnce` by `StaleFailsOnlyUnsuperseded`: the hold failed then;
     - `WindowCloseHungNoExpire` by `CloseResolves`: no expiry while the later save is stalled, and the drain never
       ends.
   - `docs/protocol/tla/README.md` lists them; `scripts/wc1-tla.sh` accepts TLC's « Action property … is violated ».
3. **Reproduce with the evidence, and name the cause** (the step-1 code is the diagnostic patch, uncommitted until
   the freeze):
   - `StoppedRendererRetry` alone, repeated, at 25 % and 100 % of a core;
   - the whole walk at 25 %;
   - failing those, CI's engine (Ubuntu 24.04, GTK 4.14, WebKitGTK 2.52, mutter 46) under Podman.

   The cause is what every reproduced failure records: `Cause`, `Error`, the flags, and whether `native-view` showed
   the notice.

   **Done (§ 6, runs 1 to 5 and CI 1 to 2):** none of 607 `StoppedRendererRetry` runs failed, 500 of them in CI's
   pinned image at CI's 4 vCPU with the diagnostic patch below. The cause of 50870727486 is therefore not proved; the
   evidence of step 1 is what will name it. The diagnostic patch (uncommitted, (scratch)/wc1h/diag-orig/ holds the
   files before it) is the smallest form of step 1's evidence:
   - `closeCoordinator.observe` and the probe's `observe` take a value (`func(string, any)`); every event but
     `close-failed` passes `nil`;
   - `abortLocked` records `close-failed` with `{attempt, reason, site, elapsedMs, toDeadlineMs, window, prepared,
     cuts}` (`files` dropped on 2026-12-22: no document name in the evidence), where `site` is the caller's file and
     line (`runtime.Caller(1)`, standing in for the cause constants) and `elapsedMs` runs from a new
     `closeAttempt.begun`;
   - the walk already prints the last 5 000 bytes of `events.jsonl` on a failed subtest, so a failure carries it.

   A throwaway test (deleted after the run) showed it: a renderer crash during a window close records
   `reason:crashed site:window_close.go:194 elapsedMs:0 toDeadlineMs:4999 prepared:false` with the window's cut.
   The coordinator's tests (`go test -run 'Close|WC1' ./cmd/inkwell`) pass with it.
4. **Fix by the proven cause.**

| Proven | Defect | Fix (after the model mutant that allows it fails the model) |
|---|---|---|
| (none needed) `page` + `error` + `wait`, fast (H2) | product: a stale hold fails the retry, a design flaw the model proved (`WindowCloseStaleHoldFails`, § 4); a candidate cause of 50870727486, not a proven one | in WC1h itself (item 1): a rejection is excused only when it is a superseded document save; « a retry's wait does not fail on a superseded save » reproduces the interleaving |
| « probe unanswered » after `close-failed` (H3) | a symptom: `native-state-asked`, no answer. Possible causes: the GTK main loop stalled after a retry (W-6 broken, an app that neither closes nor explains why), busy past the budget, or the call blocked inside it | where the main loop blocks (the stall's stack, then the render path), once the evidence tells which |
| « probe never asked » after `close-failed` | a symptom: the probe's stdin reader never took the command. Possible causes: an earlier `InvokeSyncWithResult` still blocked, the `commands` channel full (8 slots), the command lost | in the probe or the code that blocks it, once the evidence tells which |
| `native-state` answered, no `native-view` notice for the attempt (H4) | product: the render was never applied (`watchView` handed over no view, for example no cut for the window) | in `watchView` or `close_view_gtk.go`, at the place the evidence names |
| `prepare-send`, `detach`, `replaced` | product: the open stream across a stop | in `desktop_close.go`; an upstream Wails issue if the fault is Wails' |
| `expire` with the notice presented (H1 only) | the walk: Retry pressed on a page still draining | the witness of WC1h3 (the page reports no hold and no pending save) comes forward into WC1h |

If nothing reproduces, the evidence ships, the next CI failure names the cause, and § 8 keeps the residual. → WC1h

### WC1h2: trace validation

- The probe and the coordinator record the close machine's steps by the model's action names, with the variables
  each step sets:
  - coordinator steps: `Request`, `Authorize`, `ClockElapsed`/`Expire`, `SaveFailed`, `RendererLost`, `Force`,
    `CloseEvent`, `Render`;
  - page steps (`ClosePage`, `saveForClose`): `Prepare`, `Write`, `SaveAck`, `LaunchHandled`, `Goodbye`, `Ack`;
  - test steps: `Type`, `Crash`, `ChooseForce`.
- `scripts/wc1-trace.py` turns a walk transcript into a trace module. TLC then checks it against `WindowClose`, with
  unlogged steps allowed (Cirstea et al.).
- The walk validates each subtest's trace and requires a terminal model state.
- **Historical replay**, each trace classed conformant-but-slow or non-conformant:
  - from the walk artefacts: 50599175407 (`FullDiskRetry`), 50649762940 (`CrashedRendererForce`), 50870727486
    (`StoppedRendererRetry`);
  - 48927400879 and 48935374284 (`SAV-03b`, 12-12) kept no walk artefact. Their job logs are classed if they carry
    the events, and said not to be replayable otherwise.
- **Sensitivity:** for each fault mode (`stop`, `crash`, `hang`, `store`, `disk`), one model mutant that changes that
  mode's behaviour must reject the real trace of that mode.

### WC1h3: the walk acts on witnesses only

- Rows 3 and 4: the probe keeps no clock. `waitFor` has no bound; `durable` reports its pending waits as
  `durable-wait` events. This closes DW1b's diagnosis without a 5 s verdict.
- Row 5: the banner is read from the recorded `Render` steps.
- Rows 6 and 7: `watchSessionLogout`'s signal handling is extracted without a change of behaviour.
  `TestLogoutReplies` (synctest) proves that `QueryEndSession` is answered at once and `EndSession` at the attempt's
  resolution. The walk awaits both within the budget and logs the latency.
- Rows 8 and 9:
  - `SIGSTOP` at `Type` done and `Write` not done, by holding the autosave write (`auto` fault: `fault-held`, as
    DW1's disk hold; → WC1h3);
  - Enter only after a `state` answer that reports no close hold and no pending save wait.
- Crash, hang, store and disk are each injected at a named state: crash before `Request`; hang before `Prepare`;
  store with `Write` held; disk with `Write` held, then released into `SaveFailed`.
- WC1g's named contracts in the walk (`gnomeQueryEndSessionReply`, the `EndSession` step's `closeDeadline`) are
  superseded by the synctest proof. A row in `docs/autonomous-decisions.md` records it.

**Set aside:**
- a sleep after `SIGCONT`, or pressing Enter twice (a guess; #33174);
- raising `closeDeadline` (W-4's contract);
- accepting a failed retry (it drops R14's check);
- retrying a subtest (it hides a lost event);
- `is-web-process-responsive` as the witness (it answers a ping, it does not report a drain);
- one more per-subtest patch (the audit's chain).

## 6. Measurements so far (spec phase, unpatched tree)

These runs use `main` at 6d8441f4, without DEP5's dependency bump. Each is one `go test` under the walk's private
D-Bus and headless Mutter, through `scripts/heavy.sh` with `INKWELL_HEAVY_CPU` (DW1's mechanism). The single-case
runs use a scratch copy of `scripts/wc1-webkit.sh` that differs only in its `-run` pattern. Evidence is in
(scratch)/wc1h/run-N/.

| Run | What | CPU quota | Repeats | Result | Time |
|---|---|---|---|---|---|
| 1 | whole walk | 25 % | 2 | 24/24 subtests pass; `StoppedRendererRetry` 40.9 s and 43.3 s | 473 s per walk; 1 462 s from launch, slot wait included |
| 2 | `StoppedRendererRetry` alone | 25 % | 20 | 20/20 pass | about 45 s each; 1 330 s |
| 3 | `StoppedRendererRetry` alone | 100 % | 40 | 40/40 pass | 18–27 s each; 902 s |
| 4 | `StoppedRendererRetry` alone | 400 % (the CI runner's 4 vCPU) | 40 | 40/40 pass | about 12 s each; 897 s |
| 5 | whole walk | 400 % | 3 | 36/36 subtests pass | 73 s per walk; 268 s |
| CI 1 | `StoppedRendererRetry` alone, CI's image, diagnostic patch | 4 vCPU (`podman --cpus=4`) | 2 | 2/2 pass | about 13 s each; 69 s |
| CI 2 | `StoppedRendererRetry` alone, CI's image, diagnostic patch, `-failfast` | 4 vCPU | 500 | 500/500 pass | 11.95 s to 19.45 s (median 12.69 s, p99 18.16 s); 6 577 s |

`StoppedRendererRetry` passed 105 times out of 105, and 5 whole walks passed. At CI's rate of about 1 in 120 walks,
the expected number of failures in 105 runs is below one. These runs therefore neither reproduce the failure nor
refute a rare cause: by the rule of three, the 95 % upper bound on the local rate is 2.9 %. The local engine differs:
WebKitGTK 2.54 and mutter 51, against 2.52 and 46 on CI.

**CI's engine (runs CI 1 and 2).** The image is the one `desktop-walk` runs, `ghcr.io/oioio-space/inkwell-ci` at the
digest of `.github/ci-image-pin.env` (`aa7c769e…`, pinned 2026-12-12): Ubuntu 24.04.5, GTK 4.14.5, WebKitGTK 2.52.6,
mutter 46.2. Rootless Podman 6.2.1 runs it with the job's options (`--privileged --init --ipc=host`, uid 1001) and
the runner's size (the repository is public, so `ubuntu-24.04` has 4 vCPU and 16 GB: `--cpus=4 --memory=8g`, the
project's 8 GB cap). The worktree is mounted read-only, Go 1.27.5 and the module cache come from the host (the job's
`mise-tools` step installs them), and the entry point is `native_walk` of `scripts/wc1-webkit.sh`, extracted
verbatim, with the case's `-run` and `-failfast` ((scratch)/wc1h/wc1-ci-entry.sh, run-ci.sh). The frontend is the
instrumented build the walk embeds.
- `mutter.log` holds the marker of fact 1 1 000 times, two per run: the notices of attempts 1 and 2, as on CI before
  the failure. The engine therefore reproduces CI's presentation path.
- No run failed, so the diagnostic printed nothing. If one run in 120 failed as on CI, 500 clean runs would have a
  probability of 1.5 % ((119/120)^500); 0 in 607 bounds the rate of the case alone at 0.49 % (rule of three). The
  case alone, in CI's engine and at its CPU, fails markedly less than inside CI's walk.
- What CI had and these runs lacked: the eleven subtests before it in one mutter session (twelve notices, each with a
  mutter stacking assertion), a cold build on the runner's slower shared vCPU, and the runner's own noise. The next
  reproduction is therefore the whole walk in this image (about 75 s a walk at 4 vCPU), with the diagnostic; it is
  past this step's 2 h of machine time (1 h 51 min used). → WC1h

## 7. Gate of WC1h (`gates/WC1h.toml`) and freeze

The integrator's decision (2026-12-21): `contended` moves to WC1h3. The diagnostic must reach `main` quickly, so that
the next CI failure prints its reason, and at 1 failure in about 120 walks the contended repeat is a regression net,
not a proof. WC1h keeps its own proof. The criteria:
- `evidence`: every `abortLocked` call passes a cause constant (10 distinct), `close-failed` records a
  `closeFailure`, and `TestWC1W4FailureEvidence` passes (`-tags wc1hspec`);
- `page-error`: the eight Vitest cases pass (`WC1H_SPEC=1`); H2's fix lives in the adapter's `pendingWrites()`,
  which `saveForClose` already awaits, so no static check of the hold is needed;
- `walk-reads`: `TestWalkExitReadsEvents` passes (`-tags 'wc1native wc1hspec'`, which also compiles
  `TestWC1NativeViewEvidence`), and `scripts/wc1-webkit.sh`'s one `-run` pattern runs both with the walk's four other
  names, so CI's `desktop-walk` runs them on every push, and the probe records `native-state-asked` before its
  `InvokeSyncWithResult`. `TestWC1NativeViewEvidence` needs the walk's Mutter session,
  so its run is the candidate run's (`github`), not a local one: the local walk would cost a full walk per gate;
- `model`: `NoticePresented`, `NoticeSeenBeforeLeft`, `FailureFromCurrentHold`, `ExcusedOnlyWhenSuperseded`,
  `StaleFailsOnlyUnsuperseded` and their seven mutants are declared, the two notice properties checked in the mixed
  and crashed configurations; `scripts/wc1-tla.sh sound --timeout 240` and
  `mutants --timeout 60` pass. `--timeout N` is the suite's TLC budget: each TLC run is capped by `heavy.sh --timeout`
  with what is left, which counts from the slot's acquisition, so a wait for a slot is never counted (the first freeze
  set's bare `timeout` counted it: the criterion took 212 s at load 10 beside another worktree's `fe:check`, and a
  mutant went past 30 s once while waiting). With the fourth round's rule, `WindowClose` takes 100 s of TLC at load 2
  (1.40 M distinct states), the mutants 17 s (`gates/WC1h/FREEZE.md`; the round-3 encoding took 152 s at load 7.6); a full gate has the machine alone, so the
  budgets are about twice the quiet measurement. The runner writes its logs per worktree
  (`~/.cache/inkwell/tla/logs/<worktree>-<hash>`), so two worktrees never share them;
- `guards`: the freeze guards are gone (below);
- `inventory`, `claude-md`, `github` (G-4), `simplify-report`.

Caps: 1 300 s against `max_minutes` = 25; the model criterion has no outer timeout, by design (slot waits stay outside
the TLC budgets), and `max_minutes` bounds it. The product test of the proven cause is a criterion of a later revision,
once a failure names it (§ 8).

**Freeze guards** (RDV1's pattern), so that `main` stays green at the freeze, which commits the tests before the code:
- `TestWC1W4FailureEvidence` (`cmd/inkwell/wc1h_evidence_test.go`) is built only with the tag `wc1hspec`;
- `TestWalkExitReadsEvents` (`cmd/inkwell/wc1h_walkexit_test.go`) and `TestWC1NativeViewEvidence`
  (`cmd/inkwell/wc1h_nativeview_test.go`) only with `wc1native && wc1hspec`, so the `desktop-walk` job
  (`-tags wc1native`) does not build them;
- the Vitest cases run only with `WC1H_SPEC=1` (`it.runIf`, declared in `.env.reference` as `X04B_BENCH` is);
  « a close wait's rejection names the wait » loads `awaitCloseWaits` with a dynamic import, so `main`'s suite and
  type check do not need it; the adapter's cases use its existing API only, so on `main` the excused cases fail at
  their assertion on the interleaving.

The gate passes the tag and the variable; the implementation removes the guards and the `.env.reference` entry,
which `guards` checks. The evidence test reads the `close-failed` value as the walk does, through JSON, and refuses
unknown fields, so it pins the transcript's format and not a Go type.

**The split.** The freeze set: this plan, `gates/WC1h.toml`, `gates/WC1h/FREEZE.md`, the model
(`docs/protocol/tla/WindowClose.tla`, `WindowClose.cfg`, `WindowCloseCrashed.cfg`, `README.md`, the four mutant
cfgs), `scripts/wc1-tla.sh`, the tests (`wc1h_evidence_test.go`, `wc1h_walkexit_test.go`, `wc1h_nativeview_test.go`,
`closePage.test.ts`, `GoStorageAdapter.wc1h.test.ts`) and their guards (`.env.reference`), `PROGRESS.md`,
`docs/exigences.md`.
The implementation set: the diagnostic in `cmd/inkwell/window_close.go`, `desktop_close.go`, `main.go` and the
probe's `observe` in `wc1_native_test.go`, which the code then turns into the evidence above. Without the diagnostic,
the evidence test does not build under its tag (`observe` takes no value yet): red, under the tag only. Each
criterion's verbatim run, its exit, duration and red reason on both trees, is in `gates/WC1h/FREEZE.md`.

Order:
1. This plan and the draft. Done.
2. The model's view, cause, property and mutants. Done, revised four times on 2026-12-22 after the blind reviews:
   H2 proved as a design flaw and the superseded-save rule modelled as the code states it (fourth round: decided
   only once the later save has settled, a stalled later save ended by the deadline), 17 of 17 mutants killed,
   `model` green verbatim.
3. Step 3's reproduction with the diagnostic patch. Done without a reproduction (§ 6); the whole walk in CI's image
   remains (§ 8).
4. The freeze, red for the right reason, every command run verbatim, G-1 to G-4 `None`. Ready.
5. The code: the evidence (with `wait` and `deadlineMs`), the page's error name and wait (`awaitCloseWaits`), H2's
   fix (the superseded-save rule in `GoStorageAdapter.pendingWrites`, the late failure's log in `ClosePage`),
   `native-view` in the GTK render, `awaitExit` with its `native-state` probe and the probe's `native-state-asked`,
   the walk's `-run` pattern, the guards removed.

## 8. Residuals

- No reproduction names the cause yet (607 clean runs of the case, 500 in CI's engine): the cause of 50870727486
  stays open until the whole walk in CI's image or the next CI failure, which the evidence then explains. → WC1h
- CI's engine runs locally (§ 6) and shows fact 1's marker; the host's CPU is not the runner's shared vCPU, so a
  clean run there bounds, but does not equal, CI's rate. → WC1h
- The 12-12 `SAV-03b` failures kept no walk artefact, so their replay depends on their job logs. → WC1h2
- H2's rule may fail a retry spuriously: a failed save of D with no later save of D, because an earlier save of D
  stored the same content, is not excused (§ 5, item 1). Safe (nothing lost, the person retries) and rare; accepted
  with no follow-up fix, since excusing it would compare contents against the rule's exactness; WC1h2 watches the
  walk evidence for a close-failed whose cause is such a save. → WC1h2
