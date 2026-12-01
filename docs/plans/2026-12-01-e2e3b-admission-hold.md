# E2E3b — a message whose admission is not yet decidable is held, then judged (complete tier)

Tier: **complete** (bytes from a peer and their admission, §4.10, §9.4). Cross-family review before the freeze (Gemini).

## Defect, and its proven cause

E2E3's triage (PROGRESS.md, E2E3) counts 6 WebKit first-attempt failures of class A (PRV-108 ×3, PRS-37, SHEET-MU-01,
ZZ-1): the guest's indicator stays « Vérification… » while the host shows « Synchronisé ». The first kept trace (ZZ-1,
GitHub run 46593596911, E2E3a) proves the cause:

1. At a join the host sends its sync for a variant `V` both devices already hold with equal heads (08.170).
2. The guest's admitted set (`frontend/src/net/scope.ts`, `AdmittedSet`) holds the root at once (`setRoot`) but adds
   the root's variants only after the root is loaded and read (`workspace.svelte.ts` `open()`: `repo.find(root)`, then
   `refresh`). In that window `parsePeerMessage` (`admission.ts:153-159`) returns nothing for `V`, and the adapter
   drops it as « invalid peer message » (`WailsNetworkAdapter.ts`, `#receiveMessage`): not held, never replayed
   (08.224, the guest's only drop).
3. The guest's own sync for `V` (09.199) marks `V` « nothing heard » (`#shared`); the host, whose Automerge sync state
   has its heads unchanged, a reply given, and the guest's heads equal to its own, has nothing to send
   ([automerge `sync.rs`](https://github.com/automerge/automerge/blob/main/rust/automerge/src/sync.rs)
   `generate_sync_message`), so nothing about `V` ever comes back. `syncIndicator.ts:42-43` keeps « checking ».

The model `docs/protocol/tla/AdmissionHold.tla` (README « AdmissionHold ») reproduces it: today's rule
(`DropUndecided`) violates `EventuallySynced` with exactly this trace.

## Rule (amends spec §9.4 step 2 and its overflow paragraph)

Revised after the cross-family reviews of rounds 1 and 2 (Gemini, `gates/E2E3b/REVIEW.md`).

- **AH-1** A `sync`, `request` or `doc-unavailable` message, fully validated (sender, target, document id, data), for
  a document absent from the admitted set while that set is not yet **known** is **undecided**: held, not refused. An
  `ephemeral` message for a document not admitted is dropped at once, before any rate budget is spent.
- **AH-2** Once the set is known, every held message is judged: admitted → delivered when its document is ready (the
  existing hold keeps it until then), never admitted → dropped without answer, counted `not admitted`, its bytes
  released. Only a delivered message counts as received (`syncRecv`). A message refused while the set is already
  known is dropped at once, counted « invalid peer message » as today; « not admitted » counts held ones refused.
- **AH-3** One hold queue per peer (§9.4's) with three bounds: 4 messages per document, 8 MiB per peer counting each
  message at least 1 KiB (an empty message costs the floor), and 4 × 257 messages per peer (the admitted set holds at
  most 257 documents). An overflow empties the queue and resets the peer with the existing doubling cooldown (30 s to
  600 s); held messages never outlive their peer's session.
- **AH-4** Order per (peer, document): when a frame arrives for a (peer, document) that has held messages, the
  decidable ones among them are judged first (delivered or refused, in order); the frame is delivered directly only if
  none is left held, else it is held behind them. Judging also runs in the scope change's own task (the `AdmittedSet`
  listener drains) and when the loader makes a document ready.
- **AH-5** The set starts not known. It becomes known after the first reading of the epoch's root, or as soon as no
  root will be read in this epoch: the open fails, the start ends without opening a root (a pending join, no current
  project, a root to replace), or the workspace stops — known with the root only, or empty. A late failure of an older
  open never settles a newer epoch (`settle(epoch)`).
- **AH-6** An epoch change (a new root) drops what is held and what was heard, and restarts the sync sessions of the
  announced peers (as a re-arrival, announcing the new project: `setProject` before `setRoot`), so a document both
  already hold with equal heads is offered again.

## Design

- `AdmittedSet`: `known` (false at first and after `setRoot`, true after the first `refresh` of that root or
  `settle(epoch)` for the current epoch only); `refresh` accepts a missing document. Both notify their listeners.
  `openScope(admitted, url, find)` (new, `net/scope.ts`): `setRoot`, `find`, then `refresh` or, on failure,
  `settle` of that epoch — the one place `workspace.open()` loads a root's scope, so its rule is unit-tested.
- `parsePeerMessage(payload, ctx)` gets `ctx.known`; it returns `{ message, undecided }`: `undecided` only for `sync`,
  `request`, `doc-unavailable` after every other check, never for `ephemeral` (dropped when not admitted).
- `Admission.hold`: the three bounds of AH-3 (the per-document count kept per (peer, document), not by scanning);
  `Admission.drain(peer, judge)` returns the messages to deliver and the refused ones (bytes released), keeping the
  queue's order per document; `Admission.holds(peer, doc)` tells AH-4's check.
- `WailsNetworkAdapter`: holds undecided messages; on a frame for a held pair, drains that pair's decidable messages
  first, then delivers only if nothing is left held; bumps `syncRecv` on delivery; `drain()` judges;
  `scopeChanged()` also restarts the announced peers' sessions (AH-6).
- `bindScope(admitted, adapter)` (new, in `net/`): the listener `workspace.svelte.ts` installs first (before the
  repo's share refresh and the loader) and removes on `stop()` — on an epoch change `scopeChanged()`, then `drain()`.
  `workspace.svelte.ts` calls `setProject` before `setRoot`, and `settle` on every start exit that opens no root.

Out of scope (→ E2E3 residuals): a variant created after the set is known whose sync precedes the root's change; the
bounded stall (up to 20 s) when repeated epoch changes spend the host's `arrive` rate limit (3, then 1 per 20 s).

## Alternatives set aside

- Ageing out a « nothing heard » entry: the indicator would say « Synchronisé » without heads heard (`SyncedHonest`,
  the `SkipUnheard` mutant) — it hides the defect.
- Admitting a document before the root is read: a peer could make the guest store any document (§4.10; the
  `JudgeAdmitsAll` mutant).
- Resetting each peer's sync state when the scope grows: a full exchange for every variant read, and it relies on the
  peer answering a reset, which `sync.rs` does not promise for equal heads; holding uses the mechanism §9.4 already has.

## Proof (gate `gates/E2E3b.toml`)

- TLA+: `AdmissionHold` (liveness) and its wide configuration, with the mutants and witnesses of each rule, in
  `mise run tla` shard 3/3 (README « AdmissionHold »).
- Vitest, named, in `frontend/src/net/admission-hold.test.ts` and `scope.test.ts`: one test per rule AH-1..AH-6 and the
  defect's deterministic reproduction (two adapters, equal heads, the host's variant sync before the guest's refresh,
  fake timers past 60 s: both indicators « synced »); the existing `src/net` and `src/workspace` tests and
  `svelte-check` unchanged and green.
- Code mutants from a catalogue (`frontend/src/net/admission-hold.mutants.toml`: file, exact anchor, replacement),
  applied in a temporary copy, each killed by its own rule's test (M1 drop instead of hold → T1/R1, M2 judge before
  known → T2, M3 deliver past a held message → T4, M4 no count bound and M5 no byte floor → T3, M6 known never settles
  → T5, M7 no session restart → T6).
- The protocol module's tests (rule G-2: `spec.md` changes); spec §9.4 amended in its section.
- e2e (non-regression, not the proof): the class-A specs green first time under Chromium and WebKit; a GitHub candidate
  run green where no class-A spec failed a first attempt (its job logs' flaky list and its kept traces).
- Lints, inventory.
