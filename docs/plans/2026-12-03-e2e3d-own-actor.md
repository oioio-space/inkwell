# E2E3d — my own typing is never someone else's (standard tier, a product defect in the history, HIS-04)

**Defect.** When the claim timer (`CLAIM_PAUSE_MS` = 2 s, CL1 C-3) fires while a typed key still waits for the paint in
the editor sync, the person's own line is marked in their margin and named « Quelqu'un ».

**Cause (proven in the code and in the pinned Automerge source).**
1. The claim is written at the pause, unconditionally: `#settle("pause")` → `#claim` → `claimActor`
   (`frontend/src/ui/history/history.svelte.ts:263-280,303-313`, `frontend/src/history/people.ts:81-98`), an unscoped
   `handle.change` under this device's actor *X*. Nothing checks whether typing waits (`amSync.ts:145-147`).
2. The claim's `change` event reaches the editor sync with a key pending: `onChange` → `rebaseWaiting`
   (`frontend/src/editor/amSync.ts:211-226`), which writes the key with `A.changeAt(doc, reconciledHeads, …)`
   (`:234-256`); `reconciledHeads` predates the claim.
3. Automerge cannot put that change under *X*: « all changes by a given actor ID are expected to be sequential »
   (`@automerge/automerge` 3.5.0 `dist/mjs/index.d.ts:188-190`), and *X*'s latest change (the claim) is not in those
   heads. `changeAt` isolates (`dist/mjs/implementation.js:410-416`); `isolate_actor` then picks
   `with_concurrency(1)` of *X* (automerge-rs tag `js/automerge-3.5.0`, `rust/automerge/src/automerge.rs:1248-1281`):
   the actor `13b22309` ‖ LEB128(level) ‖ *X* (`rust/automerge/src/types.rs:23,78-85`; unchanged on `main`, read
   2026-12-03). A peer's change alone never forks: *X*'s previous write is in `reconciledHeads`.
4. The history reads raw change actors (`frontend/src/history/log.ts:52-66` `stepsOf`): `mine` is
   `myActors.has(actor)` (`people.ts:63`), no claim names the derived actor (`people.ts:55`, « Quelqu'un »), the
   grouping takes it for another person (`log.ts:205-208`), and `#wroteHere` (`history.svelte.ts:258-260`) does not see
   it as this device's write (C-1).

So there are two faults, not one: the claim breaks C-3 (a waiting key *is* typing), and the history does not know that
an isolated actor is its base's. The second is a class, not this race: `integrate` (`frontend/src/store/merge.ts:354-363`,
an outside edit of the file, written at the stale `base` by design) and two editors on one handle fork the same way.

**Why not the fix first proposed** (« mine follows every actor this page commits under, from `amSync`, each claimed »):
a page-local set misses `integrate`, and other peers never see it, so they still show « Quelqu'un » (U12 broken for
them); « each claimed » cannot be written — an unscoped claim always goes under *X*, and writing under the derived actor
needs a contrived `changeAt`. **Chosen:** the derived actor's id *contains* its base, so authorship is derived from the
id, the same on every peer, retroactively for documents that already hold such changes, without a format change.
Threat model: a peer may forge `13b22309`‖n‖*X*. It gets a fresh seq space (no seq collision with *X*'s chain), and
after OA-1 its changes count as mine and are hidden from my margin. A peer writing directly under *X* gets the same
(actor ids are self-asserted, a claim is « the word of that device »): no power beyond writing under *X*. Also set aside: serialising every local write behind the typing (each
writer must remember, CL1 option A's flaw); transforming waiting edits through the incoming diff (operational
transformation, which `changeAt` exists to avoid).

**Rules (one place each: OA-1 the doc comment of `authorActor` in `log.ts`; OA-2/OA-3 the doc comment of `#settle`).**
- **OA-1** The author of a change is `authorActor(change.actor)`: an actor `13b22309` ‖ LEB128(n ≥ 1, ≤ 10 bytes) ‖ *B*,
  *B* non-empty, is *B*; any other string is itself. The format is internal to automerge-rs (`pub(crate)`); stored
  documents keep 3.5.0's ids forever, so `authorActor` accepts this format permanently, even if an upgrade adds
  another (D1 fails on an upgrade that changes it; a new format is then added, this one never removed). Every reader of
  change authorship goes through it: `stepsOf` (hence sessions, claims, `authorBook`, the margin) and `#wroteHere`
  (C-1). **Both sides are compared through it:** `myActor` and `myActors` are mapped by `authorActor` too
  (`#wroteHere`, `authorBook`'s `mine`, `personOfMine`), so a random actor that happens to start with `13b22309`
  (probability 2^-32) is still the same person as its own changes.
- **OA-2** (C-3 made exact) A key waiting in an editor of the handle is typing: when the pause ends while one waits,
  nothing is written and the pause restarts; the claim lands `CLAIM_PAUSE_MS` after the key's write. New export
  `typingWaits(handle)` in `amSync.ts` reads `Waiting.waiting` (`amSync.ts:145-147`: a key pending *or* a rebase in
  flight, both typing not yet in the document); `whenWritten` reuses it.
- **OA-3** A claim written without a pause (leaving the document or the page, a new name) writes the waiting typing
  first (`flushTyped`, in `#claim`): its heads hold every key typed before it, whatever the order of the listeners.
- **OA-4** Kept: a peer's change while a key waits is rebased under *X* (no isolated actor).
- **OA-5** The E2E3j note « a dependency already an ancestor, a change written at out-of-date heads, the same
  `changeAt` path »: **not** that path. A scoped change's deps are its heads exactly (antichain); the extra dependency is
  added only on the unscoped path, *X*'s previous change when it is not a head (`automerge.rs:546-556`, E2E3j-D1). Both
  changes were written at current heads under their own actor. Harmless; the note closes here.

**Proof (gate `gates/E2E3d.toml`, frozen before the code).** Vitest, deterministic: fake timers and a held paint
(`requestAnimationFrame` stubbed to a queue the test releases), real `EditorView` + `amSync`, real `HistoryState`, real
`DocHandle`s. `log.test.ts` (D1, T4, P1, T5, T6), new `frontend/src/ui/history/own-actor.test.ts` (R1, T2, T2b, T3,
T7), `amSync.test.ts` (T9). Every test asserts its precondition (non-vacuous): the key is not in the document when the
pause ends.

| Test | Asserts |
|------|---------|
| D1 | Automerge 3.5.0: `changeAt` at heads without *X*'s latest change commits under `"13b2230901" + X`, deps exactly those heads; a second stale `changeAt`, with the level-1 actor's latest change also outside the heads, under `"13b2230902" + X`; with *X*'s latest in the heads, under *X* |
| R1 | the race: no actor but *X* in the document, the claim at key write + pause, every session `mine` and named, no margin mark (red on `main`) |
| T2 | OA-2: nothing written when the pause ends with a key waiting; the claim exactly `CLAIM_PAUSE_MS` after the key's write; `typingWaits` is true while a rebase is in flight (a peer's change with a key waiting, read from a change listener before the handle runs the write) |
| T2b | OA-2, C-5: the waiting key cannot be written (the editor ahead of the document, as amSync's « rebase cannot write » test): the owed claim still lands a pause later |
| T3 | OA-3: `pagehide`, `detach()`, `renamed()` with a key waiting: key change then claim, the claim's deps reach the key, no isolated actor; history attached before and after the editor |
| T4 | OA-1: levels 1, 127, 128, 300 map to *B*; a plain actor, the bare prefix, a truncated LEB128, an empty *B* map to themselves; a device whose own random actor starts with `13b22309`: its changes are mine and one person with it |
| P1 | OA-1, fast-check: `authorActor(derive(n, b)) === b`, `n` drawn over 1..2^20 with values ≥ 128 forced in (multi-byte LEB128); identity on every actor without the prefix |
| T5 | OA-1: *X*'s change isolated by a real `changeAt` at stale heads (as `integrate`): one session with *X*'s edits around it, `mine`, named by *X*'s claim, unmarked |
| T6 | OA-1: a peer receiving that document names it with *X*'s claim, in *X*'s session |
| T7 | OA-1, C-1: an isolated change of this device re-arms the pause (claim at its time + pause, not earlier) |
| T9 | OA-4: a peer's change while a key waits: the key's change is under *X* |

Kept green: every CL1, E2E3j and amSync test (`src/history`, `src/ui/history`, `src/editor/amSync.test.ts`); CL1 C-4 on
the real stack (netsim scenario 8, editor variant, two seeds), since OA-2 moves when a claim is written.

**Code mutants** (catalogue `frontend/src/history/own-actor.mutants.toml`, format of `claim-session.mutants.toml`), each
killed by its rule's test: M1 `authorActor` returns its input → T4/P1/T5/T6; M2 a one-byte level (no LEB128
continuation) → T4/P1; M3 `stepsOf` keeps the raw actor → T5/T6; M4 `#wroteHere` on the raw actor → T7; M5 the pause
writes while typing waits → R1/T2; M8 `typingWaits` always false (`amSync.ts`) → R1/T2; M6 the pause with typing waiting returns without re-arming → T2b; M7 `#claim`
without writing the waiting typing first → T3.

**E2E.** No new spec: the race is one frame wide and its cheapest faithful layer is the Vitest above (real Automerge,
editor sync and history; only time is controlled). WebKit runs `history.spec.ts` (HIS-04, E2E3j-E1) and
`ex0b1.spec.ts` once, retries 0, as non-regression.

**Files.** `frontend/src/history/log.ts` (`authorActor`, `stepsOf`), `frontend/src/editor/amSync.ts` (`typingWaits`),
`frontend/src/ui/history/history.svelte.ts` (`#wroteHere`, `#settle`, `#claim`), the tests and catalogue above;
`PROGRESS.md` (E2E3d done, the E2E3j note closed by OA-5); `docs/exigences.md` (HIS-04 line).

**Seen in passing (not E2E3d, to file).** `watchHeadings` (`frontend/src/history/normalize.ts:71-79`) returns when
`patchInfo.source === "change"`, which automerge-repo 2.5.6 always sets (`dist/DocHandle.js:214`, CL1's finding): the
X-04 heading correction never runs in the app. Its fix must also read authors through `authorActor`
(`normalize.ts:35-37`). → X04b. Also open: a key waits for `requestAnimationFrame`; a visible window that stops
painting keeps it out of the document (and of the peers) until a blur, key or click. → TY1

**Sources.** automerge-rs `js/automerge-3.5.0` (`automerge.rs` `isolate_actor`, `transaction_args`; `types.rs`
`with_concurrency`), https://github.com/automerge/automerge; installed `@automerge/automerge` 3.5.0 and
`@automerge/automerge-repo` 2.5.6; `changeAt` docs https://automerge.org/automerge/api-docs/js; prior art
`@automerge/automerge-codemirror` 0.2.0 (`codeMirrorToAm.js`: writes each transaction at once, never held back, so it
never isolates); CL1 plan `docs/plans/2026-11-15-cl1-claim-on-local-edits.md`; E2E3j plan.
