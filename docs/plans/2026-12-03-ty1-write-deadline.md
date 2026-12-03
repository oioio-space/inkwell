# TY1 — a typed key reaches the document within a deadline, painted or not (standard tier, a product defect)

**Defect.** A typed key waits for the next paint before the editor sync writes it to Automerge. In a window that stays
visible but stops painting, the key stays in CodeMirror only — not in the document, not saved, not sent — until a blur,
a non-text key, a click, a command or the page going hidden. The 2026-11-07 design named it a « known limit »
(`docs/perf/2026-11-07-mutter-instrumentation.md:150`) without bounding it.

**Cause (proven in the code and in the pinned WebKitGTK and GTK sources).**
1. A key that only types text is held back [TY1]: `update` → `schedule()` when the page is visible
   (`frontend/src/editor/amSync.ts:167-176`), and `schedule` is `requestAnimationFrame(() => setTimeout(flush, 0))`
   (`:181-185`) with **no time bound**. Other writes: content `blur`, `visibilitychange`, `pagehide`, captured
   non-text `keydown` and `pointerdown` (`:142-147,178-180`), any non-typed transaction (`:176`), `flushTyped` /
   `flushAllTyped` readers (projection drain `store/projection.ts:110-135`, `beforeCommand` `App.svelte:335`, history
   `#claim`, page save `workspace.svelte.ts:467-487`, a diagnostic reaching the Problems list
   `language/problems.svelte.ts:224`, itself delivered through `afterPaint`).
2. rAF runs only at a « rendering opportunity », which the user agent may withhold with no upper bound (HTML,
   « update the rendering »). On WebKitGTK 2.54.2 / GTK 4.24.1 (Fedora 45, as installed) the chain is: GTK freezes its
   frame clock after each frame until the compositor's `wl_surface.frame` callback (`gdk/wayland/gdksurface-wayland.c`
   `on_frame_clock_after_paint` :443-462, thawed only in `gdk_wayland_surface_frame_callback` :270-286); WebKit sends
   `FrameDone` to the web process only when GTK snapshots the view (`UIProcess/gtk/AcceleratedBackingStore.cpp:890-898`,
   also held while a GPU fence is pending, :872); without it `ThreadedCompositor::frameComplete` never runs (:680-704)
   and `LayerTreeHost` stays `m_isWaitingForRenderer`, so `scheduleRenderingUpdate` only records the request
   (`LayerTreeHost.cpp:141-154,438-458`): no rendering update, no rAF.
3. When frame callbacks stop while the page stays « visible »: Mutter withholds them from a fully covered surface at
   once but sends the xdg `suspended` state (which WebKit maps to page visibility since 288685@main, WebKit bug 285167,
   2.48) only ~3 s later (Chromium commit 69f60ea, 2025-02-20; « a short timeout » in Mutter 49, Mozilla bug 2009606);
   a compositor or GPU stall never sends it. KWin keeps acknowledging frame callbacks (no defect there).
4. `frontend/src/ui/afterPaint.ts` uses the same « yield after paint » pattern and *has* a 100 ms fallback (`:38-46`);
   amSync's copy does not. The root is one pattern written twice, one copy unbounded (and the bound itself is untested:
   `afterPaint.test.ts` has no fallback case).

**What the person sees meanwhile.** The text on screen; « Synchronisé » stays (`net/syncIndicator.ts:39-48` compares
Automerge heads only); no unsaved dot (`projection.ts:110` `textDirty` reads the document unflushed; `App.svelte:200`)
and no autosave armed (`projection.ts:175`, on `change`); the history claim is postponed while the key waits
(`history.svelte.ts:298`, OA-2). **Loss:** none on native close (`events.Common.WindowClosing` hook
`cmd/inkwell/desktop_close.go:34` → `saveForClose` → `flushAllTyped(true)`, `workspace.svelte.ts:487`), page hide or
reload; a crash or kill of the web process during the stall loses every waiting key (they exist only in CodeMirror),
and the peers never receive them — over ~3 s on GNOME occlusion, unbounded on a stall.

**Why the write waits for paint (kept).** L3 (`83fe637`, 2026-11-08): writing after the paint took the Automerge
change, its storage/sync timer and the App note chain out of the keystroke frame — warm handler −2.3 ms, cold −10.8 ms
(p < 1e-4), one change per frame (`mutter-instrumentation.md:150`). It is not a transaction boundary: any other trigger
already flushes at arbitrary moments, and the E2E3d rebase is unchanged.

**Tier: standard.** One page, one thread; the write path (`flush`, `rebaseWaiting`) is unchanged and its concurrency
with peers is already proven (E2E3d T9, CL1); TY1 only adds one more moment at which the existing flush runs. It is the
person's own typing on their device, not an automatic application write on several devices (§0's closed list); three
states (idle, waiting, written), so no formal model. Plan reviewed before the gate freezes (method v2, rule 4).

**Requirement.** What the person typed is in the document — hence saved and sent — within 100 ms, whatever the
compositor does; a window that paints keeps the after-paint write.

**Rules (one place each: TY-1..TY-3 the doc comment of `afterNextPaint` in `ui/afterPaint.ts`; TY-4, TY-5 amSync's).**
- **TY-1** `afterNextPaint(run): cancel` runs `run` once, at the earlier of a task after the next paint
  (`requestAnimationFrame` → `setTimeout 0`) and `PAINT_DEADLINE_MS` = 100 after the call; a hidden page: a plain task.
  `afterPaint`'s queue and amSync's `schedule` both use it (one implementation, one constant; `FALLBACK_MS` goes).
- **TY-2** A deadline, not a debounce: a batch's deadline counts from its first waiting key; later keys join the batch
  and never push it back (continuous typing into a stalled window is written every 100 ms).
- **TY-3** Once: whichever wins runs, the other is void; a flush by any other trigger, and `rebaseWaiting` (`:242`,
  which takes the waiting edits), cancel the pending `afterNextPaint` (amSync keeps the `cancel` in place of
  `scheduled`). This also fixes a defect on `main`: after another flush the old frame callback stays armed, and a key
  typed between that frame's rAF callback and its `setTimeout 0` task is written by the stale task, before its own
  paint (`:181-188`: `flush` clears `scheduled`, never the callback). No deadline can fire between `rebaseWaiting` and
  the handle's write: both run in the same task (the write is done when the peer's `handle.update` returns,
  `own-actor.test.ts:222-231`), and timers run only between tasks.
- **TY-4** Kept (PERF-TYPE-native): a window that paints within the deadline writes after the paint, one change per
  frame. 100 ms exceeds the worst allowed painted key (cold, none > 70 ms, `docs/perf/native-typing.md:9-10`) and stays
  within the 0.1 s response limit (RAIL); visible-page timers are not throttled (WebKit, Chrome: hidden pages only).
- **TY-5** Every reader waiting for typed text — `whenWritten`, `whenTypedWritten`, `typingWaits` (history claim,
  presence, language service), the projection's dirty state and autosave — sees it within the deadline. The sync
  indicator is not changed: its « Synchronisé » can lag a key by ≤ 100 ms, a tenth of its own 1 s hold
  (`SyncedHoldMs`), so SI1's model is untouched.
- **TY-6** Observable: amSync counts its scheduled writes by winner (`paint`, `deadline`); e2e builds expose them as
  `window.__inkwellTypedWrites()` under `observing()` (`workspace/observe.ts:13-14`, as `__inkwellClaims`). In a
  painting page `deadline` stays 0 — the measure that L3's gain survives (TY-4).

**Proof (gate `gates/TY1.toml`, frozen before the code).** Vitest, deterministic: fake timers and a held paint
(`requestAnimationFrame` stubbed to a queue the test releases, as `own-actor.test.ts:33-36,146`), real `EditorView` +
`amSync`, real `DocHandle`. Each test asserts its precondition: the page is `visible`, a frame is held, the key is not in
the document just before the deadline.

| Test | Asserts |
|------|---------|
| AP-1 (`afterPaint.test.ts`) | TY-1/TY-3 on the primitive: paint then task wins when it comes first (deadline timer cleared, `vi.getTimerCount()` 0); deadline wins with the paint held; `run` once when both fire; `cancel` voids both; hidden page → task. Also `afterPaint`'s queue drains at the deadline with the paint held |
| T1 (`amSync.test.ts`, red on `main`) | TY-1, TY-6: paint held forever, type « d »: absent at 99 ms, `typingWaits` true; present at 100 ms, one change, `whenWritten` callback ran, counter `deadline` 1 |
| T2 | TY-2: paint held, a key every 30 ms for 300 ms: the first key written at 100 ms, every key within 100 ms of being typed |
| T3 | TY-4, TY-6: paint every 16 ms: absent before each frame's task, present after, one change per frame, no deadline timer left, counter `deadline` 0 |
| T4a | TY-3, stale deadline: key « a », `pointerdown` flush at 10 ms, key « b » at 95 ms, paint held until 110 ms: « b » absent at 100 ms, written by its own frame |
| T4b | TY-3, stale frame callback (red on `main`): key « a », `pointerdown` flush, the held frame released (its rAF callback runs, its task not yet), key « b », then the task: « b » absent, written after its own frame |
| T4c | TY-3: a peer's change while a key waits (`rebaseWaiting`), then key « c » before the old frame's task: « c » not written by it; no deadline timer left after the rebase |
| T5 (`own-actor.test.ts`) | TY-5: paint held forever, one key: the claim lands at key + 100 ms + `CLAIM_PAUSE_MS` (on `main`: never) |
| T6 (`projection.test.ts`) | TY-5: real amSync + `startProjection`, paint held: `onDirty(true)` at 100 ms, the file written at 100 ms + save delay |
| E1 (new `frontend/e2e/typing-deadline.spec.ts`, rule 5) | real path, two people as `collab.spec.ts`, a text without Typst diagnostics: Alice's context gets an init script whose switch holds every `requestAnimationFrame` callback — amSync's and `afterPaint`'s queue alike (the compositor withholding frames; nothing of the tested path is replaced). Editor focused, hold on, `page.keyboard.type("x")` only (no actionability wait). Bob's editor shows « x » within 1 000 ms of the key (`expect.poll`, 20 ms interval) — below the 2 s claim pause, so no claim path can pass it. Read back on Alice: held frames > 0, `visibilityState` visible, no blur, Problems list empty (no diagnostic flushed), `__inkwellTypedWrites().deadline` ≥ 1. Red on `main` (no deadline; the counter absent). WebKit, retries 0 |
| E2 (same spec) | TY-4/TY-6, the kept L3 gain: one person, paint not held, 60 keys at 40 ms through `page.keyboard`: every key in the document, `__inkwellTypedWrites()` `paint` ≥ 1 and `deadline` 0. Run in the gate's exclusive slot (a frame over 100 ms on a loaded machine is the environment, not a pass/fail of the code). The native PERF-TYPE run stays the next scheduled performance measure, not gating (it needs the idle graphical host and exceeds the 45 min cap) |

**Rewritten, not weakened** (titles unchanged, so E2E3d's frozen gate still names them): E2E3d-R1, T2 and T2b
(`own-actor.test.ts:160-252`) hold the paint 0.8–2.3 s across the claim pause, which the deadline now ends. OA-2 still
holds and is exercised where it can occur: the key is typed at `PAUSE − 50`, so the pause ends while it waits (nothing
written, pause restarted); the deadline writes it at `PAUSE + 50`; the claim lands at `PAUSE + 50 + PAUSE` (R1, T2);
T2b's unwritable key fails at `PAUSE + 50` and the owed claim still lands at `2 × PAUSE`. T2's second pause « the key
still waits » is gone (impossible now; TY-1 is its replacement). T2's rebase-in-flight half is unchanged.
`heading-watch.test.ts:30-127` uses the same rig but advances 0 ms between key and paint: unaffected. Kept green: every
other `amSync`, `afterPaint`, `own-actor`, CL1, projection and preview/LSP client test (`afterPaint`'s callers);
`collab.spec.ts`, `save.spec.ts` and `history.spec.ts` on WebKit once; netsim scenario 8 (editor variant, two seeds),
since claims now land up to 100 ms after a key in a window that does not paint.

**Code mutants** (catalogue `frontend/src/editor/typing-deadline.mutants.toml`, format of `src/history/claim-session.mutants.toml`),
each killed by its rule's test: M1 amSync's `schedule` without deadline (as `main`) → T1/T5/T6 (and E1); M2 the deadline
re-armed at each key → T2; M3 a flush or `rebaseWaiting` does not cancel the pending `afterNextPaint` (stale
deadline *and* stale frame callback) → T4a/T4b/T4c; M4 the deadline as a plain
`setTimeout 0` (write before the paint) → T3/E2; M5 no `ran` guard (runs twice) → AP-1; M6 `afterPaint` without
deadline → AP-1; M7 the counter credits every write to `paint` → T1.

**Set aside.** Each key written at once (loses L3's gain); `requestIdleCallback` + `timeout` (not in WebKitGTK);
Wails window events (blur and `visibilitychange` already flush; a stall sends none); stall detection from frame
timestamps (Chromium's timer: the same bound, less simple); the indicator reading `typingWaits` (SI1's complete-tier
model for a ≤ 100 ms lag).

**Files.** `frontend/src/ui/afterPaint.ts` (`afterNextPaint`, `PAINT_DEADLINE_MS`), `frontend/src/editor/amSync.ts`
(`schedule`, `flush`, doc comment), the tests, spec and catalogue above; `docs/perf/2026-11-07-mutter-instrumentation.md`
(the « Known limit » closed by TY1); `PROGRESS.md` (TY1 done); `docs/exigences.md` (« où » of the WC1 line, whose « keep the last edits » TY1 bounds outside a close).

**Sources.** HTML « update the rendering » (rendering opportunity), https://html.spec.whatwg.org/multipage/webappapis.html#update-the-rendering ;
WebKit tag `webkitgtk-2.54.2` (`ThreadedCompositor.cpp`, `LayerTreeHost.cpp`, `AcceleratedBackingStore.cpp`); GTK tag
`4.24.1` (`gdk/wayland/gdksurface-wayland.c`); WebKit bugs 285167 (suspended → visibility, PR 38717) and 260478
(`requestIdleCallback` on GTK); Chromium 69f60ea (Mutter: frame callbacks withheld at once, suspended ~3 s later);
Mozilla bug 2009606 (Mutter 49); https://developer.chrome.com/blog/timer-throttling-in-chrome-88 ;
https://web.dev/articles/rail ; in the repo: `ui/afterPaint.ts`, the E2E3d plan.
