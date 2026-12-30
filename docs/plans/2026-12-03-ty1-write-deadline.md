# TY1 — a typed key reaches the document within a deadline, painted or not (standard tier, a product defect)

Place on the map (`docs/architecture/coherence.md` § 7): row « Durabilité d'une modification »; TY1 is its first step,
CodeMirror → document.

**Revised 2026-12-30** (step 1: the plan of 2026-12-03 re-read against today's code, then the blind specification
review): lines and versions refreshed; rules renamed TY1-1..TY1-7 (TY1-7, composition, is new); `afterNextPaint` tells
its winner; new tests in `editor/typingDeadline.test.ts`; mutants M8 and M9; E1 and E2 redesigned; « Guard ».

**Defect.** A typed key waits for the next paint before the editor sync writes it to Automerge. In a window that stays
visible but stops painting, the key stays in CodeMirror only (not in the document, not saved, not sent) until a blur, a
non-text key, a click, a command or the page going hidden. The 2026-11-07 design named it a « known limit »
(`docs/perf/2026-11-07-mutter-instrumentation.md:150`) without bounding it.

**Cause (proven in the code and in the pinned WebKitGTK and GTK sources).**
1. A key that only types text is held back: `update` → `schedule()` when the page is visible
   (`frontend/src/editor/amSync.ts:170-183`), and `schedule` is `requestAnimationFrame(() => setTimeout(flush, 0))`
   (`:187-191`) with **no time bound**. Other writes: content `blur`, `visibilitychange`, `pagehide`, captured non-text
   `keydown` and `pointerdown` (`:146-151,184-186`), any non-typed transaction (`:182`), `flushTyped` /
   `flushAllTyped` readers (projection drain `store/projection.ts:145-149`, `beforeCommand` `App.svelte:441`, history
   `#claim` `history.svelte.ts:405`, page save `workspace.svelte.ts:728,766`, a diagnostic reaching the Problems list
   `language/problems.svelte.ts:243`, itself delivered through `afterPaint`).
2. rAF runs only at a « rendering opportunity », which the user agent may withhold with no upper bound (HTML, « update
   the rendering », 21 December 2026 edition included). On WebKitGTK / GTK: GTK freezes its frame clock after each
   frame until the compositor's `wl_surface.frame` callback (`gdk/wayland/gdksurface-wayland.c`
   `on_frame_clock_after_paint` :443-462, thawed only in `gdk_wayland_surface_frame_callback` :270-285); WebKit sends
   `FrameDone` to the web process from `frameDone` (`UIProcess/gtk/AcceleratedBackingStore.cpp:790-793`), reached when
   GTK snapshots the view (`:890-911`, held while a GPU fence is pending, `:872`), and also for an unknown buffer
   (`:773`) and a context change (`:849`). Without it `ThreadedCompositor::frameComplete` never runs and
   `LayerTreeHost` stays `m_isWaitingForRenderer` (set `:447`, cleared `:454`), so `scheduleRenderingUpdate` only
   records the request (`LayerTreeHost.cpp:141-154`): no rendering update, no rAF. Read at 2.54.2 / 4.24.1 on
   2026-12-03, checked at WebKitGTK 2.54.5 / GTK 4.24.2 (Mutter 51.2) on 2026-12-30. The CI image's WebKitGTK is Ubuntu
   noble's, rebuilt weekly; the mechanism is engine-wide.
3. Frame callbacks can stop while the page stays « visible »: Mutter withholds them from a fully covered surface at once
   but sends the xdg `suspended` state (which WebKit maps to page visibility since 288685@main, bug 285167, RESOLVED
   FIXED, 2.48) only ~3 s later (Chromium 69f60ea, 2025-02-20; Mutter 49, Mozilla bug 2009606); a compositor or GPU
   stall never sends it. KWin keeps acknowledging frame callbacks.
4. `frontend/src/ui/afterPaint.ts` uses the same « yield after paint » pattern and *has* a 100 ms fallback (`:38-46`,
   `FALLBACK_MS` `:12`); amSync's copy does not, and the bound itself is untested. The root is one pattern written
   twice, one copy unbounded.

**How often, in the real app (measured 2026-12-30, WebKit, frames withheld, no deadline).** Two things write what waits
by chance. `update` writes it at *any* transaction that is not the typed insert, an effects-only one included
(`amSync.ts:182`): the completion's answer (~100 ms after a letter, a digit or « ! »; none after « . » or « , »), a
peer's cursor. And with autosave on, the projection reads the editor after the autosave delay (1 s by default; the
store's default is 300 ms) following a document change (`flushTyped`, `projection.ts:149`), its own write re-arming it
while keys keep coming. So a key stays indefinitely when it follows a quiet second and nothing moves the editor after
it (a last « . » after a pause): narrower than « every key », and real.

**What the person sees meanwhile.** The text on screen; « Synchronisé » stays (`net/syncIndicator.ts:39-48` compares
Automerge heads only); no unsaved dot (`projection.ts:126` reads the document unflushed) and no autosave armed
(`projection.ts:192-197`, on `change`); the history claim is postponed (`history.svelte.ts:360`, OA-2). **Loss:** none
on native close (`cmd/inkwell/desktop_close.go:34` → `saveForClose` → `flushAllTyped(true)`,
`workspace.svelte.ts:766`), page hide or reload; a crash or kill of the web process during the stall loses every
waiting key, and the peers never receive them (~3 s on GNOME occlusion, unbounded on a stall).

**Why the write waits for paint (kept).** L3 (`83fe637`, 2026-11-08): writing after the paint took the Automerge
change, its storage/sync timer and the App note chain out of the keystroke frame (warm handler −2.3 ms, cold −10.8 ms,
p < 1e-4; one change per frame). It is not a transaction boundary: any other trigger already flushes at arbitrary
moments, and the E2E3d rebase is unchanged.

**Tier: standard.** One page, one thread; `flush` and `rebaseWaiting` keep their write path, whose concurrency with
peers is proven (E2E3d T9, CL1); TY1 adds one more moment at which the existing flush runs. It is the person's own
typing on their device, not an automatic write on several devices (§0's closed list); three states (idle, waiting,
written), so no formal model.

**Requirement.** What the person typed is in the document, hence saved and sent, within 100 ms, whatever the compositor
does; a window that paints keeps the after-paint write.

**Deadline: 100 ms** (`PAINT_DEADLINE_MS`). The budget « frappe → affichage distant < 100 ms en LAN »
(`docs/engineering-principles.md:78`) holds for a window that paints; the deadline is the fallback for one that does
not. From below: above the cold pause budget (70 ms; warm frame work ≤ 16 ms, `docs/perf/native-typing.md:9-10`) and the
max-gap bounds 64-85 ms of the variant L3 kept (`mutter-instrumentation.md:140-146`), so a painting window keeps the
after-paint write. From above: the 0.1 s response limit (RAIL), a tenth of `SyncedHoldMs` (1 000 ms,
`net/syncIndicator.ts:16`), a twentieth of the claim pause (2 000 ms). It is the value `afterPaint` already ships.
Visible-page timers are not throttled.

**Helper: `afterNextPaint(run: (by: "paint" | "deadline") => void): () => void`**, in `frontend/src/ui/afterPaint.ts`
(the file already is the « yield after paint »; `history` and `language` import it). Call sites: `afterPaint`'s and
amSync's `schedule`. It arms the deadline timer and the frame → task; the first to fire clears the other and calls `run`
once with its name; the returned `cancel` voids both (a flag, so a queued task does nothing). Hidden page or no
`requestAnimationFrame`: a plain task, reported as `paint` (harmless: amSync flushes at once when hidden).

**Rules (one place each: TY1-1..TY1-3 the doc comment of `afterNextPaint`; TY1-4, TY1-5, TY1-7 amSync's).**
- **TY1-1** `afterNextPaint` runs `run` once, at the earlier of a task after the next paint and `PAINT_DEADLINE_MS`
  after the call; a hidden page: a plain task. `afterPaint`'s queue and amSync both use it; `FALLBACK_MS` goes.
- **TY1-2** A deadline, not a debounce: it counts from the batch's first waiting key; later keys join the batch and
  never push it back (continuous typing into a stalled window is written every 100 ms).
- **TY1-3** Once: the winner runs, the other is void; a flush by any other trigger, and `rebaseWaiting`
  (`amSync.ts:248`), cancel the pending `afterNextPaint`. This also fixes a defect on `main`: after another flush the
  old frame callback stays armed, and a key typed between it and its task is written by the stale task, before its own
  paint (`:187-194`). No deadline can fire between `rebaseWaiting` and the handle's write: one task.
- **TY1-4** Kept (PERF-TYPE-native): a window that paints within the deadline writes after the paint, one change per
  frame.
- **TY1-5** Every reader waiting for typed text (`whenWritten`, `whenTypedWritten`, `typingWaits` for history claim,
  presence and language service, the projection's dirty state and autosave) sees it within the deadline. The sync
  indicator is unchanged: « Synchronisé » can lag a key by ≤ 100 ms, so SI1's model is untouched.
  (`store/pendingText.ts`'s build after paint and idle is not this wait, `:276-278`.)
- **TY1-6** Observable: amSync counts its scheduled writes by winner (`typedWrites()`); `observeTypedWrites`
  (`workspace/observe.ts`, under `observing()`, called by `App.svelte` beside `observeDocText`) exposes
  `window.__inkwellTypedWrites()`. It shows which of the two wrote: what L3's gain and the deadline each rest on.
- **TY1-7** A composition (dead key, IME) does not delay the deadline, as it does not delay the paint: the text composed
  so far is written, and the composition goes on.

**Proof (gate `gates/TY1.toml`, frozen before the code).** Vitest, deterministic: fake timers and a held paint
(`requestAnimationFrame` stubbed to a queue the test releases, as `own-actor.test.ts`), real `EditorView` + `amSync`,
real `DocHandle`. Each test asserts its precondition (a frame is held, the key is not yet in the document). Titles
start with their id.

| Test | Rules | Asserts |
|------|-------|---------|
| AP1 (`ui/afterPaint.test.ts`) | TY1-1, TY1-3 | paint first → `run("paint")`, no timer left; paint held → `run("deadline")` at 100 ms, not at 99; a late paint runs nothing; `cancel` voids both; hidden page → a task, no frame asked |
| AP2 (same) | TY1-1 | `afterPaint`'s queue drains at the deadline with the paint held |
| T1 (`editor/typingDeadline.test.ts`) | TY1-1, TY1-6 | paint held, type « d »: absent at 99 ms, `typingWaits` true; present at 100 ms, one change, `whenWritten` ran, `deadline` +1. Red on `main` |
| T2 | TY1-2 | paint held, a key every 30 ms for 300 ms: every key within 100 ms of being typed, the first not before |
| T3 | TY1-4, TY1-6 | five frames of 16 ms, two keys each: written after the frame's task only, one change per frame, `deadline` 0, `paint` 5 |
| T4a | TY1-3 | stale deadline: key « a », `pointerdown` flush at 10 ms, key « b » at 95 ms: « b » absent at 100 ms, written by its own frame |
| T4b | TY1-3 | stale frame: key « a », `pointerdown` flush, the held rAF callback runs (its task not yet), key « b », the task: « b » absent. Red on `main` |
| T4c | TY1-3 | the same with a peer's change (`rebaseWaiting`) in place of the flush |
| T5 (`ui/history/own-actor.test.ts`) | TY1-5 | paint held for ever, one key: the claim lands at key + 100 ms + `CLAIM_PAUSE_MS` (on `main`: never) |
| T6 (`editor/typingDeadline.test.ts`) | TY1-5 | real amSync + `startProjection`, paint held: `onDirty(true)` at 100 ms, the file written the store's delay (300 ms) later |
| T7 (same) | TY1-7 | composition open, « é » composed, paint held: absent at 99 ms, written at 100 ms in one change, composition still open, editor state unchanged |
| E1 (`frontend/e2e/typing-deadline.spec.ts`) | TY1-5, TY1-6 | two people; Alice's page has Playwright's clock and an init script that holds `requestAnimationFrame` callbacks on a switch (replaced: the page's frames and timers, the deadline's `setTimeout` included, by the hold and the clock; the write path is the product's). She types « Bonjour » (Bob receives it), her timers run 5 s ahead (claim and autosave done, nothing left to write), frames held, one « . ». Bob receives « Bonjour . », and on Alice: held frames > 0, visible, focused, `deadline` grew. Without the deadline Bob keeps « Bonjour » (measured with M6) |
| E2 (same) | TY1-4, TY1-6 | one person, paint not held, 60 keys at 40 ms: `paint` grew, and every key is in the document (saved, reloaded, shown). No assertion on `deadline`: a wall-clock bound on a loaded runner. The gate runs both in its exclusive slot |

**Rewritten, not weakened** (titles unchanged, so E2E3d's frozen gate still names them): E2E3d-R1, T2 and T2b
(`own-actor.test.ts:160-260`) hold the paint across the claim pause, which the deadline now ends. OA-2 is exercised where
it can occur: the key is typed at `PAUSE − 50`, so the pause ends while it waits (nothing written, pause restarted); the
deadline writes it at `PAUSE + 50`; the claim lands at `2 × PAUSE + 50` (R1, T2); T2b's unwritable key fails at
`PAUSE + 50` and the owed claim still lands at `2 × PAUSE`. T2's second pause « the key still waits » is gone (TY1-1
replaces it); its rebase-in-flight half is unchanged. Kept green: every other `amSync`, `afterPaint`, history, store,
preview and language-client test. Not in the gate, run by `github`: the rest of the suite and the `collab`, `save`,
`history` specs; netsim is the push's.

**One pattern (criterion `once`).** `requestAnimationFrame(() => setTimeout(` is left in `ui/afterPaint.ts` and in
`ui/command/Palette.svelte:66`, which measures the paint itself (`performance.measure`): a deadline would falsify it.
The product's other frame callbacks (`App.svelte:153-155`, `setup.ts:248`, `Sheet.svelte:154`, `pendingText.ts:28`, the
shell and grid layout reads) do not write the person's text after a paint.

**Code mutants** (`frontend/src/editor/typing-deadline.mutants.toml`), each killed by its rule's test: M1 amSync without
deadline (as `main`) → T1; M2 the deadline re-armed at each key → T2; M3 a flush does not cancel → T4a/T4b; M4 the
deadline at 0 → T3; M5 cancelled or run work runs → AP1; M6 the helper without deadline → AP1/AP2; M7 every write
counted as `paint` → T1; M8 `rebaseWaiting` does not cancel → T4c; M9 the deadline refused (re-armed) during a composition → T7.

**Performance** (method v2, rule 8). One `mise run perf:type-native` run on the candidate is recorded in the block's
report. Expected: no change beyond noise (one timer and one closure per batch); the run is what confirms it.

## Guard

`gate-guard` raises five findings on the witness, against `main` and against the freeze base alike. Its ids bind file
contents, so they are computed on the final code, and the integrator writes the overrides, with this section as their
decision, before `--rehearse`.

| File | Finding | Reason |
| --- | --- | --- |
| `frontend/src/editor/amSync.ts` | timeout removed: `requestAnimationFrame(() => setTimeout(this.flush, #));` | the unbounded wait gains a bound: it goes through `afterNextPaint` |
| `frontend/src/ui/afterPaint.ts` | rewritten: `requestAnimationFrame(() => setTimeout(run, #));` | the frame → task moves into `afterNextPaint`, unchanged |
| `frontend/src/ui/afterPaint.ts` | rewritten: `const fallback = setTimeout(run, FALLBACK_MS);` | the same 100 ms, now `PAINT_DEADLINE_MS` in `afterNextPaint` |
| `frontend/src/ui/afterPaint.ts` | rewritten: `clearTimeout(fallback);` | the timer is cleared by `afterNextPaint`'s winner and `cancel` |
| `frontend/src/ui/afterPaint.ts` | rewritten: `setTimeout(drain, #);` | the drain's own yield, rewritten around the helper; no delay changes |

The first rehearsal added a sixth kind of finding: the runner's rule FR1-4 (`scripts/gate.py`) read the base's
red `e2e` (exit 1 before any `heavy.sh --exclusive` call) as « a measurement without the exclusive lock ». TY1 corrects
the rule at its root, one predicate for both sites (`unlocked_measurement`: a record without the lock; with no record,
a green exit, or a command that does not name `heavy.sh --exclusive`, the E2E4f2 shape, a runner problem; a red exit
with no record is accepted only when the command names `heavy.sh --exclusive`, and is then judged by `red_because`),
with tests FR1-4b and FR1-4c in `scripts/gate_rehearse_test.py` and the run site in `scripts/gate_resume_test.py`; the
guard's findings on these three files are overridden with this section as their decision.

**Set aside.** Each key written at once (loses L3's gain); `requestIdleCallback` + `timeout` (not in WebKitGTK); Wails
window events (blur and `visibilitychange` already flush; a stall sends none); stall detection from frame timestamps
(the same bound, less simple); the indicator reading `typingWaits` (SI1's complete-tier model for a ≤ 100 ms lag).

**Files.** `frontend/src/ui/afterPaint.ts`, `frontend/src/editor/amSync.ts`, `workspace/observe.ts`, `App.svelte`, the
tests, spec and catalogue above; `docs/ux/elements/static.json` (line numbers of `App.svelte`, regenerated by
`node scripts/ux_elements.mjs --write`); `docs/perf/2026-11-07-mutter-instrumentation.md` (the « Known limit » closed);
`PROGRESS.md` (TY1 done); `docs/exigences.md` (« où » of the WC1 line, whose « keep the last edits » TY1 bounds outside
a close).

**Sources.** HTML « update the rendering », https://html.spec.whatwg.org/multipage/webappapis.html#update-the-rendering ;
WebKit tags `webkitgtk-2.54.2` and `2.54.5` (`ThreadedCompositor.cpp`, `LayerTreeHost.cpp`,
`AcceleratedBackingStore.cpp`); GTK tags `4.24.1` and `4.24.2` (`gdk/wayland/gdksurface-wayland.c`); WebKit bugs 285167 (suspended →
visibility, PR 38717) and 260478 (`requestIdleCallback` on GTK); Chromium 69f60ea; Mozilla bug 2009606;
https://developer.chrome.com/blog/timer-throttling-in-chrome-88 ; https://web.dev/articles/rail ;
https://playwright.dev/docs/clock ; in the repo: `ui/afterPaint.ts`, the E2E3d plan, `@codemirror/view` 6.43.15
(`compositionStarted`, read by T7 and M9).
